package runtimehost

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/hicancan/local-runtime-mcp/internal/audit"
	"github.com/hicancan/local-runtime-mcp/internal/browser"
	"github.com/hicancan/local-runtime-mcp/internal/capability"
	"github.com/hicancan/local-runtime-mcp/internal/computer"
	"github.com/hicancan/local-runtime-mcp/internal/config"
	"github.com/hicancan/local-runtime-mcp/internal/filesystem"
	"github.com/hicancan/local-runtime-mcp/internal/jsrt"
	"github.com/hicancan/local-runtime-mcp/internal/mcpserver"
	runtimeprocess "github.com/hicancan/local-runtime-mcp/internal/process"
	"github.com/hicancan/local-runtime-mcp/internal/transport"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// TunnelStatus combines connector configuration, requested state, and local adapter state.
type TunnelStatus struct {
	Name           string     `json:"name"`
	Configured     bool       `json:"configured"`
	Enabled        bool       `json:"enabled"`
	ActiveBindings int        `json:"active_bindings"`
	State          string     `json:"state"`
	Address        string     `json:"address,omitempty"`
	StartedAt      *time.Time `json:"started_at,omitempty"`
	LastError      string     `json:"last_error,omitempty"`
}

// TunnelController provides local telemetry for the owner interfaces.
type TunnelController interface {
	Status() []TunnelStatus
	AttachedClients() int
}

// CapabilitySummary summarizes the live unified workflow catalog counts.
type CapabilitySummary struct {
	Workflows int `json:"workflows"`
	Disabled  int `json:"disabled"`
	LocalOnly int `json:"local_only"`
}

// Host owns the machine-local dependencies shared by every connection plane.
// Connections only determine how requests reach this one runtime.
type Host struct {
	httpServer        *mcpserver.Managed
	openaiServer      *mcpserver.Managed
	localServer       *mcpserver.Managed
	remoteRuntime     *jsrt.Engine
	localRuntime      *jsrt.Engine
	audit             *audit.Store
	bridge            *browser.Bridge
	controller        computer.Controller
	processes         *runtimeprocess.Manager
	registry          *capability.Registry
	grants            *grantStore
	machine           *machineTools
	localCapabilities http.Handler
	startedAt         time.Time
	cancel            context.CancelFunc
	closeOnce         sync.Once
	closeErr          error
}

