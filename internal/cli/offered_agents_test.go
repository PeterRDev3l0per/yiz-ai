package cli

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/PeterRDev3l0per/yiz-ai/internal/catalog"
	"github.com/PeterRDev3l0per/yiz-ai/internal/model"
	"github.com/PeterRDev3l0per/yiz-ai/internal/system"
)

// Without --agent, install and sync touch only the offered agents, whatever
// else is on the machine.
func TestDefaultAgentsAreOnlyTheOfferedOnes(t *testing.T) {
	t.Cleanup(catalog.OfferAgentsForTest(model.AgentClaudeCode))
	want := []model.AgentID{model.AgentClaudeCode}

	for name, configs := range map[string][]system.ConfigState{
		"nothing detected": nil,
		"only others":      {{Agent: "codex", Exists: true}, {Agent: "opencode", Exists: true}},
		"all":              {{Agent: "claude-code", Exists: true}, {Agent: "codex", Exists: true}, {Agent: "gemini-cli", Exists: true}},
	} {
		if got := defaultAgentsFromDetection(system.DetectionResult{Configs: configs}); !slices.Equal(got, want) {
			t.Errorf("install default with %s = %v, want %v", name, got, want)
		}
	}

	home := t.TempDir()
	for _, dir := range []string{".claude", ".codex", ".gemini", ".config/opencode"} {
		if err := os.MkdirAll(filepath.Join(home, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if got := DiscoverAgents(home); !slices.Equal(got, want) {
		t.Errorf("sync default = %v, want %v", got, want)
	}
}
