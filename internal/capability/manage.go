package capability

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// ManagedCapability is the full owner-facing view of one saved capability.
type ManagedCapability struct {
	Definition Definition `json:"definition"`
	DefJSON    string     `json:"definition_json,omitempty"`
	Script     string     `json:"script,omitempty"`
	DefPath    string     `json:"definition_path"`
	ScriptPath string     `json:"script_path"`
	DirPath    string     `json:"dir_path"`
	Dirty      bool       `json:"dirty,omitempty"`
}

// CapabilityDetail combines the live capability definition/code with its per-capability Git timeline.
type CapabilityDetail struct {
	ManagedCapability
	History GitHistory `json:"history"`
}

// ManageList returns every capability on disk (including disabled ones) with local file paths and Git dirty flags.
func (r *Registry) ManageList() []ManagedCapability {
	out := make([]ManagedCapability, 0)
	if r == nil {
		return out
	}
	if r.root != "" {
		_ = r.Reload()
	}
	dirty := r.DirtyNames()
	r.mu.RLock()
	for _, e := range r.entries {
		out = append(out, ManagedCapability{
			Definition: cloneDefinition(e.definition),
			DefPath:    e.defPath,
			ScriptPath: e.scriptPath,
			DirPath:    filepath.Dir(e.defPath),
			Dirty:      dirty[e.definition.Name],
		})
	}
	r.mu.RUnlock()
	sort.Slice(out, func(i, j int) bool { return out[i].Definition.Name < out[j].Definition.Name })
	return out
}

// Inspect returns full definition JSON, script source, local paths, and Git history for one capability.
func (r *Registry) Inspect(name string, historyLimit int) (CapabilityDetail, error) {
	if r == nil || r.root == "" {
		return CapabilityDetail{}, errors.New("capability directory is not configured")
	}
	// Reload if the file was modified externally so Studio always shows live disk content.
	_ = r.Reload()

	r.mu.RLock()
	e, ok := r.entries[name]
	r.mu.RUnlock()
	if !ok {
		return CapabilityDetail{}, fmt.Errorf("capability %q not found", name)
	}
	hist, _ := r.History(name, historyLimit)
	return CapabilityDetail{
		ManagedCapability: ManagedCapability{
			Definition: cloneDefinition(e.definition),
			DefJSON:    e.rawJSON,
			Script:     e.script,
			DefPath:    e.defPath,
			ScriptPath: e.scriptPath,
			DirPath:    filepath.Dir(e.defPath),
			Dirty:      hist.Dirty,
		},
		History: hist,
	}, nil
}

// Save validates and publishes one workflow, recording it when Git is configured.
func (r *Registry) Save(name string, definitionJSON []byte, script string, commitMsg string) (ManagedCapability, error) {
	if r == nil || r.root == "" {
		return ManagedCapability{}, errors.New("workflows directory is not configured")
	}
	defPath, scriptPath, err := capabilityFiles(r.root, name)
	if err != nil {
		return ManagedCapability{}, err
	}
	formatted, err := formatDefinitionJSON(definitionJSON)
	if err != nil {
		return ManagedCapability{}, err
	}
	name = strings.TrimSpace(name)
	if _, err := parseEntry(defPath, name, formatted, []byte(script)); err != nil {
		return ManagedCapability{}, err
	}

	r.gitMu.Lock()
	defer r.gitMu.Unlock()
	repoRoot, err := r.gitForEdit()
	if err != nil {
		return ManagedCapability{}, err
	}
	commitMsg = strings.TrimSpace(commitMsg)
	if commitMsg == "" {
		action := "create"
		if _, err := os.Lstat(defPath); err == nil {
			action = "update"
		}
		commitMsg = fmt.Sprintf("workflow(%s): %s", name, action)
	}
	changes := []workflowFileChange{{defPath, formatted}, {scriptPath, []byte(script)}}
	if err := r.changeWorkflowFiles(repoRoot, changes, commitMsg); err != nil {
		return ManagedCapability{}, err
	}
	return r.managedWorkflow(name), nil
}

