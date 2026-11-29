package runtimehost

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hicancan/local-runtime-mcp/internal/config"
)

func TestLoadWorkflowRegistryInitializesOnlyTheDefaultLibrary(t *testing.T) {
	folder := t.TempDir()
	cfg := config.Default()
	cfg.Path = filepath.Join(folder, config.FileName)
	cfg.Workflows.Directory = filepath.Join(folder, "workflows")
	loaded, err := loadWorkflowRegistry(cfg, nil)
	if err != nil || len(loaded.List()) != 0 {
		t.Fatalf("expected a fresh workflow library: %v", err)
	}
	if _, err := os.Stat(cfg.Workflows.Directory); err != nil {
		t.Fatalf("default workflow library: %v", err)
	}
	if err := os.Remove(cfg.Workflows.Directory); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfg.Workflows.Directory, []byte("existing configuration mistake"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadWorkflowRegistry(cfg, nil); err == nil || !strings.Contains(err.Error(), "not a directory") {
		t.Fatalf("an existing file at the default directory must be reported: %v", err)
	}
	cfg.Workflows.Directory = filepath.Join(folder, "custom")
	if _, err := loadWorkflowRegistry(cfg, nil); err == nil || !os.IsNotExist(err) && !strings.Contains(err.Error(), cfg.Workflows.Directory) {
		t.Fatalf("a missing custom library path must be reported: %v", err)
	}
}
