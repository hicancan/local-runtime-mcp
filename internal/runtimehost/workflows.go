package runtimehost

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/hicancan/local-runtime-mcp/internal/capability"
	"github.com/hicancan/local-runtime-mcp/internal/config"
)

func loadWorkflowRegistry(cfg *config.Config, browser capability.Browser) (*capability.Registry, error) {
	dir := cfg.Workflows.Directory
	if cfg.Path != "" && dir != "" {
		adjacent := filepath.Join(filepath.Dir(cfg.Path), config.DefaultWorkflowDirectory)
		if relative, err := filepath.Rel(adjacent, dir); err == nil && relative == "." {
			if err := os.Mkdir(dir, 0o755); err != nil && !errors.Is(err, os.ErrExist) {
				return nil, fmt.Errorf("create default workflow directory: %w", err)
			}
		}
	}
	return capability.Load(dir, browser)
}
