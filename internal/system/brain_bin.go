package system

import "os"

// BrainBinEnv names a caller-supplied yiz-brain executable (an absolute path).
// When set, the install uses that binary instead of acquiring yiz-brain, and
// dependency detection runs no tool: see DetectDependencies.
const BrainBinEnv = "YIZ_AI_BRAIN_BIN"

func callerSuppliesBrain() bool {
	return os.Getenv(BrainBinEnv) != ""
}
