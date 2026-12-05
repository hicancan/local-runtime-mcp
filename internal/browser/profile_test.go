package browser

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hicancan/local-runtime-mcp/internal/config"
)

func writeLocalState(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "Local State"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func profileBridge(t *testing.T, defaultProfile string) *Bridge {
	t.Helper()
	chrome := writeLocalState(t, `{"profile":{"info_cache":{"Default":{"name":"Work"},"Profile 6":{"name":"Home"}},"last_active_profiles":["Profile 6"]}}`)
	edge := writeLocalState(t, `{"profile":{"info_cache":{"Default":{"name":"Personal"}}}}`)
	return &Bridge{
		defaultProfile: defaultProfile,
		lastDiscover:   time.Now().Add(time.Hour), // keep the hand-made installs below
		cdpConns: map[string]*cdpEntry{
			"chrome": {discovered: DiscoveredBrowser{ID: "chrome", Label: "Google Chrome", UserDataDir: chrome}},
			"edge":   {discovered: DiscoveredBrowser{ID: "edge", Label: "Microsoft Edge", UserDataDir: edge}},
		},
		tabOwners: map[string]*tabOwnership{},
	}
}

func TestProfilesComeFromLocalStateAndIncludeTheSandbox(t *testing.T) {
	b := profileBridge(t, "edge/Default")
	got := map[string]Profile{}
	for _, p := range b.Profiles(context.Background()) {
		got[p.ID] = p
	}
	if len(got) != 4 {
		t.Fatalf("want chrome x2, edge, sandbox; got %#v", got)
	}
	if p := got["chrome/Profile 6"]; p.Name != "Home" || !p.Open || p.Renders != "when_visible" {
		t.Fatalf("chrome/Profile 6 = %#v", p)
	}
	if got["chrome/Default"].Open {
		t.Fatal("a profile missing from last_active_profiles is not open")
	}
	if !got["edge/Default"].Default || got["sandbox"].Renders != "always" {
		t.Fatalf("default/sandbox flags wrong: %#v", got)
	}
}

func TestResolveProfileNeverGuessesBetweenIdentities(t *testing.T) {
	ctx := context.Background()
	b := profileBridge(t, "")
	_, err := b.ResolveProfile(ctx, "")
	if err == nil || !strings.Contains(err.Error(), "chrome/Profile 6 (Home)") || !strings.Contains(err.Error(), "edge/Default") {
		t.Fatalf("an unset default among several profiles must list them, got %v", err)
	}
	if p, err := b.ResolveProfile(ctx, "home"); err != nil || p.ID != "chrome/Profile 6" {
		t.Fatalf("name lookup: %#v %v", p, err)
	}
	if _, err := b.ResolveProfile(ctx, "Default"); err == nil || !strings.Contains(err.Error(), "ambiguous") || strings.Contains(err.Error(), "sandbox") {
		t.Fatalf("a dir shared by two installs is ambiguous, got %v", err)
	}
	if _, err := b.ResolveProfile(ctx, "chrome/Profile 9"); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("unknown profile, got %v", err)
	}
	b.defaultProfile = "edge/Default"
	if p, err := b.ResolveProfile(ctx, ""); err != nil || p.ID != "edge/Default" {
		t.Fatalf("configured default: %#v %v", p, err)
	}
}

func TestScopedCallersStartInTheSandboxAndSeeOnlyGrants(t *testing.T) {
	b := profileBridge(t, "edge/Default")
	scoped := WithScope(context.Background(), []string{"chrome/Profile 6"})
	if p, err := b.ResolveProfile(scoped, ""); err != nil || p.ID != SandboxProfile {
		t.Fatalf("scoped default must be the sandbox, got %#v %v", p, err)
	}
	if _, err := b.ResolveProfile(scoped, "edge/Default"); err == nil || !strings.Contains(err.Error(), "not granted") {
		t.Fatalf("ungranted profile must be refused, got %v", err)
	}
	var ids []string
	for _, p := range b.Profiles(scoped) {
		ids = append(ids, p.ID)
	}
	if strings.Join(ids, ",") != "chrome/Profile 6,sandbox" {
		t.Fatalf("scoped profiles = %v", ids)
	}
}

