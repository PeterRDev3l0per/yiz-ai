package agentguidance

import (
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/catalog"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// leakMarkers are phrases of the removed receipt-driven review protocol. No
// rendered orchestrator or routing text may carry them. Matching ignores case,
// except for the acronyms, which are matched exactly so ordinary words never
// collide.
var leakMarkers = []string{
	"Native Compact Review Orchestration",
	"Review Execution Contract",
	"Provider Defect Handoff",
	"receipt",
	"gentle-ai review",
	"review assess",
	"review_due",
	"review-integration",
	"consent/v3",
	"refuter",
	"lens",
	"native review",
}

var leakAcronyms = []string{"RDD", "RAR"}

func assertNoLeakMarkers(t *testing.T, content string) {
	t.Helper()

	lower := strings.ToLower(content)
	for _, marker := range leakMarkers {
		if strings.Contains(lower, strings.ToLower(marker)) {
			t.Errorf("rendered text carries %q", marker)
		}
	}
	for _, marker := range leakAcronyms {
		if strings.Contains(content, marker) {
			t.Errorf("rendered text carries %q", marker)
		}
	}
}

// oddContractClauses are ODD instructions every installed prompt keeps.
var oddContractClauses = []string{
	"### ODD protocol (MANDATORY, in this order, on every request)",
	"Use at most one scoped independent read-only assumption challenge for a high-consequence unproven premise",
	"Deterministic failures need fixes, not model debate.",
	"Organic Driven Development Is The Default Workflow",
	"Delegated Verification Gate",
	"Native Checking Contract",
	"Lossless Blocking Prompts",
	"Delegation Rules",
	"#### Delegation Triggers",
	"Language Domain Contract",
	"Cost and Context Balance",
	"Delivery follows work units",
	"The parent spot check",
	"independent verifier",
}

func TestInstalledPromptsCarryOnlyODD(t *testing.T) {
	t.Parallel()

	for _, agent := range orchestratorRuntimes(t) {
		t.Run(string(agent), func(t *testing.T) {
			t.Parallel()

			result, err := InjectRoutingWithOptions(t.TempDir(), agent, RoutingOptions{})
			if err != nil {
				t.Fatalf("InjectRouting(%q) error = %v", agent, err)
			}
			prompt := deliveredGuidance(t, result.Files[0])
			for _, clause := range oddContractClauses {
				if !strings.Contains(prompt, clause) {
					t.Errorf("installed prompt is missing ODD clause %q", clause)
				}
			}
			assertNoLeakMarkers(t, prompt)
		})
	}
}

func TestRenderedRoutingAndOrchestratorsCarryNoLeakMarkers(t *testing.T) {
	t.Parallel()

	for _, agent := range catalog.AllAgents() {
		t.Run(string(agent.ID), func(t *testing.T) {
			t.Parallel()

			routing, err := RenderRouting(agent.ID)
			if err != nil {
				t.Fatalf("RenderRouting(%q) error = %v", agent.ID, err)
			}
			for _, want := range []string{
				"### ODD protocol (MANDATORY, in this order, on every request)",
				"Run applicable functional checks per task",
				"Never skip an existing delivery gate.",
			} {
				if !strings.Contains(routing, want) {
					t.Errorf("routing is missing ODD clause %q", want)
				}
			}
			assertNoLeakMarkers(t, routing)

			// Pi owns its prompt and Conductor has none.
			if agent.ID == model.AgentPi || agent.ID == model.AgentConductor {
				return
			}
			for _, capability := range []string{"", "small"} {
				content, err := RenderOrchestrator(agent.ID, capability)
				if err != nil {
					t.Fatalf("RenderOrchestrator(%q, %q) error = %v", agent.ID, capability, err)
				}
				assertNoLeakMarkers(t, content)
			}
		})
	}
}
