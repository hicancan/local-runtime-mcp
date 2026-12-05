package browser

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// DiscoveredBrowser describes one browser exposing its remote debugging port.
type DiscoveredBrowser struct {
	ID          string
	Label       string
	WSURL       string
	HTTPURL     string
	Fingerprint string
	Source      string
	UserDataDir string // owner of DevToolsActivePort and Local State; empty for configured endpoints
}

// browserInstall is one Chromium install this platform knows by its user-data-dir:
// where its profiles live, whether or not it is running or exposes a port.
type browserInstall struct {
	id          string
	label       string
	userDataDir string
	executables []string // absolute paths, or bare names resolved on PATH
}

func knownInstalls() []browserInstall {
	switch runtime.GOOS {
	case "windows":
		local := os.Getenv("LOCALAPPDATA")
		if local == "" {
			return nil
		}
		programs := []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"), local}
		exes := func(rel ...string) []string {
			var out []string
			for _, root := range programs {
				if root != "" {
					out = append(out, filepath.Join(append([]string{root}, rel...)...))
				}
			}
			return out
		}
		return []browserInstall{
			{id: "edge", label: "Microsoft Edge", userDataDir: filepath.Join(local, "Microsoft", "Edge", "User Data"), executables: exes("Microsoft", "Edge", "Application", "msedge.exe")},
			{id: "chrome", label: "Google Chrome", userDataDir: filepath.Join(local, "Google", "Chrome", "User Data"), executables: exes("Google", "Chrome", "Application", "chrome.exe")},
			{id: "edge-beta", label: "Microsoft Edge Beta", userDataDir: filepath.Join(local, "Microsoft", "Edge Beta", "User Data"), executables: exes("Microsoft", "Edge Beta", "Application", "msedge.exe")},
			{id: "edge-dev", label: "Microsoft Edge Dev", userDataDir: filepath.Join(local, "Microsoft", "Edge Dev", "User Data"), executables: exes("Microsoft", "Edge Dev", "Application", "msedge.exe")},
			{id: "chrome-canary", label: "Google Chrome Canary", userDataDir: filepath.Join(local, "Google", "Chrome SxS", "User Data"), executables: exes("Google", "Chrome SxS", "Application", "chrome.exe")},
			{id: "brave", label: "Brave", userDataDir: filepath.Join(local, "BraveSoftware", "Brave-Browser", "User Data"), executables: exes("BraveSoftware", "Brave-Browser", "Application", "brave.exe")},
		}
	case "darwin":
		home, _ := os.UserHomeDir()
		if home == "" {
			return nil
		}
		base := filepath.Join(home, "Library", "Application Support")
		return []browserInstall{
			{id: "chrome", label: "Google Chrome", userDataDir: filepath.Join(base, "Google", "Chrome"), executables: []string{"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"}},
			{id: "edge", label: "Microsoft Edge", userDataDir: filepath.Join(base, "Microsoft Edge"), executables: []string{"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge"}},
			{id: "chrome-canary", label: "Google Chrome Canary", userDataDir: filepath.Join(base, "Google", "Chrome Canary"), executables: []string{"/Applications/Google Chrome Canary.app/Contents/MacOS/Google Chrome Canary"}},
			{id: "brave", label: "Brave", userDataDir: filepath.Join(base, "BraveSoftware", "Brave-Browser"), executables: []string{"/Applications/Brave Browser.app/Contents/MacOS/Brave Browser"}},
		}
	default:
		home, _ := os.UserHomeDir()
		if home == "" {
			return nil
		}
		base := filepath.Join(home, ".config")
		return []browserInstall{
			{id: "chrome", label: "Google Chrome", userDataDir: filepath.Join(base, "google-chrome"), executables: []string{"google-chrome", "google-chrome-stable"}},
			{id: "chromium", label: "Chromium", userDataDir: filepath.Join(base, "chromium"), executables: []string{"chromium", "chromium-browser"}},
			{id: "edge", label: "Microsoft Edge", userDataDir: filepath.Join(base, "microsoft-edge"), executables: []string{"microsoft-edge", "microsoft-edge-stable"}},
			{id: "brave", label: "Brave", userDataDir: filepath.Join(base, "BraveSoftware", "Brave-Browser"), executables: []string{"brave-browser"}},
		}
	}
}

func readDevToolsActivePort(path string) (string, string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", "", err
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) < 2 {
		return "", "", errors.New("DevToolsActivePort has fewer than two lines")
	}
	portStr := strings.TrimSpace(lines[0])
	wsPath := strings.TrimSpace(lines[1])
	port, err := strconv.Atoi(portStr)
	if err != nil || port < 1 || port > 65535 {
		return "", "", fmt.Errorf("invalid DevToolsActivePort port %q", portStr)
	}
	if !strings.HasPrefix(wsPath, "/") {
		return "", "", fmt.Errorf("invalid DevToolsActivePort path %q", wsPath)
	}
	wsURL := fmt.Sprintf("ws://127.0.0.1:%d%s", port, wsPath)
	return wsURL, portStr + ":" + wsPath, nil
}

// DiscoverBrowsers locates the remote debugging ports: configured endpoints and the
// DevToolsActivePort of every known install. Owner profiles never need them for
// ordinary work (that goes through the extension); the port serves what only the
// browser root can do, and the sandbox.
func DiscoverBrowsers(explicit []string, disableAuto bool) []DiscoveredBrowser {
	var out []DiscoveredBrowser
	seen := map[string]bool{}

	for i, raw := range explicit {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		id := fmt.Sprintf("cdp-%d", i+1)
		label := "Configured CDP"
		if u, err := url.Parse(raw); err == nil && u.Host != "" {
			label = "CDP " + u.Host
		}
		item := DiscoveredBrowser{
			ID:          id,
			Label:       label,
			Fingerprint: raw,
			Source:      "config",
		}
		if strings.HasPrefix(raw, "ws://") || strings.HasPrefix(raw, "wss://") {
			item.WSURL = raw
		} else {
			item.HTTPURL = strings.TrimRight(raw, "/")
		}
		if !seen[item.Fingerprint] {
			seen[item.Fingerprint] = true
			out = append(out, item)
		}
	}

	if disableAuto {
		return out
	}

	for _, install := range knownInstalls() {
		path := filepath.Join(install.userDataDir, "DevToolsActivePort")
		wsURL, fp, err := readDevToolsActivePort(path)
		if err != nil || seen[fp] {
			continue
		}
		seen[fp] = true
		out = append(out, DiscoveredBrowser{
			ID:          install.id,
			Label:       install.label,
			WSURL:       wsURL,
			Fingerprint: fp,
			Source:      path,
			UserDataDir: install.userDataDir,
		})
	}
	return out
}

func resolveHTTPCDPURL(ctx context.Context, httpBase string) (string, string, error) {
	reqCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, strings.TrimRight(httpBase, "/")+"/json/version", nil)
	if err != nil {
		return "", "", err
	}
	client := &http.Client{Transport: &http.Transport{Proxy: nil}}
	resp, err := client.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("CDP /json/version returned HTTP %d", resp.StatusCode)
	}
	var payload struct {
		Browser              string `json:"Browser"`
		WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return "", "", err
	}
	if payload.WebSocketDebuggerURL == "" {
		return "", "", errors.New("CDP /json/version omitted webSocketDebuggerUrl")
	}
	return payload.WebSocketDebuggerURL, payload.Browser, nil
}
