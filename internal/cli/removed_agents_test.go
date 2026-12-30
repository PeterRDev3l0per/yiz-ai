package cli

import (
	"reflect"
	"strings"
	"testing"

	"github.com/PeterRDev3l0per/yiz-ai/internal/model"
	"github.com/PeterRDev3l0per/yiz-ai/internal/state"
	"github.com/PeterRDev3l0per/yiz-ai/internal/system"
)

// A state file saved by an earlier release may name agents that are no longer
// supported. Sync skips them and configures the rest.
func TestSyncSkipsRemovedAgentsInSavedState(t *testing.T) {
	home := installTestHome(t)
	saved := state.InstallState{
		InstalledAgents:     []string{"cursor", "claude-code", "pi"},
		SelectionConfigured: true,
		Components:          []model.ComponentID{model.ComponentBrain},
	}
	if err := state.Write(home, saved); err != nil {
		t.Fatal(err)
	}

	result, err := RunSync(nil)
	if err != nil {
		t.Fatalf("RunSync() error = %v", err)
	}
	if want := []model.AgentID{model.AgentClaudeCode}; !reflect.DeepEqual(result.Agents, want) {
		t.Fatalf("synced agents = %v, want %v", result.Agents, want)
	}
}

func TestRemovedAgentFlagIsUnsupported(t *testing.T) {
	installTestHome(t)
	_, installErr := RunInstall([]string{"--agent", "cursor"}, system.DetectionResult{})
	_, syncErr := RunSync([]string{"--agent", "cursor"})
	for name, err := range map[string]error{"install": installErr, "sync": syncErr} {
		if err == nil || !strings.Contains(err.Error(), `agente no soportado "cursor"`) {
			t.Errorf("%s error = %v, want agente no soportado", name, err)
		}
	}
}