func TestScopeGuardsTabsAndBrowserRoot(t *testing.T) {
	srv, wsURL := startMockCDPServer(t)
	defer srv.Close()
	ctx := context.Background()
	bridge, err := Start(ctx, config.Browser{CDPEndpoints: []string{wsURL}, DisableAutoCDP: true})
	if err != nil {
		t.Fatal(err)
	}
	defer bridge.Close(ctx)
	tab, err := bridge.OpenWithOptions(ctx, OpenOptions{URL: "https://a.test"})
	if err != nil {
		t.Fatalf("owner open in the lone profile: %v", err)
	}
	if tab.Profile != "cdp-1/Default" || tab.Visible == nil {
		t.Fatalf("opened tab must name its profile and visibility: %#v", tab)
	}

	denied := WithScope(ctx, nil)
	if tabs, err := bridge.Tabs(denied, "cdp-1"); err != nil || len(tabs) != 0 {
		t.Fatalf("ungranted caller must see no owner tabs, got %d %v", len(tabs), err)
	}
	if _, err := bridge.Snapshot(denied, tab.ID, 10, 100); !errors.Is(err, errOutsideScope) {
		t.Fatalf("ungranted tab access must fail, got %v", err)
	}
	if _, err := bridge.RawCDP(denied, "cdp-1", "", "Browser.getVersion", nil); !errors.Is(err, errOutsideScope) {
		t.Fatalf("browser-root CDP must fail for scoped callers, got %v", err)
	}
	if _, err := bridge.OpenWithOptions(denied, OpenOptions{Profile: "cdp-1/Default", URL: "https://b.test"}); err == nil {
		t.Fatal("ungranted open must fail")
	}

	granted := WithScope(ctx, []string{"cdp-1/Default"})
	tabs, err := bridge.Tabs(granted, "cdp-1")
	if err != nil || len(tabs) == 0 {
		t.Fatalf("granted caller must see the profile's tabs, got %d %v", len(tabs), err)
	}
	if _, err := bridge.Snapshot(granted, tab.ID, 10, 100); err != nil {
		t.Fatalf("granted tab access: %v", err)
	}
}

func TestDefaultContextIsKnownBeforeAnyOpenAndOutlivesTheDaemon(t *testing.T) {
	srv, wsURL := startMockCDPServer(t)
	defer srv.Close()
	ctx := context.Background()
	state := t.TempDir()
	start := func() *Bridge {
		bridge, err := Start(ctx, config.Browser{CDPEndpoints: []string{wsURL}, DisableAutoCDP: true, StateDir: state})
		if err != nil {
			t.Fatal(err)
		}
		return bridge
	}
	bridge := start()
	granted := WithScope(ctx, []string{"cdp-1/Default"})
	tabs, err := bridge.Tabs(granted, "cdp-1")
	if err != nil || len(tabs) == 0 {
		t.Fatalf("a granted caller must see the default profile's existing tabs on first contact, got %d %v", len(tabs), err)
	}
	for _, tab := range tabs {
		if tab.Profile != "cdp-1/Default" {
			t.Fatalf("existing tab must name its profile: %#v", tab)
		}
	}
	bridge.Close(ctx)

	// A new daemon on the same browser run starts with what the last one learned.
	again := start()
	defer again.Close(ctx)
	again.refreshDiscovered(true)
	again.mu.Lock()
	got := again.cdpConns["cdp-1"].contexts["Default"]
	again.mu.Unlock()
	if got != "CTX-DEFAULT" {
		t.Fatalf("learned contexts must survive a restart of lrmcp, got %q", got)
	}
}

func TestProfileDirOfAcceptsOnlyDirectChildrenOfTheUserDataDir(t *testing.T) {
	cases := []struct {
		path, udd, dir string
		ok             bool
	}{
		{`C:\Users\me\AppData\Local\Google\Chrome\User Data\Profile 6`, `C:\Users\me\AppData\Local\Google\Chrome\User Data`, "Profile 6", true},
		{`c:\users\ME\appdata\local\google\chrome\user data\Default\`, `C:\Users\me\AppData\Local\Google\Chrome\User Data`, "Default", true},
		{"/home/me/.config/google-chrome/Profile 1", "/home/me/.config/google-chrome", "Profile 1", true},
		{`D:\Other\Default`, `C:\Users\me\AppData\Local\Google\Chrome\User Data`, "", false},
		{`C:\x\Default`, "", "Default", true},
	}
	for _, c := range cases {
		dir, ok := profileDirOf(c.path, c.udd)
		if dir != c.dir || ok != c.ok {
			t.Errorf("profileDirOf(%q, %q) = %q %v, want %q %v", c.path, c.udd, dir, ok, c.dir, c.ok)
		}
	}
}
