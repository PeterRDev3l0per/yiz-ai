package cli

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PeterRDev3l0per/yiz-ai/internal/components/brain"
)

// memoryEngineHome points install, sync and uninstall at a throwaway home.
func memoryEngineHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	originalHome, originalCommand, originalLookPath := osUserHomeDir, runCommand, cmdLookPath
	t.Cleanup(func() { osUserHomeDir, runCommand, cmdLookPath = originalHome, originalCommand, originalLookPath })
	osUserHomeDir = func() (string, error) { return home, nil }
	runCommand = func(string, ...string) error { return nil }
	cmdLookPath = missingBinaryLookPath
	return home
}

// filesUnder returns every file below dir, keyed by its path relative to dir.
func filesUnder(t *testing.T, dir string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		files[filepath.ToSlash(rel)] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func writeHomeFile(t *testing.T, home, rel, content string) {
	t.Helper()
	path := filepath.Join(home, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestInstallAndSyncWithoutYizBrainFailBeforeWriting(t *testing.T) {
	run := map[string]func() error{
		"install": func() error {
			_, err := RunInstall([]string{"--agent", "claude-code", "--component", "brain,persona"}, linuxDetectionResult("ubuntu", "apt"))
			return err
		},
		"sync": func() error {
			_, err := RunSync([]string{"--agents", "claude-code"})
			return err
		},
	}
	for name, command := range run {
		t.Run(name, func(t *testing.T) {
			home := memoryEngineHome(t)
			writeHomeFile(t, home, ".claude/CLAUDE.md", "mine\n")
			before := filesUnder(t, home)
			brain.SetLookPathForTest(t, "", "not found")

			err := command()
			if err == nil || !strings.Contains(err.Error(), "./scripts/install.sh") {
				t.Fatalf("error = %v, want one that says to run ./scripts/install.sh", err)
			}
			after := filesUnder(t, home)
			if len(after) != len(before) || after[".claude/CLAUDE.md"] != "mine\n" {
				t.Fatalf("files were written before the refusal: %v", after)
			}
		})
	}
}

// An Engram installation belongs to Engram: install, sync and uninstall leave
// its data, plugin, MCP entry and protocol section exactly as they were.
func TestAnExistingEngramInstallationIsLeftAlone(t *testing.T) {
	home := memoryEngineHome(t)
	const section = "<!-- gentle-ai:engram-protocol -->\nEngram rules\n<!-- /gentle-ai:engram-protocol -->"
	foreign := map[string]string{
		".engram/engram.db":       "memories",
		".claude/mcp/engram.json": `{"command":"engram","args":["mcp"]}`,
		".claude/plugins/cache/engram/engram/1.0.0/plugin.json": `{"name":"engram"}`,
	}
	for rel, content := range foreign {
		writeHomeFile(t, home, rel, content)
	}
	writeHomeFile(t, home, ".claude/settings.json", `{"enabledPlugins":{"engram@engram":true}}`)
	writeHomeFile(t, home, ".claude.json", `{"mcpServers":{"engram":{"command":"/opt/engram","args":["mcp"]}}}`)
	writeHomeFile(t, home, ".claude/CLAUDE.md", section+"\n")

	check := func(step string) {
		t.Helper()
		files := filesUnder(t, home)
		for rel, content := range foreign {
			if files[rel] != content {
				t.Fatalf("%s changed %s: %q", step, rel, files[rel])
			}
		}
		for rel, want := range map[string][]string{
			".claude/settings.json": {`"engram@engram": true`},
			".claude.json":          {`"engram": {`, `"/opt/engram"`},
			".claude/CLAUDE.md":     {section},
		} {
			got := strings.ReplaceAll(files[rel], `"engram@engram":true`, `"engram@engram": true`)
			got = strings.ReplaceAll(got, `"engram":{`, `"engram": {`)
			for _, fragment := range want {
				if !strings.Contains(got, fragment) {
					t.Fatalf("%s lost %q from %s:\n%s", step, fragment, rel, files[rel])
				}
			}
		}
	}

	if _, err := RunInstall([]string{"--agent", "claude-code", "--component", "brain"}, linuxDetectionResult("ubuntu", "apt")); err != nil {
		t.Fatalf("install: %v", err)
	}
	if registry := filesUnder(t, home)[".claude.json"]; !strings.Contains(registry, `"yiz-brain"`) {
		t.Fatalf("install did not register yiz-brain: %s", registry)
	}
	check("install")
	if _, err := RunSync([]string{"--agents", "claude-code"}); err != nil {
		t.Fatalf("sync: %v", err)
	}
	check("sync")
	if _, err := RunUninstall([]string{"--agent", "claude-code", "--yes"}, &bytes.Buffer{}); err != nil {
		t.Fatalf("uninstall: %v", err)
	}
	check("uninstall")
	if registry := filesUnder(t, home)[".claude.json"]; strings.Contains(registry, `"yiz-brain"`) {
		t.Fatalf("uninstall kept the yiz-brain entry: %s", registry)
	}
}
