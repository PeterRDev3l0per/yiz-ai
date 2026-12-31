package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PeterRDev3l0per/yiz-ai/brain/internal/store"
)

func TestCmdSyncPromptPrivacyMainEntrypoint(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"import", []string{"--import"}},
		{"status", []string{"--status"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			withCwd(t, dir)
			t.Setenv("YIZ_BRAIN_DATA_DIR", dir)
			files := []string{"yiz-brain.db", "yiz-brain.db-wal", "yiz-brain.db-shm", "manifest.json"}
			for _, name := range files {
				if err := os.WriteFile(filepath.Join(dir, name), []byte("unchanged "+name), 0600); err != nil {
					t.Fatal(err)
				}
			}
			var calls []string
			oldConfig, oldMigration, oldStore := storeDefaultConfig, migrateOrphanedDatabase, storeNew
			storeDefaultConfig = func() (store.Config, error) { calls = append(calls, "config"); return store.Config{DataDir: dir}, nil }
			migrateOrphanedDatabase = func(string) { calls = append(calls, "migration") }
			storeNew = func(store.Config) (*store.Store, error) { calls = append(calls, "store"); panic("prohibited store") }
			t.Cleanup(func() {
				storeDefaultConfig, migrateOrphanedDatabase, storeNew = oldConfig, oldMigration, oldStore
			})
			stubExitWithPanic(t)
			withArgs(t, append([]string{"yiz-brain", "sync", "--include-prompts"}, tc.args...)...)
			stdout, stderr, recovered := captureOutputAndRecover(t, main)
			if recovered != exitCode(1) || stdout != "" || stderr != promptPrivacyError || len(calls) != 0 {
				t.Errorf("exit=%v stdout=%q stderr=%q prohibited hooks=%v", recovered, stdout, stderr, calls)
			}
			entries, err := os.ReadDir(dir)
			if err != nil {
				t.Fatal(err)
			}
			if len(entries) != len(files) {
				t.Errorf("artifacts changed: %v", entries)
			}
			for _, name := range files {
				got, err := os.ReadFile(filepath.Join(dir, name))
				if err != nil || !bytes.Equal(got, []byte("unchanged "+name)) {
					t.Errorf("%s changed: %q err=%v", name, got, err)
				}
			}
		})
	}
}

func TestCmdSyncPromptPrivacyMainValidPrecedence(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		help bool
	}{
		{"default", nil, false},
		{"opt-in", []string{"--include-prompts", "--project", "privacy"}, false},
		{"project named help", []string{"--include-prompts", "--project", "help"}, false},
		{"project equals mode", []string{"--include-prompts", "--project=--status"}, false},
		{"mode is invalid project value", []string{"--include-prompts", "--project", "--status"}, false},
		{"help wins", []string{"--include-prompts", "--status", "--help"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			withCwd(t, dir)
			t.Setenv("YIZ_BRAIN_DATA_DIR", dir)
			t.Setenv("YIZ_BRAIN_CLOUD_SYNC", "false")
			oldConfig := storeDefaultConfig
			storeDefaultConfig = func() (store.Config, error) { panic("configuration reached") }
			t.Cleanup(func() { storeDefaultConfig = oldConfig })
			withArgs(t, append([]string{"yiz-brain", "sync"}, tc.args...)...)
			stdout, stderr, recovered := captureOutputAndRecover(t, main)
			if stderr != "" {
				t.Fatalf("unexpected rejection: %q", stderr)
			}
			// Existing main startup resolves config even for sync help. Preflight
			// must preserve that route rather than reject the conflicting flags.
			if recovered != "configuration reached" || stdout != "" {
				t.Fatalf("valid startup stdout=%q panic=%v", stdout, recovered)
			}
			if tc.help {
				stdout, stderr, recovered = captureOutputAndRecover(t, func() { cmdSync(store.Config{DataDir: dir}) })
				if recovered != nil || stderr != "" || !strings.Contains(stdout, "uso: yiz-brain sync") {
					t.Fatalf("help stdout=%q stderr=%q panic=%v", stdout, stderr, recovered)
				}
			}
		})
	}
}

const promptPrivacyError = "yiz-brain: --include-prompts solo sirve al exportar; no se puede usar con --import ni con --status\n"

