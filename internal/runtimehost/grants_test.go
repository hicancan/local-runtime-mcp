package runtimehost

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hicancan/local-runtime-mcp/internal/browser"
	"github.com/hicancan/local-runtime-mcp/internal/capability"
	"github.com/hicancan/local-runtime-mcp/internal/config"
	"github.com/hicancan/local-runtime-mcp/internal/transport"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type echoInput struct {
	Text string `json:"text"`
}

func TestPopupReadsSavedGrantAndTogglesOnlyEnabled(t *testing.T) {
	const site = "https://studev.cn"
	path := filepath.Join(t.TempDir(), "local-runtime-mcp.yaml")
	if err := os.WriteFile(path, []byte("grants: {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	registry, err := capability.Load("", &unavailableTabs{})
	if err != nil {
		t.Fatal(err)
	}
	store := newGrantStore([]config.WebGrant{{Site: site, Use: true, Mode: "read_only", Tools: []string{"echo_read"}}}, config.RemoteGrants{}, nil, path, registry, fixtureMachine(t), nil, nil)
	for _, step := range []struct {
		method string
		body   string
		on     bool
	}{{"get", "", true}, {"set_access", `{"kind":"web","id":"https://studev.cn","enabled":false}`, false}, {"set_access", `{"kind":"web","id":"https://studev.cn","enabled":true}`, true}} {
		raw, err := store.handle(step.method, site, json.RawMessage(step.body))
		if err != nil {
			t.Fatal(err)
		}
		view := raw.(map[string]any)["site_access"].(*AccessEntry)
		if view.ID != site || view.Enabled != step.on || view.Mode != "read_only" {
			t.Fatalf("incorrect saved popup view after %s: %+v", step.method, view)
		}
	}
	saved, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(saved.Grants.Web) != 1 || !saved.Grants.Web[0].Use || saved.Grants.Web[0].Mode != "read_only" || !contains(saved.Grants.Web[0].Tools, "echo_read") {
		t.Fatal("popup toggle changed saved mode or selection")
	}
}

func fixtureMachine(t *testing.T) *machineTools {
	t.Helper()
	server := mcp.NewServer(&mcp.Implementation{Name: "fixture", Version: "1"}, nil)
	mcp.AddTool(server, &mcp.Tool{Name: "echo_read", Description: "Echo text.", Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true}},
		func(_ context.Context, _ *mcp.CallToolRequest, in echoInput) (*mcp.CallToolResult, any, error) {
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "heard " + in.Text}}}, nil, nil
		})
	machine, err := connectMachineTools(context.Background(), server)
	if err != nil {
		t.Fatal(err)
	}
	return machine
}

