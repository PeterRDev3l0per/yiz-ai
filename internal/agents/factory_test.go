package agents

import (
	"errors"
	"reflect"
	"testing"

	"github.com/PeterRDev3l0per/yiz-ai/internal/model"
	"github.com/PeterRDev3l0per/yiz-ai/internal/system"
)

func TestDefaultRegistrySupportedAgentsMatchesFactoryAgents(t *testing.T) {
	registry, err := NewDefaultRegistry()
	if err != nil {
		t.Fatalf("NewDefaultRegistry() returned error: %v", err)
	}

	want := []model.AgentID{
		model.AgentAntigravity,
		model.AgentClaudeCode,
		model.AgentCodex,

		model.AgentGeminiCLI,

		model.AgentOpenCode,
	}

	if got := registry.SupportedAgents(); !reflect.DeepEqual(got, want) {
		t.Fatalf("SupportedAgents() = %v, want %v", got, want)
	}
}

func TestFactoryRejectsUnsupportedOpenClawLookalike(t *testing.T) {
	_, err := NewAdapter(model.AgentID("openclaw-beta"))
	if err == nil {
		t.Fatalf("NewAdapter() expected unsupported agent error")
	}

	if !errors.Is(err, ErrAgentNotSupported) {
		t.Fatalf("NewAdapter() error = %v, want ErrAgentNotSupported", err)
	}
}

// TestScanConfigsAgreesWithAdapterGlobalConfigDir pins scan-vs-adapter agreement:
// every registered adapter's GlobalConfigDir must match the path reported by ScanConfigs.
func TestScanConfigsAgreesWithAdapterGlobalConfigDir(t *testing.T) {
	t.Setenv("COPILOT_HOME", "")
	home := t.TempDir()
	cfg := make(map[string]string)
	for _, c := range system.ScanConfigs(home) {
		cfg[c.Agent] = c.Path
	}
	reg, _ := NewDefaultRegistry()
	skip := map[model.AgentID]bool{}
	for _, id := range reg.SupportedAgents() {
		if a, ok := reg.Get(id); ok && !skip[id] && cfg[string(id)] != a.GlobalConfigDir(home) {
			t.Errorf("agent %q: ScanConfigs=%q, want %q", id, cfg[string(id)], a.GlobalConfigDir(home))
		}
	}
}
