package engram

import (
	"github.com/PeterRDev3l0per/yiz-ai/internal/installcmd"
	"github.com/PeterRDev3l0per/yiz-ai/internal/model"
	"github.com/PeterRDev3l0per/yiz-ai/internal/system"
)

func InstallCommand(profile system.PlatformProfile) ([][]string, error) {
	return installcmd.NewResolver().ResolveComponentInstall(profile, model.ComponentEngram)
}
