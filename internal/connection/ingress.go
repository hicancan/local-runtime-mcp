package connection

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/hicancan/local-runtime-mcp/internal/config"
	"github.com/hicancan/local-runtime-mcp/internal/runtimehost"
	"github.com/hicancan/local-runtime-mcp/internal/transport"
	cloudflaretunnel "github.com/hicancan/local-runtime-mcp/internal/tunnel/cloudflare"
	openaitunnel "github.com/hicancan/local-runtime-mcp/internal/tunnel/openai"
	"github.com/openai/tunnel-client/pkg/runtimeconfig"
)

var wireOrder = [...]string{"http", "cloudflare", "openai"}

type wireEntry struct {
	status  runtimehost.TunnelStatus
	cancel  context.CancelFunc
	retryAt time.Time
	enabled bool
}

type wireEvent struct {
	name    string
	started bool
	err     error
}

// IngressManager reconciles explicit start and stop requests with the running
// providers. Caller grants authorize traffic independently of that lifecycle.
type IngressManager struct {
	ctx      context.Context
	cancel   context.CancelFunc
	cfg      *config.Config
	host     *runtimehost.Host
	log      io.Writer
	attached func() int

	once         sync.Once
	done         chan struct{}
	events       chan wireEvent
	wiresChanged chan struct{}

	mu    sync.Mutex
	wires map[string]*wireEntry

	retryDelay    time.Duration
	runOpenAI     func(context.Context, *config.Config, *runtimehost.Host, func()) error
	runCloudflare func(context.Context, *config.Config, io.Writer, func()) error
}

func newIngressManager(ctx context.Context, cfg *config.Config, host *runtimehost.Host, log io.Writer, attached func() int) *IngressManager {
	ctx, cancel := context.WithCancel(ctx)
	if log == nil {
		log = io.Discard
	}
	manager := &IngressManager{
		ctx:          ctx,
		cancel:       cancel,
		cfg:          cfg,
		host:         host,
		log:          log,
		attached:     attached,
		done:         make(chan struct{}),
		events:       make(chan wireEvent, 2*len(wireOrder)),
		wiresChanged: make(chan struct{}, 1),
		retryDelay:   30 * time.Second,
		wires: map[string]*wireEntry{
			"openai":     {status: runtimehost.TunnelStatus{Name: "openai", State: "stopped"}},
			"cloudflare": {status: runtimehost.TunnelStatus{Name: "cloudflare", State: "stopped"}},
			"http":       {status: runtimehost.TunnelStatus{Name: "http", State: "stopped"}},
		},
		runCloudflare: func(ctx context.Context, c *config.Config, out io.Writer, started func()) error {
			return cloudflaretunnel.Run(ctx, cloudflaretunnel.Config{
				Binary: c.Cloudflare.Binary, Token: c.Cloudflare.TunnelToken, Stdout: out, Stderr: out, OnStarted: started,
			})
		},
	}
	manager.runOpenAI = func(ctx context.Context, c *config.Config, h *runtimehost.Host, started func()) error {
		return openaitunnel.Run(ctx, h.RemoteServer("openai"), openaitunnel.Config{
			TunnelID: c.OpenAI.TunnelID, APIKey: c.OpenAI.APIKey, Authorize: manager.authorizeRemote, OnStarted: started,
		})
	}
	return manager
}

func (m *IngressManager) AttachedClients() int {
	if m.attached == nil {
		return 0
	}
	return m.attached()
}

func (m *IngressManager) isConfigured(name string) bool {
	switch name {
	case "openai":
		return runtimeconfig.ValidateTunnelID(m.cfg.OpenAI.TunnelID) == nil &&
			runtimeconfig.ValidateControlPlaneAPIKey(m.cfg.OpenAI.APIKey) == nil
	case "cloudflare":
		return m.cfg.HTTP.PublicHost != "" && m.cfg.Cloudflare.TunnelToken != "" && m.isConfigured("http")
	case "http":
		cfg, err := publicHTTPConfig(m.cfg)
		return err == nil && (cfg.OAuth == nil || (cfg.OAuth.OwnerToken != "" && len(cfg.OAuth.Clients) > 0))
	}
	return false
}

// Status shows the requested and observed state of each transport.
func (m *IngressManager) Status() []runtimehost.TunnelStatus {
	access := m.host.RemoteAccessStatus(time.Now())
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]runtimehost.TunnelStatus, 0, len(wireOrder))
	for _, name := range []string{"openai", "cloudflare", "http"} {
		wire := m.wires[name]
		item := wire.status
		item.Configured = m.isConfigured(name)
		item.Enabled = m.wantedLocked(name)
		item.ActiveBindings = access.BindingCounts[name]
		if item.Address == "" && item.Configured {
			switch name {
			case "cloudflare":
				item.Address = m.cfg.HTTP.PublicHost
			case "http":
				item.Address = m.cfg.HTTP.Listen
			}
		}
		out = append(out, item)
	}
	return out
}

