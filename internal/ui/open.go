package ui

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// openLocalPath launches the OS file explorer or default editor for an existing local path.
// Only called from local-loopback owner Studio requests (127.0.0.1:9317).
func openLocalPath(raw string, reveal bool) error {
	p := strings.TrimSpace(raw)
	if p == "" {
		return errors.New("path is required")
	}
	clean := filepath.Clean(p)
	if !filepath.IsAbs(clean) {
		return errors.New("path must be absolute")
	}
	info, err := os.Stat(clean)
	if err != nil {
		// Fall back to existing parent directory if the specific file was moved/deleted.
		parent := filepath.Dir(clean)
		if pInfo, pErr := os.Stat(parent); pErr == nil && pInfo.IsDir() {
			clean = parent
			info = pInfo
			reveal = false
		} else {
			return err
		}
	}

	switch runtime.GOOS {
	case "windows":
		if info.IsDir() {
			return exec.Command("explorer.exe", clean).Start()
		}
		if reveal {
			return exec.Command("explorer.exe", "/select,"+clean).Start()
		}
		return exec.Command("cmd", "/c", "start", "", clean).Start()
	case "darwin":
		if reveal && !info.IsDir() {
			return exec.Command("open", "-R", clean).Start()
		}
		return exec.Command("open", clean).Start()
	default:
		target := clean
		if reveal && !info.IsDir() {
			target = filepath.Dir(clean)
		}
		return exec.Command("xdg-open", target).Start()
	}
}
