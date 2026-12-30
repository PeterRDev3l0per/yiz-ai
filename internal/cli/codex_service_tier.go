package cli

import (
	"errors"
	"os"

	"github.com/PeterRDev3l0per/yiz-ai/internal/components/brain"
	"github.com/PeterRDev3l0per/yiz-ai/internal/model"
	"github.com/PeterRDev3l0per/yiz-ai/internal/state"
)

// restoreCodexServiceTier selects the tier state recorded as written, which is
// also the tier yiz-ai manages. Invalid persisted values are dropped and
// never used to edit config.toml.
func restoreCodexServiceTier(selection *model.Selection, persisted state.InstallState) {
	tier := persisted.CodexServiceTier
	if !model.ValidCodexServiceTier(tier) {
		tier = ""
	}
	selection.CodexServiceTier, selection.CodexManagedServiceTier = tier, tier
}

// noteCodexServiceTier keeps the service tier a global yiz-brain injection left
// in Codex's config.toml. Results that wrote no Codex config are ignored.
func (s *runtimeState) noteCodexServiceTier(result brain.InjectionResult) {
	if s != nil && result.CodexServiceTier != nil {
		s.codexServiceTier = result.CodexServiceTier
	}
}

// recordCodexServiceTier stores yiz-brain's write result as the managed tier.
// nil means Codex config.toml was not written, so the previous value stays.
func recordCodexServiceTier(homeDir string, tier *string) error {
	if tier == nil {
		return nil
	}
	return withInstallStateLock(homeDir, func() error {
		latest, err := state.Read(homeDir)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if latest.CodexServiceTier == *tier {
			return nil
		}
		latest.CodexServiceTier = *tier
		return state.WriteReconciled(homeDir, latest)
	})
}
