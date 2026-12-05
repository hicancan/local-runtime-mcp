package runtimehost

import (
	"errors"
	"fmt"
	"net/url"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/hicancan/local-runtime-mcp/internal/browser"
	"github.com/hicancan/local-runtime-mcp/internal/capability"
	"github.com/hicancan/local-runtime-mcp/internal/config"
)

// AccessEntry describes a caller's grant, independent of each connection.
type AccessEntry struct {
	Kind       string          `json:"kind"`
	ID         string          `json:"id"`
	Label      string          `json:"label"`
	Channel    string          `json:"channel"`
	AuthLabel  string          `json:"auth_label,omitempty"`
	Detail     string          `json:"detail,omitempty"`
	Enabled    bool            `json:"enabled"`
	Configured bool            `json:"configured"`
	Removable  bool            `json:"removable,omitempty"`
	State      string          `json:"state"`
	Mode       string          `json:"mode"`
	Workflows  []string        `json:"workflows,omitempty"`
	Profiles   []string        `json:"browser_profiles,omitempty"`
	ExpiresAt  int64           `json:"expires_at,omitempty"`
	TTLSeconds int64           `json:"ttl_remaining_seconds,omitempty"`
	Bindings   []AccessBinding `json:"bindings,omitempty"`
}

type AccessBinding struct {
	config.RemoteBinding
	Label      string `json:"label"`
	State      string `json:"state"`
	Enabled    bool   `json:"enabled"`
	Removable  bool   `json:"removable"`
	TTLSeconds int64  `json:"ttl_remaining_seconds,omitempty"`
}

type AccessSnapshot struct {
	Entries            []AccessEntry           `json:"entries"`
	Tunnels            []TunnelStatus          `json:"tunnels"`
	AvailableWorkflows []capability.Definition `json:"available_workflows"`
	AvailableProfiles  []browser.Profile       `json:"available_profiles"`
	ActiveExternal     int                     `json:"active_external"`
}

type AccessUpdate struct {
	Kind       string            `json:"kind"`
	ID         string            `json:"id"`
	CallerID   string            `json:"caller_id,omitempty"`
	Label      *string           `json:"label,omitempty"`
	Enabled    *bool             `json:"enabled,omitempty"`
	Mode       string            `json:"mode,omitempty"`
	Workflows  []string          `json:"workflows,omitempty"`
	Targets    map[string]string `json:"targets,omitempty"`
	SetFlows   bool              `json:"set_workflows,omitempty"`
	TTLSeconds *int64            `json:"ttl_seconds,omitempty"`
	// Profiles replaces a remote caller's granted owner browser profiles when present.
	Profiles *[]string `json:"browser_profiles,omitempty"`
}

// normalizeSiteInput accepts "studev.cn", "https://studev.cn", or "http://127.0.0.1:4321"
// and converts it to its canonical registrable site origin.
func normalizeSiteInput(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", errors.New("website domain or origin is required")
	}
	if !strings.Contains(s, "://") {
		if strings.HasPrefix(s, "localhost") || strings.HasPrefix(s, "127.0.0.1") || strings.HasPrefix(s, "[::1]") {
			s = "http://" + s
		} else {
			s = "https://" + s
		}
	}
	u, err := url.Parse(s)
	if err != nil || u.Hostname() == "" {
		return "", fmt.Errorf("invalid website %q", raw)
	}
	origin := u.Scheme + "://" + u.Host
	return config.SiteOf(origin)
}

func webModeAndWorkflows(g config.WebGrant) (string, []string) {
	mode := g.Mode
	if mode == "" {
		if contains(g.Tools, "run") {
			mode = "full"
		} else {
			mode = "workflows"
		}
	}
	seen := map[string]bool{}
	flows := make([]string, 0, len(g.Capabilities)+len(g.Tools))
	for name := range g.Capabilities {
		if !seen[name] {
			seen[name] = true
			flows = append(flows, name)
		}
	}
	for _, name := range g.Tools {
		if strings.Contains(name, ".") && !seen[name] {
			seen[name] = true
			flows = append(flows, name)
		}
	}
	sort.Strings(flows)
	return mode, flows
}

