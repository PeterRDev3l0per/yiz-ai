package brain

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/PeterRDev3l0per/yiz-ai/internal/system"
)

func TestValidateCallerBinary(t *testing.T) {
	dir := t.TempDir()
	executable := filepath.Join(dir, "yiz-brain")
	if err := os.WriteFile(executable, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	plain := filepath.Join(dir, "plain")
	if err := os.WriteFile(plain, []byte("data"), 0o644); err != nil {
		t.Fatal(err)
	}

	for _, tt := range []struct {
		name    string
		value   string
		wantErr string
		posix   bool
	}{
		{name: "unset", value: ""},
		{name: "absolute executable", value: executable},
		{name: "relative path", value: "bin/yiz-brain", wantErr: "absolute"},
		{name: "missing file", value: filepath.Join(dir, "missing"), wantErr: "missing"},
		{name: "directory", value: dir, wantErr: "not a regular file"},
		{name: "not executable", value: plain, wantErr: "not executable", posix: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if tt.posix && runtime.GOOS == "windows" {
				t.Skip("Windows has no executable bit")
			}
			t.Setenv(system.BrainBinEnv, tt.value)
			err := ValidateCallerBinary()
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("ValidateCallerBinary() = %v, want nil", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), system.BrainBinEnv) || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("ValidateCallerBinary() = %v, want an error naming %s and %q", err, system.BrainBinEnv, tt.wantErr)
			}
		})
	}
}

func TestCallerBinaryReplacesPathLookups(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "yiz-brain")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	SetLookPathForTest(t, "", "yiz-brain not on PATH")

	t.Setenv(system.BrainBinEnv, "")
	if err := VerifyInstalled(); err == nil {
		t.Fatal("VerifyInstalled() without yiz-brain on PATH = nil, want the existing PATH error")
	}

	t.Setenv(system.BrainBinEnv, bin)
	if err := VerifyInstalled(); err != nil {
		t.Fatalf("VerifyInstalled() with %s = %v", system.BrainBinEnv, err)
	}
	if cmd := ConfigCommand(); cmd != bin {
		t.Fatalf("ConfigCommand() = %q, want %q", cmd, bin)
	}
}
