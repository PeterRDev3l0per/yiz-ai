package setup

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	brain "github.com/PeterRDev3l0per/yiz-ai/brain"
)

// marketplaceName is the name both plugin manifests declare.
const marketplaceName = "yiz-brain"

// marketplaceDir is where setup writes the local plugin marketplace.
func marketplaceDir() (string, error) {
	dataDir := strings.TrimSpace(os.Getenv("YIZ_BRAIN_DATA_DIR"))
	if dataDir == "" {
		home, err := userHomeDir()
		if err != nil {
			return "", err
		}
		dataDir = filepath.Join(home, ".yiz-brain")
	}
	return filepath.Abs(filepath.Join(dataDir, "marketplace"))
}

// writeMarketplace refreshes the local marketplace from the embedded plugins.
func writeMarketplace() (string, error) {
	root, err := marketplaceDir()
	if err != nil {
		return "", err
	}
	err = fs.WalkDir(brain.Marketplace, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		target := filepath.Join(root, filepath.FromSlash(path))
		if entry.IsDir() {
			return os.MkdirAll(target, 0o700)
		}
		data, err := brain.Marketplace.ReadFile(path)
		if err != nil {
			return err
		}
		mode := os.FileMode(0o600)
		if strings.HasSuffix(path, ".sh") {
			mode = 0o700
		}
		if err := os.WriteFile(target, data, mode); err != nil {
			return err
		}
		return os.Chmod(target, mode)
	})
	return root, err
}
