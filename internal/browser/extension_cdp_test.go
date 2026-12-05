package browser

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/websocket"
)

const testExtensionID = "abcdefghijklmnopabcdefghijklmnop"

// fakeExtension plays the lrmcp extension of one profile: it holds the control
// stream, answers the profile probe by writing to that profile's extension storage
// log, then relays CDP to a mock browser.
func fakeExtension(t *testing.T, b *Bridge, profileDir, browserWS, instanceID string) {
	t.Helper()
	origin := "chrome-extension://" + testExtensionID
	dial := func(path string) *websocket.Conn {
		cfg, err := websocket.NewConfig("ws://"+b.address+path, origin)
		if err != nil {
			t.Fatal(err)
		}
		conn, err := websocket.DialConfig(cfg)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = conn.Close() })
		return conn
	}
	p := peer(instanceID, "boot-"+instanceID)
	control := dial("/v1/connect")
	if err := websocket.JSON.Send(control, connectionMessage{Type: "authenticate", Token: testWebToken, Peer: p}); err != nil {
		t.Fatal(err)
	}
	var ready connectionMessage
	if err := websocket.JSON.Receive(control, &ready); err != nil || ready.Type != "ready" {
		t.Fatalf("control stream: %#v %v", ready, err)
	}
	go func() {
		for {
			var m connectionMessage
			if websocket.JSON.Receive(control, &m) != nil {
				return
			}
			if m.Type == "keepalive" {
				_ = websocket.JSON.Send(control, connectionMessage{Type: "keepalive"})
			}
		}
	}()

	storage := filepath.Join(profileDir, "Local Extension Settings", testExtensionID)
	if err := os.MkdirAll(storage, 0o755); err != nil {
		t.Fatal(err)
	}
	cdp := dial("/v1/cdp")
	if err := websocket.JSON.Send(cdp, extensionHello{Type: "authenticate", Token: testWebToken, InstanceID: p.InstanceID, BootID: p.BootID}); err != nil {
		t.Fatal(err)
	}
	for {
		var m extensionHandshake
		if err := websocket.JSON.Receive(cdp, &m); err != nil {
			t.Fatal(err)
		}
		if m.Type == "ready" {
			break
		}
		if m.Type != "probe" {
			t.Fatalf("extension handshake: %#v", m)
		}
		log, err := os.OpenFile(filepath.Join(storage, "000003.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = log.WriteString("\x00\x01lrmcpProfileProbe\"" + m.Nonce + "\"")
		_ = log.Close()
		_ = websocket.JSON.Send(cdp, extensionHandshake{Type: "probed"})
	}
	upstream, err := websocket.Dial(browserWS, "", "http://127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = upstream.Close() })
	relay := func(from, to *websocket.Conn) {
		for {
			var frame string
			if websocket.Message.Receive(from, &frame) != nil || websocket.Message.Send(to, frame) != nil {
				_ = from.Close()
				_ = to.Close()
				return
			}
		}
	}
	go relay(cdp, upstream)
	go relay(upstream, cdp)
}

// extensionBridge has an "edge" install with two profiles that both carry the
// extension; only "Profile 2" (named Work) connects.
func extensionBridge(t *testing.T) (*Bridge, context.Context) {
	t.Helper()
	srv, wsURL := startMockCDPServer(t)
	t.Cleanup(srv.Close)
	b, ctx := testBridge(t)
	udd := writeLocalState(t, `{"profile":{"info_cache":{"Default":{"name":"Personal"},"Profile 2":{"name":"Work"}}}}`)
	if err := os.MkdirAll(filepath.Join(udd, "Default", "Local Extension Settings", testExtensionID), 0o755); err != nil {
		t.Fatal(err)
	}
	b.installs = []browserInstall{{id: "edge", label: "Microsoft Edge", userDataDir: udd}}
	fakeExtension(t, b, filepath.Join(udd, "Profile 2"), wsURL, "work")
	deadline := time.Now().Add(3 * time.Second)
	for {
		b.mu.Lock()
		entry := b.cdpConns["edge/Profile 2"]
		b.mu.Unlock()
		if entry != nil && entry.client != nil {
			return b, ctx
		}
		if time.Now().After(deadline) {
			t.Fatal("the extension never became edge/Profile 2")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestExtensionIsTheProfileItProvesToBe(t *testing.T) {
	b, ctx := extensionBridge(t)
	got := map[string]Profile{}
	for _, p := range b.Profiles(ctx) {
		got[p.ID] = p
	}
	if p := got["edge/Profile 2"]; !p.Connected || p.Name != "Work" {
		t.Fatalf("edge/Profile 2 = %#v", p)
	}
	if got["edge/Default"].Connected {
		t.Fatal("a profile whose extension never connected is not connected")
	}
	if p, err := b.ResolveProfile(ctx, ""); err != nil || p.ID != "edge/Profile 2" {
		t.Fatalf("the lone connected profile is the default: %#v %v", p, err)
	}
	for _, ref := range []string{"", "edge", "Work", "edge/Profile 2"} {
		tabs, err := b.Tabs(ctx, ref)
		if err != nil || len(tabs) != 1 {
			t.Fatalf("Tabs(%q) = %#v %v", ref, tabs, err)
		}
		if tab := tabs[0]; tab.Profile != "edge/Profile 2" || tab.BrowserID != "edge" || tab.ID != "edge/Profile 2:T1" {
			t.Fatalf("Tabs(%q) tab = %#v", ref, tab)
		}
	}
	if _, err := b.OpenWithOptions(ctx, OpenOptions{Profile: "edge/Default", URL: "https://x.test"}); err == nil || !strings.Contains(err.Error(), "not connected") {
		t.Fatalf("opening in an unconnected profile must fail, got %v", err)
	}
	tab, err := b.OpenWithOptions(ctx, OpenOptions{Profile: "Work", URL: "https://a.test"})
	if err != nil || tab.Profile != "edge/Profile 2" || !strings.HasPrefix(tab.ID, "edge/Profile 2:") || tab.Active {
		t.Fatalf("open through the extension: %#v %v", tab, err)
	}
	if snap, err := b.Snapshot(ctx, tab.ID, 10, 100); err != nil || !strings.Contains(snap.Text, "Welcome") {
		t.Fatalf("snapshot through the extension: %#v %v", snap, err)
	}
	found := false
	for _, inst := range b.Status().Instances {
		found = found || inst.BrowserID == "edge/Profile 2" && inst.Connected
	}
	if !found {
		t.Fatalf("status must list the profile's connection: %#v", b.Status().Instances)
	}
}

func TestExtensionScopeIsTheProfile(t *testing.T) {
	b, ctx := extensionBridge(t)
	granted := WithScope(ctx, []string{"edge/Profile 2"})
	tabs, err := b.Tabs(granted, "")
	if err != nil || len(tabs) != 1 {
		t.Fatalf("granted caller must see the profile's tabs: %#v %v", tabs, err)
	}
	if _, err := b.Snapshot(granted, tabs[0].ID, 10, 100); err != nil {
		t.Fatalf("granted tab access: %v", err)
	}
	if _, err := b.RawCDP(granted, "edge/Profile 2", "", "Target.getTargets", nil); err != nil {
		t.Fatalf("a granted profile's own endpoint is confined to it, so it is usable: %v", err)
	}
	if _, err := b.HeapSnapshot(granted, tabs[0].ID, ""); err == nil || !strings.Contains(err.Error(), "only the owner") {
		t.Fatalf("heap snapshots need the port, which is owner-only; got %v", err)
	}

	denied := WithScope(ctx, nil)
	if tabs, err := b.Tabs(denied, ""); err != nil || len(tabs) != 0 {
		t.Fatalf("an ungranted caller sees no owner tabs: %#v %v", tabs, err)
	}
	if tabs, err := b.Tabs(denied, "edge"); err != nil || len(tabs) != 0 {
		t.Fatalf("an ungranted caller sees no tabs of a known browser: %#v %v", tabs, err)
	}
	if _, err := b.Snapshot(denied, "edge/Profile 2:T1", 10, 100); !errors.Is(err, errOutsideScope) {
		t.Fatalf("ungranted tab access must fail, got %v", err)
	}
	if _, err := b.RawCDP(denied, "edge/Profile 2", "", "Target.getTargets", nil); err == nil || !strings.Contains(err.Error(), "not granted") {
		t.Fatalf("ungranted endpoint must fail, got %v", err)
	}
}

func TestIdleExtensionTabsDetachAndKeepTheirBuffers(t *testing.T) {
	saved := extensionIdleDetach
	extensionIdleDetach = 150 * time.Millisecond
	t.Cleanup(func() { extensionIdleDetach = saved })
	b, ctx := extensionBridge(t)
	tab, err := b.OpenWithOptions(ctx, OpenOptions{URL: "https://a.test"})
	if err != nil {
		t.Fatal(err)
	}
	pinned, err := b.OpenWithOptions(ctx, OpenOptions{URL: "https://b.test"})
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Emulate(ctx, pinned.ID, EmulateOptions{Width: 390, Height: 844}); err != nil {
		t.Fatal(err)
	}
	b.mu.Lock()
	cl := b.cdpConns["edge/Profile 2"].client
	b.mu.Unlock()
	_, target, _ := parseTabHandle(tab.ID)
	_, pinnedTarget, _ := parseTabHandle(pinned.ID)
	deadline := time.Now().Add(3 * time.Second)
	for {
		cl.stateMu.Lock()
		parked := !cl.attached[target] && cl.tabs[target] != nil
		pinnedAttached := cl.attached[pinnedTarget]
		cl.stateMu.Unlock()
		if parked {
			if !pinnedAttached {
				t.Fatal("a tab holding emulation must stay attached")
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("an idle extension tab was never detached")
		}
		time.Sleep(20 * time.Millisecond)
	}
	reqs, err := b.Network(ctx, tab.ID, NetworkFilter{})
	if err != nil {
		t.Fatal(err)
	}
	foundDoc := false
	for _, r := range reqs {
		foundDoc = foundDoc || r.ResourceType == "document" && r.URL == "https://a.test"
	}
	if !foundDoc {
		t.Fatalf("what a parked tab captured must survive re-attaching: %#v", reqs)
	}
	cl.stateMu.Lock()
	reattached := cl.attached[target]
	cl.stateMu.Unlock()
	if !reattached {
		t.Fatal("using a parked tab re-attaches it")
	}
}

func TestAnOutdatedExtensionLearnsWhichVersionToReloadInto(t *testing.T) {
	b, _ := testBridge(t)
	cfg, err := websocket.NewConfig("ws://"+b.address+"/v1/connect", "chrome-extension://"+testExtensionID)
	if err != nil {
		t.Fatal(err)
	}
	control, err := websocket.DialConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer control.Close()
	old := peer("old", "boot-old")
	old.ExtensionVersion = "0.0.1"
	if err := websocket.JSON.Send(control, connectionMessage{Type: "authenticate", Token: testWebToken, Peer: old}); err != nil {
		t.Fatal(err)
	}
	var reply connectionMessage
	if err := websocket.JSON.Receive(control, &reply); err != nil || reply.Type != "error" || reply.Version != ExtensionVersion {
		t.Fatalf("an outdated extension must be told lrmcp's version: %#v %v", reply, err)
	}
}
