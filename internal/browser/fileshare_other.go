//go:build !windows

package browser

import "os"

func readShared(path string) ([]byte, error) { return os.ReadFile(path) }
