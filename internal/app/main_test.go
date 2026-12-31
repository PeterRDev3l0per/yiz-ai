package app

import (
	"os"
	"testing"

	"github.com/PeterRDev3l0per/yiz-ai/internal/catalog"
	"github.com/PeterRDev3l0per/yiz-ai/internal/cli"
	"github.com/PeterRDev3l0per/yiz-ai/internal/components/brain"
	"github.com/PeterRDev3l0per/yiz-ai/internal/model"
)

// TestMain offers every agent: the suite covers the flows of all of them.
func TestMain(m *testing.M) {
	// "yiz-ai panel" starts its own program as a server, and here that program
	// is this one: it would run every test again in the background.
	if len(os.Args) > 1 && os.Args[1] == "panel" {
		os.Exit(0)
	}
	catalog.OfferAgentsForTest(model.AgentClaudeCode, model.AgentOpenCode, model.AgentGeminiCLI, model.AgentCodex)
	// yiz-brain is "present" whatever the machine running the tests has.
	brain.BrainLookPath = func(name string) (string, error) { return "/usr/local/bin/" + name, nil }
	// The installer must not start a real panel from a test.
	cli.StartPanel = func(string, string) error { return nil }
	os.Exit(m.Run())
}