func computeExpiresAt(ttl *int64, existing int64) int64 {
	if ttl == nil {
		return existing
	}
	if *ttl <= 0 {
		return 0
	}
	return time.Now().Unix() + *ttl
}

func remainingTTL(expiresAt int64) int64 {
	if expiresAt <= 0 {
		return 0
	}
	rem := expiresAt - time.Now().Unix()
	if rem < 0 {
		return 0
	}
	return rem
}

func (s *grantStore) accessSnapshot() AccessSnapshot {
	now := time.Now().Unix()
	s.mu.RLock()
	ctrl := s.tunnels
	remote := cloneRemoteGrants(s.remote)
	sites := make([]config.WebGrant, 0, len(s.bySite))
	for _, g := range s.bySite {
		sites = append(sites, g)
	}
	clients := append([]config.ClientGrant(nil), s.clients...)
	s.mu.RUnlock()

	sort.Slice(sites, func(i, j int) bool { return sites[i].Site < sites[j].Site })
	profiles := []browser.Profile{}
	if s.profiles != nil {
		profiles = append(profiles, s.profiles()...)
	}
	sort.Slice(remote.Callers, func(i, j int) bool { return remote.Callers[i].ID < remote.Callers[j].ID })
	sort.Slice(remote.Bindings, func(i, j int) bool { return remote.Bindings[i].ID < remote.Bindings[j].ID })
	entries := make([]AccessEntry, 0, len(sites)+len(clients)+len(remote.Callers))
	tunnels := []TunnelStatus{}
	if ctrl != nil {
		tunnels = ctrl.Status()
	}
	activeCount := 0
	for _, caller := range remote.Callers {
		label := caller.Label
		if label == "" {
			label = caller.ID
		}
		state := grantState(caller.Disabled, caller.ExpiresAt, now)
		if state == "active" {
			activeCount++
		}
		e := AccessEntry{
			Kind: "remote", ID: caller.ID, Label: label, Channel: "remote",
			Enabled: state == "active", Configured: true, Removable: true,
			State: state, Mode: caller.EffectiveMode(), Workflows: caller.Tools, Profiles: caller.BrowserProfiles,
			ExpiresAt: caller.ExpiresAt, TTLSeconds: remainingTTL(caller.ExpiresAt),
		}
		for _, binding := range remote.Bindings {
			if binding.CallerID != caller.ID {
				continue
			}
			state := grantState(binding.Disabled, binding.ExpiresAt, now)
			e.Bindings = append(e.Bindings, AccessBinding{
				RemoteBinding: binding, Label: binding.Subject, State: state,
				Enabled: state == "active", Removable: true, TTLSeconds: remainingTTL(binding.ExpiresAt),
			})
		}
		entries = append(entries, e)
	}

	for _, c := range clients {
		expired := c.ExpiresAt > 0 && now > c.ExpiresAt
		active := !c.Disabled && !expired
		state := "stopped"
		if expired && !c.Disabled {
			state = "expired"
		} else if active {
			state = "active"
			activeCount++
		}
		flows := make([]string, 0, len(c.Capabilities))
		for name := range c.Capabilities {
			flows = append(flows, name)
		}
		sort.Strings(flows)
		entries = append(entries, AccessEntry{
			Kind:       "client",
			ID:         c.ID,
			Label:      c.ID,
			Channel:    "本机应用",
			AuthLabel:  "密钥",
			Detail:     "127.0.0.1:9317",
			Enabled:    active,
			Configured: true,
			Removable:  true,
			State:      state,
			Mode:       "workflows",
			Workflows:  flows,
			ExpiresAt:  c.ExpiresAt,
			TTLSeconds: remainingTTL(c.ExpiresAt),
		})
	}

	// 3. Authorized external websites (Web Bridge, e.g. studev.cn, hicancan.top).
	for _, g := range sites {
		mode, flows := webModeAndWorkflows(g)
		expired := g.ExpiresAt > 0 && now > g.ExpiresAt
		active := g.Use && !expired
		state := "stopped"
		if expired && g.Use {
			state = "expired"
		} else if active {
			state = "active"
			activeCount++
		}
		entries = append(entries, AccessEntry{
			Kind:       "web",
			ID:         g.Site,
			Label:      strings.TrimPrefix(strings.TrimPrefix(g.Site, "https://"), "http://"),
			Channel:    "网站",
			AuthLabel:  "扩展桥",
			Detail:     g.Site,
			Enabled:    active,
			Configured: true,
			Removable:  true,
			State:      state,
			Mode:       mode,
			Workflows:  flows,
			ExpiresAt:  g.ExpiresAt,
			TTLSeconds: remainingTTL(g.ExpiresAt),
		})
	}

	avail := []capability.Definition{}
	if s.registry != nil {
		avail = s.registry.List()
	}
	return AccessSnapshot{
		Entries:            entries,
		Tunnels:            tunnels,
		AvailableWorkflows: avail,
		AvailableProfiles:  profiles,
		ActiveExternal:     activeCount,
	}
}

