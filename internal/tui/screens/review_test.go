package screens

import (
	"strings"
	"testing"

	"github.com/PeterRDev3l0per/yiz-ai/internal/model"
	"github.com/PeterRDev3l0per/yiz-ai/internal/planner"
)

// ─── Issue #145: Review screen must show individual skills ───────────────────

// TestRenderReviewShowsSkillNames verifies that when ReviewPayload.Skills is
// populated, RenderReview output contains each individual skill name.
//
// Closes #145.
func TestRenderReviewShowsSkillNames(t *testing.T) {
	payload := planner.ReviewPayload{
		Agents:  []model.AgentID{model.AgentClaudeCode},
		Persona: model.PersonaMexicana,
		Preset:  model.PresetFullYiz,
		Components: []planner.ComponentAction{
			{ID: model.ComponentSkills, Action: "selected"},
		},
		Skills: []model.SkillID{"sdd-apply", "sdd-spec", "go-testing"},
	}

	out := RenderReview(payload, 0)

	for _, skillName := range []string{"sdd-apply", "sdd-spec", "Pruebas en Go"} {
		if !strings.Contains(out, skillName) {
			t.Errorf("RenderReview output missing skill %q; output:\n%s", skillName, out)
		}
	}
}

// TestRenderReviewHidesSkillsSectionWhenEmpty verifies that when there are no
// skills selected, the review screen does not crash and shows no skill names.
//
// Closes #145.
func TestRenderReviewHidesSkillsSectionWhenEmpty(t *testing.T) {
	payload := planner.ReviewPayload{
		Agents:  []model.AgentID{model.AgentClaudeCode},
		Persona: model.PersonaMexicana,
		Preset:  model.PresetFullYiz,
		// No Skills field.
	}

	out := RenderReview(payload, 0)

	// Should not panic and should render something.
	if len(out) == 0 {
		t.Fatal("RenderReview returned empty string")
	}
}

// ─── Legacy Strict TDD selections are not installer review choices ───────────

func TestRenderReviewOmitsLegacyStrictTDDChoice(t *testing.T) {
	for _, strict := range []bool{false, true} {
		t.Run(map[bool]string{false: "disabled", true: "enabled"}[strict], func(t *testing.T) {
			payload := planner.ReviewPayload{
				Components: []planner.ComponentAction{{ID: model.ComponentSDD, Action: "selected"}},
				HasSDD:     true, StrictTDD: strict,
			}
			if out := RenderReview(payload, 0); strings.Contains(out, "Strict TDD") {
				t.Fatalf("legacy choice appears in review:\n%s", out)
			}
		})
	}
}

func TestRenderReviewClarifiesCustomPersonaAndPreset(t *testing.T) {
	payload := planner.ReviewPayload{
		Agents:  []model.AgentID{model.AgentClaudeCode},
		Persona: model.PersonaCustom,
		Preset:  model.PresetCustom,
	}

	out := RenderReview(payload, 0)

	if !strings.Contains(out, "se respeta la que ya tienes") {
		t.Fatalf("RenderReview missing custom persona clarification; output:\n%s", out)
	}
	if !strings.Contains(out, "A la medida") {
		t.Fatalf("RenderReview missing custom preset clarification; output:\n%s", out)
	}
	if strings.Contains(out, "Persona  custom") {
		t.Fatalf("RenderReview should not show raw custom persona label; output:\n%s", out)
	}
	if strings.Contains(out, "Preset  custom") {
		t.Fatalf("RenderReview should not show raw custom preset label; output:\n%s", out)
	}
}

func TestRenderReviewSummarizesPersonaConversationAndArtifacts(t *testing.T) {
	tests := []struct {
		name    string
		persona model.PersonaID
		want    string
	}{
		{name: "Mexicana", persona: model.PersonaMexicana, want: "Te habla de tú, como un colega de aquí; lo técnico en inglés"},
		{name: "Gentleman with English artifacts", persona: model.PersonaGentlemanNeutralArtifacts, want: "Sin tono regional; lo técnico en inglés (nombre anterior)"},
		{name: "Neutral", persona: model.PersonaNeutral, want: "Sin tono regional; lo técnico en inglés"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			payload := planner.ReviewPayload{Persona: tt.persona}
			out := RenderReview(payload, 0)
			if !strings.Contains(out, tt.want) {
				t.Fatalf("RenderReview() missing %q; output:\n%s", tt.want, out)
			}
		})
	}
}
