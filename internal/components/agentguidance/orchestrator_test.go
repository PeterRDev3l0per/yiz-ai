package agentguidance

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/catalog"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

const (
	orchestratorOpenMarker       = "<!-- gentle-ai:" + OrchestratorSectionID + " -->"
	orchestratorCloseMarker      = "<!-- /gentle-ai:" + OrchestratorSectionID + " -->"
	legacyOrchestratorOpenMarker = "<!-- gentle-ai:sdd-orchestrator -->"
	routingOpenMarkerForTest     = "<!-- gentle-ai:" + RoutingSectionID + " -->"
)

// orchestratorRuntimes lists every agent whose installed prompt carries the
// orchestrator. Pi is excluded because its prompt is owned by Gentle Shell,
// and Conductor is excluded because it is detection/catalog-only and has no
// prompt file of its own.
func orchestratorRuntimes(t *testing.T) []model.AgentID {
	t.Helper()

	var selected []model.AgentID
	for _, agent := range catalog.AllAgents() {
		adapter, err := agents.NewAdapter(agent.ID)
		if err != nil {
			t.Fatalf("NewAdapter(%q) error = %v", agent.ID, err)
		}
		if !adapter.SupportsSystemPrompt() {
			continue
		}
		selected = append(selected, agent.ID)
	}
	if len(selected) != supportedAgentCount {
		t.Fatalf("selected %d orchestrator runtimes, want %d", len(selected), supportedAgentCount)
	}
	return selected
}

// headingCount counts markdown heading lines whose title contains name, so a
// prose reference to a section never counts as a second copy of it.
func headingCount(content, name string) int {
	count := 0
	for _, line := range strings.Split(content, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "#") && strings.Contains(trimmed, name) {
			count++
		}
	}
	return count
}

func TestRenderExplicitOrchestratorsIgnoreModelCapability(t *testing.T) {
	for _, agent := range orchestratorRuntimes(t) {
		if orchestratorAsset(agent) == "generic/orchestrator.md" {
			continue
		}
		t.Run(string(agent), func(t *testing.T) {
			want, err := RenderOrchestrator(agent)
			if err != nil {
				t.Fatal(err)
			}
			got, err := RenderOrchestrator(agent)
			if err != nil || got != want {
				t.Fatal("generic capability changed explicit runtime output", err)
			}
		})
	}
}

func TestInjectRoutingInstallsOrchestratorForEveryRuntime(t *testing.T) {
	t.Parallel()

	for _, agent := range orchestratorRuntimes(t) {
		t.Run(string(agent), func(t *testing.T) {
			t.Parallel()

			result, err := InjectRoutingWithOptions(t.TempDir(), agent, RoutingOptions{})
			if err != nil {
				t.Fatalf("InjectRouting(%q) error = %v", agent, err)
			}
			prompt := deliveredGuidance(t, result.Files[0])

			rendered, err := RenderOrchestrator(agent)
			if err != nil {
				t.Fatalf("RenderOrchestrator(%q) error = %v", agent, err)
			}
			if got := strings.Count(prompt, strings.TrimSpace(rendered)); got != 1 {
				t.Fatalf("installed prompt carries the rendered orchestrator %d times, want 1:\n%s", got, prompt)
			}
			if got := strings.Count(prompt, orchestratorOpenMarker); got != 1 {
				t.Fatalf("orchestrator marker count = %d, want 1", got)
			}
			if strings.Contains(prompt, legacyOrchestratorOpenMarker) {
				t.Fatal("installed prompt carries the retired sdd-orchestrator marker")
			}
			if strings.Index(prompt, orchestratorOpenMarker) > strings.Index(prompt, routingOpenMarkerForTest) {
				t.Fatal("orchestrator block must precede the routing block it points to")
			}
			if strings.Contains(prompt, "{{GENTLE_AI_") {
				t.Fatalf("installed prompt carries an unresolved placeholder:\n%s", prompt)
			}

			for _, heading := range []string{
				"Implementation Routing",
				"ODD protocol",
				"Organic Driven Development Is The Default Workflow",
				"Lossless Blocking Prompts",
				"Delegation Rules",
				"Delegated Verification Gate",
				"Native Checking Contract",
				"Language Domain Contract",
				"Cost and Context Balance",
			} {
				if got := headingCount(prompt, heading); got != 1 {
					t.Errorf("heading %q appears %d times, want 1", heading, got)
				}
			}

			for _, forbidden := range []string{"SDD Workflow", "SDD Init Guard", "Native SDD Dispatcher Guard", "Artifact Store Mode", "sdd-integration.consent"} {
				if strings.Contains(prompt, forbidden) {
					t.Errorf("installed prompt carries SDD-only content %q", forbidden)
				}
			}
		})
	}
}

