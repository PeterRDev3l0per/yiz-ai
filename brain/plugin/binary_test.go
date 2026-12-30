package plugin_test

import (
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

func buildYizBrainBinary(t *testing.T) string {
	t.Helper()
	name := "yiz-brain"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	bin := filepath.Join(t.TempDir(), name)
	cmd := exec.Command("go", "build", "-o", bin, "./cmd/yiz-brain")
	cmd.Dir = repoRoot(t)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build yiz-brain: %v\n%s", err, out)
	}
	return bin
}
