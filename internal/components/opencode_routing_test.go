package components_test

import (
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/assets"
)

// OpenCode retains the parent orchestrator, even though phase commands and their subtask topology have been retired.
func TestOpenCodeRetainsParentRouting(t *testing.T) {
	content := assets.MustRead("opencode/orchestrator.md")
	for _, required := range []string{
		"Organic Driven Development Is The Default Workflow",
		"#### Delegation Triggers", // pain-point-iteration S9 C4 dropped "Mandatory" from the heading
		"Lossless Blocking Prompts",
	} {
		if !strings.Contains(content, required) {
			t.Errorf("OpenCode orchestrator missing %q", required)
		}
	}
	for _, retired := range []string{"sdd-init", "sdd-apply", "SDD Workflow"} {
		if strings.Contains(content, retired) {
			t.Errorf("OpenCode orchestrator retains %q", retired)
		}
	}
}
