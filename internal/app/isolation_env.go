package app

import (
	"os"

	"github.com/PeterRDev3l0per/yiz-ai/internal/backup"
	"github.com/PeterRDev3l0per/yiz-ai/internal/components/engram"
	"github.com/PeterRDev3l0per/yiz-ai/internal/state"
)

// validateIsolationEnv rejects an invalid YIZ_AI_HOME or
// YIZ_AI_ENGRAM_BIN before detection or any write, then
// applies YIZ_AI_HOME to backup checks.
func validateIsolationEnv() error {
	for _, validate := range []func() error{state.ValidateHomeEnv, engram.ValidateCallerBinary} {
		if err := validate(); err != nil {
			return err
		}
	}
	applyStateHome()
	return nil
}

// applyStateHome points backup deletion checks at YIZ_AI_HOME/backups,
// where install and sync write backups when that variable is set.
func applyStateHome() {
	if os.Getenv(state.HomeEnv) == "" {
		return
	}
	backup.BackupRootFn = func() (string, error) { return state.BackupsDir(""), nil }
}
