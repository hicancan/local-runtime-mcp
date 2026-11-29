package capability

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// GitCommit summarizes one commit touching a capability's files.
type GitCommit struct {
	Hash      string `json:"hash"`
	ShortHash string `json:"short_hash"`
	Timestamp int64  `json:"timestamp"` // Unix seconds
	Author    string `json:"author"`
	Message   string `json:"message"`
}

// GitHistory is the per-capability Git timeline sliced from the shared capabilities repo.
type GitHistory struct {
	Available   bool        `json:"available"`
	RepoRoot    string      `json:"repo_root,omitempty"`
	Dirty       bool        `json:"dirty"`
	WorkingDiff string      `json:"working_diff,omitempty"`
	Commits     []GitCommit `json:"commits"`
}

var validGitHash = regexp.MustCompile(`^[0-9a-f]{7,40}$`)

func findGitRepo(dir string) (string, error) {
	if _, err := exec.LookPath("git"); err != nil {
		return "", errors.New("git executable not found")
	}
	out, err := runGit(dir, "rev-parse", "--show-toplevel")
	if err != nil {
		if strings.Contains(err.Error(), "not a git repository") {
			return "", nil
		}
		return "", err
	}
	return filepath.Abs(strings.TrimSpace(out))
}

func sameGitDir(left, right string) bool {
	a, errA := os.Stat(left)
	b, errB := os.Stat(right)
	return errA == nil && errB == nil && os.SameFile(a, b)
}

// ensureGitRepo initializes a workflow repository only for an explicit write.
func (r *Registry) ensureGitRepo() (string, error) {
	repoRoot, err := findGitRepo(r.root)
	if err != nil || repoRoot != "" {
		return repoRoot, err
	}
	if _, err := runGit(r.root, "init", "--initial-branch=main"); err != nil {
		return "", fmt.Errorf("git init: %w", err)
	}
	catalog, err := scan(r.root)
	if err != nil {
		return "", err
	}
	var paths []string
	for _, workflow := range catalog {
		paths = append(paths, workflow.defPath, workflow.scriptPath)
	}
	if err := commitGitPaths(r.root, gitRelativePaths(r.root, paths), "workflow: initial snapshot"); err != nil {
		return "", err
	}
	return r.root, nil
}

// DirtyNames returns the set of capability names that currently have uncommitted local edits.
func (r *Registry) DirtyNames() map[string]bool {
	out := map[string]bool{}
	if r == nil || r.root == "" {
		return out
	}
	r.gitMu.Lock()
	repoRoot, err := findGitRepo(r.root)
	if err != nil || repoRoot == "" {
		r.gitMu.Unlock()
		return out
	}
	relRoot, err := filepath.Rel(repoRoot, r.root)
	if err != nil {
		r.gitMu.Unlock()
		return out
	}
	args := []string{"status", "--porcelain", "--no-renames", "--untracked-files=all", "-z", "--", filepath.ToSlash(relRoot)}
	raw, err := runGit(repoRoot, args...)
	r.gitMu.Unlock()
	if err != nil || strings.TrimSpace(raw) == "" {
		return out
	}
	for line := range strings.SplitSeq(raw, "\x00") {
		if len(line) < 4 {
			continue
		}
		pathPart := line[3:]
		abs := filepath.Join(repoRoot, filepath.FromSlash(pathPart))
		rel, err := filepath.Rel(r.root, abs)
		if err != nil || strings.HasPrefix(rel, "..") {
			continue
		}
		ext := filepath.Ext(rel)
		if ext != ".json" && ext != ".js" {
			continue
		}
		name := strings.ReplaceAll(filepath.ToSlash(strings.TrimSuffix(rel, ext)), "/", ".")
		if strings.Contains(name, ".") && validName.MatchString(name) {
			out[name] = true
		}
	}
	return out
}

