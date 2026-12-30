package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	opencodeagent "github.com/gentleman-programming/gentle-ai/v5/internal/agents/opencode"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

func TestSyncRejectsUnsafeOpenCodeFileReferencesAndRollsBack(t *testing.T) {
	// RED for these inputs is exercised at the injected stat boundaries in
	// the reference package, not through the unguarded CLI.
	for _, target := range []string{"//attacker.example/share/leak", `\\.\pipe\example`} {
		t.Run(target, func(t *testing.T) {
			home := t.TempDir()
			setSyncTestHome(t, home)
			setOpenCodeTestHome(t, home)
			t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
			t.Setenv("OPENCODE_CONFIG_DIR", "")
			stubOpenCodeRuntimeVersion(t, home, openCodeRuntimeVersions[0])
			t.Chdir(t.TempDir())
			config := opencodeagent.ConfigPath(home)
			settings := filepath.Join(config, "opencode.json")
			original, err := json.Marshal(map[string]any{"agent": map[string]any{
				"my-helper": map[string]any{"prompt": "{file:" + target + "}"},
			}})
			if err != nil {
				t.Fatal(err)
			}
			mustWriteFile(t, settings, original)
			_, err = RunSyncWithSelection(home, model.Selection{Agents: []model.AgentID{model.AgentOpenCode}})
			if err == nil || !strings.Contains(err.Error(), target) || !strings.Contains(err.Error(), "remote or device paths are not supported") {
				t.Fatalf("sync error = %v, want refusal naming %q", err, target)
			}
			if got := readTextFile(t, settings); got != string(original) {
				t.Fatalf("failed sync changed original settings: %s", got)
			}
		})
	}
}

func TestSyncRejectsDanglingOpenCodeFileReferenceAndRollsBack(t *testing.T) {
	home := t.TempDir()
	setSyncTestHome(t, home)
	setOpenCodeTestHome(t, home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("OPENCODE_CONFIG_DIR", "")
	stubOpenCodeRuntimeVersion(t, home, openCodeRuntimeVersions[0])
	t.Chdir(t.TempDir())
	config := opencodeagent.ConfigPath(home)
	settings := filepath.Join(config, "opencode.json")
	missing := filepath.Join(config, "missing.md")
	original := []byte(`{"agent":{"my-helper":{"prompt":"Before {file:./missing.md} after"}}}`)
	mustWriteFile(t, settings, original)
	_, err := RunSyncWithSelection(home, model.Selection{Agents: []model.AgentID{model.AgentOpenCode}})
	if err == nil {
		t.Fatal("sync accepted a dangling file reference")
	}
	if !strings.Contains(err.Error(), missing) || !strings.Contains(err.Error(), "file reference") {
		t.Fatalf("error does not identify broken reference: %v", err)
	}
	if got := readTextFile(t, settings); got != string(original) {
		t.Fatalf("failed sync changed original settings: %s", got)
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Fatalf("failed sync created missing target: %v", err)
	}
}
