//go:build windows

package brain

import (
	"context"
	"errors"
	"os/exec"
	"testing"
	"time"
)

func TestProbeStdio_MissingRelativeWindowsExecutableIsNotInstalled(t *testing.T) {
	orig := stdioHandshakeFn
	stdioHandshakeFn = func(context.Context, time.Duration, string, ...string) error { return exec.ErrNotFound }
	t.Cleanup(func() { stdioHandshakeFn = orig })

	err := ProbeStdio(context.Background(), 0, "yiz-brain.exe", "mcp", "--tools=agent")
	if !errors.Is(err, ErrNotInstalled) {
		t.Fatalf("ProbeStdio() error = %v, want ErrNotInstalled for missing relative yiz-brain.exe", err)
	}
}
