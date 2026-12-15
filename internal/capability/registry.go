// Package capability loads reusable workflows from one directory.
package capability

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/dop251/goja"
	"github.com/google/jsonschema-go/jsonschema"
	"github.com/hicancan/local-runtime-mcp/internal/browser"
)

// Browser is implemented by the browser Bridge for resolving bound tabs.
type Browser interface {
	Tabs(context.Context, string) ([]browser.Tab, error)
}

// RunImage is an image emitted by a capability via emitImage().
type RunImage struct {
	Data     []byte
	MIMEType string
	Label    string
	Width    int
	Height   int
}

// RunRequest describes one scoped JS capability invocation.
type RunRequest struct {
	Name           string
	Title          string
	Script         string
	Input          map[string]any
	Scopes         []string
	Origins        []string
	Programs       []string
	ReadOnly       bool
	BrowserID      string
	TabID          string
	TargetURL      string
	SessionID      string
	YieldMS        int
	ValidateOutput func(any) (map[string]any, error)
	// RemoteBrowser limits browser access to the sandbox plus BrowserProfiles.
	RemoteBrowser   bool
	BrowserProfiles []string
}

// RunResult is the structured outcome of running a capability.
type RunResult struct {
	CellID     string         `json:"cell_id,omitempty"`
	Status     string         `json:"status"` // "done", "running", "error", "canceled"
	Title      string         `json:"title,omitempty"`
	Value      map[string]any `json:"value,omitempty"`
	Output     string         `json:"output,omitempty"`
	Error      string         `json:"error,omitempty"`
	DurationMS int64          `json:"duration_ms,omitempty"`
	Images     []RunImage     `json:"-"`
}

// ScriptRunner executes a scoped capability inside an isolated jsrt VM.
type ScriptRunner interface {
	RunCapability(ctx context.Context, req RunRequest) (RunResult, error)
}

// CallOptions configures one unified capability invocation.
type CallOptions struct {
	Name            string
	Input           map[string]any
	BrowserID       string
	TabID           string
	TargetURL       string
	SessionID       string
	YieldMS         int
	ReadOnly        bool
	AllowLocalOnly  bool
	Runner          ScriptRunner
	RemoteBrowser   bool
	BrowserProfiles []string
}

type Annotations struct {
	ReadOnlyHint    bool `json:"readOnlyHint"`
	DestructiveHint bool `json:"destructiveHint"`
	IdempotentHint  bool `json:"idempotentHint"`
	OpenWorldHint   bool `json:"openWorldHint"`
}

// Definition is the unified capability contract. Name comes from the relative
// file path: chatgpt/export.json is registered as chatgpt.export.
type Definition struct {
	Name         string          `json:"name"`
	Title        string          `json:"title,omitempty"`
	Description  string          `json:"description"`
	Disabled     bool            `json:"disabled,omitempty"`
	Scopes       []string        `json:"scopes"`
	Origins      []string        `json:"origins,omitempty"`
	Programs     []string        `json:"programs,omitempty"`
	InputSchema  json.RawMessage `json:"inputSchema"`
	OutputSchema json.RawMessage `json:"outputSchema"`
	Annotations  Annotations     `json:"annotations"`
}

// HasScope reports whether the capability declares scope.
func (d Definition) HasScope(scope string) bool {
	return contains(d.Scopes, scope)
}

// IsTabScoped reports whether this capability operates on one caller/owner-bound browser tab.
func (d Definition) IsTabScoped() bool {
	return d.HasScope("tab")
}

// IsLocalOnly reports whether this capability accesses host-local process or desktop primitives.
func (d Definition) IsLocalOnly() bool {
	return d.HasScope("proc") || d.HasScope("desktop")
}

var validScopes = map[string]bool{
	"tab":       true,
	"browser":   true,
	"fs.read":   true,
	"fs.write":  true,
	"proc":      true,
	"desktop":   true,
	"img":       true,
	"workflows": true,
}

type entry struct {
	definition Definition
	rawJSON    string
	script     string
	defPath    string
	scriptPath string
	input      *jsonschema.Resolved
	output     *jsonschema.Resolved
}

type Registry struct {
	mu       sync.RWMutex
	entries  map[string]entry
	browser  Browser
	runner   ScriptRunner
	root     string
	watchers []func()
	gitMu    sync.Mutex
}

