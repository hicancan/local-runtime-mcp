package browser

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

// A browser install owns one user-data-dir; a profile inside it is the identity
// (cookies, logins, extensions). So the profile, not the install, is what a caller
// chooses and what a grant names. The lrmcp extension is lrmcp's presence in a
// profile: its connection is that profile's CDP endpoint, so a profile is reachable
// exactly when its extension is connected, and every tab it lists is its own.

// SandboxProfile is the agent-owned headless instance: its own user-data-dir, never
// any of the owner's logins, and pages that always render because nothing occludes them.
const SandboxProfile = "sandbox"

// Profile is one selectable browser identity, addressed as "<browser_id>/<dir>".
type Profile struct {
	ID        string `json:"id"`
	BrowserID string `json:"browser_id"`
	Dir       string `json:"dir"`
	Name      string `json:"name,omitempty"`
	// Connected says lrmcp can reach the profile now: its extension is connected
	// (always true for the sandbox and configured endpoints).
	Connected bool `json:"connected"`
	Default   bool `json:"default,omitempty"`
	// Renders says when pages draw frames: "always" for the sandbox; "when_visible"
	// for owner profiles, where a background or occluded tab gets no frames.
	Renders string `json:"renders"`
}

func profileID(browserID, dir string) string { return browserID + "/" + dir }

// localState is the part of <user-data-dir>/Local State naming the profiles.
type localState struct {
	Profile struct {
		InfoCache map[string]struct{ Name string } `json:"info_cache"`
	} `json:"profile"`
}

// installProfiles names every profile of an install from its Local State.
func installProfiles(install browserInstall) []Profile {
	data, err := os.ReadFile(filepath.Join(install.userDataDir, "Local State"))
	if err != nil {
		return nil
	}
	var state localState
	if json.Unmarshal(data, &state) != nil {
		return nil
	}
	out := make([]Profile, 0, len(state.Profile.InfoCache))
	for dir, info := range state.Profile.InfoCache {
		out = append(out, Profile{ID: profileID(install.id, dir), BrowserID: install.id, Dir: dir, Name: info.Name, Renders: "when_visible"})
	}
	return out
}

// Profiles lists the owner's profiles of every known install, the configured
// endpoints and the sandbox, as the caller's scope may see them.
func (b *Bridge) Profiles(ctx context.Context) []Profile {
	b.refreshDiscovered(false)
	byID := map[string]Profile{}
	for _, install := range b.installs {
		for _, p := range installProfiles(install) {
			byID[p.ID] = p
		}
	}
	b.mu.Lock()
	for id, entry := range b.cdpConns {
		switch {
		case entry.extension:
			p, ok := byID[id]
			if !ok {
				p = Profile{ID: id, BrowserID: entry.install, Dir: strings.TrimPrefix(id, entry.install+"/"), Renders: "when_visible"}
			}
			p.Connected = entry.client != nil && entry.client.Alive()
			byID[id] = p
		case entry.discovered.Source == "config":
			pid := profileID(id, "Default")
			byID[pid] = Profile{ID: pid, BrowserID: id, Dir: "Default", Connected: true, Renders: "when_visible"}
		}
	}
	defaultID := b.defaultProfile
	b.mu.Unlock()
	byID[SandboxProfile] = Profile{ID: SandboxProfile, BrowserID: SandboxProfile, Dir: "Default", Name: "lrmcp sandbox", Connected: true, Renders: "always"}
	scope := scopeFrom(ctx)
	out := make([]Profile, 0, len(byID))
	for _, p := range byID {
		if scope != nil && !scope.allows(p.ID) {
			continue
		}
		p.Default = p.ID == defaultID
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// ResolveProfile turns a caller reference into exactly one profile. An empty
// reference means the owner's configured default (the sandbox for scoped remote
// callers); a lone connected profile is its own default. Anything else is an error
// that lists the choices: picking "the first browser found" would act as the wrong identity.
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
		var connected []Profile
		for _, p := range all {
			if p.ID != SandboxProfile && p.Connected {
				connected = append(connected, p)
			}
		}
		if len(connected) == 1 {
			return connected[0], nil
		}
		return Profile{}, fmt.Errorf("no default browser profile: pass { profile } or set browser.default_profile in config; connected: %s", profileChoices(connected))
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
	return Profile{}, fmt.Errorf("browser profile %q not found; available: %s", ref, profileChoices(all))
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

// profileClient is the connection that drives one profile: its extension for an
// owner profile, the port for the sandbox and a configured endpoint.
func (b *Bridge) profileClient(ctx context.Context, p Profile) (*cdpClient, error) {
	if p.ID == SandboxProfile {
		return b.resolveClient(ctx, SandboxProfile, false)
	}
	b.mu.Lock()
	entry := b.cdpConns[p.ID]
	configured := b.cdpConns[p.BrowserID] != nil && b.cdpConns[p.BrowserID].discovered.Source == "config"
	b.mu.Unlock()
	if configured {
		return b.resolveClient(ctx, p.BrowserID, false)
	}
	if entry != nil && entry.client != nil && entry.client.Alive() {
		return entry.client, nil
	}
	return nil, fmt.Errorf("browser profile %s is not connected: open it with the lrmcp extension installed and enabled (run lrmcp setup browser, then load the extension there); right after lrmcp starts, a profile's extension reconnects within 30s", p.ID)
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
