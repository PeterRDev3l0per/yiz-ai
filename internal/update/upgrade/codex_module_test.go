package upgrade

import (
	"slices"
	"testing"

	"github.com/PeterRDev3l0per/yiz-ai/internal/components/agentguidance"
	"github.com/PeterRDev3l0per/yiz-ai/internal/model"
	"github.com/PeterRDev3l0per/yiz-ai/internal/state"
)

func TestCodexModulePathsAreIncludedInUpgradeBackup(t *testing.T) {
	home := t.TempDir()
	if err := state.Write(home, state.InstallState{InstalledAgents: []string{string(model.AgentCodex)}, SelectionConfigured: true}); err != nil {
		t.Fatal(err)
	}
	want, err := agentguidance.RoutingPathsWithOptions(home, model.AgentCodex, agentguidance.RoutingOptions{CodexGlobalModules: true})
	if err != nil {
		t.Fatal(err)
	}
	got := configPathsForBackup(home)
	for _, path := range want {
		if !slices.Contains(got, path) {
			t.Errorf("upgrade backup is missing Codex module path %q", path)
		}
	}
}