func Start(ctx context.Context, cfg *config.Config) (*Host, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if cfg == nil {
		return nil, errors.New("runtime configuration is required")
	}
	normalized := *cfg
	cfg = &normalized
	cfg.NormalizeRemoteGrants()
	if err := config.ValidateBrowser(cfg.Browser); err != nil {
		return nil, err
	}
	if err := config.ValidateLocal(cfg.Local, len(cfg.Grants.Clients) > 0); err != nil {
		return nil, err
	}
	if err := validateGrantsAndCredentials(cfg); err != nil {
		return nil, err
	}
	// The Host keeps resource transport alive until its ordered Close.
	ctx, cancel := context.WithCancel(context.WithoutCancel(ctx))

	auditPath := ""
	if cfg.Path != "" {
		auditPath = filepath.Join(filepath.Dir(cfg.Path), "lrmcp-audit.db")
	}
	auditStore, err := audit.Open(auditPath)
	if err != nil {
		cancel()
		return nil, err
	}

	if cfg.Path != "" {
		cfg.Browser.SandboxDir = filepath.Join(filepath.Dir(cfg.Path), "browser-sandbox")
	}
	bridge, err := browser.Start(ctx, cfg.Browser)
	if err != nil {
		cancel()
		_ = auditStore.Close()
		return nil, err
	}
	// Keep an adjacent unpacked browser-extension directory synchronized with
	// the live bridge address/token so extracting a release archive over an
	// existing install never breaks the Edge/Chrome owner panel with a blank
	// runtime_config.js.
	if cfg.Path != "" && cfg.Browser.Token != "" {
		extDir := filepath.Join(filepath.Dir(cfg.Path), "browser-extension")
		if _, statErr := os.Stat(filepath.Join(extDir, "manifest.json")); statErr == nil {
			listen := cfg.Browser.Listen
			if listen == "" {
				listen = config.DefaultBrowser
			}
			_ = browser.ConfigureExtension(extDir, listen, cfg.Browser.Token)
		}
	}
	registry, err := loadWorkflowRegistry(cfg, bridge)
	if err != nil {
		cancel()
		_ = bridge.Close(context.Background())
		_ = auditStore.Close()
		return nil, err
	}
	if err := validateCapabilities(cfg, registry); err != nil {
		cancel()
		_ = bridge.Close(context.Background())
		_ = auditStore.Close()
		return nil, err
	}

	var localCapabilities http.Handler
	var liveClientsFn func() []config.ClientGrant
	if len(cfg.Grants.Clients) > 0 {
		copiedClients := append([]config.ClientGrant(nil), cfg.Grants.Clients...)
		liveClientsFn = func() []config.ClientGrant { return copiedClients }
		localCapabilities = localCapabilitiesHandlerDynamic(func() []config.ClientGrant { return liveClientsFn() }, registry, bridge.Status, auditStore)
	}

	controller := computer.New(ctx)
	bridge.SetDesktopGate(controller.BeginDesktopOperation)
	processes := runtimeprocess.NewManager(ctx)
	fs := filesystem.New()

	remoteRT := jsrt.NewEngine(ctx, jsrt.Dependencies{
		Process:      processes,
		Filesystem:   fs,
		Browser:      bridge,
		Computer:     controller,
		Capabilities: registry,
		LocalApps:    false,
	})
	localRT := jsrt.NewEngine(ctx, jsrt.Dependencies{
		Process:      processes,
		Filesystem:   fs,
		Browser:      bridge,
		Computer:     controller,
		Capabilities: registry,
		LocalApps:    true,
	})
	registry.SetRunner(remoteRT)

	inboundDir := ""
	if cfg.Path != "" {
		inboundDir = filepath.Join(filepath.Dir(cfg.Path), "lrmcp-inbound")
	}

	baseDeps := mcpserver.Dependencies{
		Runtime:      remoteRT,
		Process:      processes,
		Filesystem:   fs,
		Browser:      bridge,
		Computer:     controller,
		Capabilities: registry,
		Audit:        auditStore,
		InboundDir:   inboundDir,
	}
	httpDeps := baseDeps
	httpDeps.Wire = "http"
	httpDeps.LocalApps = false
	httpServer := mcpserver.NewManaged(httpDeps)

	openaiDeps := baseDeps
	openaiDeps.Wire = "openai"
	openaiDeps.LocalApps = false
	openaiServer := mcpserver.NewManaged(openaiDeps)

	localDeps := baseDeps
	localDeps.Runtime = localRT
	localDeps.Wire = "local"
	localDeps.LocalApps = true
	localServer := mcpserver.NewManaged(localDeps)

	// Websites the owner lends machine tools to reach them through an unfiltered
	// in-process MCP session (built-in machine tools only, never LocalApps).
	// Auditing for websites is recorded cleanly in webHandler with source.Origin.
	machineDeps := baseDeps
	machineDeps.Audit = nil
	machineDeps.Wire = "web"
	machineDeps.LocalApps = false
	machineServer := mcpserver.New(machineDeps)
	machine, err := connectMachineTools(ctx, machineServer)
	cleanupOnErr := func() {
		cancel()
		machine.close()
		remoteRT.Close()
		localRT.Close()
		_ = bridge.Close(context.Background())
		_ = controller.Close()
		_ = processes.Close()
		_ = auditStore.Close()
	}
	if err != nil {
		cleanupOnErr()
		return nil, err
	}
	grants := newGrantStore(cfg.Grants.Web, cfg.Grants.Remote, cfg.Grants.Clients, cfg.Path, registry, machine, controller, auditStore)
	grants.httpChannel = cfg.RemoteChannel()
	grants.profiles = func() []browser.Profile {
		var owned []browser.Profile
		for _, p := range bridge.Profiles(context.Background()) {
			if p.ID != browser.SandboxProfile {
				owned = append(owned, p)
			}
		}
		return owned
	}
	grants.publicBearerDigest = config.RemoteTokenDigest(cfg.HTTP.BearerToken)
	grants.oauthClients = make(map[string]struct{}, len(cfg.HTTP.OAuth.Clients))
	if cfg.HTTP.Auth == "oauth" {
		for _, client := range cfg.HTTP.OAuth.Clients {
			grants.oauthClients[client.ID] = struct{}{}
		}
	}
	if liveClientsFn != nil {
		liveClientsFn = grants.liveClients
	}
	if err := grants.checkAll(grants.bySite); err != nil {
		cleanupOnErr()
		return nil, err
	}
	for _, caller := range cfg.Grants.Remote.Callers {
		if err := grants.checkRemote(caller.RemoteGrant); err != nil {
			cleanupOnErr()
			return nil, fmt.Errorf("remote caller %q: %w", caller.ID, err)
		}
	}
	bridge.SetWebHandler(webHandler(grants, registry, auditStore))
	bridge.SetGrantHandler(grants.handle)
	return &Host{
		httpServer:        httpServer,
		openaiServer:      openaiServer,
		localServer:       localServer,
		remoteRuntime:     remoteRT,
		localRuntime:      localRT,
		audit:             auditStore,
		bridge:            bridge,
		controller:        controller,
		processes:         processes,
		registry:          registry,
		grants:            grants,
		machine:           machine,
		localCapabilities: localCapabilities,
		startedAt:         time.Now(),
		cancel:            cancel,
	}, nil
}

