// Package ui serves the embedded local-only Sovereign Activity & Workflow Studio
// mounted strictly under 127.0.0.1:9317/ui with single-use bootstrap auth.
package ui

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/hicancan/local-runtime-mcp/internal/audit"
	"github.com/hicancan/local-runtime-mcp/internal/browser"
	"github.com/hicancan/local-runtime-mcp/internal/capability"
	"github.com/hicancan/local-runtime-mcp/internal/computer"
	"github.com/hicancan/local-runtime-mcp/internal/config"
	"github.com/hicancan/local-runtime-mcp/internal/runtimehost"
)

//go:embed assets/*
var embeddedAssets embed.FS

const (
	cookieName     = "lrmcp_ui"
	bootstrapTTL   = 60 * time.Second
	maxActiveCodes = 32
	studioCSP      = "default-src 'self'; img-src 'self' data: blob:; style-src 'self' 'unsafe-inline'; script-src 'self'; connect-src 'self'; frame-ancestors 'none'"
)

// StatusSnapshot is the runtime summary rendered in the Studio UI control bar.
type StatusSnapshot struct {
	Version        string                        `json:"version"`
	PID            int                           `json:"pid"`
	StartedAt      time.Time                     `json:"started_at"`
	UptimeSeconds  int64                         `json:"uptime_seconds"`
	LocalListen    string                        `json:"local_listen"`
	AttachedStdio  int                           `json:"attached_stdio"`
	Browser        browser.Status                `json:"browser"`
	DesktopControl computer.ControlStatus        `json:"desktop_control"`
	Capabilities   runtimehost.CapabilitySummary `json:"capabilities"`
	Tunnels        []runtimehost.TunnelStatus    `json:"tunnels"`
	RemoteGrants   config.RemoteGrants           `json:"remote_grants"`
	WebGrants      []config.WebGrant             `json:"web_grants"`
	Access         runtimehost.AccessSnapshot    `json:"access"`
	AuditStats     audit.Stats                   `json:"audit_stats"`
}

// Backend supplies the live Host and IngressManager actions to the Studio UI.
type Backend struct {
	Audit                 *audit.Store
	Status                func(ctx context.Context) StatusSnapshot
	AccessSnapshot        func() runtimehost.AccessSnapshot
	SetAccess             func(upd runtimehost.AccessUpdate) (runtimehost.AccessSnapshot, error)
	SetTunnelEnabled      func(name string, enabled bool) (runtimehost.AccessSnapshot, error)
	AddRemoteCaller       func(runtimehost.AddRemoteCaller) (runtimehost.AccessSnapshot, error)
	AddRemoteBinding      func(runtimehost.AddRemoteBinding) (runtimehost.AccessSnapshot, string, error)
	RemoveRemoteAccess    func(kind, id string) (runtimehost.AccessSnapshot, error)
	AddWebSite            func(site string, workflows []string, ttlSeconds int64) (runtimehost.AccessSnapshot, error)
	RemoveWebSite         func(site string) (runtimehost.AccessSnapshot, error)
	RemoveClient          func(id string) (runtimehost.AccessSnapshot, error)
	DisconnectAllExternal func() (runtimehost.AccessSnapshot, error)
	ManageWorkflows       func() []capability.ManagedCapability
	InspectWorkflow       func(name string, limit int) (capability.CapabilityDetail, error)
	SaveWorkflow          func(name string, defJSON []byte, script, message string) (capability.ManagedCapability, error)
	ToggleWorkflow        func(name string, enabled bool) (capability.ManagedCapability, error)
	DeleteWorkflow        func(name string) error
	WorkflowDiff          func(name, commit string) (string, error)
	RollbackWorkflow      func(name, commit string) (capability.ManagedCapability, error)
	CommitWorkflow        func(name, message string) error
	ResolveWorkflowPath   func(name, target string) (string, error)
	ImportWorkflows       func(repoURL, ref string, selected []string) (capability.ImportResult, error)
	WorkflowRemoteStatus  func() (capability.GitRemoteStatus, error)
	SyncWorkflowRemote    func(action, remoteURL string) (capability.GitRemoteStatus, error)
	StopDesktop           func()
	KickSession           func(sessionID string) bool
	ConnectBrowser        func(ctx context.Context, browserID string) (browser.InstanceStatus, error)
}

// Studio serves /ui and /ui/api/* behind single-use bootstrap cookie auth.
type Studio struct {
	backend       Backend
	sessionSecret string
	assets        fs.FS
	mux           *http.ServeMux

	codeMu sync.Mutex
	codes  map[string]time.Time
}

