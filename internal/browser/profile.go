package browser

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
)

// A browser install owns one user-data-dir, one DevToolsActivePort and one CDP
// endpoint; a profile inside it is the identity (cookies, logins, extensions).
// So the profile, not the install, is what a caller chooses and what a grant names.

// SandboxProfile is the agent-owned headless instance: its own user-data-dir, never
// any of the owner's logins, and pages that always render because nothing occludes them.
const SandboxProfile = "sandbox"

// Profile is one selectable browser identity, addressed as "<browser_id>/<dir>".
type Profile struct {
	ID        string `json:"id"`
	BrowserID string `json:"browser_id"`
	Dir       string `json:"dir"`
	Name      string `json:"name,omitempty"`
	Open      bool   `json:"open"`
	Default   bool   `json:"default,omitempty"`
	// Renders says when pages draw frames: "always" for the sandbox; "when_visible"
	// for owner profiles, where a background or occluded tab gets no frames.
	Renders string `json:"renders"`
}

func profileID(browserID, dir string) string { return browserID + "/" + dir }

// localState is the part of <user-data-dir>/Local State naming the profiles.
type localState struct {
	Profile struct {
		InfoCache          map[string]struct{ Name string } `json:"info_cache"`
		LastActiveProfiles []string                         `json:"last_active_profiles"`
	} `json:"profile"`
}