// Server returns the public HTTP / Cloudflare remote MCP Server (excludes LocalApps).
func (h *Host) Server() *mcp.Server { return h.httpServer.Server }

// RemoteServer returns the remote-safe MCP Server bound to target ("openai" or "http").
func (h *Host) RemoteServer(target string) *mcp.Server {
	if target == "openai" {
		return h.openaiServer.Server
	}
	return h.httpServer.Server
}

// LocalServer returns the same-host MCP Server (includes LocalApps).
func (h *Host) LocalServer() *mcp.Server { return h.localServer.Server }

// LocalCapabilitiesHandler serves /capabilities/* only on the dedicated local-only listener.
func (h *Host) LocalCapabilitiesHandler() http.Handler { return h.localCapabilities }

// Audit returns the embedded SQLite WAL + FTS5 audit store.
func (h *Host) Audit() *audit.Store { return h.audit }

// SetTunnelController attaches the daemon's dynamic ingress controller so both
// the local admin API and the browser extension panel share live tunnel state.
func (h *Host) SetTunnelController(ctrl TunnelController) {
	if h == nil || h.grants == nil {
		return
	}
	h.grants.setTunnels(ctrl)
}

// SetUIBootstrap registers a callback that mints a single-use /ui/auth link
// so the browser extension popup can jump straight into the local Studio UI.
func (h *Host) SetUIBootstrap(fn func() (string, error)) {
	if h == nil || h.grants == nil {
		return
	}
	h.grants.setUIBootstrap(fn)
}

// SetRemoteGrant updates and persists a remote caller's policy.
func (h *Host) SetRemoteGrant(target string, grant config.RemoteGrant) (config.RemoteGrants, error) {
	if err := h.grants.setRemote(target, grant); err != nil {
		return config.RemoteGrants{}, err
	}
	return h.grants.remoteCopy(), nil
}

// RemoteGrants returns the active remote caller and binding catalog.
func (h *Host) RemoteGrants() config.RemoteGrants { return h.grants.remoteCopy() }

// WebGrants returns all configured website grants.
func (h *Host) WebGrants() []config.WebGrant { return h.grants.all() }

// AccessSnapshot returns caller grants alongside separate tunnel status.
func (h *Host) AccessSnapshot() AccessSnapshot { return h.grants.accessSnapshot() }

// SetAccess updates the specified caller, binding, or tunnel independently.
func (h *Host) SetAccess(upd AccessUpdate) (AccessSnapshot, error) { return h.grants.setAccess(upd) }

// AddWebSite authorizes a new external website (e.g. studev.cn or hicancan.top) with safe default workflows mode.
func (h *Host) AddWebSite(rawSite string, workflows []string, ttlSeconds int64) (AccessSnapshot, error) {
	on := true
	var ttl *int64
	if ttlSeconds > 0 {
		ttl = &ttlSeconds
	}
	return h.grants.setAccess(AccessUpdate{
		Kind:       "web",
		ID:         rawSite,
		Enabled:    &on,
		Mode:       "workflows",
		Workflows:  workflows,
		SetFlows:   true,
		TTLSeconds: ttl,
	})
}

// RemoveWebSite deletes one website entry from grants.web.
func (h *Host) RemoveWebSite(rawSite string) (AccessSnapshot, error) {
	return h.grants.removeWebSite(rawSite)
}

// RemoveClient deletes one local app client entry from grants.clients.
func (h *Host) RemoveClient(id string) (AccessSnapshot, error) {
	return h.grants.removeClient(id)
}

