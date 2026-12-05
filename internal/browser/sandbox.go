package browser

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"
)

type sandboxProcess struct {
	cmd    *exec.Cmd
	disc   DiscoveredBrowser
	exited chan struct{}
}

// ensureSandbox starts the agent-owned headless browser on first use. It has its own
// user-data-dir, so it never sees the owner's logins, and as a headless browser it
// renders every page at full rate: nothing can hide or occlude it.
func (b *Bridge) ensureSandbox(ctx context.Context) error {
	b.sandboxMu.Lock()
	defer b.sandboxMu.Unlock()
	b.mu.Lock()
	running := b.sandbox
	b.mu.Unlock()
	if running != nil {
		select {
		case <-running.exited:
		default:
			return nil
		}
	}
	exe := ""
	for _, cand := range defaultActivePortCandidates() {
		if cand.id == "edge" || cand.id == "chrome" || cand.id == "chromium" {
			if exe = firstExecutable(cand.executables); exe != "" {
				break
			}
		}
	}
	if exe == "" {
		return errors.New("sandbox needs Microsoft Edge, Google Chrome or Chromium installed")
	}
	dir := filepath.Join(os.TempDir(), "lrmcp-browser-sandbox")
	if b.stateDir != "" {
		dir = filepath.Join(b.stateDir, "browser-sandbox")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create sandbox profile: %w", err)
	}
	portFile := filepath.Join(dir, "DevToolsActivePort")
	_ = os.Remove(portFile)
	args := []string{
		"--headless=new", "--remote-debugging-port=0", "--user-data-dir=" + dir,
		"--no-first-run", "--no-default-browser-check", "--window-size=1280,800",
		"--enable-unsafe-webgpu", "--ignore-gpu-blocklist",
		"--disable-background-timer-throttling", "--disable-backgrounding-occluded-windows", "--disable-renderer-backgrounding",
	}
	if runtime.GOOS == "windows" {
		args = append(args, "--use-angle=d3d11")
	}
	cmd := exec.Command(exe, append(args, "about:blank")...)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start sandbox browser: %w", err)
	}
	proc := &sandboxProcess{cmd: cmd, exited: make(chan struct{})}
	go func() { _ = cmd.Wait(); close(proc.exited) }()
	deadline := time.NewTimer(20 * time.Second)
	defer deadline.Stop()
	tick := time.NewTicker(40 * time.Millisecond)
	defer tick.Stop()
	for {
		if wsURL, fp, err := readDevToolsActivePort(portFile); err == nil {
			proc.disc = DiscoveredBrowser{ID: SandboxProfile, Label: "lrmcp sandbox (headless)", WSURL: wsURL, Fingerprint: fp, Source: portFile, UserDataDir: dir}
			break
		}
		select {
		case <-ctx.Done():
			_ = cmd.Process.Kill()
			return ctx.Err()
		case <-proc.exited:
			return fmt.Errorf("sandbox browser %s exited before it was ready", exe)
		case <-deadline.C:
			_ = cmd.Process.Kill()
			return fmt.Errorf("sandbox browser %s did not expose DevTools within 20s", exe)
		case <-tick.C:
		}
	}
	b.mu.Lock()
	b.sandbox = proc
	b.mu.Unlock()
	b.refreshDiscovered(true)
	return nil
}

func (b *Bridge) stopSandbox() {
	b.mu.Lock()
	proc := b.sandbox
	b.sandbox = nil
	b.mu.Unlock()
	if proc != nil && proc.cmd.Process != nil {
		_ = proc.cmd.Process.Kill()
		<-proc.exited
	}
}
