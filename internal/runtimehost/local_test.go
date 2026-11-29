package runtimehost

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hicancan/local-runtime-mcp/internal/browser"
	"github.com/hicancan/local-runtime-mcp/internal/capability"
	"github.com/hicancan/local-runtime-mcp/internal/config"
)

const testCourse = "https://www.icourse163.org/learn/example#/learn/content"

type localCourseBrowser struct {
	tabs  []browser.Tab
	asked string
	calls []capability.RunRequest
}

func (b *localCourseBrowser) Tabs(_ context.Context, browserID string) ([]browser.Tab, error) {
	b.asked = browserID
	return b.tabs, nil
}

func (b *localCourseBrowser) RunCapability(_ context.Context, req capability.RunRequest) (capability.RunResult, error) {
	b.calls = append(b.calls, req)
	val := map[string]any{
		"course":   map[string]any{"title": "Example course", "url": "https://www.icourse163.org/course/example"},
		"chapters": []any{map[string]any{"title": "First chapter", "itemsLoaded": false, "items": []any{}}},
	}
	if req.ValidateOutput != nil {
		validated, err := req.ValidateOutput(val)
		if err != nil {
			return capability.RunResult{Status: "error", Error: err.Error()}, nil
		}
		return capability.RunResult{Status: "done", Value: validated}, nil
	}
	return capability.RunResult{Status: "done", Value: val}, nil
}