// New creates a Studio handler with a fresh in-memory session secret.
func New(backend Backend) (*Studio, error) {
	sub, err := fs.Sub(embeddedAssets, "assets")
	if err != nil {
		return nil, err
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return nil, err
	}
	s := &Studio{
		backend:       backend,
		sessionSecret: hex.EncodeToString(raw),
		assets:        sub,
		mux:           http.NewServeMux(),
		codes:         map[string]time.Time{},
	}
	s.registerRoutes()
	return s, nil
}

// MintBootstrapURL generates a single-use 60-second bootstrap URL for opening /ui.
func (s *Studio) MintBootstrapURL(localAddr string) (string, error) {
	if s == nil || localAddr == "" {
		return "", errors.New("studio UI address unavailable")
	}
	raw := make([]byte, 24)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	code := hex.EncodeToString(raw)
	now := time.Now()

	s.codeMu.Lock()
	for k, exp := range s.codes {
		if now.After(exp) {
			delete(s.codes, k)
		}
	}
	for len(s.codes) >= maxActiveCodes {
		var oldestKey string
		var oldestExp time.Time
		for k, exp := range s.codes {
			if oldestKey == "" || exp.Before(oldestExp) {
				oldestKey = k
				oldestExp = exp
			}
		}
		if oldestKey == "" {
			break
		}
		delete(s.codes, oldestKey)
	}
	s.codes[code] = now.Add(bootstrapTTL)
	s.codeMu.Unlock()

	return fmt.Sprintf("http://%s/ui/auth?code=%s", localAddr, code), nil
}

func (s *Studio) consumeCode(provided string) bool {
	if len(provided) != 48 {
		return false
	}
	now := time.Now()
	s.codeMu.Lock()
	defer s.codeMu.Unlock()
	matchedKey := ""
	for k, exp := range s.codes {
		if now.After(exp) {
			delete(s.codes, k)
			continue
		}
		if len(k) == len(provided) && subtle.ConstantTimeCompare([]byte(k), []byte(provided)) == 1 {
			matchedKey = k
		}
	}
	if matchedKey == "" {
		return false
	}
	delete(s.codes, matchedKey)
	return true
}

func (s *Studio) hasValidCookie(r *http.Request) bool {
	c, err := r.Cookie(cookieName)
	if err != nil || len(c.Value) != len(s.sessionSecret) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(c.Value), []byte(s.sessionSecret)) == 1
}

// ServeHTTP enforces single-use bootstrap auth, cookie validation, CSP, and CSRF checks.
func (s *Studio) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Frame-Options", "DENY")

	if (r.Method == http.MethodGet || r.Method == http.MethodHead) &&
		(r.URL.Path == "/ui/favicon.svg" || r.URL.Path == "/favicon.svg" || r.URL.Path == "/favicon.ico") {
		s.serveAsset(w, r, "favicon.svg")
		return
	}

	if r.URL.Path == "/ui/auth" {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !s.consumeCode(r.URL.Query().Get("code")) {
			writeUnauthorizedHTML(w)
			return
		}
		http.SetCookie(w, &http.Cookie{
			Name:     cookieName,
			Value:    s.sessionSecret,
			Path:     "/ui",
			HttpOnly: true,
			SameSite: http.SameSiteStrictMode,
		})
		http.Redirect(w, r, "/ui/", http.StatusSeeOther)
		return
	}

	if !s.hasValidCookie(r) {
		if strings.HasPrefix(r.URL.Path, "/ui/api/") {
			writeJSONError(w, http.StatusUnauthorized, "unauthorized", "Open the Studio via `lrmcp ui` or the browser extension button.")
			return
		}
		writeUnauthorizedHTML(w)
		return
	}

	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		if r.Header.Get("X-LRMCP-UI") != "1" {
			writeJSONError(w, http.StatusForbidden, "csrf_rejected", "Missing X-LRMCP-UI header.")
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" && !strings.EqualFold(origin, "http://"+r.Host) {
			writeJSONError(w, http.StatusForbidden, "csrf_rejected", "Cross-origin state mutation is forbidden.")
			return
		}
	}

	s.mux.ServeHTTP(w, r)
}