func readProfiles(d DiscoveredBrowser) []Profile {
	if d.ID == SandboxProfile {
		return []Profile{{ID: SandboxProfile, BrowserID: SandboxProfile, Dir: "Default", Name: "lrmcp sandbox", Open: true, Renders: "always"}}
	}
	single := []Profile{{ID: profileID(d.ID, "Default"), BrowserID: d.ID, Dir: "Default", Open: true, Renders: "when_visible"}}
	if d.UserDataDir == "" {
		return single
	}
	data, err := os.ReadFile(filepath.Join(d.UserDataDir, "Local State"))
	if err != nil {
		return single
	}
	var state localState
	if json.Unmarshal(data, &state) != nil || len(state.Profile.InfoCache) == 0 {
		return single
	}
	out := make([]Profile, 0, len(state.Profile.InfoCache))
	for dir, info := range state.Profile.InfoCache {
		out = append(out, Profile{
			ID: profileID(d.ID, dir), BrowserID: d.ID, Dir: dir, Name: info.Name,
			Open: slices.Contains(state.Profile.LastActiveProfiles, dir), Renders: "when_visible",
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// Profiles lists every profile of every running install plus the sandbox, as the
// caller's scope may see them.
func (b *Bridge) Profiles(ctx context.Context) []Profile {
	b.refreshDiscovered(false)
	b.mu.Lock()
	installs := make([]DiscoveredBrowser, 0, len(b.cdpConns)+1)
	for _, entry := range b.cdpConns {
		if entry.discovered.ID != SandboxProfile {
			installs = append(installs, entry.discovered)
		}
	}
	defaultID := b.defaultProfile
	b.mu.Unlock()
	installs = append(installs, DiscoveredBrowser{ID: SandboxProfile})
	scope := scopeFrom(ctx)
	var out []Profile
	for _, d := range installs {
		for _, p := range readProfiles(d) {
			if scope != nil && !scope.allows(p.ID) {
				continue
			}
			p.Default = p.ID == defaultID
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// ResolveProfile turns a caller reference into exactly one profile. An empty
// reference means the owner's configured default (the sandbox for scoped remote
// callers); a lone profile is its own default. Anything else is an error that
// lists the choices: picking "the first browser found" would act as the wrong identity.
func (b *Bridge) ResolveProfile(ctx context.Context, ref string) (Profile, error) {
	ref = strings.TrimSpace(ref)
	scope := scopeFrom(ctx)
	if ref == "" {
		if scope != nil {
			ref = SandboxProfile
		} else {
			b.mu.Lock()
			ref = b.defaultProfile
			b.mu.Unlock()
		}
	}
	all := b.Profiles(ctx)
	if ref == "" {
		var owned []Profile
		for _, p := range all {
			if p.ID != SandboxProfile {
				owned = append(owned, p)
			}
		}
		if len(owned) == 1 {
			return owned[0], nil
		}
		return Profile{}, fmt.Errorf("no default browser profile: pass { profile } or set browser.default_profile in config; available: %s", profileChoices(all))
	}
	var matches []Profile
	for _, p := range all {
		if p.ID == ref {
			return p, nil
		}
		if p.ID != SandboxProfile && (strings.EqualFold(p.Name, ref) || strings.EqualFold(p.Dir, ref)) {
			matches = append(matches, p)
		}
	}
	if len(matches) == 1 {
		return matches[0], nil
	}
	if len(matches) > 1 {
		return Profile{}, fmt.Errorf("browser profile %q is ambiguous; use one of: %s", ref, profileChoices(matches))
	}
	if scope != nil {
		return Profile{}, fmt.Errorf("browser profile %q is not granted to this caller; available: %s", ref, profileChoices(all))
	}
	return Profile{}, fmt.Errorf("browser profile %q not found (is its browser running with remote debugging?); available: %s", ref, profileChoices(all))
}

func profileChoices(profiles []Profile) string {
	parts := make([]string, 0, len(profiles))
	for _, p := range profiles {
		label := p.ID
		if p.Name != "" && p.Name != p.Dir {
			label += " (" + p.Name + ")"
		}
		parts = append(parts, label)
	}
	if len(parts) == 0 {
		return "none"
	}
	return strings.Join(parts, ", ")
}

// contextProfile maps a target's browserContextId back to its profile, using what
// opening tabs has taught this connection.
func (b *Bridge) contextProfileLocked(browserID, contextID string) string {
	if browserID == SandboxProfile {
		return SandboxProfile
	}
	entry := b.cdpConns[browserID]
	if entry == nil || contextID == "" {
		return ""
	}
	for dir, id := range entry.contexts {
		if id == contextID {
			return profileID(browserID, dir)
		}
	}
	return ""
}

// A browserContextId cannot be turned into a profile through CDP:
// Target.getBrowserContexts lists none of the owner's profiles, and createTarget only
// reaches the default context. So the mapping is only ever learned from exact
// evidence: chrome://version in a hidden target names the default context's profile
// on connect, and a tab launched into a named profile names its context. Context ids
// live as long as the browser process, so what was learned is kept per browser run
// (the DevToolsActivePort fingerprint) and survives lrmcp restarts.

func (b *Bridge) learnContext(browserID, dir, contextID string) {
	if contextID == "" || browserID == SandboxProfile {
		return
	}
	b.mu.Lock()
	entry := b.cdpConns[browserID]
	if entry == nil || entry.contexts[dir] == contextID {
		b.mu.Unlock()
		return
	}
	if entry.contexts == nil {
		entry.contexts = map[string]string{}
	}
	for known, id := range entry.contexts {
		if id == contextID {
			delete(entry.contexts, known) // one context is one profile
		}
	}
	entry.contexts[dir] = contextID
	runs := map[string]browserRun{}
	for id, e := range b.cdpConns {
		if id != SandboxProfile && len(e.contexts) > 0 {
			runs[id] = browserRun{Fingerprint: e.discovered.Fingerprint, Contexts: maps.Clone(e.contexts)}
		}
	}
	b.mu.Unlock()
	b.saveContexts(runs)
}

// browserRun is what one browser process taught: profile dir -> browserContextId.
type browserRun struct {
	Fingerprint string            `json:"fingerprint"`
	Contexts    map[string]string `json:"contexts"`
}

func (b *Bridge) contextsFile() string {
	if b.stateDir == "" {
		return ""
	}
	return filepath.Join(b.stateDir, "browser-contexts.json")
}

func (b *Bridge) saveContexts(runs map[string]browserRun) {
	path := b.contextsFile()
	if path == "" {
		return
	}
	b.contextsMu.Lock()
	defer b.contextsMu.Unlock()
	data, err := json.MarshalIndent(runs, "", "  ")
	if err != nil {
		return
	}
	tmp := path + ".tmp"
	if os.WriteFile(tmp, data, 0o600) == nil {
		_ = os.Rename(tmp, path)
	}
}

// savedContextsLocked returns what an earlier lrmcp learned about this same browser run.
func (b *Bridge) savedContextsLocked(d DiscoveredBrowser) map[string]string {
	path := b.contextsFile()
	if path == "" || d.ID == SandboxProfile {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var runs map[string]browserRun
	if json.Unmarshal(data, &runs) != nil {
		return nil
	}
	if run, ok := runs[d.ID]; ok && run.Fingerprint == d.Fingerprint {
		return run.Contexts
	}
	return nil
}

// identifyDefaultContext reads which profile the default context is from
// chrome://version, opened as a hidden target that never enters the tab strip.
func (b *Bridge) identifyDefaultContext(ctx context.Context, cl *cdpClient, d DiscoveredBrowser) error {
	var contexts struct {
		DefaultBrowserContextID string `json:"defaultBrowserContextId"`
	}
	if err := cl.Send(ctx, "", "Target.getBrowserContexts", nil, &contexts); err != nil {
		return err
	}
	b.mu.Lock()
	known := b.contextProfileLocked(d.ID, contexts.DefaultBrowserContextID) != ""
	b.mu.Unlock()
	if known || contexts.DefaultBrowserContextID == "" {
		return nil
	}
	var created struct {
		TargetID string `json:"targetId"`
	}
	if err := cl.Send(ctx, "", "Target.createTarget", map[string]any{"url": "chrome://version/", "hidden": true}, &created); err != nil {
		return err
	}
	defer func() {
		_ = cl.Send(context.WithoutCancel(ctx), "", "Target.closeTarget", map[string]any{"targetId": created.TargetID}, nil)
	}()
	var attached struct {
		SessionID string `json:"sessionId"`
	}
	if err := cl.Send(ctx, "", "Target.attachToTarget", map[string]any{"targetId": created.TargetID, "flatten": true}, &attached); err != nil {
		return err
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		var res struct {
			Result struct {
				Value string `json:"value"`
			} `json:"result"`
		}
		err := cl.Send(ctx, attached.SessionID, "Runtime.evaluate", map[string]any{
			"expression": "document.getElementById('profile_path')?.textContent || ''", "returnByValue": true,
		}, &res)
		if err == nil && res.Result.Value != "" {
			dir, ok := profileDirOf(res.Result.Value, d.UserDataDir)
			if !ok {
				return fmt.Errorf("%s default context is %q, outside %q", d.Label, res.Result.Value, d.UserDataDir)
			}
			b.learnContext(d.ID, dir, contexts.DefaultBrowserContextID)
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("%s did not show its profile path in chrome://version", d.Label)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(40 * time.Millisecond):
		}
	}
}

// profileDirOf splits a profile path into its directory name, checking it lies
// directly inside userDataDir (when known). Paths come from the browser's own
// platform, so both separators are accepted and Windows-style case is ignored.
func profileDirOf(profilePath, userDataDir string) (string, bool) {
	clean := strings.TrimRight(strings.ReplaceAll(strings.TrimSpace(profilePath), `\`, "/"), "/")
	i := strings.LastIndex(clean, "/")
	if i < 0 {
		return "", false
	}
	parent, dir := clean[:i], clean[i+1:]
	if dir == "" {
		return "", false
	}
	if userDataDir != "" && !strings.EqualFold(parent, strings.TrimRight(strings.ReplaceAll(userDataDir, `\`, "/"), "/")) {
		return "", false
	}
	return dir, true
}

// profileContext returns the profile's browserContextId when known and the
// browser's default context, which is the only one Target.createTarget can open in.
func (b *Bridge) profileContext(ctx context.Context, cl *cdpClient, p Profile) (known, defaultCtx string, err error) {
	var res struct {
		DefaultBrowserContextID string `json:"defaultBrowserContextId"`
	}
	if err := cl.Send(ctx, "", "Target.getBrowserContexts", nil, &res); err != nil {
		return "", "", err
	}
	b.mu.Lock()
	if entry := b.cdpConns[p.BrowserID]; entry != nil {
		known = entry.contexts[p.Dir]
	}
	b.mu.Unlock()
	return known, res.DefaultBrowserContextID, nil
}

// launchInProfile asks the running browser, through its own executable, to open a
// tab in one profile; the browser forwards the request to its live process. The
// new tab is found by a unique loopback URL, which also teaches the profile's context.
func (b *Bridge) launchInProfile(ctx context.Context, cl *cdpClient, p Profile) (targetID string, err error) {
	b.mu.Lock()
	entry := b.cdpConns[p.BrowserID]
	var d DiscoveredBrowser
	if entry != nil {
		d = entry.discovered
	}
	b.mu.Unlock()
	exe := firstExecutable(d.Executables)
	if exe == "" {
		return "", fmt.Errorf("cannot open a tab in %s: no %s executable found", p.ID, d.Label)
	}
	probe, err := b.probeURL()
	if err != nil {
		return "", err
	}
	nonce := fmt.Sprintf("%s-%d", b.prefix, b.sequence.Add(1))
	target := probe + "?n=" + nonce
	args := []string{"--profile-directory=" + p.Dir}
	if d.UserDataDir != "" {
		args = append(args, "--user-data-dir="+d.UserDataDir)
	}
	cmd := exec.Command(exe, append(args, target)...)
	if err := cmd.Start(); err != nil {
		return "", fmt.Errorf("open a tab in %s: %w", p.ID, err)
	}
	go func() { _ = cmd.Wait() }()
	deadline := time.Now().Add(15 * time.Second)
	for {
		var res struct {
			TargetInfos []struct {
				TargetID         string `json:"targetId"`
				URL              string `json:"url"`
				BrowserContextID string `json:"browserContextId"`
			} `json:"targetInfos"`
		}
		if err := cl.Send(ctx, "", "Target.getTargets", nil, &res); err != nil {
			return "", err
		}
		for _, info := range res.TargetInfos {
			if strings.Contains(info.URL, nonce) {
				b.learnContext(p.BrowserID, p.Dir, info.BrowserContextID)
				return info.TargetID, nil
			}
		}
		if time.Now().After(deadline) {
			return "", fmt.Errorf("%s did not open a tab in %s within 15s", d.Label, p.ID)
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(40 * time.Millisecond):
		}
	}
}

func firstExecutable(candidates []string) string {
	for _, c := range candidates {
		if !strings.ContainsAny(c, `/\`) {
			if path, err := exec.LookPath(c); err == nil {
				return path
			}
			continue
		}
		if info, err := os.Stat(c); err == nil && !info.IsDir() {
			return c
		}
	}
	return ""
}

// probeURL serves the blank page a launched tab first loads, so the tab can be told
// apart from every other tab before it navigates to the caller's URL.
func (b *Bridge) probeURL() (string, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.probe != "" {
		return b.probe, nil
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", fmt.Errorf("start profile probe: %w", err)
	}
	server := &http.Server{ReadHeaderTimeout: 5 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte("<!doctype html><title>lrmcp</title>"))
	})}
	go func() { _ = server.Serve(listener) }()
	b.probeServer = server
	b.probe = "http://" + listener.Addr().String() + "/"
	return b.probe, nil
}

// Scope bounds a caller to named profiles. Remote callers always carry one; the
// sandbox is always inside it, every owner profile only by explicit grant.
type Scope struct{ Profiles []string }

type scopeKey struct{}

// WithScope restricts every browser operation made with ctx to the given profiles.
func WithScope(ctx context.Context, profiles []string) context.Context {
	return context.WithValue(ctx, scopeKey{}, &Scope{Profiles: slices.Clone(profiles)})
}

// ScopeOf reports the profiles a scoped caller holds; ok is false for the owner.
func ScopeOf(ctx context.Context) (profiles []string, ok bool) {
	if s := scopeFrom(ctx); s != nil {
		return slices.Clone(s.Profiles), true
	}
	return nil, false
}

func scopeFrom(ctx context.Context) *Scope {
	if ctx == nil {
		return nil
	}
	s, _ := ctx.Value(scopeKey{}).(*Scope)
	return s
}

func (s *Scope) allows(id string) bool {
	return id == SandboxProfile || slices.Contains(s.Profiles, id)
}

var errOutsideScope = errors.New("browser operation outside this caller's granted profiles")
