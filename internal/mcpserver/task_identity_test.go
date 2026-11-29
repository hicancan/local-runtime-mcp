package mcpserver

import (
	"strings"
	"testing"

	"github.com/hicancan/local-runtime-mcp/internal/audit"
)

func TestRemoteTaskIDsAndDelegation(t *testing.T) {
	const a, b = "client-one", "client-two"
	makeID := func(c, wire, input string) string {
		t.Helper()
		id, e := remoteTaskID(c, wire, input, nil)
		if e != nil {
			t.Fatal(e)
		}
		return id
	}
	long := strings.Repeat("a", 62)
	id := makeID(a, "cloudflare", long+"x")
	if len(id) > 64 || makeID(a, "openai", id) != id || makeID(a, "openai", long+"y") == id {
		t.Fatal("long distinct labels must round-trip across routes")
	}
	if makeID(a, "http", "http:bench") != makeID(a, "openai", "bench") || makeID(b, "http", "bench") == makeID(a, "http", "bench") {
		t.Fatal("expected per-caller task ownership")
	}
	store, e := audit.Open("")
	if e != nil {
		t.Fatal(e)
	}
	defer store.Close()
	if _, err := store.RecordNote(audit.NoteInput{SessionID: id, AgentID: "ChatGPT", Assignee: b, Wire: "cloudflare", Status: "queued"}); err != nil {
		t.Fatal(err)
	}
	if got, err := remoteTaskID(b, "openai", id, store); err != nil || got != id {
		t.Fatal("assignee could not work on its assigned task")
	}
	if _, err := remoteTaskID("unrelated", "openai", id, store); err == nil {
		t.Fatal("shared display name must not confer task ownership")
	}
	if _, err := remoteTaskID(b, "openai", id, nil); err == nil {
		t.Fatal("header-only metadata cannot resolve delegated task ownership")
	}
}
