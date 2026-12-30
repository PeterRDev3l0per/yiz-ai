package filelock

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// canonicalTempDir resolves the temp root because the secure open walk refuses
// a symlinked component, and macOS keeps its temp root behind /var.
func canonicalTempDir(t *testing.T) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func TestAcquireIsExclusiveUntilReleased(t *testing.T) {
	path := filepath.Join(canonicalTempDir(t), "nested", "state.lock")
	held, err := Acquire(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Acquire(path); !errors.Is(err, ErrContended) {
		t.Fatalf("second acquisition = %v, want ErrContended", err)
	}
	if err := held.Release(); err != nil {
		t.Fatal(err)
	}
	if err := held.Release(); err != nil {
		t.Fatalf("second release = %v, want nil", err)
	}
	if after, err := os.ReadFile(path); err != nil || len(after) != 0 {
		t.Fatalf("released payload = %q err=%v, want empty", after, err)
	}
	again, err := Acquire(path)
	if err != nil {
		t.Fatalf("acquisition after release = %v", err)
	}
	if err := again.Release(); err != nil {
		t.Fatal(err)
	}
}