// History returns the per-capability Git commit log and any uncommitted working-tree diff.
func (r *Registry) History(name string, limit int) (GitHistory, error) {
	hist := GitHistory{Commits: []GitCommit{}}
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	defPath, scriptPath, err := capabilityFiles(r.root, name)
	if err != nil {
		return hist, err
	}
	r.gitMu.Lock()
	defer r.gitMu.Unlock()

	repoRoot, err := findGitRepo(r.root)
	if err != nil || repoRoot == "" {
		return hist, err
	}
	hist.Available = true
	hist.RepoRoot = repoRoot

	relDef, err1 := filepath.Rel(repoRoot, defPath)
	relJS, err2 := filepath.Rel(repoRoot, scriptPath)
	if err1 != nil || err2 != nil {
		return hist, errors.New("capability path outside git repository")
	}
	p1, p2 := filepath.ToSlash(relDef), filepath.ToSlash(relJS)

	rawLog, err := runGit(repoRoot, "log", "-n", strconv.Itoa(limit), "--format=%H%x1f%h%x1f%at%x1f%an%x1f%s", "--", p1, p2)
	if err == nil && strings.TrimSpace(rawLog) != "" {
		for _, line := range strings.Split(strings.TrimSpace(rawLog), "\n") {
			parts := strings.SplitN(line, "\x1f", 5)
			if len(parts) < 5 {
				continue
			}
			ts, _ := strconv.ParseInt(parts[2], 10, 64)
			hist.Commits = append(hist.Commits, GitCommit{
				Hash:      parts[0],
				ShortHash: parts[1],
				Timestamp: ts,
				Author:    parts[3],
				Message:   parts[4],
			})
		}
	}

	statusOut, err := runGit(repoRoot, "status", "--porcelain", "--", p1, p2)
	if err == nil && strings.TrimSpace(statusOut) != "" {
		hist.Dirty = true
		if diffOut, derr := runGit(repoRoot, "diff", "HEAD", "--", p1, p2); derr == nil && strings.TrimSpace(diffOut) != "" {
			hist.WorkingDiff = diffOut
		} else if diffOut, derr := runGit(repoRoot, "diff", "--", p1, p2); derr == nil && strings.TrimSpace(diffOut) != "" {
			hist.WorkingDiff = diffOut
		} else {
			hist.WorkingDiff = statusOut
		}
	}
	return hist, nil
}

// CommitDiff returns the unified diff for one historical commit scoped strictly to this capability's files.
func (r *Registry) CommitDiff(name, hash string) (string, error) {
	hash = strings.TrimSpace(strings.ToLower(hash))
	if !validGitHash.MatchString(hash) {
		return "", errors.New("invalid git commit hash")
	}
	defPath, scriptPath, err := capabilityFiles(r.root, name)
	if err != nil {
		return "", err
	}
	r.gitMu.Lock()
	defer r.gitMu.Unlock()

	repoRoot, err := findGitRepo(r.root)
	if err != nil {
		return "", err
	}
	if repoRoot == "" {
		return "", errors.New("workflow Git history is unavailable")
	}
	relDef, _ := filepath.Rel(repoRoot, defPath)
	relJS, _ := filepath.Rel(repoRoot, scriptPath)
	return runGit(repoRoot, "show", "--format=", "--patch", hash, "--", filepath.ToSlash(relDef), filepath.ToSlash(relJS))
}