// Root returns the resolved capabilities directory root, or "" if none is configured.
func (r *Registry) Root() string {
	if r == nil {
		return ""
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.root
}

// SetRunner attaches the default scoped JS engine used to execute capabilities.
func (r *Registry) SetRunner(runner ScriptRunner) {
	if r == nil {
		return
	}
	r.mu.Lock()
	r.runner = runner
	r.mu.Unlock()
}

// Watch calls changed after every reload so MCP tool lists stay synchronized.
func (r *Registry) Watch(changed func()) {
	if r == nil {
		return
	}
	r.mu.Lock()
	r.watchers = append(r.watchers, changed)
	r.mu.Unlock()
}

var (
	ErrInvalidInput    = errors.New("capability arguments do not match inputSchema")
	ErrTargetMissing   = errors.New("open the owner-configured target page in this browser profile")
	ErrTargetAmbiguous = errors.New("several target tabs are open; leave one matching tab")
	ErrBrowserTabs     = errors.New("target browser is unavailable")
)

var validName = regexp.MustCompile(`^[A-Za-z0-9_-]+(?:\.[A-Za-z0-9_-]+)*$`)

// Load reads and validates the complete capability tree before returning it.
func Load(directory string, executor Browser) (*Registry, error) {
	r := &Registry{entries: make(map[string]entry), browser: executor}
	if directory == "" {
		return r, nil
	}
	root, err := filepath.Abs(directory)
	if err != nil {
		return nil, fmt.Errorf("capability directory: %w", err)
	}
	info, err := os.Stat(root)
	if err != nil {
		return nil, fmt.Errorf("open configured workflow directory: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("configured workflow path is not a directory: %s", root)
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return nil, fmt.Errorf("resolve capability directory: %w", err)
	}
	entries, err := scan(root)
	if err != nil {
		return nil, err
	}
	r.root, r.entries = root, entries
	return r, nil
}

// scan reads the catalog tree and skips hidden directories and dependency trees.
func scan(root string) (map[string]entry, error) {
	entries := make(map[string]entry)
	err := filepath.WalkDir(root, func(path string, item fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if item.IsDir() && path != root && (strings.HasPrefix(item.Name(), ".") || item.Name() == "node_modules") {
			return filepath.SkipDir
		}
		if item.IsDir() || filepath.Ext(path) != ".json" {
			return nil
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		name := strings.ReplaceAll(filepath.ToSlash(strings.TrimSuffix(relative, ".json")), "/", ".")
		if filepath.Dir(relative) == "." || len(name) > 128 || !validName.MatchString(name) {
			return fmt.Errorf("capability %s: use a namespace/action file path with a valid tool name", relative)
		}
		if _, exists := entries[name]; exists {
			return fmt.Errorf("capability %s: duplicate tool name", relative)
		}
		loaded, err := loadEntry(path, name)
		if err != nil {
			return fmt.Errorf("capability %s: %w", relative, err)
		}
		entries[name] = loaded
		return nil
	})
	if err != nil {
		return nil, err
	}
	return entries, nil
}

// Reload validates the workflow directory before publishing a new catalog.
func (r *Registry) Reload() error {
	if r == nil || r.root == "" {
		return errors.New("capabilities are disabled")
	}
	r.gitMu.Lock()
	defer r.gitMu.Unlock()
	return r.reloadLocked()
}

func (r *Registry) reloadLocked() error {
	entries, err := scan(r.root)
	if err != nil {
		return err
	}
	r.replaceEntries(entries)
	return nil
}

func (r *Registry) replaceEntries(entries map[string]entry) {
	r.mu.Lock()
	r.entries = entries
	watchers := append([]func(){}, r.watchers...)
	r.mu.Unlock()
	for _, changed := range watchers {
		changed()
	}
}

func loadEntry(path, name string) (entry, error) {
	data, err := readRegularFile(path, 256<<10)
	if err != nil {
		return entry{}, fmt.Errorf("read definition: %w", err)
	}
	script, err := readRegularFile(strings.TrimSuffix(path, ".json")+".js", 1<<20)
	if err != nil {
		return entry{}, fmt.Errorf("read workflow implementation: %w", err)
	}
	return parseEntry(path, name, data, script)
}

func parseEntry(path, name string, data, script []byte) (entry, error) {
	if len(data) > 256<<10 {
		return entry{}, errors.New("workflow definition is too large")
	}
	if len(script) > 1<<20 || strings.TrimSpace(string(script)) == "" {
		return entry{}, errors.New("a nonempty same-named JavaScript implementation is required")
	}
	var file struct {
		Title        string          `json:"title"`
		Description  string          `json:"description"`
		Disabled     bool            `json:"disabled"`
		Scopes       []string        `json:"scopes"`
		Origins      []string        `json:"origins"`
		Programs     []string        `json:"programs"`
		InputSchema  json.RawMessage `json:"inputSchema"`
		OutputSchema json.RawMessage `json:"outputSchema"`
		Annotations  json.RawMessage `json:"annotations"`
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&file); err != nil {
		return entry{}, errors.New("invalid definition JSON or unknown definition field")
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return entry{}, errors.New("definition must contain one JSON object")
	}
	if strings.TrimSpace(file.Description) == "" {
		return entry{}, errors.New("description is required")
	}
	var declarations map[string]*bool
	if err := json.Unmarshal(file.Annotations, &declarations); err != nil || len(declarations) != 4 {
		return entry{}, errors.New("annotations must explicitly declare all four MCP hints")
	}
	for _, key := range []string{"readOnlyHint", "destructiveHint", "idempotentHint", "openWorldHint"} {
		if declarations[key] == nil {
			return entry{}, errors.New("annotations must explicitly declare all four MCP hints")
		}
	}
	var annotations Annotations
	_ = json.Unmarshal(file.Annotations, &annotations)
	if annotations.ReadOnlyHint && annotations.DestructiveHint {
		return entry{}, errors.New("a read-only capability cannot declare destructive effects")
	}
	scopes, err := normalizeScopes(file.Scopes)
	if err != nil {
		return entry{}, err
	}
	if contains(scopes, "tab") && contains(scopes, "browser") {
		return entry{}, errors.New("scopes cannot combine tab and browser")
	}
	if contains(scopes, "fs.write") && annotations.ReadOnlyHint {
		return entry{}, errors.New("fs.write scope requires readOnlyHint to be false")
	}
	if contains(scopes, "tab") && len(file.Origins) == 0 {
		return entry{}, errors.New("tab scope requires at least one allowed target origin")
	}
	if len(file.Origins) > 0 && !contains(scopes, "tab") && !contains(scopes, "browser") {
		return entry{}, errors.New("origins can only be declared with tab or browser scope")
	}
	origins := make([]string, 0, len(file.Origins))
	for _, raw := range file.Origins {
		u, err := url.Parse(raw)
		if err != nil || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
			return entry{}, errors.New("origins must be exact HTTP(S) origins without paths, queries or fragments")
		}
		origin, err := originOf(raw)
		if err != nil {
			return entry{}, errors.New("origins must be exact HTTP(S) origins")
		}
		if !contains(origins, origin) {
			origins = append(origins, origin)
		}
	}
	if len(file.Programs) > 0 && !contains(scopes, "proc") {
		return entry{}, errors.New("programs allowlist requires proc scope")
	}
	programs := make([]string, 0, len(file.Programs))
	for _, raw := range file.Programs {
		p := strings.TrimSpace(raw)
		if p == "" || strings.ContainsRune(p, 0) {
			return entry{}, errors.New("programs entries must be non-empty without null bytes")
		}
		if !contains(programs, p) {
			programs = append(programs, p)
		}
	}
	input, err := resolveSchema(file.InputSchema)
	if err != nil {
		return entry{}, fmt.Errorf("invalid inputSchema: %w", err)
	}
	output, err := resolveSchema(file.OutputSchema)
	if err != nil {
		return entry{}, fmt.Errorf("invalid outputSchema: %w", err)
	}
	scriptPath := strings.TrimSuffix(path, ".json") + ".js"
	if _, err := CompileScript(name, string(script)); err != nil {
		return entry{}, fmt.Errorf("invalid workflow JavaScript: %w", err)
	}
	loaded := entry{
		definition: Definition{
			Name:         name,
			Title:        file.Title,
			Description:  file.Description,
			Disabled:     file.Disabled,
			Scopes:       scopes,
			Origins:      origins,
			Programs:     programs,
			InputSchema:  file.InputSchema,
			OutputSchema: file.OutputSchema,
			Annotations:  annotations,
		},
		rawJSON:    string(data),
		script:     string(script),
		defPath:    path,
		scriptPath: scriptPath,
		input:      input,
		output:     output,
	}
	return loaded, nil
}

// CompileScript compiles a workflow implementation without executing it.
func CompileScript(name, script string) (*goja.Program, error) {
	return goja.Compile(name+".js", "(\n"+script+"\n)", false)
}

func normalizeScopes(raw []string) ([]string, error) {
	if len(raw) == 0 {
		return nil, errors.New("scopes is required and must declare at least one capability scope")
	}
	seen := make(map[string]bool, len(raw))
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		s := strings.TrimSpace(item)
		if !validScopes[s] {
			return nil, fmt.Errorf("unknown capability scope %q", item)
		}
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	sort.Strings(out)
	return out, nil
}

func resolveSchema(data []byte) (*jsonschema.Resolved, error) {
	var schema jsonschema.Schema
	if err := json.Unmarshal(data, &schema); err != nil || schema.Type != "object" {
		return nil, errors.New("schema must have type object")
	}
	return schema.Resolve(nil)
}

func readRegularFile(path string, limit int64) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > limit {
		return nil, errors.New("capability file must be a bounded regular file")
	}
	return os.ReadFile(path)
}

// List returns non-local-only capabilities (safe for remote MCP, web grants, and local clients).
func (r *Registry) List() []Definition {
	return r.definitions(false)
}

// AllDefinitions returns every registered capability including local-only (proc/desktop) tools.
func (r *Registry) AllDefinitions() []Definition {
	return r.definitions(true)
}

// Get looks up one capability definition by name.
func (r *Registry) Get(name string) (Definition, bool) {
	if r == nil {
		return Definition{}, false
	}
	r.mu.RLock()
	e, ok := r.entries[name]
	r.mu.RUnlock()
	if !ok {
		return Definition{}, false
	}
	return cloneDefinition(e.definition), true
}

func (r *Registry) definitions(includeLocalOnly bool) []Definition {
	result := make([]Definition, 0)
	if r == nil {
		return result
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, e := range r.entries {
		if e.definition.Disabled {
			continue
		}
		if !includeLocalOnly && e.definition.IsLocalOnly() {
			continue
		}
		result = append(result, cloneDefinition(e.definition))
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Name < result[j].Name })
	return result
}

func cloneDefinition(d Definition) Definition {
	d.InputSchema = append(json.RawMessage(nil), d.InputSchema...)
	d.OutputSchema = append(json.RawMessage(nil), d.OutputSchema...)
	d.Scopes = append([]string(nil), d.Scopes...)
	d.Origins = append([]string(nil), d.Origins...)
	d.Programs = append([]string(nil), d.Programs...)
	return d
}

// Call invokes one capability synchronously and returns its validated JSON output.
func (r *Registry) Call(ctx context.Context, name, browserID, tabID string, args map[string]any) (map[string]any, error) {
	res, err := r.Invoke(ctx, CallOptions{
		Name:           name,
		Input:          args,
		BrowserID:      browserID,
		TabID:          tabID,
		AllowLocalOnly: true,
	})
	if err != nil {
		return nil, err
	}
	if res.Status != "done" {
		if res.Error != "" {
			return nil, errors.New(res.Error)
		}
		return nil, errors.New("capability did not complete synchronously")
	}
	return res.Value, nil
}

// CallBound finds a unique tab at the owner's exact configured URL and invokes a tab-scoped capability.
func (r *Registry) CallBound(ctx context.Context, name, browserID, targetURL string, args map[string]any) (map[string]any, error) {
	if browserID == "" {
		return nil, ErrBrowserTabs
	}
	if targetURL == "" {
		return nil, ErrTargetMissing
	}
	res, err := r.Invoke(ctx, CallOptions{
		Name:           name,
		Input:          args,
		BrowserID:      browserID,
		TargetURL:      targetURL,
		AllowLocalOnly: false,
	})
	if err != nil {
		return nil, err
	}
	if res.Status != "done" {
		if res.Error != "" {
			return nil, errors.New(res.Error)
		}
		return nil, errors.New("capability did not complete synchronously")
	}
	return res.Value, nil
}

// Invoke is the single unified execution entry point for every capability in the catalog.
func (r *Registry) Invoke(ctx context.Context, opts CallOptions) (RunResult, error) {
	if err := ctx.Err(); err != nil {
		return RunResult{}, err
	}
	if r == nil {
		return RunResult{}, errors.New("capability is not registered")
	}
	r.mu.RLock()
	e, ok := r.entries[opts.Name]
	runner := opts.Runner
	if runner == nil {
		runner = r.runner
	}
	r.mu.RUnlock()
	if !ok {
		return RunResult{}, errors.New("capability is not registered")
	}
	if e.definition.Disabled {
		return RunResult{}, fmt.Errorf("capability %q is disabled", e.definition.Name)
	}
	if e.definition.IsLocalOnly() && !opts.AllowLocalOnly {
		return RunResult{}, fmt.Errorf("capability %q requires local-only scopes (%s)", e.definition.Name, strings.Join(e.definition.Scopes, ", "))
	}
	if opts.ReadOnly && (!e.definition.Annotations.ReadOnlyHint || e.definition.Annotations.DestructiveHint) {
		return RunResult{}, fmt.Errorf("read-only grant forbids capability %q", e.definition.Name)
	}
	args := opts.Input
	if args == nil {
		args = map[string]any{}
	}
	encoded, err := json.Marshal(args)
	if err != nil {
		return RunResult{}, errors.New("capability arguments must be JSON values")
	}
	var input map[string]any
	if err := json.Unmarshal(encoded, &input); err != nil || e.input.Validate(input) != nil {
		return RunResult{}, ErrInvalidInput
	}

	tabID := opts.TabID
	bound := opts.TargetURL != ""
	if e.definition.IsTabScoped() {
		if r.browser == nil || opts.BrowserID == "" || (tabID == "" && !bound) {
			return RunResult{}, errors.New("a browser instance and tab are required")
		}
		tabs, err := r.browser.Tabs(ctx, opts.BrowserID)
		if err != nil {
			if bound && ctx.Err() == nil {
				return RunResult{}, ErrBrowserTabs
			}
			return RunResult{}, err
		}
		found := false
		for _, tab := range tabs {
			if bound && tab.URL != opts.TargetURL || !bound && tab.ID != tabID {
				continue
			}
			if found {
				return RunResult{}, ErrTargetAmbiguous
			}
			// A connection can select the whole install or one exact profile.
			if tab.BrowserID != opts.BrowserID && tab.Profile != opts.BrowserID {
				return RunResult{}, errors.New("capability tab belongs to another browser instance")
			}
			origin, err := originOf(tab.URL)
			if err != nil || !contains(e.definition.Origins, origin) {
				return RunResult{}, errors.New("target origin is not allowed for capability")
			}
			tabID = tab.ID
			found = true
			if !bound {
				break
			}
		}
		if !found || tabID == "" {
			if bound {
				return RunResult{}, ErrTargetMissing
			}
			return RunResult{}, errors.New("capability tab is not present in the selected browser instance")
		}
	}

	if runner == nil {
		return RunResult{}, errors.New("capability script runner is unavailable")
	}

	title := e.definition.Title
	if title == "" {
		title = e.definition.Name
	}
	validateOut := func(raw any) (map[string]any, error) {
		data, err := json.Marshal(raw)
		if err != nil {
			return nil, errors.New("capability result is not JSON")
		}
		var output map[string]any
		if err := json.Unmarshal(data, &output); err != nil || output == nil || e.output.Validate(output) != nil {
			return nil, errors.New("capability result does not match outputSchema")
		}
		return output, nil
	}

	return runner.RunCapability(ctx, RunRequest{
		Name:            e.definition.Name,
		Title:           title,
		Script:          e.script,
		Input:           input,
		Scopes:          append([]string(nil), e.definition.Scopes...),
		Origins:         append([]string(nil), e.definition.Origins...),
		Programs:        append([]string(nil), e.definition.Programs...),
		ReadOnly:        e.definition.Annotations.ReadOnlyHint || opts.ReadOnly,
		BrowserID:       opts.BrowserID,
		TabID:           tabID,
		TargetURL:       opts.TargetURL,
		SessionID:       opts.SessionID,
		YieldMS:         opts.YieldMS,
		ValidateOutput:  validateOut,
		RemoteBrowser:   opts.RemoteBrowser,
		BrowserProfiles: opts.BrowserProfiles,
	})
}

func contains(values []string, wanted string) bool {
	for _, value := range values {
		if value == wanted {
			return true
		}
	}
	return false
}

// OriginOf normalizes and validates an exact HTTP(S) origin from a URL.
func OriginOf(raw string) (string, error) {
	return originOf(raw)
}

func originOf(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Opaque != "" || u.User != nil || u.Hostname() == "" || u.Scheme != "http" && u.Scheme != "https" {
		return "", errors.New("invalid target URL")
	}
	host, port := strings.ToLower(u.Hostname()), u.Port()
	if strings.ContainsAny(host, "* \\\t\r\n") {
		return "", errors.New("invalid target host")
	}
	if ip := net.ParseIP(host); ip != nil {
		host = ip.String()
	}
	if port != "" {
		number, err := strconv.Atoi(port)
		if err != nil || number < 0 || number > 65535 {
			return "", errors.New("invalid target port")
		}
	}
	if u.Scheme == "http" && port == "80" || u.Scheme == "https" && port == "443" {
		port = ""
	}
	if port != "" {
		host = net.JoinHostPort(host, port)
	} else if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	return u.Scheme + "://" + host, nil
}
