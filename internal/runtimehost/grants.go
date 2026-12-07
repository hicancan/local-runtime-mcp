package runtimehost

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/hicancan/local-runtime-mcp/internal/audit"
	"github.com/hicancan/local-runtime-mcp/internal/browser"
	"github.com/hicancan/local-runtime-mcp/internal/capability"
	"github.com/hicancan/local-runtime-mcp/internal/computer"
	"github.com/hicancan/local-runtime-mcp/internal/config"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// grantStore holds the owner's web and remote grants while the Host runs. The
// configuration file stays their one source: a change from the extension panel
// or admin API takes effect at once and is written back into that file, touching
// nothing else in it (environment overrides and secrets never leave memory).
type grantStore struct {
	// profiles lists the owner's browser profiles a remote caller can be granted.
	profiles            func() []browser.Profile
	mu                  sync.RWMutex
	bySite              map[string]config.WebGrant
	remote              config.RemoteGrants
	clients             []config.ClientGrant
	path                string
	registry            *capability.Registry
	machine             *machineTools
	controller          computer.Controller
	audit               *audit.Store
	tunnels             TunnelController
	uiBootstrap         func() (string, error)
	httpChannel         string
	publicBearerDigest  string
	oauthClients        map[string]struct{}
	remoteAccessChanges chan struct{}
}

func newGrantStore(
	grants []config.WebGrant,
	remote config.RemoteGrants,
	clients []config.ClientGrant,
	path string,
	registry *capability.Registry,
	machine *machineTools,
	controller computer.Controller,
	auditStore *audit.Store,
) *grantStore {
	store := &grantStore{
		bySite:              map[string]config.WebGrant{},
		remoteAccessChanges: make(chan struct{}, 1),
		remote:              cloneRemoteGrants(remote),
		clients:             append([]config.ClientGrant(nil), clients...),
		path:                path,
		registry:            registry,
		machine:             machine,
		controller:          controller,
		audit:               auditStore,
	}
	for _, g := range grants {
		store.bySite[g.Site] = g
	}
	return store
}

func (s *grantStore) setTunnels(ctrl TunnelController) {
	s.mu.Lock()
	s.tunnels = ctrl
	s.mu.Unlock()
}

func (s *grantStore) setUIBootstrap(fn func() (string, error)) {
	s.mu.Lock()
	s.uiBootstrap = fn
	s.mu.Unlock()
}

func (s *grantStore) remoteCopy() config.RemoteGrants {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return cloneRemoteGrants(s.remote)
}

// get finds the grant covering one page origin.
func (s *grantStore) get(origin string) (config.WebGrant, bool) {
	site, err := config.SiteOf(origin)
	if err != nil {
		return config.WebGrant{}, false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	g, ok := s.bySite[site]
	return g, ok
}

func (s *grantStore) all() []config.WebGrant {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]config.WebGrant, 0, len(s.bySite))
	for _, g := range s.bySite {
		out = append(out, g)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Site < out[j].Site })
	return out
}

// check refuses a grant naming anything the Host does not offer, or a page tool on a site that does not offer its
// tools, as Start refuses such a configuration. providers answers, for a page origin, whether its site provides.
func (s *grantStore) check(g config.WebGrant, providers providerLookup) error {
	if !config.ValidSite(g.Site) {
		return errors.New("a grant needs one site, like https://example.com")
	}
	if !g.Use && (len(g.Capabilities) > 0 || len(g.Tools) > 0) {
		return errors.New("a site uses nothing until its use switch is on")
	}
	definitions := map[string]capability.Definition{}
	for _, d := range s.registry.List() {
		definitions[d.Name] = d
	}
	for name, target := range g.Capabilities {
		t, err := url.Parse(target)
		if err != nil || t.Host == "" || t.User != nil || t.Scheme != "https" && t.Scheme != "http" {
			return fmt.Errorf("page tool %q needs an absolute HTTP(S) page", name)
		}
		d, ok := definitions[name]
		if !ok || !allowsTarget(d, target) {
			return fmt.Errorf("page tool %q does not work on %s", name, t.Host)
		}
		if !providers.lookup(t.Scheme + "://" + t.Host) {
			return fmt.Errorf("%s does not offer its page tools", t.Host)
		}
	}
	for _, name := range g.Tools {
		if _, ok := s.machine.find(name); ok {
			continue
		}
		if d, ok := definitions[name]; ok && !d.IsTabScoped() && !d.IsLocalOnly() {
			continue
		}
		return fmt.Errorf("machine tool %q is not offered", name)
	}
	return nil
}

// checkAll checks a whole set of grants against each other.
func (s *grantStore) checkAll(grants map[string]config.WebGrant) error {
	for _, g := range grants {
		if err := s.check(g, providerLookup(grants)); err != nil {
			return err
		}
	}
	return nil
}

