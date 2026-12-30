package app

import (
	"os"
	"testing"

	"github.com/PeterRDev3l0per/yiz-ai/internal/catalog"
	"github.com/PeterRDev3l0per/yiz-ai/internal/components/brain"
	"github.com/PeterRDev3l0per/yiz-ai/internal/model"
)

// TestMain offers every agent: the suite covers the flows of all of them.
func TestMain(m *testing.M) {
	catalog.OfferAgentsForTest(model.AgentClaudeCode, model.AgentOpenCode, model.AgentGeminiCLI, model.AgentCodex)
	// yiz-brain is "present" whatever the machine running the tests has.
	brain.BrainLookPath = func(name string) (string, error) { return "/usr/local/bin/" + name, nil }
	os.Exit(m.Run())
}
