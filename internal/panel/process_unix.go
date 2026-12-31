//go:build !windows

package panel

import (
	"errors"
	"os/exec"
	"syscall"
)

func pidAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}

// startDetached lets the panel outlive the terminal that started it.
func startDetached(command func() *exec.Cmd) (tied bool, err error) {
	cmd := command()
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return false, err
	}
	return false, cmd.Process.Release()
}