func (s *grantStore) setAccess(upd AccessUpdate) (AccessSnapshot, error) {
	if upd.TTLSeconds != nil && (*upd.TTLSeconds < 0 || *upd.TTLSeconds > int64((1<<63-1)/time.Second)) {
		return AccessSnapshot{}, errors.New("ttl_seconds is out of range")
	}
	switch upd.Kind {
	case "web":
		site, err := normalizeSiteInput(upd.ID)
		if err != nil {
			return AccessSnapshot{}, err
		}
		s.mu.RLock()
		existing, ok := s.bySite[site]
		s.mu.RUnlock()
		if !ok {
			existing = config.WebGrant{Site: site, Mode: "workflows"}
		}
		if upd.Enabled != nil {
			existing.Use = *upd.Enabled
		}
		if upd.Mode != "" {
			if upd.Mode != "workflows" && upd.Mode != "read_only" && upd.Mode != "full" {
				return AccessSnapshot{}, fmt.Errorf("invalid access mode %q", upd.Mode)
			}
			existing.Mode = upd.Mode
		} else if existing.Mode == "" {
			existing.Mode = "workflows"
		}
		existing.ExpiresAt = computeExpiresAt(upd.TTLSeconds, existing.ExpiresAt)
		if upd.SetFlows || upd.Mode != "" {
			flows := upd.Workflows
			if !upd.SetFlows {
				_, flows = webModeAndWorkflows(existing)
			}
			s.applyWebWorkflows(&existing, flows)
		}
		if err := s.upsertWeb(existing); err != nil {
			return AccessSnapshot{}, err
		}
		s.audit.RecordSystem("access", fmt.Sprintf("Updated website access %s (enabled=%t mode=%s)", site, existing.Use, existing.Mode), map[string]any{"site": site, "enabled": existing.Use, "mode": existing.Mode})

	case "remote", "binding":
		if err := s.updateRemoteAccess(upd); err != nil {
			return AccessSnapshot{}, err
		}
	case "client":
		if err := s.updateClient(upd); err != nil {
			return AccessSnapshot{}, err
		}

	default:
		return AccessSnapshot{}, fmt.Errorf("unknown external access kind %q", upd.Kind)
	}
	return s.accessSnapshot(), nil
}

func (s *grantStore) applyWebWorkflows(g *config.WebGrant, flows []string) {
	defs := map[string]capability.Definition{}
	if s.registry != nil {
		for _, d := range s.registry.List() {
			defs[d.Name] = d
		}
	}
	caps := map[string]string{}
	tools := make([]string, 0, len(flows)+3)
	for _, name := range flows {
		d, ok := defs[name]
		if !ok {
			continue
		}
		if d.IsTabScoped() && len(d.Origins) > 0 {
			if prev, had := g.Capabilities[name]; had && allowsTarget(d, prev) {
				caps[name] = prev
			} else {
				caps[name] = d.Origins[0] + "/"
			}
		} else if !d.IsTabScoped() && !d.IsLocalOnly() {
			tools = append(tools, name)
		}
	}
	if g.Mode == "full" {
		for _, builtIn := range []string{"run", "wait", "session"} {
			if !contains(tools, builtIn) {
				tools = append(tools, builtIn)
			}
		}
	}
	slices.Sort(tools)
	tools = slices.Compact(tools)
	g.Capabilities = caps
	g.Tools = tools
}

