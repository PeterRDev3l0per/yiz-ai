package guard

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// python is the name of the official installer; python3 opens the store.
const python = "python"

// shell finds the one that comes with Git, which is in the PATH of its hooks
// but not in the one of PowerShell.
func shell() string {
	if found, err := exec.LookPath("sh"); err == nil {
		return found
	}
	if out, err := exec.Command("git", "--exec-path").Output(); err == nil {
		for dir := filepath.FromSlash(strings.TrimSpace(string(out))); dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
			found := filepath.Join(dir, "bin", "sh.exe")
			if _, err := os.Stat(found); err == nil {
				return found
			}
		}
	}
	return "sh"
}
