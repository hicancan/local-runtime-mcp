package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/hicancan/local-runtime-mcp/internal/audit"
	"github.com/hicancan/local-runtime-mcp/internal/browser"
	"github.com/hicancan/local-runtime-mcp/internal/capability"
	"github.com/hicancan/local-runtime-mcp/internal/filesystem"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestLocalOnlyCapabilityHasNoServerRouteWithoutLocalActivation(t *testing.T) {
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	path, _ := json.Marshal(executable)
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "fixture"), 0o755); err != nil {
		t.Fatal(err)
	}
	definition := fmt.Sprintf(`{
		"description":"Read a local CLI app",
		"scopes":["proc"],
		"programs":[%s],
		"inputSchema":{"type":"object","properties":{},"additionalProperties":false},
		"outputSchema":{"type":"object","properties":{"ok":{"type":"boolean"}},"required":["ok"],"additionalProperties":false},
		"annotations":{"readOnlyHint":true,"destructiveHint":false,"idempotentHint":true,"openWorldHint":false}
	}`, path)
	if err := os.WriteFile(filepath.Join(root, "fixture", "read.json"), []byte(definition), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "fixture", "read.js"), []byte(`async () => ({ ok: true })`), 0o644); err != nil {
		t.Fatal(err)
	}
	registry, err := capability.Load(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		local bool
	}{
		{"http and tunnel", false},
		{"stdio", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			serverTransport, clientTransport := mcp.NewInMemoryTransports()
			go func() { _ = New(Dependencies{Capabilities: registry, LocalApps: tc.local}).Run(ctx, serverTransport) }()
			client := mcp.NewClient(&mcp.Implementation{Name: "app-catalog-fixture", Version: "1"}, nil)
			session, err := client.Connect(ctx, clientTransport, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer session.Close()
			listed, err := session.ListTools(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			found := false
			for _, tool := range listed.Tools {
				if tool.Name == "fixture.read" {
					found = true
				}
			}
			if found != tc.local {
				t.Fatal("local-only capability visibility does not match its activation")
			}
			if !tc.local {
				result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "fixture.read", Arguments: map[string]any{}})
				if err == nil && !result.IsError {
					t.Fatal("unregistered local-only capability remained callable")
				}
			}
		})
	}
}

type capabilityBrowser struct{}

func (*capabilityBrowser) Tabs(context.Context, string) ([]browser.Tab, error) {
	return []browser.Tab{{ID: "tab", BrowserID: "chrome", Profile: "chrome/Default", URL: "https://example.test/course"}}, nil
}