func TestGrantChangesGoBackToTheFileAndNothingElse(t *testing.T) {
	path := filepath.Join(t.TempDir(), "local-runtime-mcp.yaml")
	original := "browser:\n  token: \"kept-browser-token-0123456789abcdefghij\"\ngrants:\n  web:\n    - site: https://old.example\n"
	if err := os.WriteFile(path, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	registry, err := capability.Load("", &unavailableTabs{})
	if err != nil {
		t.Fatal(err)
	}
	store := newGrantStore(nil, config.RemoteGrants{}, nil, path, registry, fixtureMachine(t), nil, nil)
	if err := store.set(config.WebGrant{Site: "https://studev.example", Use: true, Tools: []string{"echo_read"}}); err != nil {
		t.Fatal(err)
	}
	if err := store.set(config.WebGrant{Site: "https://studev.example", Use: true, Tools: []string{"process_run"}}); err == nil {
		t.Fatal("a tool the Host does not offer was granted")
	}
	saved, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Browser.Token != "kept-browser-token-0123456789abcdefghij" {
		t.Fatalf("the rest of the file changed: token %q", saved.Browser.Token)
	}
	if len(saved.Grants.Web) != 1 || saved.Grants.Web[0].Site != "https://studev.example" || saved.Grants.Web[0].Tools[0] != "echo_read" {
		t.Fatalf("grants not written back: %+v", saved.Grants.Web)
	}
	if err := store.set(config.WebGrant{Site: "https://studev.example"}); err != nil {
		t.Fatal(err)
	}
	if _, ok := store.get("https://studev.example"); ok {
		t.Fatal("an empty grant should remove the origin")
	}
}

func TestLentMachineToolsAreListedWithAnnotationsAndRun(t *testing.T) {
	registry, err := capability.Load("", &unavailableTabs{})
	if err != nil {
		t.Fatal(err)
	}
	store := newGrantStore([]config.WebGrant{{Site: "https://studev.example", Use: true, Tools: []string{"echo_read"}}}, config.RemoteGrants{}, nil, "", registry, fixtureMachine(t), nil, nil)
	handler := webHandler(store, registry, nil)
	source := browser.WebSource{Origin: "https://studev.example"}
	listed, err := handler(context.Background(), source, browser.WebRequest{Method: "capabilities.list", Params: json.RawMessage(`{}`)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	definitions := listed.([]capability.Definition)
	if len(definitions) != 1 || definitions[0].Name != "echo_read" || !definitions[0].Annotations.ReadOnlyHint {
		t.Fatalf("lent tool not listed with its annotation: %+v", definitions)
	}
	result, err := handler(context.Background(), source, browser.WebRequest{Method: "capabilities.invoke", Params: json.RawMessage(`{"name":"echo_read","input":{"text":"hi"}}`)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.(map[string]any)["text"].(string), "heard hi") {
		t.Fatalf("tool did not run: %+v", result)
	}
	sub := browser.WebSource{Origin: "https://app.studev.example"}
	if _, err := handler(context.Background(), sub, browser.WebRequest{Method: "capabilities.list", Params: json.RawMessage(`{}`)}, nil); err != nil {
		t.Fatalf("a subdomain of the granted site was refused: %v", err)
	}
	other := browser.WebSource{Origin: "https://other.example"}
	if _, err := handler(context.Background(), other, browser.WebRequest{Method: "capabilities.invoke", Params: json.RawMessage(`{"name":"echo_read","input":{}}`)}, nil); err == nil {
		t.Fatal("a site without the grant ran a machine tool")
	}
}

func TestSwitchesAreKeptWithNothingTickedAndProvidingGuardsPageTools(t *testing.T) {
	path := filepath.Join(t.TempDir(), "local-runtime-mcp.yaml")
	if err := os.WriteFile(path, []byte("grants:\n  web: []\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "icourse"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "icourse", "outline.json"), []byte(`{"description":"Read the outline.","scopes":["tab"],"inputSchema":{"type":"object"},"outputSchema":{"type":"object"},"annotations":{"readOnlyHint":true,"destructiveHint":false,"idempotentHint":true,"openWorldHint":false},"origins":["https://www.icourse163.org"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "icourse", "outline.js"), []byte(`async (_input, { tab }) => await tab.eval(() => ({}))`), 0o600); err != nil {
		t.Fatal(err)
	}
	registry, err := capability.Load(dir, &unavailableTabs{})
	if err != nil {
		t.Fatal(err)
	}
	store := newGrantStore(nil, config.RemoteGrants{}, nil, path, registry, fixtureMachine(t), nil, nil)
	if err := store.set(config.WebGrant{Site: "https://icourse163.org", Provide: true}); err != nil {
		t.Fatal(err)
	}
	if err := store.set(config.WebGrant{Site: "https://hicancan.top", Use: true}); err != nil {
		t.Fatal(err)
	}
	saved, _ := config.Load(path)
	if len(saved.Grants.Web) != 2 {
		t.Fatalf("switches without ticks were not kept: %+v", saved.Grants.Web)
	}
	lend := config.WebGrant{Site: "https://hicancan.top", Use: true, Capabilities: map[string]string{"icourse.outline": testCourse}}
	if err := store.set(lend); err != nil {
		t.Fatal(err)
	}
	if err := store.set(config.WebGrant{Site: "https://icourse163.org"}); err != nil {
		t.Fatal(err)
	}
	if g, _ := store.get("https://studev.hicancan.top"); len(g.Capabilities) != 0 || !g.Use {
		t.Fatalf("the lend outlived its provider: %+v", g)
	}
	if err := store.set(lend); err == nil {
		t.Fatal("a page tool was lent from a site that does not provide")
	}
	if err := store.set(config.WebGrant{Site: "https://other.example", Tools: []string{"echo_read"}}); err == nil {
		t.Fatal("tools were granted with the use switch off")
	}
}

type fakeTunnelCtrl struct {
	active map[string]bool
}

func (f *fakeTunnelCtrl) Status() []TunnelStatus {
	out := []TunnelStatus{}
	for _, n := range []string{"openai", "cloudflare", "http"} {
		state := "stopped"
		if f.active[n] {
			state = "active"
		}
		out = append(out, TunnelStatus{Name: n, Configured: true, State: state})
	}
	return out
}
func (f *fakeTunnelCtrl) AttachedClients() int { return 3 }

func TestUnifiedExternalAccessModel(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	dir := t.TempDir()
	wfDir := filepath.Join(dir, "workflows")
	writeWorkflowFixture(t, wfDir, "demo/read", `{
		"title": "Demo Read",
		"description": "Read demo tab",
		"scopes": ["tab"],
		"origins": ["https://example.test"],
		"inputSchema": {"type":"object","properties":{},"additionalProperties":false},
		"outputSchema": {"type":"object","properties":{"ok":{"type":"boolean"}},"required":["ok"],"additionalProperties":false},
		"annotations": {"readOnlyHint":true,"destructiveHint":false,"idempotentHint":true,"openWorldHint":false}
	}`, "async () => ({ ok: true })")
	writeWorkflowFixture(t, wfDir, "demo/export", `{
		"title": "Demo Export",
		"description": "Browser + fs export",
		"scopes": ["browser","fs.write"],
		"origins": ["https://example.test"],
		"inputSchema": {"type":"object","properties":{},"additionalProperties":false},
		"outputSchema": {"type":"object","properties":{"ok":{"type":"boolean"}},"required":["ok"],"additionalProperties":false},
		"annotations": {"readOnlyHint":false,"destructiveHint":false,"idempotentHint":true,"openWorldHint":true}
	}`, "async () => ({ ok: true })")

	path := filepath.Join(dir, "local-runtime-mcp.yaml")
	yamlText := "browser:\n  listen: 127.0.0.1:0\nworkflows:\n  directory: " + filepath.ToSlash(wfDir) + "\ngrants:\n  clients:\n    - id: studev-win\n      token: " + strings.Repeat("s", 32) + "\n  remote:\n    tokens:\n      - id: bearer-1\n        token: " + strings.Repeat("d", 32) + "\n"
	if err := os.WriteFile(path, []byte(yamlText), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Resolve(path, config.Overrides{})
	if err != nil {
		t.Fatal(err)
	}
	host, err := Start(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = host.Close(context.Background()) })

	ctrl := &fakeTunnelCtrl{active: map[string]bool{"cloudflare": true}}
	host.SetTunnelController(ctrl)

	if _, err := host.AddWebSite("studev.cn", nil, 0); err != nil {
		t.Fatal(err)
	}
	webUpdate := AccessUpdate{Kind: "web", ID: "studev.cn", Mode: "read_only", SetFlows: true, Workflows: []string{"demo.read"}}
	if _, err := host.SetAccess(webUpdate); err == nil {
		t.Fatal("a website workflow accepted a guessed target page")
	}
	webUpdate.Targets = map[string]string{"demo.read": "https://elsewhere.test/course"}
	if _, err := host.SetAccess(webUpdate); err == nil {
		t.Fatal("a website workflow accepted an undeclared origin")
	}
	webUpdate.Targets["demo.read"] = "https://example.test/course"
	if _, err := host.SetAccess(webUpdate); err != nil {
		t.Fatal(err)
	}
	grant, _ := host.grants.get("https://studev.cn")
	workflow, _ := host.grants.registry.Get("demo.read")
	if target, allowed := webToolTarget(grant, grant.Mode, workflow, false); !allowed || target != "https://example.test/course" {
		t.Fatalf("website workflow did not use the owner-bound page: %q", target)
	}
	snap, err := host.AddWebSite("https://hicancan.top", []string{"demo.export"}, 3600)
	if err != nil || len(snap.Entries) != 4 || len(snap.Tunnels) != 3 || snap.ActiveExternal != 4 {
		t.Fatalf("caller catalog and independent tunnel status: %+v (%v)", snap, err)
	}
	if e := snap.Entries[0]; e.ID != "bearer-1" || e.Kind != "remote" || len(e.Bindings) != 1 {
		t.Fatalf("migration lost the named bearer: %+v", e)
	}
	enabled, disabled := true, false
	if _, err := host.SetAccess(AccessUpdate{Kind: "binding", ID: "bearer:bearer-1", Enabled: &enabled}); err != nil {
		t.Fatal(err)
	}
	if d := host.RemoteAccessStatus(time.Now()); d.BindingCounts["http"] != 1 {
		t.Fatalf("enabled binding did not request HTTP: %+v", d)
	}
	if _, err := host.SetAccess(AccessUpdate{Kind: "binding", ID: "bearer:bearer-1", Enabled: &disabled}); err != nil {
		t.Fatal(err)
	}
	if _, err := host.SetAccess(AccessUpdate{Kind: "tunnel", ID: "cloudflare", Enabled: &enabled}); err == nil {
		t.Fatal("transport accepted a direct state change")
	}
	snap = host.AccessSnapshot()
	if binding := snap.Entries[0].Bindings[0]; binding.Enabled || binding.State != "stopped" {
		t.Fatalf("cycling a transport revived a disabled binding: %+v", binding)
	}
	if _, err := host.SetAccess(AccessUpdate{Kind: "tunnel", ID: "cloudflare", Mode: "full"}); err == nil {
		t.Fatal("transport accepted a caller policy")
	}
	if _, err := host.SetAccess(AccessUpdate{Kind: "client", ID: "studev-win", SetFlows: true, Workflows: []string{"demo.export"}}); err == nil {
		t.Fatal("a broad workflow entered an exact-page local app grant")
	}
	if _, err := host.SetAccess(AccessUpdate{Kind: "client", ID: "studev-win", SetFlows: true, Workflows: []string{"demo.read"}, Targets: map[string]string{"demo.read": "https://example.test/course"}}); err != nil {
		t.Fatal(err)
	}
	if clients := host.grants.liveClients(); len(clients) != 1 || clients[0].Capabilities["demo.read"] == "" {
		t.Fatalf("local app grant changed incorrectly: %+v", clients)
	}
	snap, err = host.DisconnectAllExternal()
	if err != nil || snap.ActiveExternal != 0 || len(host.RemoteAccessStatus(time.Now()).BindingCounts) != 0 {
		t.Fatalf("disabling callers must withdraw all ingress demand: %+v (%v)", snap, err)
	}
	if snap.Entries[0].Bindings[0].Enabled {
		t.Fatal("disable callers revived a disabled binding")
	}
	snap, err = host.RemoveClient("studev-win")
	if err != nil || len(snap.Entries) != 3 {
		t.Fatalf("remove local app: %+v (%v)", snap, err)
	}
}

func TestCallerPoliciesAndBearerIssuanceOverHTTP(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	path := filepath.Join(t.TempDir(), config.FileName)
	cfg := config.Default()
	cfg.Path = path
	host, err := Start(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = host.Close(context.Background()) })
	for _, id := range []string{"owner", "other"} {
		if _, err := host.AddRemoteCaller(AddRemoteCaller{ID: id}); err != nil {
			t.Fatal(err)
		}
	}
	_, first, err := host.AddRemoteBinding(AddRemoteBinding{CallerID: "owner", Kind: "bearer", Subject: "first"})
	if err != nil {
		t.Fatal(err)
	}
	snap, second, err := host.AddRemoteBinding(AddRemoteBinding{CallerID: "other", Kind: "bearer", Subject: "second"})
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil || strings.Contains(string(data), first) || strings.Contains(string(data), second) {
		t.Fatal("issued bearer was persisted in plaintext")
	}
	public, _ := json.Marshal(snap)
	if strings.Contains(string(public), first) || strings.Contains(string(public), config.RemoteTokenDigest(first)) {
		t.Fatal("access view included bearer credential data")
	}
	endpoint, _ := multiIngressHTTP(t, ctx, host, transport.HTTPConfig{Listen: "127.0.0.1:0", Authorize: host.AuthorizeRemote})
	connect := func(token string) *mcp.ClientSession {
		t.Helper()
		client := mcp.NewClient(&mcp.Implementation{Name: "local test"}, nil)
		session, err := client.Connect(ctx, &mcp.StreamableClientTransport{
			Endpoint:             endpoint,
			HTTPClient:           &http.Client{Transport: callerRoundTripper{token}},
			DisableStandaloneSSE: true,
		}, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = session.Close() })
		return session
	}
	owner, other := connect(first), connect(second)
	assertToolCount := func(session *mcp.ClientSession, n int) {
		t.Helper()
		got, err := session.ListTools(ctx, nil)
		if err != nil || len(got.Tools) != n {
			t.Fatalf("expected %d tools, got %+v (%v)", n, got, err)
		}
	}
	assertToolCount(owner, 0)
	assertToolCount(other, 0)
	for _, id := range []string{"owner", "other"} {
		if _, err := host.SetAccess(AccessUpdate{Kind: "remote", ID: id, Mode: "full"}); err != nil {
			t.Fatal(err)
		}
	}
	assertToolCount(owner, 3)
	run := func(session *mcp.ClientSession, code string) string {
		t.Helper()
		res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "run", Arguments: map[string]any{
			"title":      "Verify independent remote state",
			"session_id": "http:shared-label",
			"code":       code,
		}})
		if err != nil || res.IsError {
			t.Fatalf("run failed: %+v (%v)", res, err)
		}
		return res.Content[0].(*mcp.TextContent).Text
	}
	run(owner, `var marker = "owner-value";`)
	if got := run(other, `return typeof marker;`); !strings.Contains(got, `"value":"undefined"`) {
		t.Fatalf("another authenticated caller shared VM state: %s", got)
	}
	tasks := func(session *mcp.ClientSession, arguments map[string]any, wantError bool) map[string]any {
		t.Helper()
		res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "session", Arguments: arguments})
		if err != nil || res.IsError != wantError {
			t.Fatalf("session %v failed: %+v (%v)", arguments, res, err)
		}
		if wantError {
			return nil
		}
		decoded := map[string]any{}
		if err := decodeToolJSON(res, &decoded); err != nil {
			t.Fatal(err)
		}
		return decoded
	}
	firstTask := tasks(owner, map[string]any{"action": "get", "session_id": "http:shared-label"}, false)
	secondTask := tasks(other, map[string]any{"action": "get", "session_id": "http:shared-label"}, false)
	firstID, secondID := firstTask["session_id"], secondTask["session_id"]
	if firstID == secondID || firstID == nil || secondID == nil {
		t.Fatalf("authenticated callers shared an audit timeline: %v, %v", firstID, secondID)
	}
	tasks(other, map[string]any{"action": "done", "session_id": firstID}, true)
	tasks(owner, map[string]any{"action": "update", "session_id": firstID, "agent_id": "unverified-owner"}, false)
	original, err := host.Audit().GetSession(firstID.(string))
	if err != nil || original.AgentID != "shared-label" || original.Status != "working" {
		t.Fatalf("verified session assignment drifted: %+v (%v)", original, err)
	}
	delegated := tasks(owner, map[string]any{"action": "start", "title": "Delegate fixture", "assignee": "other"}, false)
	delegatedID := delegated["session_id"]
	tasks(other, map[string]any{"action": "done", "session_id": delegatedID}, false)
	if got := tasks(owner, map[string]any{"action": "get", "session_id": delegatedID}, false); got["status"] != "done" {
		t.Fatalf("cross-caller delegation no longer joined its timeline: %+v", got)
	}
	if _, err := host.SetAccess(AccessUpdate{Kind: "remote", ID: "owner", Mode: "read_only"}); err != nil {
		t.Fatal(err)
	}
	res, err := owner.CallTool(ctx, &mcp.CallToolParams{Name: "run", Arguments: map[string]any{
		"title": "Reject mutating proc call", "code": `await proc.run("echo", ["nope"]);`,
	}})
	if err != nil || !res.IsError {
		t.Fatalf("read-only restriction failed: %+v (%v)", res, err)
	}
	if _, err := host.SetAccess(AccessUpdate{Kind: "remote", ID: "owner", Mode: "workflows", SetFlows: true}); err != nil {
		t.Fatal(err)
	}
	assertToolCount(owner, 0)
	assertToolCount(other, 3)
	if _, err := host.SetAccess(AccessUpdate{Kind: "remote", ID: "other", Profiles: &[]string{"edge/Default", "sandbox", " edge/Default"}}); err != nil {
		t.Fatal(err)
	}
	if a, ok := host.AuthorizeRemote(transport.RemoteIdentity{Kind: "bearer", Channel: "http", Subject: second}); !ok || strings.Join(a.Browser, ",") != "edge/Default" {
		t.Fatalf("granted browser profiles must reach the caller, deduplicated and without the implicit sandbox: %+v", a.Browser)
	}
	res, err = other.CallTool(ctx, &mcp.CallToolParams{Name: "run", Arguments: map[string]any{
		"title": "Probe browser scope", "code": `await browser.open("https://example.com/", { profile: "chrome/Profile 1" })`,
	}})
	if err != nil || !res.IsError || !strings.Contains(fmt.Sprint(res.Content[0]), "not granted") {
		t.Fatalf("a remote caller must not open in an ungranted profile: %+v (%v)", res, err)
	}
	if _, err := host.RemoveRemoteAccess("binding", "bearer:first"); err != nil {
		t.Fatal(err)
	}
	if _, ok := host.AuthorizeRemote(transport.RemoteIdentity{Kind: "bearer", Channel: "http", Subject: first}); ok {
		t.Fatal("revoked bearer still authenticates")
	}
	if a, ok := host.AuthorizeRemote(transport.RemoteIdentity{Kind: "bearer", Channel: "http", Subject: second}); !ok || a.CallerID != "other" {
		t.Fatal("revocation disturbed another caller")
	}
}

type callerRoundTripper struct{ token string }

func (t callerRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.Header.Set("Authorization", "Bearer "+t.token)
	req.Header.Set("X-LRMCP-Agent", "shared-label")
	req.Header.Set("CF-Connecting-IP", "127.0.0.1")
	return http.DefaultTransport.RoundTrip(req)
}
