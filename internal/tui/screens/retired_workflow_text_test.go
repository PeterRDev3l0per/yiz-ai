package screens

import (
	"regexp"
	"testing"

	"github.com/PeterRDev3l0per/yiz-ai/internal/model"
)

// TestScreensShowNoRetiredWorkflowText guards S2 of the SDD retirement: no
// screen offers SDD or OpenSpec as a current feature.
func TestScreensShowNoRetiredWorkflowText(t *testing.T) {
	retired := regexp.MustCompile(`(?i)sdd|openspec`)
	for name, view := range map[string]string{
		"complete":            RenderComplete(CompletePayload{ConfiguredAgents: 1, InstalledComponents: 1}),
		"preset":              RenderPreset(model.PresetEcosystemOnly, 0),
		"opencode background": RenderOpenCodeBackground(0),

		"uninstall yiz-brain scope": RenderUninstallBrainScope(false, model.BrainUninstallScopeGlobal, 0),
	} {
		if match := retired.FindString(view); match != "" {
			t.Errorf("%s screen shows retired workflow text %q:\n%s", name, match, view)
		}
	}
}

func TestEcosystemPresetDescribesItsComponents(t *testing.T) {
	view := RenderPreset(model.PresetEcosystemOnly, 0)
	if !regexp.MustCompile(`Memoria, skills, documentación al día y revisión de cambios`).MatchString(view) {
		t.Fatalf("Dev Stack description does not list its components:\n%s", view)
	}
}