// Rollback validates and commits historical workflow files without changing unrelated paths.
func (r *Registry) Rollback(name, hash string) (ManagedCapability, error) {
	hash = strings.TrimSpace(strings.ToLower(hash))
	if !validGitHash.MatchString(hash) {
		return ManagedCapability{}, errors.New("invalid git commit hash")
	}
	defPath, scriptPath, err := capabilityFiles(r.root, name)
	if err != nil {
		return ManagedCapability{}, err
	}
	name = strings.TrimSpace(name)
	r.gitMu.Lock()
	defer r.gitMu.Unlock()
	repoRoot, err := findGitRepo(r.root)
	if err != nil {
		return ManagedCapability{}, err
	}
	if repoRoot == "" {
		return ManagedCapability{}, errors.New("workflow Git history is unavailable")
	}
	rels := gitRelativePaths(repoRoot, []string{defPath, scriptPath})
	if len(rels) != 2 {
		return ManagedCapability{}, errors.New("workflow paths must belong to the Git repository")
	}
	status, err := runGit(repoRoot, append([]string{"status", "--porcelain", "--"}, rels...)...)
	if err != nil {
		return ManagedCapability{}, err
	}
	if status != "" {
		return ManagedCapability{}, errors.New("commit the local workflow changes before restoring Git history")
	}
	defJSON, err := runGit(repoRoot, "show", hash+":"+rels[0])
	if err != nil {
		return ManagedCapability{}, fmt.Errorf("read historical workflow definition: %w", err)
	}
	script, err := runGit(repoRoot, "show", hash+":"+rels[1])
	if err != nil {
		return ManagedCapability{}, fmt.Errorf("read historical workflow script: %w", err)
	}
	if _, err := parseEntry(defPath, name, []byte(defJSON), []byte(script)); err != nil {
		return ManagedCapability{}, fmt.Errorf("historical workflow is invalid: %w", err)
	}
	changes := []workflowFileChange{{defPath, []byte(defJSON)}, {scriptPath, []byte(script)}}
	if err := r.changeWorkflowFiles(repoRoot, changes, fmt.Sprintf("workflow(%s): restore %.7s", name, hash)); err != nil {
		return ManagedCapability{}, err
	}
	return r.managedWorkflow(name), nil
}

// CommitDirty validates and records external working-tree changes to one workflow.
func (r *Registry) CommitDirty(name, message string) error {
	defPath, scriptPath, err := capabilityFiles(r.root, name)
	if err != nil {
		return err
	}
	r.gitMu.Lock()
	defer r.gitMu.Unlock()
	catalog, err := scan(r.root)
	if err != nil {
		return err
	}
	msg := strings.TrimSpace(message)
	if msg == "" {
		msg = fmt.Sprintf("workflow(%s): snapshot local edits", strings.TrimSpace(name))
	}
	repoRoot, err := r.ensureGitRepo()
	if err != nil {
		return err
	}
	rels := gitRelativePaths(repoRoot, []string{defPath, scriptPath})
	if len(rels) != 2 {
		return errors.New("workflow paths must belong to the Git repository")
	}
	if err := commitGitPaths(repoRoot, rels, msg); err != nil {
		return err
	}
	r.replaceEntries(catalog)
	return nil
}

// gitForEdit preserves local workflow editing when Git or a commit identity is unavailable.
func (r *Registry) gitForEdit() (string, error) {
	if _, err := exec.LookPath("git"); err != nil {
		return "", nil
	}
	if _, err := runGit(r.root, "-c", "user.useConfigOnly=true", "var", "GIT_AUTHOR_IDENT"); err != nil {
		return "", nil
	}
	return r.ensureGitRepo()
}

func gitRelativePaths(repoRoot string, absPaths []string) []string {
	rels := make([]string, 0, len(absPaths))
	for _, abs := range absPaths {
		rel, err := filepath.Rel(repoRoot, abs)
		if err != nil || strings.HasPrefix(rel, "..") {
			continue
		}
		rels = append(rels, filepath.ToSlash(rel))
	}
	return rels
}

