//go:build windows

package tui

import (
	"fmt"
	"os"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/testsupport/windowsrunner"
)

// The test process must look like an ordinary Windows account:
//   - windowsrunner owns new objects by the user SID and expands the 8.3 temp
//     alias;
//   - LOCALAPPDATA points at a private temp folder so no test reads or writes
//     the runner profile.
func TestMain(m *testing.M) {
	windowsrunner.Prepare("tui")
	local, err := os.MkdirTemp("", "gentle-ai-tui-localappdata-")
	if err != nil {
		fmt.Fprintf(os.Stderr, "tui tests: cannot create a private LOCALAPPDATA: %v\n", err)
		os.Exit(1)
	}
	if err := os.Setenv("LOCALAPPDATA", local); err != nil {
		fmt.Fprintf(os.Stderr, "tui tests: cannot set LOCALAPPDATA: %v\n", err)
		os.Exit(1)
	}
	code := m.Run()
	_ = os.RemoveAll(local)
	os.Exit(code)
}
