package persona

import (
	"os"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/testenv"
)

// TestMain neutralizes ambient agent runtime-dir overrides such as
// OPENCODE_CONFIG_DIR before any test runs: adapter config-path resolution
// reads them directly from the environment, bypassing whatever t.TempDir()
// home a test passes in.
func TestMain(m *testing.M) {
	testenv.Isolate()
	os.Exit(m.Run())
}