func (s *grantStore) checkRemote(g config.RemoteGrant) error {
	if len(g.Tools) == 0 {
		return nil
	}
	pages := map[string]bool{}
	for _, d := range s.registry.List() {
		pages[d.Name] = true
	}
	for _, name := range g.Tools {
		if _, ok := s.machine.find(name); ok {
			continue
		}
		if pages[name] {
			continue
		}
		return fmt.Errorf("remote tool %q is not offered", name)
	}
	return nil
}

// providerLookup answers, for one page origin, whether the site covering it provides its page tools.
type providerLookup map[string]config.WebGrant

func (p providerLookup) lookup(origin string) bool {
	site, err := config.SiteOf(origin)
	return err == nil && p[site].Provide
}

func siteCovers(site, origin string) bool {
	covering, err := config.SiteOf(origin)
	return err == nil && covering == site
}

// set replaces one origin's grant (an empty one removes it) and writes the grants back to the file.
func (s *grantStore) set(g config.WebGrant) error {
	slices.Sort(g.Tools)
	g.Tools = slices.Compact(g.Tools)
	s.mu.Lock()
	defer s.mu.Unlock()
	next := map[string]config.WebGrant{}
	for site, existing := range s.bySite {
		next[site] = existing
	}
	if !g.Use && !g.Provide {
		delete(next, g.Site)
	} else {
		next[g.Site] = g
	}
	// A site that stops providing takes back every lend of its page tools.
	if !g.Provide {
		for site, other := range next {
			kept := map[string]string{}
			for name, target := range other.Capabilities {
				if t, err := url.Parse(target); err != nil || !siteCovers(g.Site, t.Scheme+"://"+t.Host) {
					kept[name] = target
				}
			}
			if len(kept) != len(other.Capabilities) {
				other.Capabilities = kept
				next[site] = other
			}
		}
	}
	if err := s.check(g, providerLookup(next)); err != nil {
		return err
	}
	if err := s.checkAll(next); err != nil {
		return err
	}
	if s.path != "" {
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
			return fmt.Errorf("save grants: %w", err)
		}
	}
	s.bySite = next
	return nil
}

