package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PeterRDev3l0per/yiz-ai/brain/internal/store"
)

func TestCmdImportEngram(t *testing.T) {
	source := testConfig(t)
	mustSeedObservation(t, source, "s1", "proj", "decision", "from engram", "content", "project")
	s, err := store.New(source)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	// The default source is ~/.engram.
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	engram := filepath.Join(home, ".engram")
	if err := os.MkdirAll(engram, 0o700); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(source.DataDir, "yiz-brain.db"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(engram, "engram.db"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := testConfig(t)

	for _, tc := range []struct {
		args []string
		want []string
	}{
		{[]string{"--dry-run"}, []string{"Simulación", "Sesiones: 1 nuevas", "Memorias: 1 nuevas", "Prompts: 0 nuevos"}},
		{nil, []string{"Importación terminada", "Memorias: 1 nuevas, 0 actualizadas (1 en Engram)"}},
		{[]string{"--from", engram}, []string{"Memorias: 0 nuevas, 0 actualizadas (1 en Engram)"}},
	} {
		withArgs(t, append([]string{"yiz-brain", "import-engram"}, tc.args...)...)
		stdout, stderr := captureOutput(t, func() { cmdImportEngram(cfg) })
		for _, want := range tc.want {
			if !strings.Contains(stdout, want) {
				t.Fatalf("args %v: output missing %q: %q %q", tc.args, want, stdout, stderr)
			}
		}
	}

	stubExitWithPanic(t)
	for _, args := range [][]string{{"--from", t.TempDir()}, {"--unknown"}, {"--from"}} {
		withArgs(t, append([]string{"yiz-brain", "import-engram"}, args...)...)
		_, stderr, recovered := captureOutputAndRecover(t, func() { cmdImportEngram(cfg) })
		if recovered != exitCode(1) || stderr == "" {
			t.Fatalf("args %v: exit = %v, stderr = %q", args, recovered, stderr)
		}
	}
}
