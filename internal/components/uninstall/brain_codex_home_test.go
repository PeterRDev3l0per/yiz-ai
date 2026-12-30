package uninstall

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/PeterRDev3l0per/yiz-ai/internal/agents/codex"
	"github.com/PeterRDev3l0per/yiz-ai/internal/components/brain"
	"github.com/PeterRDev3l0per/yiz-ai/internal/model"
	"github.com/PeterRDev3l0per/yiz-ai/internal/system"
)

// TestComponentOperationsBrain_CodexHonorsCodexHomeOverride pins issue #5031
// end to end for the yiz-brain component: when CODEX_HOME points at an existing
// directory and the supplied home is the real user home, injection writes the
// Codex instruction files under the override, and the uninstaller targets and
// removes exactly those files — no orphan under <home>/.codex.
func TestComponentOperationsBrain_CodexHonorsCodexHomeOverride(t *testing.T) {
	restore := codex.SetRuntimeVersionCommandForTest("codex-cli 0.144.0", nil)
	t.Cleanup(restore)

	homeDir := t.TempDir()
	t.Setenv("HOME", homeDir)
	t.Setenv("USERPROFILE", homeDir)

	override := t.TempDir()
	t.Setenv("CODEX_HOME", override)

	canonical, err := filepath.EvalSymlinks(override)
	if err != nil {
		t.Fatalf("EvalSymlinks: %v", err)
	}
	workspaceDir := t.TempDir()

	svc, err := NewService(homeDir, workspaceDir, "dev")
	if err != nil {
		t.Fatalf("NewService() error = %v", err)
	}
	adapter, ok := svc.registry.Get(model.AgentCodex)
	if !ok {
		t.Fatal("codex adapter not found in registry")
	}

	// Write via the real injector, like the consolidated-assets test: any
	// drift between renderer and uninstaller must fail here.
	if _, err := brain.InjectWithOptions(homeDir, adapter, brain.InjectOptions{}); err != nil {
		t.Fatalf("brain.InjectWithOptions(codex) error = %v", err)
	}

	instructionsPath := filepath.Join(canonical, "yiz-brain-instructions.md")
	compactPath := filepath.Join(canonical, "yiz-brain-compact-prompt.md")
	for _, path := range []string{instructionsPath, compactPath} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("expected yiz-brain injection to create %q under CODEX_HOME: %v", path, err)
		}
	}

	// Nothing may be written into the stale <home>/.codex root.
	for _, name := range []string{"yiz-brain-instructions.md", "yiz-brain-compact-prompt.md"} {
		if _, err := os.Stat(filepath.Join(homeDir, ".codex", name)); !os.IsNotExist(err) {
			t.Fatalf("expected no %q under <home>/.codex when CODEX_HOME is set, err = %v", name, err)
		}
	}

	svc.SetBrainUninstallScope(model.BrainUninstallScopeGlobal)

	ops, targets, err := svc.componentOperations(adapter, model.ComponentBrain)
	if err != nil {
		t.Fatalf("componentOperations() error = %v", err)
	}

	for _, want := range []string{instructionsPath, compactPath} {
		if !slices.Contains(targets, want) {
			t.Fatalf("componentOperations() targets missing %q (CODEX_HOME root); got: %v", want, targets)
		}
	}

	for _, op := range ops {
		if _, _, err := op.apply(op.path); err != nil {
			t.Fatalf("op.apply(%q) error = %v", op.path, err)
		}
	}

	for _, path := range []string{instructionsPath, compactPath} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("expected %q to be removed by uninstall, err = %v", path, err)
		}
	}

	// No orphaned yiz-brain asset left behind in the override root either.
	if entries, err := os.ReadDir(canonical); err == nil {
		for _, entry := range entries {
			if strings.HasPrefix(entry.Name(), "yiz-brain-") {
				t.Fatalf("orphaned yiz-brain asset left behind after uninstall: %s", entry.Name())
			}
		}
	}
}

// TestBrainUninstallKeepsCodexHomeOverrideRoot pins that global yiz-brain
// uninstall never prunes the caller-provided CODEX_HOME directory, even when it
// ends up empty: ValidateCodexHome requires the override to exist, so pruning
// it would make every later install or uninstall fail. The default
// <home>/.codex keeps its empty-directory pruning, because install recreates it.
func TestBrainUninstallKeepsCodexHomeOverrideRoot(t *testing.T) {
	restore := codex.SetRuntimeVersionCommandForTest("codex-cli 0.144.0", nil)
	t.Cleanup(restore)

	for _, tc := range []struct {
		name      string
		override  bool
		withBrain bool
	}{
		{name: "override with yiz-brain files", override: true, withBrain: true},
		{name: "override without yiz-brain files", override: true},
		{name: "default root", withBrain: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			homeDir := t.TempDir()
			t.Setenv("HOME", homeDir)
			t.Setenv("USERPROFILE", homeDir)
			root := filepath.Join(homeDir, ".codex")
			if tc.override {
				root = t.TempDir()
				t.Setenv("CODEX_HOME", root)
			} else {
				t.Setenv("CODEX_HOME", "")
			}

			svc, err := NewService(homeDir, t.TempDir(), "dev")
			if err != nil {
				t.Fatalf("NewService() error = %v", err)
			}
			adapter, ok := svc.registry.Get(model.AgentCodex)
			if !ok {
				t.Fatal("codex adapter not found in registry")
			}
			if tc.withBrain {
				if _, err := brain.InjectWithOptions(homeDir, adapter, brain.InjectOptions{}); err != nil {
					t.Fatalf("brain.InjectWithOptions(codex) error = %v", err)
				}
				// Leave only the yiz-brain-owned files, so the root ends up empty.
				if err := os.Remove(filepath.Join(root, "config.toml")); err != nil && !os.IsNotExist(err) {
					t.Fatal(err)
				}
			}

			svc.SetBrainUninstallScope(model.BrainUninstallScopeGlobal)
			ops, _, err := svc.componentOperations(adapter, model.ComponentBrain)
			if err != nil {
				t.Fatalf("componentOperations() error = %v", err)
			}
			for _, op := range ops {
				if _, _, err := op.apply(op.path); err != nil {
					t.Fatalf("op.apply(%q) error = %v", op.path, err)
				}
			}

			prunesRoot := false
			for _, op := range ops {
				if op.typeID == opRemoveIfEmpty && op.path == root {
					prunesRoot = true
				}
			}
			if !tc.override {
				if !prunesRoot {
					t.Fatalf("expected uninstall to keep pruning the default root %q when empty", root)
				}
				return
			}
			if prunesRoot {
				t.Fatalf("uninstall queued pruning of the CODEX_HOME override %q", root)
			}
			if _, err := os.Stat(root); err != nil {
				t.Fatalf("uninstall removed the CODEX_HOME override %q: %v", root, err)
			}
			if err := system.ValidateCodexHome(homeDir); err != nil {
				t.Fatalf("ValidateCodexHome() after uninstall = %v, want nil", err)
			}
		})
	}
}