func TestUnifiedCapabilitiesDiscoverableProposableAndCallableThroughRealMCP(t *testing.T) {
	root := t.TempDir()
	outDir := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "example"), 0o755); err != nil {
		t.Fatal(err)
	}
	tabDef := `{
  "title":"Read an example page","description":"Read the selected example page",
  "scopes":["tab"],
  "origins":["https://example.test"],
  "inputSchema":{"type":"object","$defs":{"text":{"type":"string"}},"properties":{"text":{"$ref":"#/$defs/text"}},"required":["text"],"additionalProperties":false},
  "outputSchema":{"type":"object","properties":{"text":{"type":"string"}},"required":["text"],"additionalProperties":false},
  "annotations":{"readOnlyHint":true,"destructiveHint":false,"idempotentHint":true,"openWorldHint":true}
}`
	if err := os.WriteFile(filepath.Join(root, "example", "read.json"), []byte(tabDef), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "example", "read.js"), []byte("async function(input) { return {text: 'echo:' + input.text}; }"), 0o644); err != nil {
		t.Fatal(err)
	}

	workflowDef := `{
  "title":"Save binary artifact","description":"Write base64 bytes via scoped fs.write",
  "scopes":["fs.write"],
  "inputSchema":{"type":"object","properties":{"path":{"type":"string"},"b64":{"type":"string"}},"required":["path","b64"],"additionalProperties":false},
  "outputSchema":{"type":"object","properties":{"bytes":{"type":"integer"},"hasProc":{"type":"boolean"}},"required":["bytes","hasProc"],"additionalProperties":false},
  "annotations":{"readOnlyHint":false,"destructiveHint":false,"idempotentHint":true,"openWorldHint":false}
}`
	workflowScript := `async function(input) {
  const w = await fs.write(input.path, { base64: input.b64 }, { mode: "overwrite", create_parents: true });
  return { bytes: w.bytes, hasProc: typeof proc !== "undefined" };
}`

	registry, err := capability.Load(root, &capabilityBrowser{})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	go func() {
		_ = New(Dependencies{Capabilities: registry, Filesystem: filesystem.New()}).Run(ctx, serverTransport)
	}()
	client := mcp.NewClient(&mcp.Implementation{Name: "capability-client", Version: "1"}, nil)
	session, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	listed, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	var found *mcp.Tool
	for _, registered := range listed.Tools {
		if registered.Name == "example.read" {
			found = registered
		}
	}
	if found == nil || len(listed.Tools) != 4 || found.Title != "Read an example page" || !found.Annotations.ReadOnlyHint {
		t.Fatalf("tab capability not registered cleanly: len=%d found=%+v", len(listed.Tools), found)
	}
	// Verify routed inputSchema preserves $ref resolution.
	data, _ := json.Marshal(found.InputSchema)
	var schema jsonschema.Schema
	if err := json.Unmarshal(data, &schema); err != nil {
		t.Fatal(err)
	}
	resolved, err := schema.Resolve(nil)
	if err != nil {
		t.Fatal("advertised tool schema has a broken reference:", err)
	}
	arguments := map[string]any{"browser_id": "chrome/Default", "tab_id": "tab", "arguments": map[string]any{"text": "question"}}
	if err := resolved.Validate(arguments); err != nil {
		t.Fatal("actual tools/list schema rejects valid routed arguments:", err)
	}
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "example.read", Arguments: arguments})
	if err != nil || result.IsError {
		t.Fatalf("real MCP tab capability call failed: err=%v res=%+v", err, result)
	}
	var output map[string]any
	decodeStructured(t, result, &output)
	if output["text"] != "echo:question" {
		t.Fatalf("unexpected output: %+v", output)
	}

	// Save a reusable workflow directly via run's workflows.save() — hot-reloads immediately into MCP tools/list!
	saveCode := "await workflows.save('example.save_bin', " + workflowDef + ", " + fmt.Sprintf("%q", workflowScript) + ")"
	savedRun, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "run", Arguments: map[string]any{
		"title": "save reusable workflow",
		"code":  saveCode,
	}})
	if err != nil || savedRun.IsError {
		t.Fatalf("workflows.save via run failed: %v %+v", err, savedRun)
	}
	listedNames := func() map[string]bool {
		names := map[string]bool{}
		again, _ := session.ListTools(ctx, nil)
		for _, registered := range again.Tools {
			names[registered.Name] = true
		}
		return names
	}
	if !listedNames()["example.save_bin"] {
		t.Fatal("saved workflow did not live-sync to MCP client")
	}
	outFile := filepath.Join(outDir, "sub", "bin.dat")
	wfRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "example.save_bin",
		Arguments: map[string]any{"path": outFile, "b64": "AQID/w=="},
	})
	if err != nil || wfRes.IsError {
		t.Fatalf("workflow capability call failed: err=%v res=%+v", err, wfRes)
	}
	var wfOut map[string]any
	decodeStructured(t, wfRes, &wfOut)
	if wfOut["bytes"] != float64(4) || wfOut["hasProc"] != false {
		t.Fatalf("unexpected workflow result (proc must not be exposed!): %+v", wfOut)
	}
	raw, err := os.ReadFile(outFile)
	if err != nil || string(raw) != string([]byte{1, 2, 3, 255}) {
		t.Fatalf("written binary mismatch: %x err=%v", raw, err)
	}
}

