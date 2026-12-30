package cli

import "github.com/PeterRDev3l0per/yiz-ai/internal/statecoord"

func withInstallStateLock(homeDir string, operation func() error) error {
	return statecoord.WithLock(homeDir, operation)
}