func (s *grantStore) upsertWeb(g config.WebGrant) error {
	slices.Sort(g.Tools)
	g.Tools = slices.Compact(g.Tools)
	s.mu.Lock()
	defer s.mu.Unlock()

	if !config.ValidSite(g.Site) {
		return errors.New("a grant needs one site, like https://studev.cn")
	}
	if err := s.checkWebEntry(g); err != nil {
		return err
	}
	next := map[string]config.WebGrant{}
	for site, existing := range s.bySite {
		next[site] = existing
	}
	next[g.Site] = g
	if err := s.saveWebGrantsLocked(next); err != nil {
		return err
	}
	s.bySite = next
	return nil
}

func (s *grantStore) removeWebSite(rawSite string) (AccessSnapshot, error) {
	site, err := normalizeSiteInput(rawSite)
	if err != nil {
		return AccessSnapshot{}, err
	}
	s.mu.Lock()
	next := map[string]config.WebGrant{}
	for k, v := range s.bySite {
		if k != site {
			next[k] = v
		}
	}
	if err := s.saveWebGrantsLocked(next); err != nil {
		s.mu.Unlock()
		return AccessSnapshot{}, err
	}
	s.bySite = next
	s.mu.Unlock()
	s.audit.RecordSystem("access", "Removed authorized website "+site, map[string]any{"site": site})
	return s.accessSnapshot(), nil
}

func (s *grantStore) removeClient(id string) (AccessSnapshot, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return AccessSnapshot{}, errors.New("client id is required")
	}
	s.mu.Lock()
	kept := make([]config.ClientGrant, 0, len(s.clients))
	for _, c := range s.clients {
		if c.ID != id {
			kept = append(kept, c)
		}
	}
	if s.path != "" {
		raw, err := config.Load(s.path)
		if err != nil {
			s.mu.Unlock()
			return AccessSnapshot{}, err
		}
		rawKept := make([]config.ClientGrant, 0, len(raw.Grants.Clients))
		for _, c := range raw.Grants.Clients {
			if c.ID != id {
				rawKept = append(rawKept, c)
			}
		}
		raw.Grants.Clients = rawKept
		if _, err := config.Save(s.path, raw); err != nil {
			s.mu.Unlock()
			return AccessSnapshot{}, fmt.Errorf("save clients: %w", err)
		}
	}
	s.clients = kept
	s.mu.Unlock()
	s.audit.RecordSystem("access", "Removed local app grant "+id, map[string]any{"client": id})
	return s.accessSnapshot(), nil
}

func (s *grantStore) saveWebGrantsLocked(next map[string]config.WebGrant) error {
	if s.path == "" {
		return nil
	}
	raw, err := config.Load(s.path)
	if err != nil {
		return err
	}
	raw.Grants.Web = make([]config.WebGrant, 0, len(next))
	for _, kept := range next {
		raw.Grants.Web = append(raw.Grants.Web, kept)
	}
	sort.Slice(raw.Grants.Web, func(i, j int) bool { return raw.Grants.Web[i].Site < raw.Grants.Web[j].Site })
	if _, err := config.Save(s.path, raw); err != nil {
		return fmt.Errorf("save web grants: %w", err)
	}
	return nil
}

