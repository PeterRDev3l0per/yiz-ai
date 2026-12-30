package brain

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/PeterRDev3l0per/yiz-ai/internal/system"
)

func TestVerifyInstalled(t *testing.T) {
	SetLookPathForTest(t, "/opt/homebrew/bin/yiz-brain", "")
	if err := VerifyInstalled(); err != nil {
		t.Fatalf("VerifyInstalled() error = %v", err)
	}

	SetLookPathForTest(t, "", "missing")
	if err := VerifyInstalled(); err == nil {
		t.Fatalf("VerifyInstalled() expected missing binary error")
	}
}

// A yiz-brain installed next to yiz-ai is used when PATH does not list it.
func TestFindFallsBackToTheBinaryBesideYizAI(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX executable bits")
	}
	t.Setenv(system.BrainBinEnv, "")
	dir := t.TempDir()
	bin := filepath.Join(dir, "yiz-brain")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	SetLookPathForTest(t, "", "")
	executablePath = func() (string, error) { return filepath.Join(dir, "yiz-ai"), nil }

	if got, ok := Find(); !ok || got != bin {
		t.Fatalf("Find() = %q, %v; want %q", got, ok, bin)
	}
	if got := ConfigCommand(); got != bin {
		t.Fatalf("ConfigCommand() = %q, want the absolute path %q", got, bin)
	}
	if err := VerifyInstalled(); err != nil {
		t.Fatalf("VerifyInstalled() error = %v", err)
	}
}

func TestVerifyVersionCommandUsesTimeoutAndProvidedBinary(t *testing.T) {
	original := runVersionCommand
	t.Cleanup(func() { runVersionCommand = original })

	var gotCommand string
	var sawDeadline bool
	runVersionCommand = func(ctx context.Context, command string) ([]byte, error) {
		gotCommand = command
		_, sawDeadline = ctx.Deadline()
		return []byte("yiz-brain 1.18.0\n"), nil
	}

	version, err := VerifyVersionCommand("/tmp/beta/yiz-brain")
	if err != nil {
		t.Fatalf("VerifyVersionCommand() error = %v", err)
	}
	if version != "yiz-brain 1.18.0" {
		t.Fatalf("version = %q, want trimmed output", version)
	}
	if gotCommand != "/tmp/beta/yiz-brain" {
		t.Fatalf("command = %q, want provided binary", gotCommand)
	}
	if !sawDeadline {
		t.Fatal("VerifyVersionCommand() context had no deadline")
	}
}

func TestVerifyVersionCommandFallsBackOnTimeoutError(t *testing.T) {
	original := runVersionCommand
	t.Cleanup(func() { runVersionCommand = original })

	runVersionCommand = func(ctx context.Context, _ string) ([]byte, error) {
		if _, ok := ctx.Deadline(); !ok {
			t.Fatal("VerifyVersionCommand() context had no deadline")
		}
		return nil, context.DeadlineExceeded
	}

	_, err := VerifyVersionCommand("/tmp/hung/yiz-brain")
	if err == nil {
		t.Fatal("VerifyVersionCommand() error = nil, want timeout error")
	}
	if !strings.Contains(err.Error(), "yiz-brain version command failed") {
		t.Fatalf("VerifyVersionCommand() error = %v, want wrapped version command failure", err)
	}
}
