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

// DiscoveredBrowser describes one local Chromium browser exposing browser-level CDP.
type DiscoveredBrowser struct {
	ID          string
	Label       string
	WSURL       string
	HTTPURL     string
	Fingerprint string
	Source      string
	UserDataDir string   // owner of DevToolsActivePort and Local State; empty for configured endpoints
	Executables []string // absolute paths, or bare names resolved on PATH
}

type activePortCandidate struct {
	id          string
	label       string
	path        string
	executables []string
}

func defaultActivePortCandidates() []activePortCandidate {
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
		return []activePortCandidate{
			{id: "edge", label: "Microsoft Edge", path: filepath.Join(local, "Microsoft", "Edge", "User Data", "DevToolsActivePort"), executables: exes("Microsoft", "Edge", "Application", "msedge.exe")},
			{id: "chrome", label: "Google Chrome", path: filepath.Join(local, "Google", "Chrome", "User Data", "DevToolsActivePort"), executables: exes("Google", "Chrome", "Application", "chrome.exe")},
			{id: "edge-beta", label: "Microsoft Edge Beta", path: filepath.Join(local, "Microsoft", "Edge Beta", "User Data", "DevToolsActivePort"), executables: exes("Microsoft", "Edge Beta", "Application", "msedge.exe")},
			{id: "edge-dev", label: "Microsoft Edge Dev", path: filepath.Join(local, "Microsoft", "Edge Dev", "User Data", "DevToolsActivePort"), executables: exes("Microsoft", "Edge Dev", "Application", "msedge.exe")},
			{id: "chrome-canary", label: "Google Chrome Canary", path: filepath.Join(local, "Google", "Chrome SxS", "User Data", "DevToolsActivePort"), executables: exes("Google", "Chrome SxS", "Application", "chrome.exe")},
			{id: "brave", label: "Brave", path: filepath.Join(local, "BraveSoftware", "Brave-Browser", "User Data", "DevToolsActivePort"), executables: exes("BraveSoftware", "Brave-Browser", "Application", "brave.exe")},
		}
	case "darwin":
		home, _ := os.UserHomeDir()
		if home == "" {
			return nil
		}
		base := filepath.Join(home, "Library", "Application Support")
		return []activePortCandidate{
			{id: "chrome", label: "Google Chrome", path: filepath.Join(base, "Google", "Chrome", "DevToolsActivePort"), executables: []string{"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"}},
			{id: "edge", label: "Microsoft Edge", path: filepath.Join(base, "Microsoft Edge", "DevToolsActivePort"), executables: []string{"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge"}},
			{id: "chrome-canary", label: "Google Chrome Canary", path: filepath.Join(base, "Google", "Chrome Canary", "DevToolsActivePort"), executables: []string{"/Applications/Google Chrome Canary.app/Contents/MacOS/Google Chrome Canary"}},
			{id: "brave", label: "Brave", path: filepath.Join(base, "BraveSoftware", "Brave-Browser", "DevToolsActivePort"), executables: []string{"/Applications/Brave Browser.app/Contents/MacOS/Brave Browser"}},
		}
	default:
		home, _ := os.UserHomeDir()
		if home == "" {
			return nil
		}
		base := filepath.Join(home, ".config")
		return []activePortCandidate{
			{id: "chrome", label: "Google Chrome", path: filepath.Join(base, "google-chrome", "DevToolsActivePort"), executables: []string{"google-chrome", "google-chrome-stable"}},
			{id: "chromium", label: "Chromium", path: filepath.Join(base, "chromium", "DevToolsActivePort"), executables: []string{"chromium", "chromium-browser"}},
			{id: "edge", label: "Microsoft Edge", path: filepath.Join(base, "microsoft-edge", "DevToolsActivePort"), executables: []string{"microsoft-edge", "microsoft-edge-stable"}},
			{id: "brave", label: "Brave", path: filepath.Join(base, "BraveSoftware", "Brave-Browser", "DevToolsActivePort"), executables: []string{"brave-browser"}},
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

// DiscoverBrowsers locates local Chromium instances exposing browser-level CDP
// via DevToolsActivePort files and any explicitly configured endpoints.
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

	for _, cand := range defaultActivePortCandidates() {
		wsURL, fp, err := readDevToolsActivePort(cand.path)
		if err != nil || seen[fp] {
			continue
		}
		seen[fp] = true
		out = append(out, DiscoveredBrowser{
			ID:          cand.id,
			Label:       cand.label,
			WSURL:       wsURL,
			Fingerprint: fp,
			Source:      cand.path,
			UserDataDir: filepath.Dir(cand.path),
			Executables: cand.executables,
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
