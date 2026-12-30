package agentguidance

import (
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/assets"
)

// TestVerifierRunsOnlyForANamedHighRiskItem is pain-point-iteration S9 C1:
// the independent verifier is for concrete occasions only. Every installed
// orchestrator adds it only when the parent names a Task Size high-risk item;
// a native high tier, an unclear or failed assessment, and the writer's model
// or effort (the retired small-model bias) never add one by themselves.
func TestVerifierRunsOnlyForANamedHighRiskItem(t *testing.T) {
	t.Parallel()

	for _, agent := range orchestratorRuntimes(t) {
		t.Run(string(agent), func(t *testing.T) {
			t.Parallel()

			result, err := InjectRoutingWithOptions(t.TempDir(), agent, RoutingOptions{})
			if err != nil {
				t.Fatalf("InjectRouting(%q) error = %v", agent, err)
			}
			prompt := deliveredGuidance(t, result.Files[0])
			for _, want := range []string{
				"The independent verifier is for concrete occasions only",
				"6. **Verification rule**: only a change that names a Task Size high-risk item gets an independent verifier after the change's own checks, as rarely as possible; a native tier, an unclear or failed assessment, and the writer's model or effort never add one by themselves",
				"**Verification trigger:** only a change whose Risk line names a high-risk item gets an independent verifier after the change's own checks, as rarely as possible",
				"verify per unit only when that unit names a high-risk item (its Risk line or the escalation over its actual diff), never because of the model or effort that wrote the code",
				"separate verifier, whatever model wrote the change",
			} {
				if !strings.Contains(prompt, want) {
					t.Errorf("installed orchestrator for %q is missing %q", agent, want)
				}
			}
			for _, retired := range []string{
				"small-model", "smaller-model", "a mini model", "low effort or",
				"high or unassessable", "**High or unclear**", "that tier wins",
			} {
				if strings.Contains(prompt, retired) {
					t.Errorf("installed orchestrator for %q keeps retired verifier trigger %q", agent, retired)
				}
			}
		})
	}
}

// TestOpenCodeWorkerReportIsNeverTheVerificationOfRecord keeps the writer's
// own contract consistent with S1: its report is self-verification, and the
// risk tier decides whether an independent verifier also runs.
func TestOpenCodeWorkerReportIsNeverTheVerificationOfRecord(t *testing.T) {
	t.Parallel()

	worker := assets.MustRead("opencode/agents/gentle-ai-worker.md")
	if strings.Contains(worker, "verification of record") {
		t.Fatal("OpenCode worker still calls its report the verification of record when RDD is on")
	}
	if !strings.Contains(worker, "a named high-risk item, not the risk tier alone, decides whether an independent verifier also runs") {
		t.Fatal("OpenCode worker does not say a named high-risk item decides the independent verifier (S9 C1: the tier alone never adds one)")
	}
}