func TestCmdSyncPromptPrivacyDefaultNotice(t *testing.T) {
	for _, args := range [][]string{{"yiz-brain", "sync"}, {"yiz-brain", "sync", "--all"}, {"yiz-brain", "sync", "--project", "privacy"}} {
		t.Run(strings.Join(args[2:], " "), func(t *testing.T) {
			withCwd(t, t.TempDir())
			t.Setenv("YIZ_BRAIN_CLOUD_SYNC", "false")
			t.Setenv("YIZ_BRAIN_PROJECT", "privacy")
			withArgs(t, args...)
			stdout, stderr := captureOutput(t, func() { cmdSync(testConfig(t)) })
			if stderr != "" || !strings.Contains(stdout, "No se incluyen tus mensajes") || !strings.Contains(stdout, "No hay nada nuevo") {
				t.Fatalf("stdout=%q stderr=%q", stdout, stderr)
			}
		})
	}
}

func TestCmdSyncPromptPrivacyRejectBeforeStore(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"import", []string{"--import"}},
		{"status", []string{"--status"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			withCwd(t, dir)
			cfg := testConfig(t)
			withArgs(t, append([]string{"yiz-brain", "sync", "--include-prompts"}, tc.args...)...)
			old := storeNew
			storeNew = func(store.Config) (*store.Store, error) { t.Fatal("rejection opened store"); return nil, nil }
			t.Cleanup(func() { storeNew = old })
			stubExitWithPanic(t)
			stdout, stderr, recovered := captureOutputAndRecover(t, func() { cmdSync(cfg) })
			if recovered != exitCode(1) || stdout != "" || stderr != promptPrivacyError {
				t.Fatalf("exit=%v stdout=%q stderr=%q", recovered, stdout, stderr)
			}
			entries, err := os.ReadDir(dir)
			if err != nil {
				t.Fatal(err)
			}
			if len(entries) != 0 {
				t.Fatalf("rejection created artifacts: %v", entries)
			}
		})
	}
}

func TestCmdSyncPromptPrivacyHelp(t *testing.T) {
	withArgs(t, "yiz-brain", "sync", "--help")
	stdout, stderr := captureOutput(t, printSyncUsage)
	for _, want := range []string{"--include-prompts", "no se incluyen"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("help missing %q: %s", want, stdout)
		}
	}
	if stderr != "" {
		t.Fatal(stderr)
	}
}

func TestCmdSyncPromptPrivacyOptInAndWarning(t *testing.T) {
	withCwd(t, t.TempDir())
	t.Setenv("YIZ_BRAIN_CLOUD_SYNC", "false")
	cfg := testConfig(t)
	mustSeedObservation(t, cfg, "privacy-session", "privacy", "note", "sensitive title", "sensitive observation", "project")
	mustSeedPrompt(t, cfg, "privacy-session", "privacy")
	withArgs(t, "yiz-brain", "sync", "--project", "privacy")
	stdout, stderr := captureOutput(t, func() { cmdSync(cfg) })
	if stderr != "" || !strings.Contains(stdout, "  Mensajes:  0") {
		t.Fatalf("default stdout=%q stderr=%q", stdout, stderr)
	}
	warning, instruction := strings.Index(stdout, "Aviso:"), strings.Index(stdout, "Para agregarla a Git:")
	if warning < 0 || instruction < warning || !strings.Contains(stdout, "para siempre en el historial de Git") {
		t.Fatalf("missing warning before instruction: %q", stdout)
	}
	withArgs(t, "yiz-brain", "sync", "--project", "privacy", "--include-prompts")
	stdout, stderr = captureOutput(t, func() { cmdSync(cfg) })
	if stderr != "" || strings.Contains(stdout, "No se incluyen tus mensajes") || !strings.Contains(stdout, "  Mensajes:  1") {
		t.Fatalf("opt-in stdout=%q stderr=%q", stdout, stderr)
	}
	withArgs(t, "yiz-brain", "sync", "--project", "privacy", "--include-prompts")
	stdout, stderr = captureOutput(t, func() { cmdSync(cfg) })
	if stderr != "" || !strings.Contains(stdout, "No hay nada nuevo") {
		t.Fatalf("repeated opt-in stdout=%q stderr=%q", stdout, stderr)
	}
}
