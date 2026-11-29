package connection

import (
	"context"
	"errors"
	"io"
	"net"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/hicancan/local-runtime-mcp/internal/audit"
	"github.com/hicancan/local-runtime-mcp/internal/config"
	"github.com/hicancan/local-runtime-mcp/internal/runtimehost"
	"github.com/hicancan/local-runtime-mcp/internal/transport"
)

func TestExplicitLocalTransportSelection(t *testing.T) {
	for _, value := range []Options{
		{Transport: "stdio"},
		{Transport: "daemon"},
	} {
		if err := value.Validate(); err != nil {
			t.Fatal(err)
		}
	}
	for _, value := range []Options{
		{},
		{Transport: "sse"},
		{Transport: "local"},
		{Transport: "http"},
	} {
		if value.Validate() == nil {
			t.Fatalf("invalid selection accepted: %+v", value)
		}
	}
}

func TestTunnelsStartAndStopIndependentlyOfCallerGrants(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	cfg := config.Default()
	cfg.Browser = config.Browser{Listen: "127.0.0.1:0", DisableAutoCDP: true}
	cfg.HTTP = config.HTTP{Listen: reservePort(t), PublicHost: "fixture.invalid", Auth: "bearer"}
	cfg.Cloudflare.TunnelToken = "fixture-not-used"
	cfg.OpenAI = config.OpenAI{TunnelID: "tunnel_0123456789abcdef0123456789abcdef", APIKey: "sk-proj-test-key-0123456789abcdef"}
	cfg.Grants.Remote = config.RemoteGrants{
		Schema:  1,
		Callers: []config.RemoteCaller{{ID: "owner"}, {ID: "other"}},
		Bindings: []config.RemoteBinding{
			{ID: "bearer:first", CallerID: "owner", Kind: "bearer", Channel: "cloudflare", Subject: "first", CredentialDigest: config.RemoteTokenDigest(strings.Repeat("x", 32))},
			{ID: "bearer:second", CallerID: "other", Kind: "bearer", Channel: "cloudflare", Subject: "second", CredentialDigest: config.RemoteTokenDigest(strings.Repeat("y", 32))},
			{ID: "openai:openai", CallerID: "owner", Kind: "openai", Channel: "openai", Subject: "openai", Disabled: true},
		},
	}
	host, err := runtimehost.Start(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer host.Close(context.Background())
	manager := newIngressManager(ctx, cfg, host, io.Discard, nil)
	defer manager.Close()
	host.SetTunnelController(manager)
	var cfStarts, openAIStarts atomic.Int32
	manager.runCloudflare = func(ctx context.Context, _ *config.Config, _ io.Writer, ready func()) error {
		cfStarts.Add(1)
		ready()
		<-ctx.Done()
		return ctx.Err()
	}
	openAIReady := make(chan struct{})
	openAIFail := make(chan error, 1)
	stopped := make(chan struct{})
	release := make(chan struct{})
	defer close(release)
	manager.runOpenAI = func(ctx context.Context, _ *config.Config, _ *runtimehost.Host, ready func()) error {
		run := openAIStarts.Add(1)
		if run == 1 {
			select {
			case <-openAIReady:
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		ready()
		select {
		case err := <-openAIFail:
			return err
		case <-ctx.Done():
			if run == 1 {
				close(stopped)
				<-release
			}
			return ctx.Err()
		}
	}
	manager.Start()
	await := func(name, state string, enabled bool, bindings int) runtimehost.TunnelStatus {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for {
			w := findWire(manager.Status(), name)
			if w.State == state && w.Enabled == enabled && w.ActiveBindings == bindings {
				return w
			}
			if time.Now().After(deadline) {
				t.Fatalf("%s did not reach state=%s enabled=%v bindings=%d: %+v", name, state, enabled, bindings, w)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	set := func(kind, id string, enabled bool, ttl *int64) {
		t.Helper()
		if _, err := host.SetAccess(runtimehost.AccessUpdate{Kind: kind, ID: id, Enabled: &enabled, TTLSeconds: ttl}); err != nil {
			t.Fatal(err)
		}
	}
	await("cloudflare", "stopped", false, 2)
	await("http", "stopped", false, 0)
	if err := manager.Enable([]string{"cloudflare", "unexpected"}); err == nil {
		t.Fatal("invalid tunnel list accepted")
	}
	await("cloudflare", "stopped", false, 2)
	if err := manager.SetEnabled("http", true); err == nil {
		t.Fatal("Cloudflare origin exposed a separate operator switch")
	}
	if err := manager.Enable([]string{"cloudflare"}); err != nil {
		t.Fatal(err)
	}
	cf := await("cloudflare", "active", true, 2)
	await("http", "active", true, 0)
	await("openai", "stopped", false, 0)
	sharedTTL := int64(2)
	set("binding", "bearer:first", true, &sharedTTL)
	if updated := await("cloudflare", "active", true, 1); !cf.StartedAt.Equal(*updated.StartedAt) || cfStarts.Load() != 1 {
		t.Fatal("expiry of one shared binding restarted the route")
	}
	for deadline := time.Now().Add(2 * time.Second); ; {
		events, err := host.Audit().ListEvents(audit.EventFilter{SessionID: "system:daemon", Limit: 25})
		if err != nil {
			t.Fatal(err)
		}
		if slices.ContainsFunc(events, func(e audit.Event) bool {
			return e.Kind == "access" && e.Summary == "Remote authorization lease expired"
		}) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("expiry on a shared route did not emit an access change")
		}
		time.Sleep(10 * time.Millisecond)
	}

	if err := manager.Enable([]string{"openai"}); err != nil {
		t.Fatal(err)
	}
	await("openai", "starting", true, 0)
	close(openAIReady)
	started := await("openai", "active", true, 0)
	openAIIdentity := transport.RemoteIdentity{Kind: config.RemoteOpenAI, Channel: "openai", Subject: "openai"}
	if _, ok := manager.authorizeRemote(openAIIdentity); ok {
		t.Fatal("starting an unbound OpenAI transport granted caller access")
	}
	set("binding", "openai:openai", true, nil)
	if w := await("openai", "active", true, 1); !w.StartedAt.Equal(*started.StartedAt) {
		t.Fatal("enabling a caller binding restarted OpenAI")
	}
	if _, ok := manager.authorizeRemote(openAIIdentity); !ok {
		t.Fatal("enabling a binding did not grant the configured caller access")
	}
	if err := manager.SetEnabled("openai", false); err != nil {
		t.Fatal(err)
	}
	<-stopped
	if err := manager.SetEnabled("openai", true); err != nil {
		t.Fatal(err)
	}
	await("openai", "stopping", true, 1)
	if openAIStarts.Load() != 1 {
		t.Fatal("started a replacement before the previous provider exited")
	}
	release <- struct{}{}
	openAI := await("openai", "active", true, 1)
	if err := manager.SetEnabled("cloudflare", false); err != nil {
		t.Fatal(err)
	}
	cfIdentity := transport.RemoteIdentity{Kind: "bearer", Channel: "cloudflare", Subject: strings.Repeat("y", 32)}
	if _, ok := manager.authorizeRemote(cfIdentity); ok {
		t.Fatal("stopping a tunnel admitted a new request before shutdown")
	}
	await("cloudflare", "stopped", false, 1)
	await("http", "stopped", false, 0)
	if w := await("openai", "active", true, 1); !w.StartedAt.Equal(*openAI.StartedAt) {
		t.Fatal("withdrawing Cloudflare disturbed OpenAI")
	}
	if err := manager.SetEnabled("cloudflare", true); err != nil {
		t.Fatal(err)
	}
	cf = await("cloudflare", "active", true, 1)
	if _, ok := manager.authorizeRemote(cfIdentity); !ok {
		t.Fatal("restarting Cloudflare did not preserve caller bindings")
	}
	if err := manager.SetEnabled("openai", false); err != nil {
		t.Fatal(err)
	}
	await("openai", "stopped", false, 1)
	if w := await("cloudflare", "active", true, 1); !w.StartedAt.Equal(*cf.StartedAt) {
		t.Fatal("withdrawing OpenAI disturbed Cloudflare")
	}
	if err := manager.SetEnabled("openai", true); err != nil {
		t.Fatal(err)
	}
	await("openai", "active", true, 1)
	openAIFail <- errors.New("fixture upstream disconnect")
	if w := await("openai", "error", true, 1); !strings.Contains(w.LastError, "fixture upstream disconnect") {
		t.Fatalf("provider error not surfaced: %+v", w)
	}
	await("cloudflare", "active", true, 1)
	set("binding", "openai:openai", false, nil)
	await("openai", "error", true, 0)
	if err := manager.SetEnabled("openai", false); err != nil {
		t.Fatal(err)
	}
	await("openai", "stopped", false, 0)

	ttl := int64(1)
	set("remote", "other", true, &ttl)
	await("cloudflare", "active", true, 0)
	await("http", "active", true, 0)
	if _, ok := manager.authorizeRemote(cfIdentity); ok {
		t.Fatal("expired binding still authorized on a running tunnel")
	}
	if err := manager.SetEnabled("cloudflare", false); err != nil {
		t.Fatal(err)
	}
	await("cloudflare", "stopped", false, 0)
	await("http", "stopped", false, 0)
	conn, err := net.DialTimeout("tcp", cfg.HTTP.Listen, 200*time.Millisecond)
	if err == nil {
		conn.Close()
		t.Fatal("stopping Cloudflare left the loopback HTTP port open")
	}
	permanent := int64(0)
	set("binding", "bearer:first", true, &permanent)
	await("cloudflare", "stopped", false, 1)
	if err := manager.SetEnabled("cloudflare", true); err != nil {
		t.Fatal(err)
	}
	await("cloudflare", "active", true, 1)
	await("http", "active", true, 0)

	var done sync.WaitGroup
	done.Go(manager.Close)
	done.Go(manager.Close)
	done.Wait()
	for _, w := range manager.Status() {
		if w.State != "stopped" {
			t.Fatalf("wire did not stop: %+v", w)
		}
	}
	restarted := newIngressManager(ctx, cfg, host, io.Discard, nil)
	restarted.runCloudflare = manager.runCloudflare
	restarted.runOpenAI = manager.runOpenAI
	restarted.Start()
	defer restarted.Close()
	for _, w := range restarted.Status() {
		if w.State != "stopped" || w.Enabled {
			t.Fatalf("daemon restart leaked enabled transport: %+v", w)
		}
	}
	if w := findWire(restarted.Status(), "cloudflare"); w.ActiveBindings != 1 {
		t.Fatalf("restarting changed caller grants: %+v", w)
	}
}

func TestPublicAuthenticationIsSelectedIndependently(t *testing.T) {
	cfg := config.Default()
	cfg.HTTP.PublicHost = "mcp.example.com"
	cfg.HTTP.BearerToken = "static-credential-not-an-oauth-token"
	got, err := publicHTTPConfig(cfg)
	if err != nil || got.OAuth != nil || got.InternalToken {
		t.Fatal("static HTTP mode changed")
	}
	cfg.HTTP.Auth = "oauth"
	got, err = publicHTTPConfig(cfg)
	if err != nil || got.OAuth == nil || got.OAuth.Issuer != "https://mcp.example.com" || got.InternalToken {
		t.Fatalf("OAuth entrance: %v", err)
	}
	cfg.HTTP.Auth = "invalid"
	if _, err = publicHTTPConfig(cfg); err == nil {
		t.Fatal("invalid auth accepted")
	}
}

func findWire(list []runtimehost.TunnelStatus, name string) runtimehost.TunnelStatus {
	for _, item := range list {
		if item.Name == name {
			return item
		}
	}
	return runtimehost.TunnelStatus{}
}
