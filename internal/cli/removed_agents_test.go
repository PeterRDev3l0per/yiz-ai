package cli

import (
	"reflect"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/state"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
)

// A state file saved by an earlier release may name agents that are no longer
// supported. Sync skips them and configures the rest.
func TestSyncSkipsRemovedAgentsInSavedState(t *testing.T) {
	home := installTestHome(t)
	saved := state.InstallState{
		InstalledAgents:     []string{"cursor", "claude-code", "pi"},
		SelectionConfigured: true,
		Components:          []model.ComponentID{model.ComponentEngram},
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
		if err == nil || !strings.Contains(err.Error(), `unsupported agent "cursor"`) {
			t.Errorf("%s error = %v, want unsupported agent", name, err)
		}
	}
}
