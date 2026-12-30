package cli

import (
	"reflect"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/state"
)

// A state file saved by an earlier release still carries review role keys. Sync
// loads it and keeps those entries as they are.
func TestSyncKeepsRemovedModelAssignmentKeys(t *testing.T) {
	home := installTestHome(t)
	saved := state.InstallState{
		InstalledAgents:     []string{"claude-code", "codex", "kiro-ide", "opencode"},
		SelectionConfigured: true,
		Components:          []model.ComponentID{model.ComponentEngram},
		Persona:             "neutral",
		ClaudePhaseAssignments: map[string]state.ClaudePhaseAssignmentState{
			"review-risk": {Model: "haiku"}, "jd-judge-a": {Model: "sonnet"},
		},
		KiroModelAssignments:       map[string]string{"risk": "auto", "default": "auto"},
		CodexModelAssignments:      map[string]string{"rdd-risk": "low", "odd-worker": "low"},
		CodexPhaseModelAssignments: map[string]string{"rdd-risk": "gpt-5.4", "odd-worker": "gpt-5.4"},
		ModelAssignments: map[string]state.ModelAssignmentState{
			"review-risk": {ProviderID: "openai", ModelID: "saved"},
		},
	}
	if err := state.Write(home, saved); err != nil {
		t.Fatal(err)
	}

	if _, err := RunSync(nil); err != nil {
		t.Fatalf("RunSync() error = %v", err)
	}

	got, err := state.Read(home)
	if err != nil {
		t.Fatal(err)
	}
	for name, pair := range map[string][2]any{
		"claude":      {got.ClaudePhaseAssignments, saved.ClaudePhaseAssignments},
		"kiro":        {got.KiroModelAssignments, saved.KiroModelAssignments},
		"codex":       {got.CodexModelAssignments, saved.CodexModelAssignments},
		"codex phase": {got.CodexPhaseModelAssignments, saved.CodexPhaseModelAssignments},
		"opencode":    {got.ModelAssignments, saved.ModelAssignments},
	} {
		if !reflect.DeepEqual(pair[0], pair[1]) {
			t.Errorf("%s assignments = %v, want %v", name, pair[0], pair[1])
		}
	}
}
