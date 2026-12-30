package app

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PeterRDev3l0per/yiz-ai/internal/backup"
	"github.com/PeterRDev3l0per/yiz-ai/internal/state"
	"github.com/PeterRDev3l0per/yiz-ai/internal/system"
)

func TestRunArgsRejectsInvalidIsolationVariablesBeforeDetection(t *testing.T) {
	for _, tc := range []struct {
		name  string
		env   string
		value string
	}{
		{"relative YIZ_AI_HOME", state.HomeEnv, "relative/state"},

		{"missing YIZ_AI_BRAIN_BIN", system.BrainBinEnv, filepath.Join(t.TempDir(), "yiz-brain")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setupMockHome(t, t.TempDir())
			t.Setenv(tc.env, tc.value)
			oldDetect, oldEnsure := detectSystem, ensureCurrentOSSupported
			t.Cleanup(func() { detectSystem, ensureCurrentOSSupported = oldDetect, oldEnsure })
			ensureCurrentOSSupported = func() error { return nil }
			detectSystem = func(context.Context) (system.DetectionResult, error) {
				t.Fatal("system detection ran despite an invalid isolation variable")
				return system.DetectionResult{}, nil
			}

			err := RunArgs([]string{"install", "--agent", "pi", "--dry-run"}, &bytes.Buffer{})
			if err == nil || !strings.Contains(err.Error(), tc.env) {
				t.Fatalf("RunArgs() error = %v, want an error naming %s", err, tc.env)
			}
		})
	}
}

func TestBackupRootFollowsYizAIHome(t *testing.T) {
	home := t.TempDir()
	setupMockHome(t, home)
	restore := backup.BackupRootFn
	t.Cleanup(func() { backup.BackupRootFn = restore })

	t.Setenv(state.HomeEnv, "")
	applyStateHome()
	if got, err := backup.BackupRootFn(); err != nil || got != filepath.Join(home, ".yiz-ai", "backups") {
		t.Fatalf("default BackupRootFn() = %q, %v", got, err)
	}

	override := filepath.Join(t.TempDir(), "yiz-ai")
	t.Setenv(state.HomeEnv, override)
	applyStateHome()
	if got, err := backup.BackupRootFn(); err != nil || got != filepath.Join(override, "backups") {
		t.Fatalf("BackupRootFn() with %s = %q, %v", state.HomeEnv, got, err)
	}
}
