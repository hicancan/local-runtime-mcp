package connection

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"testing"
	"time"

	"github.com/hicancan/local-runtime-mcp/internal/config"
	"github.com/hicancan/local-runtime-mcp/internal/transport"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func reservePort(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	_ = l.Close()
	return addr
}

func TestUnifiedDaemonSharesOneHostAcrossStdioProxiesAndHotPlugsHTTP(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()

	localAddr := reservePort(t)
	publicAddr := reservePort(t)
	browserAddr := reservePort(t)

	localToken := strings.Repeat("l", 32)
	publicToken := strings.Repeat("p", 32)
	browserToken := strings.Repeat("b", 32)
	clientToken := strings.Repeat("c", 32)

	cfg := &config.Config{
		Browser: config.Browser{Listen: browserAddr, Token: browserToken},
		Local:   config.Local{Listen: localAddr, Token: localToken},
		HTTP:    config.HTTP{Listen: publicAddr, Auth: "bearer", BearerToken: publicToken},
		Grants: config.Grants{
			Clients: []config.ClientGrant{
				{ID: "studev-win", Token: clientToken},
			},
			Remote: config.RemoteGrants{
				Schema:  1,
				Callers: []config.RemoteCaller{{ID: "fixture"}},
				Bindings: []config.RemoteBinding{{
					ID: "bearer:" + config.PublicBearer, CallerID: "fixture", Kind: "bearer",
					Channel: "http", Subject: config.PublicBearer, Disabled: true,
				}},
			},
		},
	}

	daemonCtx, stopDaemon := context.WithCancel(ctx)
	var daemonLog bytes.Buffer
	daemonDone := make(chan error, 1)
	go func() {
		daemonDone <- Run(daemonCtx, cfg, Options{Transport: "daemon"}, strings.NewReader(""), io.Discard, &daemonLog)
	}()
	t.Cleanup(func() {
		stopDaemon()
		if err := <-daemonDone; err != nil {
			t.Errorf("daemon shutdown: %v (log=%s)", err, daemonLog.String())
		}
	})

	deadline := time.Now().Add(5 * time.Second)
	for !transport.ProbeLocal(ctx, localAddr, localToken) {
		if time.Now().After(deadline) {
			t.Fatalf("daemon local plane never became ready; log=%s", daemonLog.String())
		}
		time.Sleep(30 * time.Millisecond)
	}

	// Launch two concurrent stdio clients; both must attach as thin proxies to the
	// running daemon rather than starting competing Hosts.
	connectStdio := func(name string) (*mcp.ClientSession, *bytes.Buffer) {
		t.Helper()
		cToPR, cToPW := io.Pipe()
		pToCR, pToCW := io.Pipe()
		var stderr bytes.Buffer
		done := make(chan error, 1)
		go func() {
			err := Run(ctx, cfg, Options{Transport: "stdio"}, cToPR, pToCW, &stderr)
			_ = pToCW.Close()
			done <- err
		}()
		client := mcp.NewClient(&mcp.Implementation{Name: name, Version: "1"}, nil)
		session, err := client.Connect(ctx, &mcp.IOTransport{Reader: pToCR, Writer: cToPW}, nil)
		if err != nil {
			t.Fatalf("connect %s: %v (stderr=%s)", name, err, stderr.String())
		}
		t.Cleanup(func() {
			_ = session.Close()
			_ = cToPW.Close()
			_ = pToCR.Close()
			select {
			case err := <-done:
				if err != nil {
					t.Errorf("stdio proxy %s error: %v", name, err)
				}
			case <-time.After(3 * time.Second):
				t.Errorf("stdio proxy %s stuck on exit", name)
			}
		})
		return session, &stderr
	}

	client1, log1 := connectStdio("client-1")
	client2, log2 := connectStdio("client-2")

	if !strings.Contains(log1.String(), "attached to running local runtime") || !strings.Contains(log2.String(), "attached to running local runtime") {
		t.Fatalf("expected stdio thin proxy attach; log1=%q log2=%q", log1.String(), log2.String())
	}

	// Admin status reports 2 attached stdio sessions and stopped remote wires.
	var status DaemonStatus
	if err := transport.AdminRequest(ctx, localAddr, localToken, http.MethodGet, "/admin/status", nil, &status); err != nil {
		t.Fatal(err)
	}
	if status.AttachedStdio != 2 {
		t.Fatalf("expected 2 attached stdio clients, got %d", status.AttachedStdio)
	}
	daemonPID := status.PID
	if findWire(status.Tunnels, "http").State != "stopped" {
		t.Fatalf("expected http wire stopped before hot-plug: %+v", status.Tunnels)
	}

	// Start the HTTP route through authenticated Studio controls.
	var bootstrap struct{ URL string }
	if err := transport.AdminRequest(ctx, localAddr, localToken, http.MethodPost, "/admin/ui/bootstrap", nil, &bootstrap); err != nil {
		t.Fatal(err)
	}
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	studio := &http.Client{Jar: jar, Timeout: 3 * time.Second}
	resp, err := studio.Get(bootstrap.URL)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("Studio bootstrap status=%d", resp.StatusCode)
	}
	setBinding := func(enabled bool, want string) {
		t.Helper()
		body, _ := json.Marshal(map[string]any{"kind": "binding", "id": "bearer:" + config.PublicBearer, "enabled": enabled})
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://"+localAddr+"/ui/api/access/set", bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-LRMCP-UI", "1")
		resp, err := studio.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("Studio update status=%d", resp.StatusCode)
		}
		expiry := time.Now().Add(3 * time.Second)
		for {
			if err := transport.AdminRequest(ctx, localAddr, localToken, http.MethodGet, "/admin/status", nil, &status); err != nil {
				t.Fatal(err)
			}
			w := findWire(status.Tunnels, "http")
			if w.State == want && (w.ActiveBindings > 0) == enabled {
				break
			}
			if time.Now().After(expiry) {
				t.Fatalf("expected HTTP %s, got %+v", want, w)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	setBinding(true, "stopped")
	if findWire(status.Tunnels, "http").Enabled {
		t.Fatal("editing the Studio binding started its transport")
	}
	if err := transport.AdminRequest(ctx, localAddr, clientToken, http.MethodPost, "/admin/tunnels/start", map[string]any{"names": []string{"http"}}, nil); err == nil {
		t.Fatal("a scoped local-client credential started a transport")
	}
	var requested DaemonStatus
	if err := transport.AdminRequest(ctx, localAddr, localToken, http.MethodPost, "/admin/tunnels/start", map[string]any{"names": []string{"http"}}, &requested); err != nil {
		t.Fatal(err)
	}
	if w := findWire(requested.Tunnels, "http"); !w.Enabled || w.ActiveBindings != 1 {
		t.Fatalf("start API status lost the switch or binding count: %+v", w)
	}
	setBinding(true, "active")

	// Both proxies still see the SAME configured browser bridge via `run`.
	for idx, session := range []*mcp.ClientSession{client1, client2} {
		res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "run", Arguments: map[string]any{
			"title": "Check shared browser bridge",
			"code":  "return await browser.status();",
		}})
		if err != nil || res.IsError {
			t.Fatalf("client-%d browser.status failed: %v %+v", idx+1, err, res)
		}
		raw, _ := json.Marshal(res.Content)
		if !strings.Contains(string(raw), browserAddr) || strings.Contains(string(raw), "unavailable") {
			t.Fatalf("client-%d lost shared browser bridge: %s", idx+1, raw)
		}
	}

	// Verify token boundaries on 9317 and hot-plugged 9316.
	directHTTP := &http.Client{Transport: &http.Transport{Proxy: nil}, Timeout: 3 * time.Second}
	check := func(method, url, token string, want int) {
		t.Helper()
		req, _ := http.NewRequestWithContext(ctx, method, url, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := directHTTP.Do(req)
		if err != nil {
			t.Fatalf("%s %s: %v", method, url, err)
		}
		resp.Body.Close()
		if resp.StatusCode != want {
			t.Fatalf("%s %s status=%d want=%d", method, url, resp.StatusCode, want)
		}
	}
	check(http.MethodGet, "http://"+localAddr+"/capabilities", clientToken, http.StatusOK)
	check(http.MethodPost, "http://"+localAddr+"/mcp", clientToken, http.StatusUnauthorized)
	check(http.MethodGet, "http://"+localAddr+"/admin/status", clientToken, http.StatusUnauthorized)
	check(http.MethodGet, "http://"+localAddr+"/v1/models", clientToken, http.StatusNotFound)
	check(http.MethodGet, "http://"+publicAddr+"/capabilities", clientToken, http.StatusNotFound)
	check(http.MethodGet, "http://"+publicAddr+"/admin/status", localToken, http.StatusNotFound)

	putTunnel := func(body map[string]any, csrf bool, want int) {
		t.Helper()
		raw, _ := json.Marshal(body)
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://"+localAddr+"/ui/api/tunnels/set", bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		if csrf {
			req.Header.Set("X-LRMCP-UI", "1")
		}
		resp, err := studio.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != want {
			t.Fatalf("transport update returned %d, expected %d", resp.StatusCode, want)
		}
	}
	putTunnel(map[string]any{"name": "http", "enabled": false}, false, http.StatusForbidden)
	putTunnel(map[string]any{"name": "http"}, true, http.StatusBadRequest)
	putTunnel(map[string]any{"name": "http", "enabled": false}, true, http.StatusOK)
	setBinding(true, "stopped")
	if status.PID != daemonPID || status.AttachedStdio != 2 || findWire(status.Tunnels, "http").Enabled {
		t.Fatalf("stopping HTTP affected the daemon or failed to change the switch: %+v", status)
	}
	setBinding(false, "stopped")
	putTunnel(map[string]any{"name": "http", "enabled": true}, true, http.StatusOK)
	setBinding(false, "active")
	if status.PID != daemonPID || status.AttachedStdio != 2 || !findWire(status.Tunnels, "http").Enabled {
		t.Fatalf("starting HTTP affected the daemon or failed to change the switch: %+v", status)
	}
	check(http.MethodPost, "http://"+publicAddr+"/mcp", publicToken, http.StatusUnauthorized)
	setBinding(true, "active")
	setBinding(false, "active")
	if w := findWire(status.Tunnels, "http"); w.State != "active" || !w.Enabled || status.AttachedStdio != 2 {
		t.Fatalf("removing the last grant changed transport state: %+v", status)
	}
}

