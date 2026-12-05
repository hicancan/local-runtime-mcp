//go:build !windows

package connection

import (
	"context"
	"errors"
	"os/exec"
	"syscall"
	"time"
)

func configureDetached(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Setsid: true,
	}
}

// WaitExit returns once process pid no longer exists. A daemon is gone only when
// its process is: it still holds the audit database after its port stops answering.
func WaitExit(ctx context.Context, pid int) error {
	if pid <= 0 {
		return nil
	}
	for {
		if err := syscall.Kill(pid, 0); errors.Is(err, syscall.ESRCH) {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(20 * time.Millisecond):
		}
	}
}
