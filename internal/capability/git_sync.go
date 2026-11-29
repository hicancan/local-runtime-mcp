package capability

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type importFile struct {
	path string
	data string
}

// ImportFromGit validates a source and commits the selected new workflows in one batch.
func (r *Registry) ImportFromGit(repoURL, ref string, selected []string) (ImportResult, error) {
	if r == nil || r.root == "" {
		return ImportResult{}, errors.New("workflows directory is not configured")
	}
	repoURL, ref = strings.TrimSpace(repoURL), strings.TrimSpace(ref)
	if err := validateGitLocation(repoURL); err != nil {
		return ImportResult{}, err
	}
	if strings.HasPrefix(ref, "-") || strings.ContainsAny(ref, "\r\n\x00") {
		return ImportResult{}, errors.New("invalid Git branch or tag")
	}
	expanded, err := runGit("", "ls-remote", "--get-url", "--", repoURL)
	if err != nil {
		return ImportResult{}, errors.New("could not resolve workflow source")
	}
	if err := validateGitLocation(strings.TrimSpace(expanded)); err != nil {
		return ImportResult{}, fmt.Errorf("resolved workflow source: %w", err)
	}

	tmpDir, err := os.MkdirTemp("", "lrmcp-wf-import-*")
	if err != nil {
		return ImportResult{}, err
	}
	defer os.RemoveAll(tmpDir)

	cloneArgs := []string{"clone", "--depth", "1", "--no-local"}
	if ref != "" {
		cloneArgs = append(cloneArgs, "--branch", ref)
	}
	cloneArgs = append(cloneArgs, "--", repoURL, tmpDir)
	if _, err := runRemoteGit("", cloneArgs...); err != nil {
		return ImportResult{}, fmt.Errorf("clone workflow source: %w", err)
	}
	sha, err := runGit(tmpDir, "rev-parse", "--short", "HEAD")
	if err != nil {
		return ImportResult{}, err
	}

	scanRoot := tmpDir
	if info, err := os.Lstat(filepath.Join(tmpDir, "workflows")); err == nil && info.IsDir() {
		scanRoot = filepath.Join(tmpDir, "workflows")
	}
	discovered, err := scan(scanRoot)
	if err != nil {
		return ImportResult{}, fmt.Errorf("validate imported workflows: %w", err)
	}
	if len(discovered) == 0 {
		return ImportResult{}, errors.New("no workflow file pairs found in repository")
	}
	names := make([]string, 0, len(discovered))
	if len(selected) == 0 {
		for name := range discovered {
			names = append(names, name)
		}
	} else {
		seen := make(map[string]bool, len(selected))
		for _, item := range selected {
			name := strings.TrimSpace(item)
			if _, ok := discovered[name]; !ok {
				return ImportResult{}, fmt.Errorf("workflow %q was not found in the source repository", name)
			}
			if !seen[name] {
				seen[name] = true
				names = append(names, name)
			}
		}
	}
	sort.Strings(names)
	return r.applyImport(repoURL, strings.TrimSpace(sha), discovered, names)
}

func (r *Registry) applyImport(repoURL, sourceCommit string, discovered map[string]entry, names []string) (ImportResult, error) {
	r.gitMu.Lock()
	defer r.gitMu.Unlock()

	current, err := scan(r.root)
	if err != nil {
		return ImportResult{}, fmt.Errorf("validate the local workflow library: %w", err)
	}
	result := ImportResult{RepoURL: repoURL, Commit: sourceCommit, Imported: []string{}}
	var files []importFile
	for _, name := range names {
		source := discovered[name]
		if local, exists := current[name]; exists {
			if local.rawJSON != source.rawJSON || local.script != source.script {
				return ImportResult{}, fmt.Errorf("workflow %q already exists with different content", name)
			}
			result.Skipped = append(result.Skipped, name)
			continue
		}
		defPath, scriptPath, err := capabilityFiles(r.root, name)
		if err != nil {
			return ImportResult{}, err
		}
		for _, path := range []string{defPath, scriptPath} {
			if _, err := os.Lstat(path); err == nil {
				return ImportResult{}, fmt.Errorf("workflow %q collides with an existing local file", name)
			} else if !errors.Is(err, os.ErrNotExist) {
				return ImportResult{}, err
			}
		}
		files = append(files, importFile{defPath, source.rawJSON}, importFile{scriptPath, source.script})
		result.Imported = append(result.Imported, name)
	}
	if len(files) == 0 {
		return result, nil
	}

	repoRoot, err := r.ensureGitRepo()
	if err != nil {
		return ImportResult{}, err
	}
	paths := make([]string, len(files))
	for i, file := range files {
		paths[i] = file.path
	}
	rels := gitRelativePaths(repoRoot, paths)
	if len(rels) != len(paths) {
		return ImportResult{}, errors.New("workflow import paths must belong to the workflow repository")
	}
	status, err := runGit(repoRoot, append([]string{"status", "--porcelain", "--"}, rels...)...)
	if err != nil {
		return ImportResult{}, err
	}
	if status != "" {
		return ImportResult{}, errors.New("import would replace uncommitted local workflow changes")
	}
	if ignored, err := runGit(repoRoot, append([]string{"check-ignore", "--"}, rels...)...); err == nil && ignored != "" {
		return ImportResult{}, errors.New("destination workflow files are excluded by Git ignore rules")
	}

	root, err := os.OpenRoot(r.root)
	if err != nil {
		return ImportResult{}, err
	}
	defer root.Close()
	written := make([]string, 0, len(files))
	keepFiles := false
	defer func() {
		if !keepFiles {
			for _, path := range written {
				_ = root.Remove(path)
			}
		}
	}()
	for _, file := range files {
		path, err := filepath.Rel(r.root, file.path)
		if err != nil {
			return ImportResult{}, err
		}
		if err := root.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return ImportResult{}, err
		}
		f, err := root.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err != nil {
			return ImportResult{}, err
		}
		written = append(written, path)
		_, writeErr := f.WriteString(file.data)
		if err := errors.Join(writeErr, f.Close()); err != nil {
			return ImportResult{}, err
		}
	}
	catalog, err := scan(r.root)
	if err != nil {
		return ImportResult{}, err
	}
	message := fmt.Sprintf("workflow: import %d from %s", len(result.Imported), sourceCommit)
	if err := commitGitPaths(repoRoot, rels, message); err != nil {
		return ImportResult{}, fmt.Errorf("commit imported workflows: %w", err)
	}
	keepFiles = true
	r.replaceEntries(catalog)
	return result, nil
}