func (m *IngressManager) Enable(names []string) error {
	return m.setEnabled(names, true)
}

func (m *IngressManager) SetEnabled(name string, enabled bool) error {
	return m.setEnabled([]string{name}, enabled)
}

func (m *IngressManager) setEnabled(names []string, enabled bool) error {
	if len(names) == 0 || len(names) > len(wireOrder) {
		return errors.New("provide one to three remote transport names")
	}
	m.mu.Lock()
	if m.ctx.Err() != nil {
		m.mu.Unlock()
		return errors.New("daemon is shutting down")
	}
	for _, name := range names {
		if m.wires[name] == nil {
			m.mu.Unlock()
			return fmt.Errorf("unknown remote transport %q", name)
		}
		if name == "http" && m.cfg.RemoteChannel() == "cloudflare" {
			m.mu.Unlock()
			return errors.New("manage the HTTP origin through its Cloudflare tunnel")
		}
		if enabled && !m.isConfigured(name) {
			m.mu.Unlock()
			return fmt.Errorf("remote transport %q is not configured", name)
		}
	}
	var changed []string
	for _, name := range names {
		wire := m.wires[name]
		if wire.enabled != enabled {
			wire.enabled = enabled
			changed = append(changed, name)
		}
	}
	m.mu.Unlock()
	if len(changed) != 0 {
		summary := "Requested remote transport start"
		if !enabled {
			summary = "Requested remote transport stop"
		}
		m.host.Audit().RecordSystem("system", summary, map[string]any{"transports": changed, "enabled": enabled})
		select {
		case m.wiresChanged <- struct{}{}:
		default:
		}
	}
	return nil
}

// Stop admits no new requests, including during asynchronous provider shutdown.
func (m *IngressManager) authorizeRemote(identity transport.RemoteIdentity) (transport.RemoteAuthorization, bool) {
	m.mu.Lock()
	wire := m.wires[identity.Channel]
	enabled := wire != nil && wire.enabled && m.ctx.Err() == nil
	m.mu.Unlock()
	if !enabled {
		return transport.RemoteAuthorization{}, false
	}
	return m.host.AuthorizeRemote(identity)
}

func (m *IngressManager) Start() {
	m.once.Do(func() { go m.serve() })
}

func (m *IngressManager) serve() {
	defer close(m.done)
	var previousExpiry time.Time
	for m.ctx.Err() == nil {
		now := time.Now()
		if !previousExpiry.IsZero() && !now.Before(previousExpiry) {
			m.host.Audit().RecordSystem("access", "Remote authorization lease expired", map[string]any{"expired_at": previousExpiry.Unix()})
		}
		previousExpiry = m.host.RemoteAccessStatus(now).NextExpiry
		next := m.reconcile(previousExpiry, now)
		var timer *time.Timer
		var wake <-chan time.Time
		if !next.IsZero() {
			timer = time.NewTimer(max(0, time.Until(next)))
			wake = timer.C
		}
		select {
		case <-m.ctx.Done():
		case <-m.host.RemoteAccessChanges():
		case <-m.wiresChanged:
		case <-wake:
		case event := <-m.events:
			m.handleEvent(event)
		}
		if timer != nil {
			timer.Stop()
		}
	}

	m.mu.Lock()
	for i := len(wireOrder) - 1; i >= 0; i-- {
		m.wires[wireOrder[i]].enabled = false
		m.stopLocked(wireOrder[i])
	}
	m.mu.Unlock()
	// Wait for providers' own cleanup before closing their shared runtime.
	for m.hasRunningWire() {
		m.handleEvent(<-m.events)
	}
}

func (m *IngressManager) hasRunningWire() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, wire := range m.wires {
		if wire.cancel != nil {
			return true
		}
	}
	return false
}

func (m *IngressManager) wantedLocked(name string) bool {
	return m.wires[name].enabled || name == "http" && m.wires["cloudflare"].enabled
}