// SetEnabled changes the workflow definition without committing edits to its script.
func (r *Registry) SetEnabled(name string, enabled bool) (ManagedCapability, error) {
	if r == nil || r.root == "" {
		return ManagedCapability{}, errors.New("workflows directory is not configured")
	}
	defPath, _, err := capabilityFiles(r.root, name)
	if err != nil {
		return ManagedCapability{}, err
	}
	name = strings.TrimSpace(name)
	r.gitMu.Lock()
	defer r.gitMu.Unlock()

	raw, err := readRegularFile(defPath, 256<<10)
	if err != nil {
		return ManagedCapability{}, fmt.Errorf("read workflow %q: %w", name, err)
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil || obj == nil {
		return ManagedCapability{}, errors.New("invalid workflow definition JSON")
	}
	var disabled bool
	if raw := obj["disabled"]; raw != nil {
		if err := json.Unmarshal(raw, &disabled); err != nil {
			return ManagedCapability{}, errors.New("invalid workflow disabled flag")
		}
	}
	if enabled == !disabled {
		if err := r.reloadLocked(); err != nil {
			return ManagedCapability{}, err
		}
		return r.managedWorkflow(name), nil
	}
	action := "enable"
	if enabled {
		delete(obj, "disabled")
	} else {
		action = "disable"
		obj["disabled"] = json.RawMessage("true")
	}
	updated, err := json.MarshalIndent(obj, "", "  ")
	if err != nil {
		return ManagedCapability{}, err
	}

	repoRoot, err := r.gitForEdit()
	if err != nil {
		return ManagedCapability{}, err
	}
	if err := r.changeWorkflowFiles(repoRoot, []workflowFileChange{{defPath, append(updated, '\n')}}, fmt.Sprintf("workflow(%s): %s", name, action)); err != nil {
		return ManagedCapability{}, err
	}
	return r.managedWorkflow(name), nil
}

// Delete removes one workflow's files and publishes the new catalog.
func (r *Registry) Delete(name string) error {
	if r == nil || r.root == "" {
		return errors.New("workflows directory is not configured")
	}
	defPath, scriptPath, err := capabilityFiles(r.root, name)
	if err != nil {
		return err
	}
	r.gitMu.Lock()
	defer r.gitMu.Unlock()
	if _, err := os.Lstat(defPath); err != nil {
		return fmt.Errorf("workflow %q not found: %w", name, err)
	}
	repoRoot, err := r.gitForEdit()
	if err != nil {
		return err
	}
	return r.changeWorkflowFiles(repoRoot, []workflowFileChange{{defPath, nil}, {scriptPath, nil}}, fmt.Sprintf("workflow(%s): delete", strings.TrimSpace(name)))
}

func (r *Registry) managedWorkflow(name string) ManagedCapability {
	r.mu.RLock()
	e := r.entries[name]
	r.mu.RUnlock()
	return ManagedCapability{
		Definition: cloneDefinition(e.definition),
		DefJSON:    e.rawJSON,
		Script:     e.script,
		DefPath:    e.defPath,
		ScriptPath: e.scriptPath,
		DirPath:    filepath.Dir(e.defPath),
	}
}

type workflowFileChange struct {
	path string
	data []byte
}

// changeWorkflowFiles publishes the new catalog after validation and Git commit.
func (r *Registry) changeWorkflowFiles(repoRoot string, changes []workflowFileChange, message string) (err error) {
	folder, err := os.OpenRoot(r.root)
	if err != nil {
		return err
	}
	defer folder.Close()
	paths := make([]string, len(changes))
	relative := make([]string, len(changes))
	previous := make([][]byte, len(changes))
	for i, change := range changes {
		paths[i] = change.path
		relative[i], err = filepath.Rel(r.root, change.path)
		if err != nil {
			return err
		}
		info, err := folder.Lstat(relative[i])
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || info.Size() > 1<<20 {
			return errors.New("workflow changes require bounded regular files")
		}
		previous[i], err = folder.ReadFile(relative[i])
		if err != nil {
			return err
		}
	}
	var touched int
	defer func() {
		if err != nil {
			for i := range touched {
				err = errors.Join(err, writeWorkflowFile(folder, relative[i], previous[i]))
			}
		}
	}()
	for i, change := range changes {
		if err := writeWorkflowFile(folder, relative[i], change.data); err != nil {
			return err
		}
		touched++
	}
	catalog, err := scan(r.root)
	if err != nil {
		return err
	}
	if repoRoot != "" {
		rels := gitRelativePaths(repoRoot, paths)
		if len(rels) != len(paths) {
			return errors.New("workflow paths must belong to the Git repository")
		}
		if err := commitGitPaths(repoRoot, rels, message); err != nil {
			return fmt.Errorf("record workflow changes: %w", err)
		}
	}
	r.replaceEntries(catalog)
	return nil
}

func writeWorkflowFile(folder *os.Root, path string, data []byte) error {
	if data == nil {
		if err := folder.Remove(path); !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	dir := filepath.Dir(path)
	if err := folder.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	temp := filepath.Join(dir, ".lrmcp-workflow-"+rand.Text()+".tmp")
	file, err := folder.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	defer folder.Remove(temp)
	_, writeErr := file.Write(data)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return err
	}
	return folder.Rename(temp, path)
}

// ResolveOpenPath returns the validated local path for opening a capability's script, definition, or directory.
func (r *Registry) ResolveOpenPath(name, target string) (string, error) {
	if r == nil || r.root == "" {
		return "", errors.New("capability directory is not configured")
	}
	defPath, scriptPath, err := capabilityFiles(r.root, name)
	if err != nil {
		return "", err
	}
	switch target {
	case "definition", "json":
		if _, err := os.Stat(defPath); err != nil {
			return "", fmt.Errorf("capability %q definition not found", name)
		}
		return defPath, nil
	case "dir", "folder":
		dir := filepath.Dir(defPath)
		if _, err := os.Stat(dir); err != nil {
			return "", fmt.Errorf("capability %q folder not found", name)
		}
		return dir, nil
	default:
		if _, err := os.Stat(scriptPath); err != nil {
			return "", fmt.Errorf("capability %q script not found", name)
		}
		return scriptPath, nil
	}
}

// capabilityFiles maps namespace.action into validated .json and .js file paths under root.
func capabilityFiles(root, name string) (string, string, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 128 || !validName.MatchString(name) || !strings.Contains(name, ".") {
		return "", "", errors.New("capability name must be namespace.action (alphanumeric, -, _)")
	}
	parts := strings.Split(name, ".")
	for _, p := range parts {
		if p == "" || strings.HasPrefix(p, ".") {
			return "", "", errors.New("invalid capability name segment")
		}
	}
	rel := filepath.Join(parts...)
	base := filepath.Join(root, rel)
	cleanRoot := filepath.Clean(root)
	cleanBase := filepath.Clean(base)
	if !strings.HasPrefix(strings.ToLower(cleanBase), strings.ToLower(cleanRoot+string(filepath.Separator))) {
		return "", "", errors.New("capability path escapes root directory")
	}
	return cleanBase + ".json", cleanBase + ".js", nil
}

func formatDefinitionJSON(raw []byte) ([]byte, error) {
	var buf bytes.Buffer
	if err := json.Indent(&buf, bytes.TrimSpace(raw), "", "  "); err != nil {
		return nil, errors.New("invalid definition JSON")
	}
	buf.WriteByte('\n')
	return buf.Bytes(), nil
}