func (s *Studio) registerRoutes() {
	s.mux.HandleFunc("GET /ui", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/ui/", http.StatusMovedPermanently)
	})
	s.mux.HandleFunc("GET /ui/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/ui/" {
			s.serveAsset(w, r, strings.TrimPrefix(r.URL.Path, "/ui/"))
			return
		}
		s.serveAsset(w, r, "index.html")
	})

	s.mux.HandleFunc("GET /ui/api/status", func(w http.ResponseWriter, r *http.Request) {
		if s.backend.Status == nil {
			writeJSON(w, http.StatusOK, StatusSnapshot{})
			return
		}
		writeJSON(w, http.StatusOK, s.backend.Status(r.Context()))
	})

	s.mux.HandleFunc("GET /ui/api/sessions", func(w http.ResponseWriter, r *http.Request) {
		limit := parseIntQuery(r, "limit", 200, 1, 500)
		sessions, err := s.backend.Audit.ListSessions(limit)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "audit_error", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"sessions": sessions})
	})

	s.mux.HandleFunc("GET /ui/api/events", func(w http.ResponseWriter, r *http.Request) {
		f := audit.EventFilter{
			SessionID: r.URL.Query().Get("session_id"),
			AgentID:   r.URL.Query().Get("agent_id"),
			Wire:      r.URL.Query().Get("wire"),
			Kind:      r.URL.Query().Get("kind"),
			Status:    r.URL.Query().Get("status"),
			BeforeID:  parseInt64Query(r, "before_id"),
			AfterID:   parseInt64Query(r, "after_id"),
			Limit:     parseIntQuery(r, "limit", 250, 1, 1000),
		}
		events, err := s.backend.Audit.ListEvents(f)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "audit_error", err.Error())
			return
		}
		result := map[string]any{"events": events}
		if f.SessionID != "" {
			wires, err := s.backend.Audit.SessionWires(f.SessionID)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "audit_error", err.Error())
				return
			}
			result["wires"] = wires
		}
		writeJSON(w, http.StatusOK, result)
	})

	s.mux.HandleFunc("GET /ui/api/search", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query().Get("q")
		limit := parseIntQuery(r, "limit", 80, 1, 200)
		events, err := s.backend.Audit.Search(q, limit)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "audit_error", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"query": q, "events": events})
	})

	s.mux.HandleFunc("GET /ui/api/blobs/{hash}", func(w http.ResponseWriter, r *http.Request) {
		hash := r.PathValue("hash")
		data, err := s.backend.Audit.GetBlob(hash)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", http.DetectContentType(data))
		w.Header().Set("Cache-Control", "private, max-age=86400")
		_, _ = w.Write(data)
	})

	s.mux.HandleFunc("GET /ui/api/export", func(w http.ResponseWriter, r *http.Request) {
		sid := r.URL.Query().Get("session_id")
		filename := "lrmcp-audit.jsonl"
		if sid != "" {
			filename = "lrmcp-" + audit.SanitizeID(strings.ReplaceAll(sid, ":", "-")) + ".jsonl"
		}
		w.Header().Set("Content-Type", "application/x-ndjson; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
		_ = s.backend.Audit.ExportJSONL(w, sid)
	})

	s.mux.HandleFunc("GET /ui/api/stream", func(w http.ResponseWriter, r *http.Request) {
		ServeSSE(w, r, s.backend.Audit)
	})

	s.mux.HandleFunc("POST /ui/api/audit/delete", func(w http.ResponseWriter, r *http.Request) {
		var req audit.DeleteRequest
		if err := decodeJSON(w, r, &req); err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid_request", "Provide agent_ids and/or session_ids.")
			return
		}
		res, err := s.backend.Audit.Delete(req)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, "audit_delete_failed", err.Error())
			return
		}
		stats, _ := s.backend.Audit.Stats()
		writeJSON(w, http.StatusOK, map[string]any{"deleted": res, "stats": stats})
	})

	// --- Workflows (CRUD + Enable/Disable + Per-Workflow Git History & Rollback + Local Open) ---

	s.mux.HandleFunc("GET /ui/api/workflows", func(w http.ResponseWriter, _ *http.Request) {
		list := []capability.ManagedCapability{}
		if s.backend.ManageWorkflows != nil {
			list = s.backend.ManageWorkflows()
		}
		writeJSON(w, http.StatusOK, map[string]any{"workflows": list})
	})

	s.mux.HandleFunc("GET /ui/api/workflows/detail", func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimSpace(r.URL.Query().Get("name"))
		if name == "" || s.backend.InspectWorkflow == nil {
			writeJSONError(w, http.StatusBadRequest, "invalid_request", "workflow name is required.")
			return
		}
		limit := parseIntQuery(r, "limit", 40, 1, 100)
		detail, err := s.backend.InspectWorkflow(name, limit)
		if err != nil {
			writeJSONError(w, http.StatusNotFound, "workflow_not_found", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, detail)
	})

	s.mux.HandleFunc("GET /ui/api/workflows/diff", func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimSpace(r.URL.Query().Get("name"))
		commit := strings.TrimSpace(r.URL.Query().Get("commit"))
		if name == "" || commit == "" || s.backend.WorkflowDiff == nil {
			writeJSONError(w, http.StatusBadRequest, "invalid_request", "name and commit are required.")
			return
		}
		diff, err := s.backend.WorkflowDiff(name, commit)
		if err != nil {
			writeJSONError(w, http.StatusUnprocessableEntity, "diff_failed", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"diff": diff})
	})

	s.mux.HandleFunc("POST /ui/api/workflows/save", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Name           string `json:"name"`
			DefinitionJSON string `json:"definition_json"`
			Script         string `json:"script"`
			Message        string `json:"message"`
		}
		if err := decodeJSONLimit(w, r, &req, 2<<20); err != nil || strings.TrimSpace(req.Name) == "" {
			writeJSONError(w, http.StatusBadRequest, "invalid_request", "name, definition_json, and script are required.")
			return
		}
		if s.backend.SaveWorkflow == nil {
			writeJSONError(w, http.StatusServiceUnavailable, "unavailable", "Workflow saving is unavailable.")
			return
		}
		if _, err := s.backend.SaveWorkflow(req.Name, []byte(req.DefinitionJSON), req.Script, req.Message); err != nil {
			writeJSONError(w, http.StatusUnprocessableEntity, "save_failed", err.Error())
			return
		}
		detail, _ := s.backend.InspectWorkflow(req.Name, 40)
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":        true,
			"detail":    detail,
			"workflows": s.backend.ManageWorkflows(),
		})
	})

	s.mux.HandleFunc("POST /ui/api/workflows/toggle", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Name    string `json:"name"`
			Enabled bool   `json:"enabled"`
		}
		if err := decodeJSON(w, r, &req); err != nil || strings.TrimSpace(req.Name) == "" {
			writeJSONError(w, http.StatusBadRequest, "invalid_request", "name and enabled are required.")
			return
		}
		if s.backend.ToggleWorkflow == nil {
			writeJSONError(w, http.StatusServiceUnavailable, "unavailable", "Workflow toggle is unavailable.")
			return
		}
		if _, err := s.backend.ToggleWorkflow(req.Name, req.Enabled); err != nil {
			writeJSONError(w, http.StatusUnprocessableEntity, "toggle_failed", err.Error())
			return
		}
		detail, _ := s.backend.InspectWorkflow(req.Name, 40)
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":        true,
			"detail":    detail,
			"workflows": s.backend.ManageWorkflows(),
		})
	})

	s.mux.HandleFunc("POST /ui/api/workflows/delete", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Name string `json:"name"`
		}
		if err := decodeJSON(w, r, &req); err != nil || strings.TrimSpace(req.Name) == "" {
			writeJSONError(w, http.StatusBadRequest, "invalid_request", "name is required.")
			return
		}
		if s.backend.DeleteWorkflow == nil {
			writeJSONError(w, http.StatusServiceUnavailable, "unavailable", "Workflow deletion is unavailable.")
			return
		}
		if err := s.backend.DeleteWorkflow(req.Name); err != nil {
			writeJSONError(w, http.StatusUnprocessableEntity, "delete_failed", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":        true,
			"workflows": s.backend.ManageWorkflows(),
		})
	})

	s.mux.HandleFunc("POST /ui/api/workflows/rollback", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Name   string `json:"name"`
			Commit string `json:"commit"`
		}
		if err := decodeJSON(w, r, &req); err != nil || strings.TrimSpace(req.Name) == "" || strings.TrimSpace(req.Commit) == "" {
			writeJSONError(w, http.StatusBadRequest, "invalid_request", "name and commit are required.")
			return
		}
		if s.backend.RollbackWorkflow == nil {
			writeJSONError(w, http.StatusServiceUnavailable, "unavailable", "Workflow rollback is unavailable.")
			return
		}
		if _, err := s.backend.RollbackWorkflow(req.Name, req.Commit); err != nil {
			writeJSONError(w, http.StatusUnprocessableEntity, "rollback_failed", err.Error())
			return
		}
		detail, _ := s.backend.InspectWorkflow(req.Name, 40)
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":        true,
			"detail":    detail,
			"workflows": s.backend.ManageWorkflows(),
		})
	})

	s.mux.HandleFunc("POST /ui/api/workflows/commit", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Name    string `json:"name"`
			Message string `json:"message"`
		}
		if err := decodeJSON(w, r, &req); err != nil || strings.TrimSpace(req.Name) == "" {
			writeJSONError(w, http.StatusBadRequest, "invalid_request", "name is required.")
			return
		}
		if s.backend.CommitWorkflow == nil {
			writeJSONError(w, http.StatusServiceUnavailable, "unavailable", "Git commit is unavailable.")
			return
		}
		if err := s.backend.CommitWorkflow(req.Name, req.Message); err != nil {
			writeJSONError(w, http.StatusUnprocessableEntity, "commit_failed", err.Error())
			return
		}
		detail, _ := s.backend.InspectWorkflow(req.Name, 40)
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":        true,
			"detail":    detail,
			"workflows": s.backend.ManageWorkflows(),
		})
	})

	s.mux.HandleFunc("POST /ui/api/workflows/open", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Name   string `json:"name"`
			Target string `json:"target"` // "script" | "definition" | "dir"
			Reveal bool   `json:"reveal"`
		}
		if err := decodeJSON(w, r, &req); err != nil || strings.TrimSpace(req.Name) == "" {
			writeJSONError(w, http.StatusBadRequest, "invalid_request", "name is required.")
			return
		}
		if s.backend.ResolveWorkflowPath == nil {
			writeJSONError(w, http.StatusServiceUnavailable, "unavailable", "Workflow path resolution unavailable.")
			return
		}
		p, err := s.backend.ResolveWorkflowPath(req.Name, req.Target)
		if err != nil {
			writeJSONError(w, http.StatusNotFound, "path_not_found", err.Error())
			return
		}
		if err := openLocalPath(p, req.Reveal); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "open_failed", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "path": p})
	})

	s.mux.HandleFunc("POST /ui/api/workflows/import", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			RepoURL  string   `json:"repo_url"`
			Ref      string   `json:"ref"`
			Selected []string `json:"selected"`
		}
		if err := decodeJSON(w, r, &req); err != nil || strings.TrimSpace(req.RepoURL) == "" {
			writeJSONError(w, http.StatusBadRequest, "invalid_request", "repo_url is required.")
			return
		}
		if s.backend.ImportWorkflows == nil {
			writeJSONError(w, http.StatusServiceUnavailable, "unavailable", "Workflow Git import is unavailable.")
			return
		}
		res, err := s.backend.ImportWorkflows(req.RepoURL, req.Ref, req.Selected)
		if err != nil {
			writeJSONError(w, http.StatusUnprocessableEntity, "import_failed", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "import": res, "workflows": s.backend.ManageWorkflows()})
	})

	s.mux.HandleFunc("GET /ui/api/workflows/remote", func(w http.ResponseWriter, _ *http.Request) {
		if s.backend.WorkflowRemoteStatus == nil {
			writeJSON(w, http.StatusOK, capability.GitRemoteStatus{})
			return
		}
		st, err := s.backend.WorkflowRemoteStatus()
		if err != nil {
			writeJSON(w, http.StatusOK, capability.GitRemoteStatus{})
			return
		}
		writeJSON(w, http.StatusOK, st)
	})

	s.mux.HandleFunc("POST /ui/api/workflows/sync", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Action    string `json:"action"` // "set_remote" | "pull" | "push"
			RemoteURL string `json:"remote_url"`
		}
		if err := decodeJSON(w, r, &req); err != nil || strings.TrimSpace(req.Action) == "" {
			writeJSONError(w, http.StatusBadRequest, "invalid_request", "action is required.")
			return
		}
		if s.backend.SyncWorkflowRemote == nil {
			writeJSONError(w, http.StatusServiceUnavailable, "unavailable", "Workflow Git sync is unavailable.")
			return
		}
		st, err := s.backend.SyncWorkflowRemote(req.Action, req.RemoteURL)
		if err != nil {
			writeJSONError(w, http.StatusUnprocessableEntity, "sync_failed", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "remote": st, "workflows": s.backend.ManageWorkflows()})
	})

	s.mux.HandleFunc("POST /ui/api/tunnels/set", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Name    string `json:"name"`
			Enabled *bool  `json:"enabled"`
		}
		if err := decodeJSON(w, r, &req); err != nil || req.Name == "" || req.Enabled == nil {
			writeJSONError(w, http.StatusBadRequest, "invalid_request", "A transport name and enabled boolean are required.")
			return
		}
		if s.backend.SetTunnelEnabled == nil {
			writeJSONError(w, http.StatusServiceUnavailable, "unavailable", "Transport controls are unavailable.")
			return
		}
		snap, err := s.backend.SetTunnelEnabled(req.Name, *req.Enabled)
		if err != nil {
			writeJSONError(w, http.StatusUnprocessableEntity, "transport_failed", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "access": snap})
	})

	// --- External caller and binding access ---

	s.mux.HandleFunc("GET /ui/api/access", func(w http.ResponseWriter, _ *http.Request) {
		if s.backend.AccessSnapshot == nil {
			writeJSON(w, http.StatusOK, runtimehost.AccessSnapshot{})
			return
		}
		writeJSON(w, http.StatusOK, s.backend.AccessSnapshot())
	})

	s.mux.HandleFunc("POST /ui/api/access/set", func(w http.ResponseWriter, r *http.Request) {
		var req runtimehost.AccessUpdate
		if err := decodeJSON(w, r, &req); err != nil || req.Kind == "" || req.ID == "" {
			writeJSONError(w, http.StatusBadRequest, "invalid_request", "kind and id are required.")
			return
		}
		if s.backend.SetAccess == nil {
			writeJSONError(w, http.StatusServiceUnavailable, "unavailable", "Access control is unavailable.")
			return
		}
		snap, err := s.backend.SetAccess(req)
		if err != nil {
			writeJSONError(w, http.StatusUnprocessableEntity, "access_failed", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "access": snap})
	})

	s.mux.HandleFunc("POST /ui/api/access/caller/add", func(w http.ResponseWriter, r *http.Request) {
		var req runtimehost.AddRemoteCaller
		if err := decodeJSON(w, r, &req); err != nil || req.ID == "" {
			writeJSONError(w, http.StatusBadRequest, "invalid_request", "A caller ID is required.")
			return
		}
		if s.backend.AddRemoteCaller == nil {
			writeJSONError(w, http.StatusServiceUnavailable, "unavailable", "Caller management is unavailable.")
			return
		}
		snap, err := s.backend.AddRemoteCaller(req)
		if err != nil {
			writeJSONError(w, http.StatusUnprocessableEntity, "caller_failed", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "access": snap})
	})

	s.mux.HandleFunc("POST /ui/api/access/binding/add", func(w http.ResponseWriter, r *http.Request) {
		var req runtimehost.AddRemoteBinding
		if err := decodeJSON(w, r, &req); err != nil || req.CallerID == "" || req.Kind == "" {
			writeJSONError(w, http.StatusBadRequest, "invalid_request", "A caller ID and binding kind are required.")
			return
		}
		if s.backend.AddRemoteBinding == nil {
			writeJSONError(w, http.StatusServiceUnavailable, "unavailable", "Binding management is unavailable.")
			return
		}
		snap, token, err := s.backend.AddRemoteBinding(req)
		if err != nil {
			writeJSONError(w, http.StatusUnprocessableEntity, "binding_failed", err.Error())
			return
		}
		out := map[string]any{"ok": true, "access": snap}
		if token != "" {
			w.Header().Set("Cache-Control", "no-store")
			out["token"] = token
		}
		writeJSON(w, http.StatusOK, out)
	})

	s.mux.HandleFunc("POST /ui/api/access/web/add", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Site       string   `json:"site"`
			Workflows  []string `json:"workflows"`
			TTLSeconds int64    `json:"ttl_seconds"`
		}
		if err := decodeJSON(w, r, &req); err != nil || strings.TrimSpace(req.Site) == "" {
			writeJSONError(w, http.StatusBadRequest, "invalid_request", "site is required.")
			return
		}
		if s.backend.AddWebSite == nil {
			writeJSONError(w, http.StatusServiceUnavailable, "unavailable", "Web site grant management is unavailable.")
			return
		}
		snap, err := s.backend.AddWebSite(req.Site, req.Workflows, req.TTLSeconds)
		if err != nil {
			writeJSONError(w, http.StatusUnprocessableEntity, "add_site_failed", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "access": snap})
	})

	s.mux.HandleFunc("POST /ui/api/access/remove", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Kind string `json:"kind"`
			ID   string `json:"id"`
		}
		if err := decodeJSON(w, r, &req); err != nil || req.Kind == "" || req.ID == "" {
			writeJSONError(w, http.StatusBadRequest, "invalid_request", "kind and id are required.")
			return
		}
		var (
			snap runtimehost.AccessSnapshot
			err  error
		)
		switch req.Kind {
		case "web":
			if s.backend.RemoveWebSite == nil {
				writeJSONError(w, http.StatusServiceUnavailable, "unavailable", "Web removal unavailable.")
				return
			}
			snap, err = s.backend.RemoveWebSite(req.ID)
		case "client":
			if s.backend.RemoveClient == nil {
				writeJSONError(w, http.StatusServiceUnavailable, "unavailable", "Client removal unavailable.")
				return
			}
			snap, err = s.backend.RemoveClient(req.ID)
		case "remote", "binding":
			if s.backend.RemoveRemoteAccess == nil {
				writeJSONError(w, http.StatusServiceUnavailable, "unavailable", "Remote access removal is unavailable.")
				return
			}
			snap, err = s.backend.RemoveRemoteAccess(req.Kind, req.ID)
		default:
			writeJSONError(w, http.StatusBadRequest, "invalid_request", "Unknown caller or binding kind.")
			return
		}
		if err != nil {
			writeJSONError(w, http.StatusUnprocessableEntity, "remove_failed", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "access": snap})
	})

	s.mux.HandleFunc("POST /ui/api/access/disconnect_all", func(w http.ResponseWriter, _ *http.Request) {
		if s.backend.DisconnectAllExternal == nil {
			writeJSONError(w, http.StatusServiceUnavailable, "unavailable", "Disconnect all is unavailable.")
			return
		}
		snap, err := s.backend.DisconnectAllExternal()
		if err != nil {
			writeJSONError(w, http.StatusUnprocessableEntity, "disconnect_failed", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "access": snap})
	})

	s.mux.HandleFunc("POST /ui/api/desktop/stop", func(w http.ResponseWriter, _ *http.Request) {
		if s.backend.StopDesktop != nil {
			s.backend.StopDesktop()
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	})

	// --- Session Management (Rename, Kick, Clean Finished, Open Local Dir/Artifact) ---

	s.mux.HandleFunc("POST /ui/api/sessions/kick", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			SessionID string `json:"session_id"`
		}
		if err := decodeJSON(w, r, &req); err != nil || req.SessionID == "" {
			writeJSONError(w, http.StatusBadRequest, "invalid_request", "session_id is required.")
			return
		}
		disconnected := false
		if s.backend.KickSession != nil {
			disconnected = s.backend.KickSession(req.SessionID)
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "disconnected": disconnected})
	})

	s.mux.HandleFunc("POST /ui/api/sessions/rename", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			SessionID string `json:"session_id"`
			Title     string `json:"title"`
		}
		if err := decodeJSON(w, r, &req); err != nil || strings.TrimSpace(req.SessionID) == "" || strings.TrimSpace(req.Title) == "" {
			writeJSONError(w, http.StatusBadRequest, "invalid_request", "session_id and title are required.")
			return
		}
		sess, err := s.backend.Audit.RenameSession(req.SessionID, req.Title)
		if err != nil {
			writeJSONError(w, http.StatusUnprocessableEntity, "rename_failed", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "session": sess})
	})

	s.mux.HandleFunc("POST /ui/api/sessions/clean_done", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			AgentID string `json:"agent_id"`
		}
		if err := decodeJSON(w, r, &req); err != nil || strings.TrimSpace(req.AgentID) == "" {
			writeJSONError(w, http.StatusBadRequest, "invalid_request", "agent_id is required.")
			return
		}
		res, err := s.backend.Audit.CleanAgentFinished(req.AgentID)
		if err != nil {
			writeJSONError(w, http.StatusUnprocessableEntity, "clean_failed", err.Error())
			return
		}
		stats, _ := s.backend.Audit.Stats()
		writeJSON(w, http.StatusOK, map[string]any{"deleted": res, "stats": stats})
	})

	s.mux.HandleFunc("POST /ui/api/sessions/open", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Path   string `json:"path"`
			Reveal bool   `json:"reveal"`
		}
		if err := decodeJSON(w, r, &req); err != nil || strings.TrimSpace(req.Path) == "" {
			writeJSONError(w, http.StatusBadRequest, "invalid_request", "path is required.")
			return
		}
		if err := openLocalPath(req.Path, req.Reveal); err != nil {
			writeJSONError(w, http.StatusUnprocessableEntity, "open_failed", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "path": req.Path})
	})

	s.mux.HandleFunc("POST /ui/api/browser/connect", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			BrowserID string `json:"browser_id"`
		}
		_ = decodeJSON(w, r, &req)
		if s.backend.ConnectBrowser == nil {
			writeJSONError(w, http.StatusServiceUnavailable, "browser_unavailable", "Browser CDP engine is unavailable.")
			return
		}
		inst, err := s.backend.ConnectBrowser(r.Context(), req.BrowserID)
		if err != nil {
			writeJSONError(w, http.StatusUnprocessableEntity, "browser_connect_failed", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"instance": inst})
	})
}

