package cli

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/PeterRDev3l0per/yiz-ai/internal/model"
	"github.com/PeterRDev3l0per/yiz-ai/internal/state"
	"github.com/PeterRDev3l0per/yiz-ai/internal/system"
)

// An install made while gga was a component keeps working: the ID leaves the
// saved state and the user's own gga files stay as they are.
func TestOldStateWithGGASyncsAndUninstallsWithoutTouchingIt(t *testing.T) {
	home := t.TempDir()
	t.Chdir(t.TempDir())
	t.Setenv("HOME", home)
	restoreHome, restoreCommand, restoreLookPath := osUserHomeDir, runCommand, cmdLookPath
	t.Cleanup(func() { osUserHomeDir, runCommand, cmdLookPath = restoreHome, restoreCommand, restoreLookPath })
	osUserHomeDir = func() (string, error) { return home, nil }
	runCommand = func(string, ...string) error { return nil }
	cmdLookPath = func(name string) (string, error) { return "/usr/local/bin/" + name, nil }

	owned := map[string]string{}
	for _, rel := range []string{".config/gga/config", ".config/gga/AGENTS.md", ".local/share/gga/lib/pr_mode.sh", ".local/bin/gga"} {
		path := filepath.Join(home, filepath.FromSlash(rel))
		owned[path] = "mine: " + rel
		writeCLIRestoreFile(t, path, owned[path])
	}
	writeCLIRestoreFile(t, state.Path(home), `{"installed_agents":["claude-code"],"selection_configured":true,"components":["brain","gga","skills"],"preset":"full-yiz","persona":"neutral","last_update_check":"2026-07-11T12:00:00Z"}`)

	result, err := RunSync([]string{"--agents", "claude-code"})
	if err != nil {
		t.Fatalf("RunSync() error = %v", err)
	}
	if want := []model.ComponentID{model.ComponentBrain, model.ComponentSkills}; !slices.Equal(result.Selection.Components, want) {
		t.Fatalf("synced components = %v, want %v", result.Selection.Components, want)
	}
	saved := readCLIRestoreFile(t, state.Path(home))
	if strings.Contains(saved, "gga") || !strings.Contains(saved, "last_update_check") {
		t.Fatalf("saved state = %s, want no gga and the old update date kept", saved)
	}

	if _, err := RunUninstallWithSelection(home, t.TempDir(), []model.AgentID{model.AgentClaudeCode}, nil); err != nil {
		t.Fatalf("uninstall error = %v", err)
	}
	for path, want := range owned {
		if got, err := os.ReadFile(path); err != nil || string(got) != want {
			t.Errorf("%s = %q, %v; want it untouched", path, got, err)
		}
	}
}

func TestInstallRejectsTheRetiredGGAComponent(t *testing.T) {
	flags, err := ParseInstallFlags([]string{"--agent", "claude-code", "--component", "gga"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = NormalizeInstallFlags(flags, system.DetectionResult{}); err == nil || err.Error() != `componente no soportado "gga"` {
		t.Fatalf("error = %v, want the usual unsupported component error", err)
	}
}