// DisconnectAllExternal disables all caller grants.
func (h *Host) DisconnectAllExternal() (AccessSnapshot, error) {
	return h.grants.disconnectAllExternal()
}

func (h *Host) AuthorizeRemote(identity transport.RemoteIdentity) (transport.RemoteAuthorization, bool) {
	return h.grants.authorizeRemote(identity)
}

func (h *Host) AddRemoteCaller(req AddRemoteCaller) (AccessSnapshot, error) {
	if err := h.grants.addRemoteCaller(req); err != nil {
		return AccessSnapshot{}, err
	}
	return h.AccessSnapshot(), nil
}

func (h *Host) AddRemoteBinding(req AddRemoteBinding) (AccessSnapshot, string, error) {
	token, err := h.grants.addRemoteBinding(req)
	if err != nil {
		return AccessSnapshot{}, "", err
	}
	return h.AccessSnapshot(), token, nil
}

func (h *Host) RemoveRemoteAccess(kind, id string) (AccessSnapshot, error) {
	if err := h.grants.removeRemoteAccess(kind, id); err != nil {
		return AccessSnapshot{}, err
	}
	return h.AccessSnapshot(), nil
}

// ManageWorkflows returns every saved workflow on disk (including disabled ones) with local paths & Git dirty flags.
func (h *Host) ManageWorkflows() []capability.ManagedCapability { return h.registry.ManageList() }

// InspectWorkflow returns full code, definition JSON, local paths, and per-workflow Git history.
func (h *Host) InspectWorkflow(name string, limit int) (capability.CapabilityDetail, error) {
	return h.registry.Inspect(name, limit)
}

// SaveWorkflow creates or updates a workflow, hot-reloads MCP tools, and auto-commits to Git.
func (h *Host) SaveWorkflow(name string, defJSON []byte, script, message string) (capability.ManagedCapability, error) {
	saved, err := h.registry.Save(name, defJSON, script, message)
	if err == nil {
		h.audit.RecordSystem("workflow", "Saved workflow "+name, map[string]any{"name": name})
	}
	return saved, err
}

// ToggleWorkflow enables or disables a workflow in its definition JSON, hot-reloads, and auto-commits.
func (h *Host) ToggleWorkflow(name string, enabled bool) (capability.ManagedCapability, error) {
	saved, err := h.registry.SetEnabled(name, enabled)
	if err == nil {
		state := "enabled"
		if !enabled {
			state = "disabled"
		}
		h.audit.RecordSystem("workflow", "Workflow "+name+" "+state, map[string]any{"name": name, "enabled": enabled})
	}
	return saved, err
}

// DeleteWorkflow removes a workflow from disk, hot-reloads, and commits deletion.
func (h *Host) DeleteWorkflow(name string) error {
	if err := h.registry.Delete(name); err != nil {
		return err
	}
	h.audit.RecordSystem("workflow", "Deleted workflow "+name, map[string]any{"name": name})
	return nil
}

// WorkflowDiff returns the unified Git diff for one historical commit of a workflow.
func (h *Host) WorkflowDiff(name, commit string) (string, error) {
	return h.registry.CommitDiff(name, commit)
}

// RollbackWorkflow restores a workflow to a historical Git commit, hot-reloads, and commits.
func (h *Host) RollbackWorkflow(name, commit string) (capability.ManagedCapability, error) {
	saved, err := h.registry.Rollback(name, commit)
	if err == nil {
		h.audit.RecordSystem("workflow", "Rolled back workflow "+name+" to "+commit, map[string]any{"name": name, "commit": commit})
	}
	return saved, err
}

// CommitWorkflow snapshots uncommitted external-editor edits to a workflow into Git.
func (h *Host) CommitWorkflow(name, message string) error {
	return h.registry.CommitDirty(name, message)
}

// ResolveWorkflowPath resolves a validated local path inside the workflows root for opening in Explorer/editor.
func (h *Host) ResolveWorkflowPath(name, target string) (string, error) {
	return h.registry.ResolveOpenPath(name, target)
}

// ImportWorkflowsFromGit clones an external Git workflow repository and imports valid workflows.
func (h *Host) ImportWorkflowsFromGit(repoURL, ref string, selected []string) (capability.ImportResult, error) {
	res, err := h.registry.ImportFromGit(repoURL, ref, selected)
	if err == nil {
		h.audit.RecordSystem("workflow", fmt.Sprintf("Imported %d workflows from %s", len(res.Imported), res.RepoURL), map[string]any{"repo": res.RepoURL, "imported": res.Imported})
	}
	return res, err
}