func (m *IngressManager) reconcile(next, now time.Time) time.Time {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := len(wireOrder) - 1; i >= 0; i-- {
		name := wireOrder[i]
		if !m.wantedLocked(name) && (name != "http" || m.wires["cloudflare"].cancel == nil) {
			m.stopLocked(name)
		}
	}
	for _, name := range wireOrder {
		w := m.wires[name]
		if !m.wantedLocked(name) || w.cancel != nil || m.ctx.Err() != nil {
			continue
		}
		if name == "cloudflare" && m.wires["http"].status.State != "active" {
			continue
		}
		if !w.retryAt.After(now) {
			if err := m.startLocked(name); err != nil {
				m.failedLocked(name, now, err)
			}
		}
		if next.IsZero() || !w.retryAt.IsZero() && w.retryAt.Before(next) {
			next = w.retryAt
		}
	}
	return next
}

func (m *IngressManager) startLocked(name string) error {
	address := ""
	var run func(context.Context, func()) error
	switch name {
	case "openai":
		if err := runtimeconfig.ValidateTunnelID(m.cfg.OpenAI.TunnelID); err != nil {
			return fmt.Errorf("openai tunnel not configured: %w", err)
		}
		if err := runtimeconfig.ValidateControlPlaneAPIKey(m.cfg.OpenAI.APIKey); err != nil {
			return fmt.Errorf("openai api_key not configured: %w", err)
		}
		run = func(ctx context.Context, started func()) error {
			return m.runOpenAI(ctx, m.cfg, m.host, started)
		}
	case "cloudflare":
		if m.cfg.HTTP.PublicHost == "" || m.cfg.Cloudflare.TunnelToken == "" {
			return errors.New("Cloudflare requires http.public_host and cloudflare.tunnel_token")
		}
		address = m.cfg.HTTP.PublicHost
		run = func(ctx context.Context, started func()) error {
			return m.runCloudflare(ctx, m.cfg, m.log, started)
		}
	case "http":
		cfg, err := publicHTTPConfig(m.cfg)
		if err != nil {
			return err
		}
		cfg.Authorize = m.authorizeRemote
		httpServer, err := transport.NewHTTP(m.host.RemoteServer("http"), cfg)
		if err != nil {
			return err
		}
		address = httpServer.Address()
		run = func(ctx context.Context, started func()) error {
			started()
			return httpServer.Run(ctx)
		}
	}
	ctx, cancel := context.WithCancel(m.ctx)
	w := m.wires[name]
	w.cancel = cancel
	w.retryAt = time.Time{}
	w.status.Address = address
	m.setStateLocked(name, "starting", "")
	go func() {
		err := run(ctx, func() {
			m.events <- wireEvent{name: name, started: true}
		})
		m.events <- wireEvent{name: name, err: err}
	}()
	return nil
}

func (m *IngressManager) stopLocked(name string) {
	w := m.wires[name]
	w.retryAt = time.Time{}
	if w.status.State == "stopping" || w.status.State == "stopped" {
		return
	}
	if w.cancel != nil {
		m.setStateLocked(name, "stopping", "")
		w.cancel()
	} else {
		m.setStateLocked(name, "stopped", "")
	}
}

func (m *IngressManager) handleEvent(event wireEvent) {
	m.mu.Lock()
	defer m.mu.Unlock()
	w := m.wires[event.name]
	if event.started {
		if w.status.State == "starting" {
			now := time.Now()
			w.status.StartedAt = &now
			m.setStateLocked(event.name, "active", "")
		}
		return
	}
	w.cancel()
	w.cancel = nil
	w.status.Address, w.status.StartedAt = "", nil
	if w.status.State == "stopping" || m.ctx.Err() != nil {
		m.setStateLocked(event.name, "stopped", "")
		return
	}
	if event.err == nil {
		event.err = errors.New("provider exited unexpectedly")
	}
	m.failedLocked(event.name, time.Now(), event.err)
}

func (m *IngressManager) failedLocked(name string, now time.Time, err error) {
	m.wires[name].retryAt = now.Add(m.retryDelay)
	m.setStateLocked(name, "error", err.Error())
}

func (m *IngressManager) setStateLocked(name, state, lastError string) {
	status := &m.wires[name].status
	if status.State == state && status.LastError == lastError {
		return
	}
	status.State, status.LastError = state, lastError
	summary := fmt.Sprintf("Remote wire %s %s", name, state)
	detail := map[string]any{"wire": name, "state": state}
	if status.Address != "" {
		detail["address"] = status.Address
	}
	if lastError != "" {
		detail["error"] = lastError
		summary += ": " + lastError
	}
	fmt.Fprintln(m.log, summary)
	m.host.Audit().RecordSystem("system", summary, detail)
}

func (m *IngressManager) Close() {
	m.cancel()
	m.Start()
	<-m.done
}
