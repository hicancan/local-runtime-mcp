//go:build windows

package connection

import (
	"context"
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

func configureDetached(cmd *exec.Cmd) {
	// Per Win32 CreateProcessW, CREATE_NO_WINDOW is ignored when combined with
	// DETACHED_PROCESS; using CREATE_NEW_PROCESS_GROUP | CREATE_NO_WINDOW keeps
	// the detached daemon completely windowless without console flashes.
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: windows.CREATE_NEW_PROCESS_GROUP | windows.CREATE_NO_WINDOW,
		HideWindow:    true,
	}
}

// WaitExit returns once process pid no longer exists. A daemon is gone only when
// its process is: it still holds the audit database after its port stops answering.
func WaitExit(ctx context.Context, pid int) error {
	if pid <= 0 {
		return nil
	}
	handle, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		return nil // already gone
	}
	defer windows.CloseHandle(handle)
	for {
		event, err := windows.WaitForSingleObject(handle, 20)
		if err != nil || event == windows.WAIT_OBJECT_0 {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}
}