// WorkflowRemoteStatus returns the local workflows Git repository's remote sync state.
func (h *Host) WorkflowRemoteStatus() (capability.GitRemoteStatus, error) {
	return h.registry.RemoteStatus()
}

// SyncWorkflowRemote sets origin or pulls/pushes the local workflows Git repository.
func (h *Host) SyncWorkflowRemote(action, remoteURL string) (capability.GitRemoteStatus, error) {
	st, err := h.registry.SyncRemote(action, remoteURL)
	if err == nil {
		h.audit.RecordSystem("workflow", "Workflow repo sync: "+action, map[string]any{"action": action, "remote": st.RemoteURL})
	}
	return st, err
}

// KickSession closes any active MCP server session matching sessionID and marks it closed in audit.
func (h *Host) KickSession(sessionID string) bool {
	kicked := false
	if h.localServer != nil && h.localServer.CloseSession(sessionID) {
		kicked = true
	}
	if h.httpServer != nil && h.httpServer.CloseSession(sessionID) {
		kicked = true
	}
	if h.openaiServer != nil && h.openaiServer.CloseSession(sessionID) {
		kicked = true
	}
	h.audit.MarkSessionClosed(sessionID)
	h.audit.RecordSystem("system", "Closed session "+sessionID, map[string]any{"session_id": sessionID, "disconnected": kicked})
	return kicked
}

// BrowserStatus returns the current status of connected browser profiles.
func (h *Host) BrowserStatus() browser.Status { return h.bridge.Status() }

// DesktopStatus returns the current desktop physical control status.
func (h *Host) DesktopStatus(ctx context.Context) computer.ControlStatus {
	status, err := h.controller.Control(ctx, computer.ControlOptions{Kind: "status"})
	if err != nil {
		return computer.ControlStatus{Status: "unavailable"}
	}
	return status
}

// StopDesktop revokes active desktop physical control immediately.
func (h *Host) StopDesktop() {
	h.controller.LocalStop()
	h.audit.RecordSystem("system", "Owner revoked desktop physical control", nil)
}

// CapabilitiesSummary returns counts of loaded and disabled workflows.
func (h *Host) CapabilitiesSummary() CapabilitySummary {
	all := h.registry.ManageList()
	disabled := 0
	localOnly := 0
	for _, m := range all {
		if m.Definition.Disabled {
			disabled++
		}
		if m.Definition.IsLocalOnly() {
			localOnly++
		}
	}
	return CapabilitySummary{
		Workflows: len(all) - disabled,
		Disabled:  disabled,
		LocalOnly: localOnly,
	}
}

// StartedAt returns the timestamp when the Host started.
func (h *Host) StartedAt() time.Time { return h.startedAt }

// ConnectBrowser connects (or reconnects) a discovered Chromium CDP instance.
func (h *Host) ConnectBrowser(ctx context.Context, browserID string) (browser.InstanceStatus, error) {
	return h.bridge.Connect(ctx, browserID)
}

// CleanupLocalSession releases a disconnected local stdio session's VM,
// temporary browser tabs, and active task mapping cleanly.
func (h *Host) CleanupLocalSession(sessionID string) {
	if h != nil && h.localServer != nil {
		h.localServer.CleanupSession(sessionID)
	}
}

func (h *Host) Close(ctx context.Context) error {
	h.closeOnce.Do(func() {
		h.cancel()
		h.machine.close()
		if h.remoteRuntime != nil {
			h.remoteRuntime.Close()
		}
		if h.localRuntime != nil {
			h.localRuntime.Close()
		}
		h.closeErr = errors.Join(h.bridge.Close(ctx), h.controller.Close(), h.processes.Close(), h.audit.Close())
	})
	return h.closeErr
}

func remoteFilter(g config.RemoteGrant) audit.ToolPolicy {
	mode := g.EffectiveMode()
	if mode == "full" && !g.ReadOnly && len(g.Tools) == 0 {
		return nil
	}
	allowed := make(map[string]bool, len(g.Tools))
	for _, name := range g.Tools {
		allowed[name] = true
	}
	return func(name string, readOnly, destructive bool) bool {
		if (mode == "read_only" || g.ReadOnly) && (!readOnly || destructive) {
			return false
		}
		if (mode == "workflows" || len(allowed) > 0) && !allowed[name] {
			return false
		}
		return true
	}
}
