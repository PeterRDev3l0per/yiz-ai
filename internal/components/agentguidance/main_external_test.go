package agentguidance_test

import (
	"os"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/codex"
	"github.com/gentleman-programming/gentle-ai/v5/internal/testenv"
)

// TestMain neutralizes ambient agent runtime-dir overrides (PI_CODING_AGENT_DIR
// and friends): this package's many catalog.AllAgents() loops resolve Pi's
// config path, and a developer shell exporting that var would otherwise
// redirect these tests into the real ~/.pi. It also pins a supported Codex
// runtime version, because the Codex GPT-5.6 check shells out to
// `codex --version` and would otherwise let the host binary decide results.
func TestMain(m *testing.M) {
	testenv.Isolate()
	_ = codex.SetRuntimeVersionCommandForTest("codex-cli 0.144.0", nil)
	os.Exit(m.Run())
}