// normalizeProfiles keeps a grant's owner profiles sorted and unique; the sandbox
// is never listed because every caller already has it.
func normalizeProfiles(profiles []string) []string {
	out := make([]string, 0, len(profiles))
	for _, p := range profiles {
		if p = strings.TrimSpace(p); p != "" && p != browser.SandboxProfile {
			out = append(out, p)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func (s *grantStore) setRemote(target string, g config.RemoteGrant) error {
	g.Mode = g.EffectiveMode()
	g.BrowserProfiles = normalizeProfiles(g.BrowserProfiles)
	g.Tools = slices.Clone(g.Tools)
	slices.Sort(g.Tools)
	g.Tools = slices.Compact(g.Tools)
	if err := s.checkRemote(g); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	next := cloneRemoteGrants(s.remote)
	idx := callerIndex(next, target)
	if idx < 0 {
		return fmt.Errorf("unknown remote caller %q", target)
	}
	g.ExpiresAt = next.Callers[idx].ExpiresAt
	next.Callers[idx].RemoteGrant = g
	if err := s.saveRemoteLocked(next); err != nil {
		return err
	}
	s.audit.RecordSystem("access", "Updated remote caller "+target, nil)
	return nil
}

// view supplies the browser extension's current-site controls and local status.
func (s *grantStore) view(origin string) map[string]any {
	site, _ := config.SiteOf(origin)
	s.mu.RLock()
	ctrl := s.tunnels
	hasUI := s.uiBootstrap != nil
	s.mu.RUnlock()

	attached := 0
	if ctrl != nil {
		attached = ctrl.AttachedClients()
	}
	desktopOwned := false
	if s.controller != nil {
		if st, err := s.controller.Control(context.Background(), computer.ControlOptions{Kind: "status"}); err == nil && st.Status == "owned" {
			desktopOwned = true
		}
	}
	var access *AccessEntry
	if grant, ok := s.get(origin); ok {
		entry := webAccessEntry(grant, time.Now().Unix())
		access = &entry
	}
	return map[string]any{
		"site":        site,
		"site_access": access,
		"grants":      s.all(),
		"pageTools":   s.registry.List(),
		"machine":     s.machine.list(),
		"runtime": map[string]any{
			"attached_clients": attached,
			"desktop_owned":    desktopOwned,
			"ui_available":     hasUI,
		},
	}
}

func (s *grantStore) handle(method, origin string, body json.RawMessage) (any, error) {
	switch method {
	case "ui_bootstrap":
		s.mu.RLock()
		fn := s.uiBootstrap
		s.mu.RUnlock()
		if fn == nil {
			return nil, errors.New("local studio UI is unavailable in this mode")
		}
		url, err := fn()
		if err != nil {
			return nil, err
		}
		return map[string]any{"url": url}, nil
	case "set_access":
		var upd AccessUpdate
		if err := json.Unmarshal(body, &upd); err != nil {
			return nil, errors.New("invalid access update")
		}
		if upd.Kind != "web" {
			return nil, errors.New("use Studio to manage remote or application access")
		}
		if _, err := s.setAccess(upd); err != nil {
			return nil, err
		}
	case "remove_site":
		var req struct {
			Site string `json:"site"`
		}
		if err := json.Unmarshal(body, &req); err != nil || req.Site == "" {
			return nil, errors.New("site is required")
		}
		if _, err := s.removeWebSite(req.Site); err != nil {
			return nil, err
		}
	case "set":
		var g config.WebGrant
		if err := json.Unmarshal(body, &g); err != nil {
			return nil, errors.New("invalid grant")
		}
		if err := s.set(g); err != nil {
			return nil, err
		}
	case "stop_desktop":
		if s.controller != nil {
			s.controller.LocalStop()
			s.audit.RecordSystem("system", "Owner revoked desktop physical control", nil)
		}
	}
	return s.view(origin), nil
}

// machineTools lends built-in tools to websites through an in-process MCP session to the Host's own Server, so a
// web call runs exactly what a local MCP client would, with the same validation and locks.
type machineTools struct {
	session       *mcp.ClientSession
	serverSession *mcp.ServerSession
	tools         []capability.Definition
}

func (m *machineTools) close() {
	if m == nil {
		return
	}
	if m.session != nil {
		_ = m.session.Close()
	}
	if m.serverSession != nil {
		_ = m.serverSession.Close()
	}
}

func connectMachineTools(ctx context.Context, server *mcp.Server) (*machineTools, error) {
	clientSide, serverSide := mcp.NewInMemoryTransports()
	serverSession, err := server.Connect(ctx, serverSide, nil)
	if err != nil {
		return nil, err
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "web-grants", Version: "1"}, nil)
	session, err := client.Connect(ctx, clientSide, nil)
	if err != nil {
		_ = serverSession.Close()
		return nil, err
	}
	listed, err := session.ListTools(ctx, nil)
	if err != nil {
		_ = session.Close()
		_ = serverSession.Close()
		return nil, err
	}
	m := &machineTools{session: session, serverSession: serverSession}
	for _, t := range listed.Tools {
		// Namespaced tools are page and app tools, granted by their own rules.
		if strings.Contains(t.Name, ".") {
			continue
		}
		input, _ := json.Marshal(t.InputSchema)
		output := json.RawMessage(`{"type":"object"}`)
		if t.OutputSchema != nil {
			output, _ = json.Marshal(t.OutputSchema)
		}
		a := capability.Annotations{}
		if t.Annotations != nil {
			a.ReadOnlyHint = t.Annotations.ReadOnlyHint
			a.IdempotentHint = t.Annotations.IdempotentHint
			a.DestructiveHint = t.Annotations.DestructiveHint != nil && *t.Annotations.DestructiveHint
			a.OpenWorldHint = t.Annotations.OpenWorldHint != nil && *t.Annotations.OpenWorldHint
		}
		m.tools = append(m.tools, capability.Definition{Name: t.Name, Title: t.Title, Description: t.Description, InputSchema: input, OutputSchema: output, Annotations: a})
	}
	return m, nil
}

func (m *machineTools) list() []capability.Definition {
	if m == nil {
		return nil
	}
	return m.tools
}

func (m *machineTools) find(name string) (capability.Definition, bool) {
	for _, t := range m.list() {
		if t.Name == name {
			return t, true
		}
	}
	return capability.Definition{}, false
}

// call runs one machine tool and gives back what a page can read: its structured result, or its text.
func (m *machineTools) call(ctx context.Context, name string, input map[string]any) (any, error) {
	result, err := m.session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: input})
	if err != nil {
		return nil, err
	}
	var text []string
	images := 0
	for _, c := range result.Content {
		switch v := c.(type) {
		case *mcp.TextContent:
			text = append(text, v.Text)
		case *mcp.ImageContent:
			images++
		}
	}
	if result.IsError {
		return nil, errors.New(strings.Join(text, "\n"))
	}
	if result.StructuredContent != nil {
		return result.StructuredContent, nil
	}
	joined := strings.Join(text, "\n")
	if strings.HasPrefix(strings.TrimSpace(joined), "{") {
		var parsed map[string]any
		if json.Unmarshal([]byte(joined), &parsed) == nil && parsed != nil {
			if images > 0 {
				if _, exists := parsed["images"]; !exists {
					parsed["images"] = images
				}
			}
			return parsed, nil
		}
	}
	out := map[string]any{"text": joined}
	if images > 0 {
		out["images"] = images
	}
	return out, nil
}