// RemoteStatus inspects a standalone workflow library's Git origin and local changes.
func (r *Registry) RemoteStatus() (GitRemoteStatus, error) {
	if r == nil || r.root == "" {
		return GitRemoteStatus{}, errors.New("workflows directory is not configured")
	}
	r.gitMu.Lock()
	defer r.gitMu.Unlock()
	return workflowGitStatus(r.root)
}

func workflowGitStatus(root string) (GitRemoteStatus, error) {
	repoRoot, err := findGitRepo(root)
	if err != nil {
		return GitRemoteStatus{}, err
	}
	if repoRoot == "" {
		return GitRemoteStatus{Available: true, RepoRoot: root}, nil
	}
	if !sameGitDir(root, repoRoot) {
		return GitRemoteStatus{}, errors.New("cloud sync requires the workflows directory to be its own Git repository")
	}
	st := GitRemoteStatus{Available: true, RepoRoot: repoRoot}
	ref, err := runGit(repoRoot, "symbolic-ref", "--quiet", "HEAD")
	if err != nil {
		return GitRemoteStatus{}, errors.New("select a local branch before synchronizing workflows")
	}
	st.Branch = strings.TrimPrefix(strings.TrimSpace(ref), "refs/heads/")
	if raw, err := runGit(repoRoot, "remote", "get-url", "origin"); err == nil {
		st.RemoteURL = strings.TrimSpace(raw)
		if err := validateGitLocation(st.RemoteURL); err != nil {
			return GitRemoteStatus{}, fmt.Errorf("configured Git origin: %w", err)
		}
	}
	raw, err := runGit(repoRoot, "status", "--porcelain")
	if err != nil {
		return GitRemoteStatus{}, err
	}
	st.Dirty = raw != ""
	return st, nil
}

// SyncRemote binds origin, pushes the current branch, or applies a validated fast-forward.
func (r *Registry) SyncRemote(action, remoteURL string) (GitRemoteStatus, error) {
	if r == nil || r.root == "" {
		return GitRemoteStatus{}, errors.New("workflows directory is not configured")
	}
	action, remoteURL = strings.TrimSpace(strings.ToLower(action)), strings.TrimSpace(remoteURL)
	switch action {
	case "set_remote":
		if err := validateGitLocation(remoteURL); err != nil {
			return GitRemoteStatus{}, err
		}
	case "pull", "push":
	default:
		return GitRemoteStatus{}, fmt.Errorf("unknown workflow sync action %q", action)
	}

	r.gitMu.Lock()
	defer r.gitMu.Unlock()
	repoRoot, err := r.ensureGitRepo()
	if err != nil {
		return GitRemoteStatus{}, err
	}
	if !sameGitDir(r.root, repoRoot) {
		return GitRemoteStatus{}, errors.New("cloud sync requires the workflows directory to be its own Git repository")
	}

	if action == "set_remote" {
		expanded, err := runGit(repoRoot, "ls-remote", "--get-url", "--", remoteURL)
		if err != nil {
			return GitRemoteStatus{}, errors.New("could not resolve workflow Git origin")
		}
		if err := validateGitLocation(strings.TrimSpace(expanded)); err != nil {
			return GitRemoteStatus{}, fmt.Errorf("resolved workflow Git origin: %w", err)
		}
		command := "add"
		if _, err := runGit(repoRoot, "remote", "get-url", "origin"); err == nil {
			command = "set-url"
		}
		if _, err := runGit(repoRoot, "remote", command, "origin", remoteURL); err != nil {
			return GitRemoteStatus{}, errors.New("could not set workflow Git origin")
		}
		return workflowGitStatus(r.root)
	}

	status, err := workflowGitStatus(r.root)
	if err != nil {
		return GitRemoteStatus{}, err
	}
	if status.RemoteURL == "" {
		return GitRemoteStatus{}, errors.New("bind a workflow Git origin before syncing")
	}
	var output string
	switch action {
	case "push":
		pushURL, err := runGit(repoRoot, "remote", "get-url", "--push", "--all", "origin")
		if err != nil {
			return GitRemoteStatus{}, errors.New("could not read workflow Git push origin")
		}
		if strings.TrimSpace(pushURL) != status.RemoteURL {
			return GitRemoteStatus{}, errors.New("workflow cloud sync requires a single Git origin for pull and push")
		}
		if err := validateGitCatalog(repoRoot, "HEAD"); err != nil {
			return GitRemoteStatus{}, fmt.Errorf("validate workflows before pushing: %w", err)
		}
		output, err = runRemoteGit(repoRoot, "push", "--set-upstream", "origin", "HEAD:refs/heads/"+status.Branch)
		if err != nil {
			return GitRemoteStatus{}, err
		}
	case "pull":
		if status.Dirty {
			return GitRemoteStatus{}, errors.New("commit local workflow changes before pulling")
		}
		output, err = r.pullWorkflows(repoRoot, status.Branch)
		if err != nil {
			return GitRemoteStatus{}, err
		}
	}
	status, err = workflowGitStatus(r.root)
	status.Output = strings.TrimSpace(output)
	return status, err
}

