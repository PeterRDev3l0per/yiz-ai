//go:build !windows

package tui

import (
	"os"
	"testing"

	"github.com/PeterRDev3l0per/yiz-ai/internal/catalog"
	"github.com/PeterRDev3l0per/yiz-ai/internal/model"
)

// TestMain gives the suite an empty home: the confirm screens read the saved
// telemetry choice and save a changed one.
func TestMain(m *testing.M) {
	_ = os.Unsetenv("YIZ_AI_HOME")
	home, err := os.MkdirTemp("", "yiz-ai-tui-home-")
	if err != nil {
		panic(err)
	}
	if err := os.Setenv("HOME", home); err != nil {
		panic(err)
	}
	// The suite covers the menus of every agent; offered_test.go covers what
	// is offered today.
	catalog.OfferAgentsForTest(model.AgentClaudeCode, model.AgentOpenCode, model.AgentGeminiCLI, model.AgentCodex)
	code := m.Run()
	_ = os.RemoveAll(home)
	os.Exit(code)
}