func writeWorkflowFixture(t *testing.T, root, rel, defJSON, script string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full+".json", []byte(defJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full+".js", []byte(script), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestLocalClientCapabilitiesAreScopedPerClientWithoutBorrowingWebGrant(t *testing.T) {
	peer := &localCourseBrowser{tabs: []browser.Tab{{ID: "a", BrowserID: "owner", URL: testCourse}}}
	wfDir := t.TempDir()
	writeWorkflowFixture(t, wfDir, "icourse/outline", `{
		"title": "Course Outline",
		"description": "Read course outline",
		"scopes": ["tab"],
		"origins": ["https://www.icourse163.org"],
		"inputSchema": {"type":"object","properties":{},"additionalProperties":false},
		"outputSchema": {"type":"object","properties":{"course":{"type":"object"},"chapters":{"type":"array"}},"required":["course","chapters"],"additionalProperties":false},
		"annotations": {"readOnlyHint":true,"destructiveHint":false,"idempotentHint":true,"openWorldHint":false}
	}`, "async (_input, { tab }) => await tab.eval(() => ({}))")
	writeWorkflowFixture(t, wfDir, "deepseek/start", `{
		"title": "Start prompt",
		"description": "Send a mutating prompt",
		"scopes": ["tab"],
		"origins": ["https://chat.deepseek.com"],
		"inputSchema": {"type":"object","properties":{},"additionalProperties":false},
		"outputSchema": {"type":"object","properties":{"ok":{"type":"boolean"}},"required":["ok"],"additionalProperties":false},
		"annotations": {"readOnlyHint":false,"destructiveHint":false,"idempotentHint":false,"openWorldHint":true}
	}`, "async () => ({ ok: true })")
	writeWorkflowFixture(t, wfDir, "deepseek/read", `{
		"title": "Read conversation",
		"description": "Read conversation",
		"scopes": ["tab"],
		"origins": ["https://chat.deepseek.com"],
		"inputSchema": {"type":"object","properties":{},"additionalProperties":false},
		"outputSchema": {"type":"object","properties":{"text":{"type":"string"}},"required":["text"],"additionalProperties":false},
		"annotations": {"readOnlyHint":true,"destructiveHint":false,"idempotentHint":true,"openWorldHint":false}
	}`, "async () => ({ text: '' })")

	registry, err := capability.Load(wfDir, peer)
	if err != nil {
		t.Fatal(err)
	}
	registry.SetRunner(peer)
	studevToken := strings.Repeat("s", 32)
	otherToken := strings.Repeat("h", 32)
	clients := []config.ClientGrant{
		{
			ID:    "studev-win",
			Token: studevToken,
			Capabilities: map[string]string{
				"icourse.outline": testCourse,
				"deepseek.start":  "https://chat.deepseek.com/",
			},
		},
		{
			ID:    "reader-only",
			Token: otherToken,
		},
	}
	chosen := func() browser.Status {
		return browser.Status{Instances: []browser.InstanceStatus{{BrowserID: "owner", Connected: true}}}
	}
	handler := localCapabilitiesHandler(clients, registry, chosen, nil)
	request := func(handler http.Handler, token, method, path, body string) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json; charset=utf-8")
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}

	// Second client has no capabilities granted.
	otherList := request(handler, otherToken, http.MethodGet, "/capabilities", "")
	if otherList.Code != http.StatusOK || strings.TrimSpace(otherList.Body.String()) != "[]" {
		t.Fatalf("unexpected empty client capability list: %d %s", otherList.Code, otherList.Body.String())
	}

	// Unauthenticated or wrong token is rejected.
	if unauth := request(handler, strings.Repeat("z", 32), http.MethodGet, "/capabilities", ""); unauth.Code != http.StatusUnauthorized {
		t.Fatalf("wrong token accepted: %d", unauth.Code)
	}

	// StuDev Windows sees only its granted read-only capability (deepseek.start is mutating so excluded).
	listed := request(handler, studevToken, http.MethodGet, "/capabilities", "")
	var definitions []capability.Definition
	if listed.Code != http.StatusOK || json.Unmarshal(listed.Body.Bytes(), &definitions) != nil || len(definitions) != 1 || definitions[0].Name != "icourse.outline" || definitions[0].Title != "Course Outline" {
		t.Fatalf("unexpected scoped catalog %s", listed.Body)
	}

	const invoke = "/capabilities/invoke"
	const course = `{"name":"icourse.outline","input":{}}`
	for _, test := range []struct{ name, token, path, body, code string }{
		{"mutating registered capability", studevToken, invoke, `{"name":"deepseek.start","input":{}}`, "capability_not_granted"},
		{"ungranted read-only capability", studevToken, invoke, `{"name":"deepseek.read","input":{}}`, "capability_not_granted"},
		{"other client ungranted capability", otherToken, invoke, course, "capability_not_granted"},
		{"machine tool", studevToken, invoke, `{"name":"process_run","input":{}}`, "capability_not_granted"},
		{"direct browser", studevToken, invoke, `{"name":"icourse.outline","input":{},"browser_id":"other"}`, "invalid_request"},
		{"direct target", studevToken, invoke, `{"name":"icourse.outline","input":{},"url":"https://elsewhere.example"}`, "invalid_request"},
		{"target query", studevToken, invoke + "?tab_id=other", course, "invalid_request"},
		{"bad schema", studevToken, invoke, `{"name":"icourse.outline","input":{"url":"https://elsewhere.example"}}`, "invalid_input"},
	} {
		t.Run(test.name, func(t *testing.T) {
			result := request(handler, test.token, http.MethodPost, test.path, test.body)
			if result.Code < 400 || !strings.Contains(result.Body.String(), `"code":"`+test.code+`"`) || len(peer.calls) != 0 {
				t.Fatalf("request reached browser or wrong response: %d %s", result.Code, result.Body)
			}
		})
	}

	result := request(handler, studevToken, http.MethodPost, invoke, course)
	if result.Code != http.StatusOK || !strings.Contains(result.Body.String(), `"itemsLoaded":false`) || peer.asked != "owner" || len(peer.calls) != 1 || peer.calls[0].TabID != "a" {
		t.Fatalf("exact allowed page was not read once: %d %s", result.Code, result.Body)
	}

	// Browser profile ambiguity & selection
	states := []browser.InstanceStatus{{BrowserID: "unknown", Connected: true}, {BrowserID: "owner", Connected: true}}
	status := func() browser.Status { return browser.Status{Instances: states} }
	for _, test := range []struct{ owner, code string }{{"", "browser_ambiguous"}, {"missing", "browser_unavailable"}} {
		c := []config.ClientGrant{{ID: "studev-win", Token: studevToken, BrowserID: test.owner, Capabilities: map[string]string{"icourse.outline": testCourse}}}
		result := request(localCapabilitiesHandler(c, registry, status, nil), studevToken, http.MethodPost, invoke, course)
		if result.Code < 400 || !strings.Contains(result.Body.String(), test.code) || len(peer.calls) != 1 {
			t.Fatalf("unexpected profile handling %d %s", result.Code, result.Body)
		}
	}

	peer.tabs = append(peer.tabs, browser.Tab{ID: "b", BrowserID: "owner", URL: testCourse})
	c := []config.ClientGrant{{ID: "studev-win", Token: studevToken, BrowserID: "owner", Capabilities: map[string]string{"icourse.outline": testCourse}}}
	result = request(localCapabilitiesHandler(c, registry, status, nil), studevToken, http.MethodPost, invoke, course)
	if result.Code != http.StatusConflict || !strings.Contains(result.Body.String(), "target_ambiguous") || len(peer.calls) != 1 {
		t.Fatalf("duplicate target must not execute: %d %s", result.Code, result.Body)
	}
	peer.tabs = []browser.Tab{{ID: "a", BrowserID: "owner", URL: testCourse + "/different"}}
	result = request(localCapabilitiesHandler(c, registry, status, nil), studevToken, http.MethodPost, invoke, course)
	if result.Code != http.StatusConflict || !strings.Contains(result.Body.String(), "target_unavailable") || len(peer.calls) != 1 {
		t.Fatalf("different same-site record must not execute: %d %s", result.Code, result.Body)
	}
}

func TestValidateGrantsRejectsDuplicateTokensAndInvalidClientIDs(t *testing.T) {
	cfg := config.Default()
	tok := strings.Repeat("a", 32)
	cfg.Grants.Clients = []config.ClientGrant{{ID: "Bad ID", Token: tok}}
	if err := validateGrantsAndCredentials(cfg); err == nil {
		t.Fatal("invalid client ID accepted")
	}
	cfg.Grants.Clients = []config.ClientGrant{
		{ID: "client-a", Token: tok},
		{ID: "client-b", Token: tok},
	}
	if err := validateGrantsAndCredentials(cfg); err == nil {
		t.Fatal("duplicate token across two clients accepted")
	}
	cfg.Grants.Clients = []config.ClientGrant{
		{ID: "client-a", Token: tok},
		{ID: "client-b", Token: strings.Repeat("b", 32)},
	}
	cfg.Local.Token = strings.Repeat("c", 32)
	if err := validateGrantsAndCredentials(cfg); err != nil {
		t.Fatalf("valid independent client grants rejected: %v", err)
	}
}