func commitGitPaths(repoRoot string, rels []string, message string) (err error) {
	if len(rels) == 0 {
		return nil
	}
	statusArgs := append([]string{"status", "--porcelain", "--no-renames", "--untracked-files=all", "-z", "--"}, rels...)
	status, err := runGit(repoRoot, statusArgs...)
	if err != nil || status == "" {
		return err
	}
	var untracked []string
	for record := range strings.SplitSeq(status, "\x00") {
		if strings.HasPrefix(record, "?? ") {
			untracked = append(untracked, record[3:])
		}
	}
	committed := false
	if len(untracked) > 0 {
		defer func() {
			if !committed {
				_, restoreErr := runGit(repoRoot, append([]string{"reset", "--"}, untracked...)...)
				err = errors.Join(err, restoreErr)
			}
		}()
		if _, err := runGit(repoRoot, append([]string{"add", "--intent-to-add", "--"}, untracked...)...); err != nil {
			return err
		}
	}
	var changes string
	diffArgs := []string{"diff", "--name-only", "--no-renames", "-z"}
	if _, err := runGit(repoRoot, "rev-parse", "--verify", "HEAD"); err == nil {
		changes, err = runGit(repoRoot, append(diffArgs, append([]string{"HEAD", "--"}, rels...)...)...)
		if err != nil {
			return err
		}
	} else {
		unstaged, err := runGit(repoRoot, append(diffArgs, append([]string{"--"}, rels...)...)...)
		if err != nil {
			return err
		}
		staged, err := runGit(repoRoot, append(diffArgs, append([]string{"--cached", "--"}, rels...)...)...)
		if err != nil {
			return err
		}
		changes = unstaged + staged
	}
	if changes == "" {
		return nil
	}
	paths := strings.Split(strings.TrimSuffix(changes, "\x00"), "\x00")
	commitArgs := append([]string{"--only", "-m", message, "--"}, paths...)
	_, err = runGitCommit(repoRoot, commitArgs...)
	committed = err == nil
	return err
}

func runGit(dir string, args ...string) (string, error) {
	return runGitWithEnv(dir, nil, args...)
}

func runGitWithEnv(dir string, env []string, args ...string) (string, error) {
	return gitCommand(context.Background(), dir, env, args...)
}

func runRemoteGit(dir string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Second)
	defer cancel()
	return gitCommand(ctx, dir, []string{
		"GIT_ALLOW_PROTOCOL=file:http:https:ssh",
		"GIT_TERMINAL_PROMPT=0",
		"GCM_INTERACTIVE=never",
		"GIT_LFS_SKIP_SMUDGE=1",
	}, args...)
}

func gitCommand(ctx context.Context, dir string, env []string, args ...string) (string, error) {
	full := []string{"-c", "core.quotepath=false"}
	if dir != "" {
		full = append(full, "-C", dir)
	}
	cmd := exec.CommandContext(ctx, "git", append(full, args...)...)
	cmd.WaitDelay = 2 * time.Second
	configureCommand(cmd)
	for _, variable := range os.Environ() {
		name, _, _ := strings.Cut(variable, "=")
		name = strings.ToUpper(name)
		switch name {
		case "GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR", "GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES":
			continue
		}
		if strings.HasPrefix(name, "GIT_AUTHOR_") || strings.HasPrefix(name, "GIT_COMMITTER_") {
			continue
		}
		cmd.Env = append(cmd.Env, variable)
	}
	cmd.Env = append(cmd.Env, "LC_ALL=C")
	cmd.Env = append(cmd.Env, env...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return stdout.String(), errors.New(msg)
	}
	return stdout.String(), nil
}

func runGitCommit(dir string, commitArgs ...string) (string, error) {
	args := []string{"-c", "user.useConfigOnly=true", "commit"}
	if len(commitArgs) == 1 && !strings.HasPrefix(commitArgs[0], "-") {
		args = append(args, "-m", commitArgs[0])
	} else {
		args = append(args, commitArgs...)
	}
	return runGit(dir, args...)
}

// ImportResult summarizes workflows imported from an external Git repository.
type ImportResult struct {
	RepoURL  string   `json:"repo_url"`
	Commit   string   `json:"commit,omitempty"`
	Imported []string `json:"imported"`
	Skipped  []string `json:"skipped,omitempty"`
}

// GitRemoteStatus describes the local workflows Git repository's remote sync configuration.
type GitRemoteStatus struct {
	Available bool   `json:"available"`
	RepoRoot  string `json:"repo_root,omitempty"`
	Branch    string `json:"branch,omitempty"`
	RemoteURL string `json:"remote_url,omitempty"`
	Dirty     bool   `json:"dirty"`
	Output    string `json:"output,omitempty"`
}
