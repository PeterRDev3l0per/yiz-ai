package screens

import (
	"os"
	"testing"

	"github.com/PeterRDev3l0per/yiz-ai/internal/catalog"
	"github.com/PeterRDev3l0per/yiz-ai/internal/model"
)

// TestMain offers every agent: the suite covers the menus of all of them.
func TestMain(m *testing.M) {
	catalog.OfferAgentsForTest(model.AgentClaudeCode, model.AgentOpenCode, model.AgentGeminiCLI, model.AgentCodex)
	os.Exit(m.Run())
}
