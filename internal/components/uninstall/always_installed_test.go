package uninstall

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/PeterRDev3l0per/yiz-ai/internal/agents/claude"
	"github.com/PeterRDev3l0per/yiz-ai/internal/components/agentguidance"
	"github.com/PeterRDev3l0per/yiz-ai/internal/components/nativeagents"
	"github.com/PeterRDev3l0per/yiz-ai/internal/model"
)

// installAlwaysInstalled writes the guidance and the agents that every
// installation gets, whatever the components, over a user's own files.
func installAlwaysInstalled(t *testing.T, home, rules string) (prompt, agentsDir string) {
	t.Helper()
	t.Setenv("HOME", home)
	adapter := claude.NewAdapter()
	prompt, agentsDir = adapter.SystemPromptFile(home), adapter.SubAgentsDir(home)
	if err := os.MkdirAll(agentsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for path, content := range map[string]string{prompt: rules, filepath.Join(agentsDir, "mine.md"): "my agent"} {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := agentguidance.InjectRoutingWithOptions(home, model.AgentClaudeCode, agentguidance.RoutingOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := nativeagents.InstallNativeAgents(home, adapter, nativeagents.InstallOptions{}); err != nil {
		t.Fatal(err)
	}
	return prompt, agentsDir
}

func uninstallClaude(t *testing.T, home string, components ...model.ComponentID) Result {
	t.Helper()
	svc, err := NewService(home, t.TempDir(), "dev")
	if err != nil {
		t.Fatal(err)
	}
	result, err := svc.PartialUninstall([]model.AgentID{model.AgentClaudeCode}, components)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func fileNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

func TestFullUninstallLeavesOnlyTheUsersInstructionsAndAgents(t *testing.T) {
	const rules = "# My rules\n\nKeep this.\n"
	home := t.TempDir()
	prompt, agentsDir := installAlwaysInstalled(t, home, rules)
	if names := fileNames(t, agentsDir); len(names) != 5 {
		t.Fatalf("setup: agents = %v, want three, the ledger and mine.md", names)
	}

	uninstallClaude(t, home)

	if raw, err := os.ReadFile(prompt); err != nil || string(raw) != rules {
		t.Errorf("CLAUDE.md after uninstall = %q, %v; want %q", raw, err, rules)
	}
	if names := fileNames(t, agentsDir); len(names) != 1 || names[0] != "mine.md" {
		t.Errorf("agents after uninstall = %v, want only mine.md", names)
	}
}

func TestFullUninstallKeepsAnEditedAgent(t *testing.T) {
	home := t.TempDir()
	_, agentsDir := installAlwaysInstalled(t, home, "mine\n")
	edited := filepath.Join(agentsDir, "jd-judge-a.md")
	if err := os.WriteFile(edited, []byte("edited by me"), 0o600); err != nil {
		t.Fatal(err)
	}

	uninstallClaude(t, home)

	if raw, err := os.ReadFile(edited); err != nil || string(raw) != "edited by me" {
		t.Errorf("edited agent = %q, %v; want it kept", raw, err)
	}
	if names := fileNames(t, agentsDir); len(names) != 2 {
		t.Errorf("agents after uninstall = %v, want the edited one and mine.md", names)
	}
}

// Removing one component keeps the working method and its agents.
func TestComponentUninstallKeepsTheMethod(t *testing.T) {
	home := t.TempDir()
	prompt, agentsDir := installAlwaysInstalled(t, home, "mine\n")
	before, err := os.ReadFile(prompt)
	if err != nil {
		t.Fatal(err)
	}

	uninstallClaude(t, home, model.ComponentPermission)

	if after, err := os.ReadFile(prompt); err != nil || string(after) != string(before) {
		t.Errorf("CLAUDE.md changed when only permissions were removed: %v", err)
	}
	if names := fileNames(t, agentsDir); len(names) != 5 {
		t.Errorf("agents = %v, want all of them", names)
	}
}