func TestInjectRoutingOrchestratorIsIdempotentForEveryRuntime(t *testing.T) {
	t.Parallel()

	for _, agent := range orchestratorRuntimes(t) {
		t.Run(string(agent), func(t *testing.T) {
			t.Parallel()

			targetDir := t.TempDir()
			first, err := InjectRoutingWithOptions(targetDir, agent, RoutingOptions{})
			if err != nil {
				t.Fatal(err)
			}
			afterFirst := readFile(t, first.Files[0])

			second, err := InjectRoutingWithOptions(targetDir, agent, RoutingOptions{})
			if err != nil {
				t.Fatal(err)
			}
			if second.Changed {
				t.Fatal("second identical injection reported a change")
			}
			if got := readFile(t, first.Files[0]); got != afterFirst {
				t.Fatalf("second injection rewrote the prompt:\n%s", got)
			}
		})
	}
}

// A v3.7.0 prompt carried the orchestrator under the SDD-owned marker. The
// upgrade must convert that block in place — never keep it beside a new one —
// and leave every byte the user wrote outside managed markers untouched.
func TestInjectRoutingReplacesLegacySDDOrchestratorBlockInPlace(t *testing.T) {
	t.Parallel()

	for _, agent := range markdownSectionAgents(t) {
		t.Run(string(agent), func(t *testing.T) {
			t.Parallel()

			targetDir := t.TempDir()
			adapter, err := agents.NewAdapter(agent)
			if err != nil {
				t.Fatal(err)
			}
			promptPath := adapter.SystemPromptFile(targetDir)
			legacy := "USER PREAMBLE\n\n" +
				legacyOrchestratorOpenMarker + "\n# SDD Workflow\nArtifact Store Mode\n<!-- /gentle-ai:sdd-orchestrator -->\n\n" +
				"USER MIDDLE\n\n" +
				routingOpenMarkerForTest + "\nstale routing\n<!-- /gentle-ai:" + RoutingSectionID + " -->\n\n" +
				"USER EPILOGUE\n"
			if err := os.MkdirAll(filepath.Dir(promptPath), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(promptPath, []byte(legacy), 0o600); err != nil {
				t.Fatal(err)
			}

			if _, err := InjectRoutingWithOptions(targetDir, agent, RoutingOptions{}); err != nil {
				t.Fatal(err)
			}
			got := readFile(t, promptPath)

			if strings.Contains(got, legacyOrchestratorOpenMarker) || strings.Contains(got, "SDD Workflow") {
				t.Fatalf("legacy SDD orchestrator block survived the upgrade:\n%s", got)
			}
			if count := strings.Count(got, orchestratorOpenMarker); count != 1 {
				t.Fatalf("orchestrator block count = %d, want 1", count)
			}
			preamble := strings.Index(got, "USER PREAMBLE")
			orchestrator := strings.Index(got, orchestratorOpenMarker)
			middle := strings.Index(got, "USER MIDDLE")
			routing := strings.Index(got, routingOpenMarkerForTest)
			epilogue := strings.Index(got, "USER EPILOGUE")
			if preamble != 0 || !(preamble < orchestrator && orchestrator < middle && middle < routing && routing < epilogue) {
				t.Fatalf("upgrade did not keep the v3.7.0 layout and user text in place:\n%s", got)
			}
			if info, err := os.Stat(promptPath); err != nil {
				t.Fatal(err)
			} else if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
				t.Fatalf("prompt mode = %v, want preserved 0600", info.Mode().Perm())
			}
		})
	}
}

// A prompt that already carries the current block and a stale legacy copy (for
// example, restored from an old backup) converges on exactly one block.
func TestInjectRoutingDropsLegacyOrchestratorBesideCurrentBlock(t *testing.T) {
	t.Parallel()

	targetDir := t.TempDir()
	adapter, err := agents.NewAdapter(model.AgentClaudeCode)
	if err != nil {
		t.Fatal(err)
	}
	promptPath := adapter.SystemPromptFile(targetDir)
	existing := "USER\n\n" + orchestratorOpenMarker + "\nold current\n" + orchestratorCloseMarker + "\n\n" +
		legacyOrchestratorOpenMarker + "\nlegacy\n<!-- /gentle-ai:sdd-orchestrator -->\n"
	if err := os.MkdirAll(filepath.Dir(promptPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(promptPath, []byte(existing), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := InjectRoutingWithOptions(targetDir, model.AgentClaudeCode, RoutingOptions{}); err != nil {
		t.Fatal(err)
	}
	got := readFile(t, promptPath)
	if strings.Contains(got, legacyOrchestratorOpenMarker) || strings.Contains(got, "old current") {
		t.Fatalf("stale orchestrator copies survived:\n%s", got)
	}
	if count := strings.Count(got, orchestratorOpenMarker); count != 1 || !strings.HasPrefix(got, "USER\n") {
		t.Fatalf("want one orchestrator block after user text, got %d:\n%s", count, got)
	}
}