func (r *Registry) pullWorkflows(repoRoot, branch string) (string, error) {
	if _, err := runRemoteGit(repoRoot, "fetch", "--no-tags", "origin", "refs/heads/"+branch); err != nil {
		return "", err
	}
	fetched, err := runGit(repoRoot, "rev-parse", "--verify", "FETCH_HEAD^{commit}")
	if err != nil {
		return "", err
	}
	commit := strings.TrimSpace(fetched)
	if _, err := runGit(repoRoot, "rev-parse", "--verify", "HEAD"); err == nil {
		if _, err := runGit(repoRoot, "merge-base", "--is-ancestor", commit, "HEAD"); err == nil {
			return "Local branch already contains the remote branch.", nil
		}
		if _, err := runGit(repoRoot, "merge-base", "--is-ancestor", "HEAD", commit); err != nil {
			return "", errors.New("workflow branches diverged; reconcile them in Git before pulling")
		}
	}
	if err := validateGitCatalog(repoRoot, commit); err != nil {
		return "", fmt.Errorf("remote workflow catalog is invalid: %w", err)
	}
	out, err := runGit(repoRoot, "merge", "--ff-only", "--no-edit", commit)
	if err != nil {
		return "", err
	}
	if err := r.reloadLocked(); err != nil {
		return "", fmt.Errorf("reload pulled workflows: %w", err)
	}
	return out, nil
}

func validateGitCatalog(repoRoot, commit string) error {
	temp, err := os.MkdirTemp("", "lrmcp-wf-tree-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(temp)
	tree := filepath.Join(temp, "tree")
	if err := os.Mkdir(tree, 0o755); err != nil {
		return err
	}
	env := []string{"GIT_INDEX_FILE=" + filepath.Join(temp, "index"), "GIT_LFS_SKIP_SMUDGE=1"}
	if _, err := runGitWithEnv(repoRoot, env, "read-tree", commit); err != nil {
		return err
	}
	if _, err := runGitWithEnv(repoRoot, env, "checkout-index", "--all", "--prefix="+filepath.ToSlash(tree)+"/"); err != nil {
		return err
	}
	_, err = scan(tree)
	return err
}

// validateGitLocation accepts local paths and standard Git transports without embedded credentials.
func validateGitLocation(location string) error {
	if location == "" || strings.HasPrefix(location, "-") || strings.ContainsAny(location, "\r\n\x00") {
		return errors.New("a valid Git repository URL or local path is required")
	}
	if !strings.Contains(location, "://") {
		if strings.Contains(location, "::") {
			return errors.New("custom Git remote helpers are not supported")
		}
		if strings.Contains(location, "@") && strings.ContainsAny(location, "?#") {
			return errors.New("Git repository URLs must omit query parameters and fragments")
		}
		return nil
	}
	u, err := url.Parse(location)
	if err != nil {
		return errors.New("invalid Git repository URL")
	}
	if u.RawQuery != "" || u.ForceQuery || strings.Contains(location, "#") {
		return errors.New("Git repository URLs must omit query parameters and fragments")
	}
	switch u.Scheme {
	case "https", "http":
		if u.User != nil {
			return errors.New("use a Git credential helper instead of credentials in a Git URL")
		}
	case "ssh":
		if u.User != nil {
			if _, hasPassword := u.User.Password(); hasPassword {
				return errors.New("SSH Git URLs may contain a username only")
			}
		}
	case "file":
		if u.User != nil {
			return errors.New("file Git URLs must omit user information")
		}
	default:
		return errors.New("unsupported Git repository URL scheme")
	}
	return nil
}
