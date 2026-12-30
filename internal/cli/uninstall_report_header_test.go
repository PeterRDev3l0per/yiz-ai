package cli

import (
	"strings"
	"testing"

	componentuninstall "github.com/PeterRDev3l0per/yiz-ai/internal/components/uninstall"
	"github.com/PeterRDev3l0per/yiz-ai/internal/model"
)

// A batch that failed for one agent must not open with "complete". The user
// reads the header before the manual-cleanup detail printed further down.
func TestRenderUninstallReportHeaderNamesAPartialBatch(t *testing.T) {
	report := RenderUninstallReport(componentuninstall.Result{
		FailedAgents: []model.AgentID{model.AgentGeminiCLI},
	})
	header := strings.SplitN(report, "\n", 2)[0]
	if !strings.Contains(header, "completada en parte") {
		t.Fatalf("header = %q, want it to name the batch as partial", header)
	}
	if !strings.Contains(header, "Gemini") && !strings.Contains(header, "gemini") {
		t.Fatalf("header = %q, want it to name the failed agent", header)
	}
}

func TestRenderUninstallReportHeaderStaysCompleteWhenNothingFailed(t *testing.T) {
	report := RenderUninstallReport(componentuninstall.Result{})
	header := strings.SplitN(report, "\n", 2)[0]
	if header != "Desinstalación completada" {
		t.Fatalf("header = %q, want the unchanged complete header", header)
	}
}
