//go:build windows

package panel

import (
	"errors"
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

func pidAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(handle)
	var code uint32
	return windows.GetExitCodeProcess(handle, &code) == nil && code == 259 // STILL_ACTIVE
}

// startDetached lets the panel outlive the terminal that started it. The panel
// gets a console without a window, which the programs it runs share: without
// any, Windows opens a visible one for each of them.
//
// Some programs close everything that a command started once it ends. Leaving
// their job avoids it; when they forbid that, the panel starts anyway and the
// answer says that it is tied to them.
func startDetached(command func() *exec.Cmd) (tied bool, err error) {
	start := func(flags uint32) error {
		cmd := command()
		cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_PROCESS_GROUP | windows.CREATE_NO_WINDOW | flags}
		if err := cmd.Start(); err != nil {
			return err
		}
		return cmd.Process.Release()
	}
	err = start(windows.CREATE_BREAKAWAY_FROM_JOB)
	if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		return true, start(0)
	}
	return false, err
}