func (s *grantStore) updateClient(upd AccessUpdate) error {
	defs := map[string]capability.Definition{}
	if s.registry != nil {
		for _, d := range s.registry.List() {
			defs[d.Name] = d
		}
	}

	s.mu.Lock()
	idx := -1
	for i := range s.clients {
		if s.clients[i].ID == upd.ID {
			idx = i
			break
		}
	}
	if idx < 0 {
		s.mu.Unlock()
		return fmt.Errorf("local app %q not found", upd.ID)
	}
	c := s.clients[idx]
	if upd.Enabled != nil {
		c.Disabled = !*upd.Enabled
	}
	c.ExpiresAt = computeExpiresAt(upd.TTLSeconds, c.ExpiresAt)
	if upd.SetFlows {
		caps := map[string]string{}
		for _, name := range upd.Workflows {
			d, ok := defs[name]
			if !ok || !localClientWorkflow(d) {
				s.mu.Unlock()
				return fmt.Errorf("local apps require a read-only tab workflow: %q", name)
			}
			target, supplied := upd.Targets[name]
			if !supplied {
				target = c.Capabilities[name]
			}
			target = strings.TrimSpace(target)
			if !validTargetURL(target) || !allowsTarget(d, target) {
				s.mu.Unlock()
				return fmt.Errorf("local app workflow %q requires an exact target URL on one of its declared origins", name)
			}
			caps[name] = target
		}
		c.Capabilities = caps
	}
	if s.path != "" {
		raw, err := config.Load(s.path)
		if err != nil {
			s.mu.Unlock()
			return err
		}
		for i := range raw.Grants.Clients {
			if raw.Grants.Clients[i].ID == c.ID {
				raw.Grants.Clients[i].Disabled = c.Disabled
				raw.Grants.Clients[i].ExpiresAt = c.ExpiresAt
				if upd.SetFlows {
					raw.Grants.Clients[i].Capabilities = c.Capabilities
				}
			}
		}
		if _, err := config.Save(s.path, raw); err != nil {
			s.mu.Unlock()
			return fmt.Errorf("save client grant: %w", err)
		}
	}
	s.clients[idx] = c
	s.mu.Unlock()
	s.audit.RecordSystem("access", fmt.Sprintf("Updated local app %s (enabled=%t)", c.ID, !c.Disabled), map[string]any{"client": c.ID, "disabled": c.Disabled})
	return nil
}

// disconnectAllExternal disables each caller grant and preserves the tunnel and
// binding states, so the owner can restore a caller without reviving revoked access.
func (s *grantStore) disconnectAllExternal() (AccessSnapshot, error) {
	s.mu.Lock()
	nextWeb := map[string]config.WebGrant{}
	for site, g := range s.bySite {
		g.Use, g.Provide = false, false
		nextWeb[site] = g
	}
	nextRemote := cloneRemoteGrants(s.remote)
	for i := range nextRemote.Callers {
		nextRemote.Callers[i].Disabled = true
	}
	nextClients := append([]config.ClientGrant(nil), s.clients...)
	for i := range nextClients {
		nextClients[i].Disabled = true
	}
	if s.path != "" {
		raw, err := config.Load(s.path)
		if err != nil {
			s.mu.Unlock()
			return AccessSnapshot{}, err
		}
		for i := range raw.Grants.Web {
			raw.Grants.Web[i].Use, raw.Grants.Web[i].Provide = false, false
		}
		for i := range raw.Grants.Clients {
			raw.Grants.Clients[i].Disabled = true
		}
		raw.Grants.Remote = persistedRemoteGrants(nextRemote)
		if _, err := config.Save(s.path, raw); err != nil {
			s.mu.Unlock()
			return AccessSnapshot{}, fmt.Errorf("save disabled callers: %w", err)
		}
	}
	s.bySite, s.remote, s.clients = nextWeb, nextRemote, nextClients
	s.signalRemoteAccessLocked()
	s.mu.Unlock()
	s.audit.RecordSystem("access", "Disabled all external callers", nil)
	return s.accessSnapshot(), nil
}

func (s *grantStore) liveClients() []config.ClientGrant {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]config.ClientGrant, len(s.clients))
	copy(out, s.clients)
	return out
}

func (s *grantStore) checkWebEntry(g config.WebGrant) error {
	definitions := map[string]capability.Definition{}
	if s.registry != nil {
		for _, d := range s.registry.List() {
			definitions[d.Name] = d
		}
	}
	for name, target := range g.Capabilities {
		t, err := url.Parse(target)
		if err != nil || t.Host == "" || t.User != nil || t.Scheme != "https" && t.Scheme != "http" {
			return fmt.Errorf("workflow %q needs an absolute HTTP(S) page", name)
		}
		d, ok := definitions[name]
		if !ok || !allowsTarget(d, target) {
			return fmt.Errorf("workflow %q does not match origin %s", name, t.Host)
		}
	}
	for _, name := range g.Tools {
		if _, ok := s.machine.find(name); ok {
			continue
		}
		if d, ok := definitions[name]; ok && !d.IsTabScoped() && !d.IsLocalOnly() {
			continue
		}
		return fmt.Errorf("tool %q is not offered", name)
	}
	return nil
}
