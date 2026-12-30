package dirlink

import (
	"fmt"
	"os/exec"
	"strings"
	"syscall"
)

// Junction links a folder without the right to create symbolic links.
func Junction(source, path string) error {
	cmd := exec.Command("cmd.exe")
	// cmd reads its line by itself, so it is written as it expects it. A name
	// cannot hold a quote in Windows.
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `cmd.exe /d /s /c "mklink /J "` + path + `" "` + source + `""`, HideWindow: true}
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("enlazar %s: %w: %s", path, err, strings.TrimSpace(string(out)))
	}
	return nil
}