func (s *Studio) serveAsset(w http.ResponseWriter, r *http.Request, name string) {
	if strings.Contains(name, "..") || strings.ContainsAny(name, "\\\x00") {
		http.NotFound(w, r)
		return
	}
	data, err := fs.ReadFile(s.assets, name)
	if err != nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Security-Policy", studioCSP)
	switch {
	case strings.HasSuffix(name, ".html"):
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
	case strings.HasSuffix(name, ".css"):
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
	case strings.HasSuffix(name, ".js"):
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	case strings.HasSuffix(name, ".svg"):
		w.Header().Set("Content-Type", "image/svg+xml")
	default:
		w.Header().Set("Content-Type", "application/octet-stream")
	}
	_, _ = w.Write(data)
}

// ServeSSE streams live audit packets as Server-Sent Events to either /ui/api/stream
// or /admin/audit/stream.
func ServeSSE(w http.ResponseWriter, r *http.Request, store *audit.Store) {
	flusher, ok := w.(http.Flusher)
	if !ok || store == nil {
		writeJSONError(w, http.StatusInternalServerError, "stream_unavailable", "Streaming is not supported.")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)
	if _, err := io.WriteString(w, ": connected\n\n"); err != nil {
		return
	}
	flusher.Flush()

	ch, unsub := store.Subscribe()
	defer unsub()

	ticker := time.NewTicker(20 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
			if _, err := io.WriteString(w, ": keepalive\n\n"); err != nil {
				return
			}
			flusher.Flush()
		case pkt, open := <-ch:
			if !open {
				return
			}
			b, err := json.Marshal(pkt)
			if err != nil {
				continue
			}
			if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", pkt.Type, b); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

func writeUnauthorizedHTML(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", studioCSP)
	w.WriteHeader(http.StatusUnauthorized)
	_, _ = io.WriteString(w, `<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>lrmcp studio — locked</title><link rel="icon" type="image/svg+xml" href="/ui/favicon.svg"><style>body{margin:0;min-height:100vh;display:grid;place-items:center;font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",sans-serif;background:#f8f9fa;color:#111827}.card{max-width:420px;padding:28px 32px;background:#fff;border:1px solid #e5e7eb;border-radius:14px;box-shadow:0 2px 10px rgba(0,0,0,.04)}.head{display:flex;align-items:center;gap:10px;margin-bottom:10px}.head img{width:26px;height:26px;display:block}h1{margin:0;font-size:18px;font-weight:600}p{margin:0 0 12px;font-size:14px;line-height:1.6;color:#4b5563}code{background:#f3f4f6;padding:2px 6px;border-radius:5px;font-size:13px;color:#111827}</style></head><body><div class="card"><div class="head"><img src="/ui/favicon.svg" alt="lrmcp"><h1>Local Runtime Studio</h1></div><p>This local-only dashboard requires a single-use owner session from your machine.</p><p>Run <code>lrmcp ui</code> in your terminal or click <strong>Studio</strong> in the <code>L</code> browser extension.</p></div></body></html>`)
}

func parseIntQuery(r *http.Request, name string, def, min, max int) int {
	raw := r.URL.Query().Get(name)
	if raw == "" {
		return def
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return def
	}
	if v < min {
		return min
	}
	if v > max {
		return max
	}
	return v
}

func parseInt64Query(r *http.Request, name string) int64 {
	raw := r.URL.Query().Get(name)
	if raw == "" {
		return 0
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || v < 0 {
		return 0
	}
	return v
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) error {
	return decodeJSONLimit(w, r, target, 256<<10)
}

func decodeJSONLimit(w http.ResponseWriter, r *http.Request, target any, limit int64) error {
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	if err != nil {
		return err
	}
	return json.Unmarshal(data, target)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeJSONError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}
