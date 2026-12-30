// Package brain connects the agents to yiz-brain, the memory engine of yiz-ai.
// yiz-brain is built and installed from the same clone as yiz-ai; nothing here
// downloads or builds it.
package brain

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/PeterRDev3l0per/yiz-ai/internal/system"
)

// BinaryName is the yiz-brain command.
const BinaryName = "yiz-brain"

var (
	// BrainLookPath resolves yiz-brain on PATH. Tests replace it.
	BrainLookPath = exec.LookPath
	// executablePath locates the running yiz-ai binary.
	executablePath     = os.Executable
	execCommandContext = exec.CommandContext
)

// SetLookPathForTest replaces BrainLookPath for the duration of a test. A
// non-empty errMsg also hides a yiz-brain next to the running binary.
func SetLookPathForTest(t interface {
	Helper()
	Cleanup(func())
}, result, errMsg string) {
	t.Helper()
	origLook, origExecutable := BrainLookPath, executablePath
	BrainLookPath = func(string) (string, error) {
		if errMsg != "" {
			return "", fmt.Errorf("%s", errMsg)
		}
		return result, nil
	}
	if errMsg != "" {
		executablePath = func() (string, error) { return "", fmt.Errorf("%s", errMsg) }
	}
	t.Cleanup(func() { BrainLookPath, executablePath = origLook, origExecutable })
}

// CallerBinary returns the caller-supplied yiz-brain executable named by
// system.BrainBinEnv. Only an absolute value counts; ValidateCallerBinary
// rejects anything else at startup.
func CallerBinary() (string, bool) {
	bin := os.Getenv(system.BrainBinEnv)
	if bin == "" || !filepath.IsAbs(bin) {
		return "", false
	}
	return filepath.Clean(bin), true
}

// ValidateCallerBinary checks that system.BrainBinEnv, when set, names an
// absolute path to an existing executable file.
func ValidateCallerBinary() error {
	bin := os.Getenv(system.BrainBinEnv)
	if bin == "" {
		return nil
	}
	if !filepath.IsAbs(bin) {
		return fmt.Errorf("%s must be an absolute path, got %q", system.BrainBinEnv, bin)
	}
	info, err := os.Stat(bin)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("%s=%s: file is missing", system.BrainBinEnv, bin)
		}
		return fmt.Errorf("%s=%s: %w", system.BrainBinEnv, bin, err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s=%s: not a regular file", system.BrainBinEnv, bin)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm()&0o111 == 0 {
		return fmt.Errorf("%s=%s: file is not executable", system.BrainBinEnv, bin)
	}
	return nil
}

// besideRunningBinary returns the yiz-brain installed next to yiz-ai.
func besideRunningBinary() (string, bool) {
	self, err := executablePath()
	if err != nil {
		return "", false
	}
	name := BinaryName
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	path := filepath.Join(filepath.Dir(self), name)
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return "", false
	}
	if runtime.GOOS != "windows" && info.Mode().Perm()&0o111 == 0 {
		return "", false
	}
	return path, true
}

// Find returns the yiz-brain executable: the one named by system.BrainBinEnv,
// else the one on PATH, else the one next to the running yiz-ai.
func Find() (string, bool) {
	if bin, ok := CallerBinary(); ok {
		return bin, true
	}
	if path, err := BrainLookPath(BinaryName); err == nil && path != "" {
		return path, true
	}
	return besideRunningBinary()
}

// ConfigCommand is the command written into the agents' MCP entries: the bare
// name when PATH resolves it, and an absolute path otherwise.
func ConfigCommand() string {
	if bin, ok := CallerBinary(); ok {
		return bin
	}
	if path, err := BrainLookPath(BinaryName); err == nil && path != "" {
		return BinaryName
	}
	if path, ok := besideRunningBinary(); ok {
		return path
	}
	return BinaryName
}

// Require proves yiz-brain can be used before anything is written.
func Require() error {
	if err := ValidateCallerBinary(); err != nil {
		return err
	}
	if bin, ok := CallerBinary(); ok {
		if _, err := VerifyVersionCommand(bin); err != nil {
			return fmt.Errorf("%s=%s does not run: %w", system.BrainBinEnv, bin, err)
		}
		return nil
	}
	return VerifyInstalled()
}

// VerifyInstalled reports whether yiz-brain can be found.
func VerifyInstalled() error {
	if _, ok := CallerBinary(); ok {
		return ValidateCallerBinary()
	}
	if _, ok := Find(); !ok {
		return fmt.Errorf("no se encontró %s ni en el PATH ni junto a yiz-ai; ejecuta ./scripts/install.sh desde el clon de yiz-ai y vuelve a intentarlo", BinaryName)
	}
	return nil
}

var runVersionCommand = func(ctx context.Context, command string) ([]byte, error) {
	cmd := execCommandContext(ctx, command, "version")
	cmd.Stdin = nil
	return cmd.Output()
}

// VerifyVersion runs "yiz-brain version" and returns the trimmed output.
func VerifyVersion() (string, error) {
	bin, ok := Find()
	if !ok {
		bin = BinaryName
	}
	return VerifyVersionCommand(bin)
}

// VerifyVersionCommand is like VerifyVersion for the provided command path.
func VerifyVersionCommand(command string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), versionProbeTimeout)
	defer cancel()

	out, err := runVersionCommand(ctx, command)
	if err != nil {
		return "", fmt.Errorf("%s version command failed: %w", BinaryName, err)
	}
	version := strings.TrimSpace(string(out))
	if version == "" {
		return "", fmt.Errorf("%s version returned empty output", BinaryName)
	}
	return version, nil
}