func TestSessionDelegationAndCrossAgentWaitThroughMCP(t *testing.T) {
	store, err := audit.Open("")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	sT, cT := mcp.NewInMemoryTransports()
	go func() { _ = New(Dependencies{Audit: store, Wire: "local"}).Run(ctx, sT) }()
	session, err := mcp.NewClient(&mcp.Implementation{Name: "coordinator", Version: "1"}, nil).Connect(ctx, cT, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	// 1. Coordinator delegates task to chatgpt without hijacking its own session.
	startRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "session",
		Arguments: map[string]any{
			"action":    "start",
			"title":     "Cloud task",
			"assignee":  "chatgpt",
			"prompt":    "Produce summary for unit 1",
			"artifacts": []string{"D:/notes/u1.md"},
		},
	})
	if err != nil || startRes.IsError {
		t.Fatalf("delegation start failed: %v %+v", err, startRes)
	}
	var started map[string]any
	decodeStructured(t, startRes, &started)
	taskID, _ := started["session_id"].(string)
	startEv := int64(started["event_id"].(float64))
	if !strings.HasPrefix(taskID, "task-") || started["status"] != "queued" {
		t.Fatalf("unexpected delegated task: %+v", started)
	}

	// 2. Peer fetches full prompt via session(action="get").
	getRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "session",
		Arguments: map[string]any{"action": "get", "session_id": taskID},
	})
	if err != nil || getRes.IsError {
		t.Fatalf("session get failed: %v %+v", err, getRes)
	}
	var got map[string]any
	decodeStructured(t, getRes, &got)
	sessMap := got["session"].(map[string]any)
	if sessMap["prompt"] != "Produce summary for unit 1" || sessMap["assignee"] != "chatgpt" {
		t.Fatalf("session get lost prompt/assignee: %+v", sessMap)
	}

	// 3. Coordinator calls wait(session_id) while cloud peer finishes in background.
	go func() {
		time.Sleep(60 * time.Millisecond)
		_, _ = store.RecordNote(audit.NoteInput{
			SessionID: taskID,
			AgentID:   "chatgpt",
			Wire:      "cloudflare",
			Status:    "done",
			Message:   "Unit 1 summary complete",
			Artifacts: []string{"D:/notes/u1_done.md"},
		})
	}()
	waitRes, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "wait",
		Arguments: map[string]any{
			"session_id":     taskID,
			"after_event_id": startEv,
			"yield_ms":       5000,
		},
	})
	if err != nil || waitRes.IsError {
		t.Fatalf("session wait failed: %v %+v", err, waitRes)
	}
	var waited map[string]any
	txt := waitRes.Content[0].(*mcp.TextContent).Text
	if err := json.Unmarshal([]byte(txt), &waited); err != nil {
		t.Fatalf("invalid wait json %q: %v", txt, err)
	}
	if waited["matched"] != true || waited["reason"] != "status" {
		t.Fatalf("wait did not match done transition: %+v", waited)
	}
	ws := waited["session"].(map[string]any)
	if ws["status"] != "done" || !strings.Contains(ws["result_json"].(string), "u1_done.md") {
		t.Fatalf("wait returned wrong session payload: %+v", ws)
	}
}

func TestRoutedCapabilitySchemaDoesNotRewriteLiteralExamplesOrEmbeddedResources(t *testing.T) {
	for _, source := range []string{
		`{"type":"object","properties":{"data":{"type":"object","default":{"$ref":"#/literal"}}}}`,
		`{"$id":"https://schemas.example.test/arguments","type":"object","$defs":{"text":{"type":"string"}},"properties":{"text":{"$ref":"#/$defs/text"}}}`,
	} {
		wrapped := capabilityInputSchema(json.RawMessage(source))
		data, _ := json.Marshal(wrapped)
		var schema jsonschema.Schema
		if err := json.Unmarshal(data, &schema); err != nil {
			t.Fatal(err)
		}
		if _, err := schema.Resolve(nil); err != nil {
			t.Fatal("nested argument schema no longer resolves:", err)
		}
		var original map[string]any
		_ = json.Unmarshal([]byte(source), &original)
		if original["$id"] != nil {
			value := wrapped["properties"].(map[string]any)["arguments"].(map[string]any)
			text := value["properties"].(map[string]any)["text"].(map[string]any)
			if text["$ref"] != "#/$defs/text" {
				t.Fatal("embedded resource references were rebased outside their resource")
			}
		} else {
			value := wrapped["properties"].(map[string]any)["arguments"].(map[string]any)
			literal := value["properties"].(map[string]any)["data"].(map[string]any)["default"].(map[string]any)
			if literal["$ref"] != "#/literal" {
				t.Fatal("literal data was mistaken for a schema reference")
			}
		}
	}
}
