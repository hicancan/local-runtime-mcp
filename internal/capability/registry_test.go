package capability

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hicancan/local-runtime-mcp/internal/browser"
)

const definitionJSON = `{
  "title":"Echo a page value",
  "description":"Read a value from the selected page",
  "scopes":["tab"],
  "origins":["https://example.test"],
  "inputSchema":{"type":"object","properties":{"text":{"type":"string"}},"required":["text"],"additionalProperties":false},
  "outputSchema":{"type":"object","properties":{"text":{"type":"string"}},"required":["text"],"additionalProperties":false},
  "annotations":{"readOnlyHint":true,"destructiveHint":false,"idempotentHint":true,"openWorldHint":true}
}`

const workflowDefinitionJSON = `{
  "title":"Export chat",
  "description":"Export a conversation using browser and binary fs.write",
  "scopes":["browser","fs.write"],
  "origins":["https://example.test"],
  "inputSchema":{"type":"object","properties":{"id":{"type":"string"}},"required":["id"],"additionalProperties":false},
  "outputSchema":{"type":"object","properties":{"saved":{"type":"string"}},"required":["saved"],"additionalProperties":false},
  "annotations":{"readOnlyHint":false,"destructiveHint":false,"idempotentHint":true,"openWorldHint":true}
}`

type fakeBrowser struct {
	tabs     []browser.Tab
	tabCalls int
}

func (b *fakeBrowser) Tabs(ctx context.Context, instance string) ([]browser.Tab, error) {
	b.tabCalls++
	return b.tabs, ctx.Err()
}

type fakeRunner struct {
	calls []RunRequest
	run   func(context.Context, RunRequest) (RunResult, error)
}

func (f *fakeRunner) RunCapability(ctx context.Context, req RunRequest) (RunResult, error) {
	f.calls = append(f.calls, req)
	if f.run != nil {
		return f.run(ctx, req)
	}
	raw := map[string]any{"text": req.Input["text"]}
	if req.ValidateOutput != nil {
		val, err := req.ValidateOutput(raw)
		if err != nil {
			return RunResult{Status: "error", Error: err.Error()}, nil
		}
		return RunResult{Status: "done", Value: val}, nil
	}
	return RunResult{Status: "done", Value: raw}, nil
}

func writeCapability(t *testing.T, root, name, definition, script string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path+".json", []byte(definition), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path+".js", []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}
}

func registryFixture(t *testing.T) (*Registry, *fakeBrowser, *fakeRunner) {
	t.Helper()
	root := t.TempDir()
	writeCapability(t, root, "example/echo", definitionJSON, "async function(input, { tab }) { return await tab.eval(x => ({text:x}), input.text); }")
	b := &fakeBrowser{tabs: []browser.Tab{{ID: "tab", BrowserID: "profile", URL: "https://example.test/course?private=not-returned"}}}
	r, err := Load(root, b)
	if err != nil {
		t.Fatal(err)
	}
	runner := &fakeRunner{}
	r.SetRunner(runner)
	return r, b, runner
}

func TestBoundTargetUsesExactProfileInsideInstall(t *testing.T) {
	r, b, runner := registryFixture(t)
	b.tabs[0].BrowserID = ""
	call := func(profile string) error {
		_, err := r.CallBound(context.Background(), "example.echo", profile, b.tabs[0].URL, map[string]any{"text": "ok"})
		return err
	}
	if err := call(""); !errors.Is(err, ErrBrowserTabs) || b.tabCalls != 0 {
		t.Fatalf("missing profile: %v", err)
	}
	if err := call("chrome/Default"); err == nil || len(runner.calls) != 0 {
		t.Fatalf("unknown profile: %v", err)
	}
	b.tabs[0].BrowserID = "chrome"
	b.tabs[0].Profile = "chrome/Default"
	if err := call("chrome/Work"); err == nil || len(runner.calls) != 0 {
		t.Fatalf("cross-profile invocation: %v", err)
	}
	if err := call("chrome/Default"); err != nil {
		t.Fatal(err)
	}
	if len(runner.calls) != 1 || runner.calls[0].BrowserID != "chrome/Default" {
		t.Fatal("lost exact profile")
	}
	b.tabs = append(b.tabs, b.tabs[0])
	if err := call("chrome/Default"); !errors.Is(err, ErrTargetAmbiguous) || len(runner.calls) != 1 {
		t.Fatalf("duplicate target: %v", err)
	}
}