func TestFirstStdioHostsLocalPlaneInProcessWhenAutoSpawnDisabled(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	localAddr := reservePort(t)
	browserAddr := reservePort(t)
	cfg := &config.Config{
		Browser: config.Browser{Listen: browserAddr, Token: strings.Repeat("b", 32)},
		Local:   config.Local{Listen: localAddr, Token: strings.Repeat("l", 32)},
	}

	connect := func(name string) (*mcp.ClientSession, *bytes.Buffer) {
		t.Helper()
		cToPR, cToPW := io.Pipe()
		pToCR, pToCW := io.Pipe()
		var stderr bytes.Buffer
		done := make(chan error, 1)
		go func() {
			err := Run(ctx, cfg, Options{Transport: "stdio", AutoSpawnDaemon: false}, cToPR, pToCW, &stderr)
			_ = pToCW.Close()
			done <- err
		}()
		client := mcp.NewClient(&mcp.Implementation{Name: name, Version: "1"}, nil)
		session, err := client.Connect(ctx, &mcp.IOTransport{Reader: pToCR, Writer: cToPW}, nil)
		if err != nil {
			t.Fatalf("connect %s: %v (stderr=%s)", name, err, stderr.String())
		}
		t.Cleanup(func() {
			_ = session.Close()
			_ = cToPW.Close()
			_ = pToCR.Close()
			select {
			case err := <-done:
				if err != nil {
					t.Errorf("%s error: %v", name, err)
				}
			case <-time.After(3 * time.Second):
				t.Errorf("%s did not exit cleanly", name)
			}
		})
		return session, &stderr
	}

	first, log1 := connect("first")
	if strings.Contains(log1.String(), "attached to running local runtime") {
		t.Fatalf("first stdio unexpectedly attached: %s", log1.String())
	}
	second, log2 := connect("second")
	if !strings.Contains(log2.String(), "attached to running local runtime") {
		t.Fatalf("second stdio did not attach to first: %s", log2.String())
	}
	for idx, s := range []*mcp.ClientSession{first, second} {
		res, err := s.CallTool(ctx, &mcp.CallToolParams{Name: "run", Arguments: map[string]any{
			"title": "Check shared browser bridge",
			"code":  "return await browser.status();",
		}})
		if err != nil || res.IsError {
			t.Fatalf("session %d browser.status failed: %v %+v", idx+1, err, res)
		}
		raw, _ := json.Marshal(res.Content)
		if !strings.Contains(string(raw), browserAddr) || strings.Contains(string(raw), "unavailable") {
			t.Fatalf("session %d did not share browser bridge: %s", idx+1, raw)
		}
	}
}
