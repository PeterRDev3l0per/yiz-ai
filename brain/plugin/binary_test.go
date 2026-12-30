package plugin_test

import (
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

func buildEngramBinary(t *testing.T) string {
	t.Helper()
	name := "engram"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	bin := filepath.Join(t.TempDir(), name)
	cmd := exec.Command("go", "build", "-o", bin, "./cmd/engram")
	cmd.Dir = repoRoot(t)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build engram: %v\n%s", err, out)
	}
	return bin
}