func TestLoadTreeHasOneIdentityAndDetachedDefinitions(t *testing.T) {
	root := t.TempDir()
	writeCapability(t, root, "z/read", definitionJSON, "async (input, {tab}) => ({text:input.text})")
	writeCapability(t, root, "a/read", definitionJSON, "async (input, {tab}) => ({text:input.text})")
	writeCapability(t, root, "host/cli", `{
		"description":"Local CLI tool",
		"scopes":["proc"],
		"programs":["C:\\Tools\\demo.exe"],
		"inputSchema":{"type":"object","properties":{},"additionalProperties":false},
		"outputSchema":{"type":"object","properties":{"ok":{"type":"boolean"}},"required":["ok"],"additionalProperties":false},
		"annotations":{"readOnlyHint":true,"destructiveHint":false,"idempotentHint":true,"openWorldHint":false}
	}`, "async () => ({ok:true})")
	r, err := Load(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	listed := r.List()
	if len(listed) != 2 || listed[0].Name != "a.read" || listed[1].Name != "z.read" {
		t.Fatalf("List() should omit local-only proc tools: %+v", listed)
	}
	all := r.AllDefinitions()
	if len(all) != 3 || !all[1].IsLocalOnly() {
		t.Fatalf("AllDefinitions() should include local-only tool: %+v", all)
	}
	listed[0].Origins[0] = "https://other.test"
	listed[0].Scopes[0] = "proc"
	listed[0].InputSchema[0] = '!'
	listed[0].Annotations.ReadOnlyHint = false
	actual := r.List()[0]
	if actual.Origins[0] != "https://example.test" || actual.Scopes[0] != "tab" || actual.InputSchema[0] != '{' || !actual.Annotations.ReadOnlyHint {
		t.Fatal("List exposed mutable registry state")
	}
	empty, err := Load("", nil)
	if err != nil || len(empty.List()) != 0 {
		t.Fatal("empty configuration must disable capabilities")
	}
	if _, err := Load(filepath.Join(root, "missing"), nil); err == nil {
		t.Fatal("configured missing directory was silently ignored")
	}
}

func TestLoadRejectsInvalidOrAmbiguousDefinitions(t *testing.T) {
	for _, tc := range []struct{ name, definition string }{
		{"unknown-field", strings.Replace(definitionJSON, `"title":`, `"unexpected":true,"title":`, 1)},
		{"legacy-command-rejected", strings.Replace(definitionJSON, `"scopes":["tab"],`, `"command":{"executable":"x"},`, 1)},
		{"missing-scopes", strings.Replace(definitionJSON, `"scopes":["tab"],`, ``, 1)},
		{"unknown-scope", strings.Replace(definitionJSON, `"scopes":["tab"]`, `"scopes":["magic"]`, 1)},
		{"tab-and-browser-conflict", strings.Replace(definitionJSON, `"scopes":["tab"]`, `"scopes":["tab","browser"]`, 1)},
		{"fs-write-with-readonly", strings.Replace(workflowDefinitionJSON, `"readOnlyHint":false`, `"readOnlyHint":true`, 1)},
		{"tab-without-origins", strings.Replace(definitionJSON, `"origins":["https://example.test"],`, ``, 1)},
		{"origins-without-browser-or-tab", strings.Replace(definitionJSON, `"scopes":["tab"]`, `"scopes":["fs.read"]`, 1)},
		{"programs-without-proc", strings.Replace(definitionJSON, `"scopes":["tab"],`, `"scopes":["tab"],"programs":["git"],`, 1)},
		{"duplicate-name-source", strings.Replace(definitionJSON, `"title":`, `"name":"other","title":`, 1)},
		{"missing-hint", strings.Replace(definitionJSON, `"readOnlyHint":true,`, ``, 1)},
		{"null-hint", strings.Replace(definitionJSON, `"readOnlyHint":true`, `"readOnlyHint":null`, 1)},
		{"inconsistent-hint", strings.Replace(definitionJSON, `"destructiveHint":false`, `"destructiveHint":true`, 1)},
		{"wildcard-origin", strings.ReplaceAll(definitionJSON, "https://example.test", "https://*.example.test")},
		{"origin-path", strings.ReplaceAll(definitionJSON, "https://example.test", "https://example.test/course")},
		{"origin-credentials", strings.ReplaceAll(definitionJSON, "https://example.test", "https://user:password@example.test")},
		{"origin-not-http", strings.ReplaceAll(definitionJSON, "https://example.test", "file:///private")},
		{"origin-invalid-port", strings.ReplaceAll(definitionJSON, "https://example.test", "https://example.test:65536")},
		{"invalid-schema", strings.Replace(definitionJSON, `"inputSchema":{"type":"object"`, `"inputSchema":{"type":"string"`, 1)},
		{"remote-ref", strings.Replace(definitionJSON, `"inputSchema":{"type":"object"`, `"inputSchema":{"$ref":"https://schema.invalid/not-fetched","type":"object"`, 1)},
		{"trailing-json", definitionJSON + ` {}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			writeCapability(t, root, "example/read", tc.definition, "async input => ({text:input.text})")
			if _, err := Load(root, nil); err == nil {
				t.Fatal("invalid capability was published")
			}
		})
	}
	t.Run("missing-script", func(t *testing.T) {
		root := t.TempDir()
		writeCapability(t, root, "example/read", definitionJSON, "async input => ({text:input.text})")
		if err := os.Remove(filepath.Join(root, "example", "read.js")); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(root, nil); err == nil {
			t.Fatal("missing implementation was ignored")
		}
	})
	t.Run("path-collision", func(t *testing.T) {
		root := t.TempDir()
		writeCapability(t, root, "a.b/read", definitionJSON, "async input => ({text:input.text})")
		writeCapability(t, root, "a/b.read", definitionJSON, "async input => ({text:input.text})")
		if _, err := Load(root, nil); err == nil {
			t.Fatal("two file paths registered the same name")
		}
	})
	t.Run("root-tool-has-no-namespace", func(t *testing.T) {
		root := t.TempDir()
		writeCapability(t, root, "browser_action", definitionJSON, "async input => ({text:input.text})")
		if _, err := Load(root, nil); err == nil {
			t.Fatal("a capability can overwrite an unnamespaced built-in tool")
		}
	})
}

func TestCallRejectsWrongParametersOrTargetBeforeExecution(t *testing.T) {
	for _, tc := range []struct {
		name     string
		instance string
		tab      browser.Tab
		args     map[string]any
	}{
		{"input-type", "profile", browser.Tab{ID: "tab", URL: "https://example.test"}, map[string]any{"text": 7}},
		{"input-extra", "profile", browser.Tab{ID: "tab", URL: "https://example.test"}, map[string]any{"text": "yes", "script": "ignored"}},
		{"other-instance", "profile", browser.Tab{ID: "tab", BrowserID: "other", URL: "https://example.test"}, map[string]any{"text": "yes"}},
		{"other-tab", "profile", browser.Tab{ID: "other", URL: "https://example.test"}, map[string]any{"text": "yes"}},
		{"other-origin", "profile", browser.Tab{ID: "tab", URL: "https://evil.test"}, map[string]any{"text": "yes"}},
		{"origin-suffix", "profile", browser.Tab{ID: "tab", URL: "https://example.test.evil.test"}, map[string]any{"text": "yes"}},
		{"other-port", "profile", browser.Tab{ID: "tab", URL: "https://example.test:8443"}, map[string]any{"text": "yes"}},
		{"no-instance", "", browser.Tab{ID: "tab", URL: "https://example.test"}, map[string]any{"text": "yes"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, b, runner := registryFixture(t)
			b.tabs = []browser.Tab{tc.tab}
			if _, err := r.Call(context.Background(), "example.echo", tc.instance, "tab", tc.args); err == nil {
				t.Fatal("call unexpectedly succeeded")
			}
			if len(runner.calls) != 0 {
				t.Fatal("rejected call reached runner execution")
			}
		})
	}
}

func TestCallValidatesOutputAndDoesNotReplay(t *testing.T) {
	r, _, runner := registryFixture(t)
	runner.run = func(_ context.Context, req RunRequest) (RunResult, error) {
		_, err := req.ValidateOutput(map[string]any{"text": 9})
		return RunResult{Status: "error", Error: err.Error()}, nil
	}
	if _, err := r.Call(context.Background(), "example.echo", "profile", "tab", map[string]any{"text": "hi"}); err == nil {
		t.Fatal("invalid output was returned")
	}
	if len(runner.calls) != 1 {
		t.Fatal("output failure replayed execution")
	}
	runner.calls = nil
	runner.run = func(context.Context, RunRequest) (RunResult, error) {
		return RunResult{}, errors.New("lost response")
	}
	if _, err := r.Call(context.Background(), "example.echo", "profile", "tab", map[string]any{"text": "hi"}); err == nil || len(runner.calls) != 1 {
		t.Fatal("unknown side-effect outcome was retried")
	}
}

func TestCallCancellationReachesRunner(t *testing.T) {
	r, b, runner := registryFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := r.Call(ctx, "example.echo", "profile", "tab", map[string]any{"text": "hi"}); !errors.Is(err, context.Canceled) || b.tabCalls != 0 {
		t.Fatal("canceled admission touched browser")
	}
	runner.run = func(ctx context.Context, _ RunRequest) (RunResult, error) {
		<-ctx.Done()
		return RunResult{}, ctx.Err()
	}
	ctx, cancel = context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := r.Call(ctx, "example.echo", "profile", "tab", map[string]any{"text": "hi"}); !errors.Is(err, context.DeadlineExceeded) || len(runner.calls) != 1 {
		t.Fatal("deadline did not propagate without replay")
	}
}

func TestDefaultPortOriginsUseTheBrowserSerialization(t *testing.T) {
	root := t.TempDir()
	writeCapability(t, root, "example/read", strings.ReplaceAll(definitionJSON, "https://example.test", "https://EXAMPLE.test:443/"), "async input => ({text:input.text})")
	r, err := Load(root, nil)
	if err != nil || r.List()[0].Origins[0] != "https://example.test" {
		t.Fatal("origin is incompatible with location.origin serialization:", err)
	}
}

func TestUnifiedWorkflowScopesLoadAndValidate(t *testing.T) {
	root := t.TempDir()
	writeCapability(t, root, "demo/export", workflowDefinitionJSON, "async (input, { browser, fs }) => ({ saved: input.id })")
	writeCapability(t, root, "demo/read", definitionJSON, "async (input, { tab }) => ({ text: input.text })")
	writeCapability(t, root, "demo/start", `{
		"title": "Trigger action",
		"description": "Mutating tab action",
		"scopes": ["tab"],
		"origins": ["https://example.test"],
		"inputSchema": {"type":"object","properties":{"prompt":{"type":"string"}},"required":["prompt"],"additionalProperties":false},
		"outputSchema": {"type":"object","properties":{"started":{"type":"boolean"}},"required":["started"],"additionalProperties":false},
		"annotations": {"readOnlyHint":false,"destructiveHint":false,"idempotentHint":false,"openWorldHint":true}
	}`, "async () => ({ started: true })")

	r, err := Load(root, nil)
	if err != nil {
		t.Fatal("unified workflow fixtures failed production loader:", err)
	}
	wanted := map[string]bool{
		"demo.export": false,
		"demo.read":   true,
		"demo.start":  false,
	}
	for _, d := range r.List() {
		readOnly, ok := wanted[d.Name]
		if !ok {
			continue
		}
		if d.Annotations.ReadOnlyHint != readOnly || len(d.Scopes) == 0 {
			t.Fatalf("workflow %s has unexpected hints or scopes: %+v", d.Name, d)
		}
		if d.Name == "demo.start" && d.Annotations.IdempotentHint {
			t.Fatal("mutating action must not be advertised as safe to replay")
		}
		if d.Name == "demo.export" && (!d.HasScope("browser") || !d.HasScope("fs.write")) {
			t.Fatalf("demo.export must declare browser and fs.write scopes: %+v", d.Scopes)
		}
		delete(wanted, d.Name)
	}
	if len(wanted) != 0 {
		t.Fatalf("missing fixture workflows: %+v", wanted)
	}
}
