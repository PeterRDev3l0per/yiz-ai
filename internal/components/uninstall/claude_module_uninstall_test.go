package uninstall

import (
	"os"
	"testing"

	"github.com/PeterRDev3l0per/yiz-ai/internal/backup"
)

// #5256 U2c: a complete Claude uninstall retires the user-global module pilot
// to the monolithic orchestrator; a narrower uninstall leaves it alone.

const claudeModuleUserText = "# My rules\n\nprefix text\n\nsuffix text\n"

// recordingSnapshotter records whether each planned path existed when the
// snapshot was taken, which precedes every uninstall write.
type recordingSnapshotter struct{ existed map[string]bool }

func (r *recordingSnapshotter) Create(snapshotDir string, paths []string) (backup.Manifest, error) {
	r.existed = map[string]bool{}
	for _, path := range paths {
		_, err := os.Lstat(path)
		r.existed[path] = err == nil
	}
	return backup.Manifest{}, os.MkdirAll(snapshotDir, 0o755)
}

func readTestFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
