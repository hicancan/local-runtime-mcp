package capability

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestManageSaveToggleDeleteAndPerCapabilityGitHistory(t *testing.T) {
	requireGitIdentity(t)
	dir := t.TempDir()
	reg, err := Load(dir, nil)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	watched := 0
	reg.Watch(func() { watched++ })

	defV1 := []byte(`{
  "title": "Demo v1",
  "description": "First version",
  "scopes": ["fs.read"],
  "inputSchema": { "type": "object", "properties": {}, "additionalProperties": false },
  "outputSchema": { "type": "object", "properties": { "v": { "type": "number" } }, "required": ["v"], "additionalProperties": false },
  "annotations": { "readOnlyHint": true, "destructiveHint": false, "idempotentHint": true, "openWorldHint": false }
}`)
	saved, err := reg.Save("demo.echo", defV1, "async function () { return { v: 1 }; }\n", "")
	if err != nil {
		t.Fatalf("Save v1: %v", err)
	}
	if saved.Definition.Name != "demo.echo" || watched != 1 {
		t.Fatalf("unexpected save state: %+v watched=%d", saved, watched)
	}

	// Update to v2.
	defV2 := strings.Replace(string(defV1), "First version", "Second version", 1)
	if _, err := reg.Save("demo.echo", []byte(defV2), "async function () { return { v: 2 }; }\n", "capability(demo.echo): bump to v2"); err != nil {
		t.Fatalf("Save v2: %v", err)
	}
	// A separately staged script update must survive a definition-only toggle.
	if err := os.WriteFile(saved.ScriptPath, []byte("async function () { return { v: 5 }; }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gitOK(t, dir, "add", "--", "demo/echo.js")

	// Disable capability: must disappear from List() & Invoke(), remain in ManageList().
	if _, err := reg.SetEnabled("demo.echo", false); err != nil {
		t.Fatalf("SetEnabled(false): %v", err)
	}
	if len(reg.List()) != 0 {
		t.Fatalf("disabled capability leaked into List(): %+v", reg.List())
	}
	if len(reg.ManageList()) != 1 || !reg.ManageList()[0].Definition.Disabled {
		t.Fatalf("ManageList should include disabled capability: %+v", reg.ManageList())
	}
	if _, err := reg.Invoke(context.Background(), CallOptions{Name: "demo.echo"}); err == nil || !strings.Contains(err.Error(), "disabled") {
		t.Fatalf("expected disabled error on Invoke, got %v", err)
	}

	// Re-enable capability.
	if _, err := reg.SetEnabled("demo.echo", true); err != nil {
		t.Fatalf("SetEnabled(true): %v", err)
	}
	if len(reg.List()) != 1 {
		t.Fatalf("re-enabled capability missing from List()")
	}
	if staged := gitOK(t, dir, "diff", "--cached", "--name-only"); strings.TrimSpace(staged) != "demo/echo.js" {
		t.Fatalf("definition toggle changed the staged script: %q", staged)
	}

	// Per-capability Git history should have create + update + disable + enable commits.
	detail, err := reg.Inspect("demo.echo", 20)
	if err != nil {
		t.Fatalf("Inspect: %v", err)
	}
	if !detail.History.Available || len(detail.History.Commits) < 4 {
		t.Fatalf("expected >=4 git commits, got %+v", detail.History)
	}

	// Diff of a commit must show the v2 change.
	v2Hash := ""
	v1Hash := ""
	for _, c := range detail.History.Commits {
		if strings.Contains(c.Message, "bump to v2") {
			v2Hash = c.Hash
		}
		if strings.Contains(c.Message, "create") {
			v1Hash = c.Hash
		}
	}
	if v2Hash == "" || v1Hash == "" {
		t.Fatalf("missing expected commit hashes in %+v", detail.History.Commits)
	}
	diff, err := reg.CommitDiff("demo.echo", v2Hash)
	if err != nil || !strings.Contains(diff, "Second version") || !strings.Contains(diff, "v: 2") {
		t.Fatalf("unexpected commit diff: err=%v diff=%s", err, diff)
	}

	// External editor dirty detection + commit snapshot.
	if err := os.WriteFile(detail.ScriptPath, []byte("async function () { return { v: 99 }; }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	dirtyHist, err := reg.History("demo.echo", 10)
	if err != nil || !dirtyHist.Dirty || !strings.Contains(dirtyHist.WorkingDiff, "v: 99") {
		t.Fatalf("expected dirty working diff, got %+v err=%v", dirtyHist, err)
	}
	if _, err := reg.Rollback("demo.echo", v1Hash); err == nil || !strings.Contains(err.Error(), "commit the local") {
		t.Fatalf("rollback did not protect local edits: %v", err)
	}
	if err := reg.CommitDirty("demo.echo", "manual external edit"); err != nil {
		t.Fatalf("CommitDirty: %v", err)
	}

	// Rollback cleanly restores v1 content!
	restored, err := reg.Rollback("demo.echo", v1Hash)
	if err != nil {
		t.Fatalf("Rollback: %v", err)
	}
	if !strings.Contains(restored.Script, "v: 1") || restored.Definition.Description != "First version" {
		t.Fatalf("rollback did not restore v1: %+v", restored)
	}

	// ResolveOpenPath resolves script/definition/dir cleanly inside root.
	p, err := reg.ResolveOpenPath("demo.echo", "script")
	if err != nil || filepath.Base(p) != "echo.js" {
		t.Fatalf("ResolveOpenPath: %q err=%v", p, err)
	}

	// Delete removes files and commits deletion.
	if err := reg.Delete("demo.echo"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if len(reg.ManageList()) != 0 {
		t.Fatalf("expected empty catalog after Delete")
	}
}

func TestImportFromGitAndRemoteSync(t *testing.T) {
	requireGitIdentity(t)
	// 1. Build a source Git repository hosting a workflow under workflows/ext/hello.{json,js}.
	srcRepo := t.TempDir()
	wfDir := filepath.Join(srcRepo, "workflows", "ext")
	if err := os.MkdirAll(wfDir, 0o755); err != nil {
		t.Fatal(err)
	}
	def := `{
  "title": "Hello Workflow",
  "description": "Imported workflow fixture",
  "scopes": ["fs.read"],
  "inputSchema": { "type": "object", "properties": {}, "additionalProperties": false },
  "outputSchema": { "type": "object", "properties": { "ok": { "type": "boolean" } }, "required": ["ok"], "additionalProperties": false },
  "annotations": { "readOnlyHint": true, "destructiveHint": false, "idempotentHint": true, "openWorldHint": false }
}`
	if err := os.WriteFile(filepath.Join(wfDir, "hello.json"), []byte(def), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wfDir, "hello.js"), []byte("async function () { return { ok: true }; }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := runGit(srcRepo, "init", "-b", "main"); err != nil {
		t.Fatalf("git init src: %v", err)
	}
	if _, err := runGit(srcRepo, "add", "-A"); err != nil {
		t.Fatalf("git add src: %v", err)
	}
	if _, err := runGitCommit(srcRepo, "init source workflow repo"); err != nil {
		t.Fatalf("git commit src: %v", err)
	}

	// 2. Import into a fresh local workflows directory.
	localDir := t.TempDir()
	reg, err := Load(localDir, nil)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	res, err := reg.ImportFromGit(srcRepo, "main", nil)
	if err != nil {
		t.Fatalf("ImportFromGit: %v", err)
	}
	if len(res.Imported) != 1 || res.Imported[0] != "ext.hello" || res.Commit == "" {
		t.Fatalf("unexpected import result: %+v", res)
	}
	if _, err := os.Stat(filepath.Join(localDir, "ext", ".git")); !os.IsNotExist(err) {
		t.Fatal("nested .git directory should never be created on import")
	}
	if len(reg.List()) != 1 || reg.List()[0].Name != "ext.hello" {
		t.Fatalf("imported workflow did not hot-reload: %+v", reg.List())
	}
	retry, err := reg.ImportFromGit(srcRepo, "main", []string{"ext.hello"})
	if err != nil || len(retry.Imported) != 0 || len(retry.Skipped) != 1 || retry.Skipped[0] != "ext.hello" {
		t.Fatalf("identical import should skip: %+v err=%v", retry, err)
	}

	writeCapability(t, srcRepo, "workflows/ext/another", def, "async () => ({ ok: true })")
	gitOK(t, srcRepo, "add", "-A")
	if _, err := runGitCommit(srcRepo, "add another workflow"); err != nil {
		t.Fatal(err)
	}
	if _, err := reg.ImportFromGit(srcRepo, "main", []string{"ext.another", "ext.missing"}); err == nil {
		t.Fatal("import accepted only a subset of requested names")
	}
	localScript := filepath.Join(localDir, "ext", "hello.js")
	localEdit := []byte("async () => ({ ok: false })\n")
	if err := os.WriteFile(localScript, localEdit, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := reg.ImportFromGit(srcRepo, "main", nil); err == nil {
		t.Fatal("import overwrote an existing local workflow")
	}
	if result, err := os.ReadFile(localScript); err != nil || string(result) != string(localEdit) {
		t.Fatalf("workflow changed after failed import: %q %v", result, err)
	}
	if _, err := os.Stat(filepath.Join(localDir, "ext", "another.js")); !os.IsNotExist(err) {
		t.Fatal("failed import copied a subset of the batch")
	}
	if err := reg.CommitDirty("ext.hello", "edit local workflow"); err != nil {
		t.Fatal(err)
	}
	readme := filepath.Join(localDir, "README.md")
	if err := os.WriteFile(readme, []byte("independent staged change\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gitOK(t, localDir, "add", "--", "README.md")
	if res, err := reg.ImportFromGit(srcRepo, "main", []string{"ext.another"}); err != nil || len(res.Imported) != 1 {
		t.Fatalf("selected import failed: %+v %v", res, err)
	}
	if got := gitOK(t, localDir, "diff", "--cached", "--name-only"); strings.TrimSpace(got) != "README.md" {
		t.Fatalf("import changed an independent staged file: %q", got)
	}
	if _, err := runGitCommit(localDir, "document local library"); err != nil {
		t.Fatal(err)
	}

	// 3. Configure a bare remote repo and verify set_remote + push + pull roundtrip.
	bareRemote := t.TempDir()
	if _, err := runGit(bareRemote, "init", "--bare"); err != nil {
		t.Fatalf("git init bare: %v", err)
	}
	st, err := reg.SyncRemote("set_remote", bareRemote)
	if err != nil || !st.Available || st.RemoteURL != bareRemote {
		t.Fatalf("set_remote failed: st=%+v err=%v", st, err)
	}
	st, err = reg.SyncRemote("push", "")
	if err != nil {
		t.Fatalf("push failed: %v", err)
	}
	st, err = reg.SyncRemote("pull", "")
	if err != nil {
		t.Fatalf("pull failed: %v", err)
	}

	// Bind an empty library on a second machine and pull the existing cloud branch.
	peerDir := t.TempDir()
	peer, err := Load(peerDir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := peer.SyncRemote("set_remote", bareRemote); err != nil {
		t.Fatal(err)
	}
	if _, err := peer.SyncRemote("pull", ""); err != nil || len(peer.List()) != 2 {
		t.Fatalf("first pull into empty library: workflows=%+v err=%v", peer.List(), err)
	}
	if _, err := peer.Save("ext.peer", []byte(def), "async () => ({ ok: true })", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := peer.SyncRemote("push", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := reg.SyncRemote("pull", ""); err != nil || len(reg.List()) != 3 {
		t.Fatalf("fast-forward did not reload library: workflows=%+v err=%v", reg.List(), err)
	}
	validHead := gitOK(t, localDir, "rev-parse", "HEAD")

	if err := os.WriteFile(filepath.Join(peerDir, "ext", "peer.js"), []byte("not valid JavaScript }"), 0o600); err != nil {
		t.Fatal(err)
	}
	gitOK(t, peerDir, "add", "-A")
	if _, err := runGitCommit(peerDir, "publish broken fixture"); err != nil {
		t.Fatal(err)
	}
	if _, err := peer.SyncRemote("push", ""); err == nil || !strings.Contains(err.Error(), "invalid workflow JavaScript") {
		t.Fatalf("expected invalid workflow to be rejected before push: %v", err)
	}
	gitOK(t, peerDir, "push", "origin", "HEAD:refs/heads/"+st.Branch)
	if err := os.WriteFile(readme, []byte("uncommitted local edit\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := reg.SyncRemote("pull", ""); err == nil || !strings.Contains(err.Error(), "commit local workflow changes") {
		t.Fatalf("pull should protect uncommitted local changes: %v", err)
	}
	gitOK(t, localDir, "restore", "--", "README.md")
	if _, err := reg.SyncRemote("pull", ""); err == nil || !strings.Contains(err.Error(), "invalid workflow JavaScript") {
		t.Fatalf("expected rejection of broken cloud workflow, got %v", err)
	}
	if got := gitOK(t, localDir, "rev-parse", "HEAD"); got != validHead || len(reg.List()) != 3 {
		t.Fatalf("rejected pull changed local head or catalog: head=%s workflows=%+v", got, reg.List())
	}
	if got := gitOK(t, localDir, "status", "--porcelain"); got != "" {
		t.Fatalf("rejected pull changed working tree or index: %s", got)
	}
}

func TestWorkflowGitRejectsCredentialURLsAndParentSync(t *testing.T) {
	root := t.TempDir()
	gitOK(t, root, "init", "-b", "main")
	library := filepath.Join(root, "workflows")
	if err := os.Mkdir(library, 0o755); err != nil {
		t.Fatal(err)
	}
	reg, err := Load(library, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := reg.SyncRemote("set_remote", "git@github.com:example/workflows.git"); err == nil || !strings.Contains(err.Error(), "own Git repository") {
		t.Fatalf("sync inside parent Git repo: %v", err)
	}
	if got := gitOK(t, root, "remote"); got != "" {
		t.Fatalf("changed parent repository remotes: %q", got)
	}

	for _, address := range []string{
		"https://fixture-credential@example.test/workflows.git",
		"https://example.test/workflows.git?credential=fixture-credential",
		"ssh://git:fixture-credential@example.test/workflows.git",
		"ext::restricted-helper",
	} {
		if _, err := reg.ImportFromGit(address, "", nil); err == nil || strings.Contains(err.Error(), "fixture-credential") {
			t.Fatal("unsafe source URL was accepted or included in error text")
		}
	}
	if err := validateGitLocation("ssh://git@example.test/org/workflows.git"); err != nil {
		t.Fatalf("SSH username should be supported: %v", err)
	}
}

func gitOK(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := runGit(dir, args...)
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
	return out
}

func requireGitIdentity(t *testing.T) {
	t.Helper()
	name, errName := runGit("", "config", "--get", "user.name")
	email, errEmail := runGit("", "config", "--get", "user.email")
	if errName == nil && errEmail == nil && strings.TrimSpace(name) != "" && strings.TrimSpace(email) != "" {
		return
	}
	config := filepath.Join(t.TempDir(), "gitconfig")
	if err := os.WriteFile(config, []byte("[user]\n\tname = Workflow Test\n\temail = fixture@example.test\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", config)
}
