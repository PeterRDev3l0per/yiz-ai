//go:build unix

package filelock

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"syscall"
	"testing"

	"golang.org/x/sys/unix"
)

// sameDirectory reports whether the open file descriptor and the directory
// at path refer to the exact same underlying inode, so an anchor comparison
// does not depend on path string equality.
func sameDirectory(t *testing.T, fd int, path string) bool {
	t.Helper()
	var fdStat unix.Stat_t
	if err := unix.Fstat(fd, &fdStat); err != nil {
		t.Fatal(err)
	}
	pathStat, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	pathSys, ok := pathStat.Sys().(*syscall.Stat_t)
	if !ok {
		t.Fatal("path stat does not expose syscall.Stat_t")
	}
	return uint64(fdStat.Dev) == uint64(pathSys.Dev) && fdStat.Ino == pathSys.Ino
}

func TestAcquireRejectsSymlinkAndPreservesTarget(t *testing.T) {
	target := filepath.Join(t.TempDir(), "external-target")
	want := []byte("external data must not be lock metadata\n")
	if err := os.WriteFile(target, want, 0o600); err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(t.TempDir(), "state", "LOCK")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}

	if _, err := acquire(path); err == nil {
		t.Fatal("acquire(symlink) succeeded")
	}
	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("external target changed: got %q, want %q", got, want)
	}
}

func TestAcquireRejectsSymlinkedParentAndPreservesTarget(t *testing.T) {
	externalStore := filepath.Join(t.TempDir(), "external-store")
	if err := os.MkdirAll(externalStore, 0o755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(externalStore, "LOCK")
	want := []byte("external data must not be lock metadata\n")
	if err := os.WriteFile(target, want, 0o600); err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(t.TempDir(), "state", "LOCK")
	if err := os.Symlink(externalStore, filepath.Dir(path)); err != nil {
		t.Fatal(err)
	}

	if _, err := acquire(path); err == nil {
		t.Fatal("acquire(symlinked parent) succeeded")
	}
	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("external target changed through parent: got %q, want %q", got, want)
	}
}

func TestAcquireRejectsSymlinkSwapAtOpenBoundary(t *testing.T) {
	target := filepath.Join(t.TempDir(), "external-target")
	want := []byte("external data must not be lock metadata\n")
	if err := os.WriteFile(target, want, 0o600); err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(t.TempDir(), "state", "LOCK")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("old lock\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	previousHook := beforeOpen
	beforeOpen = func(openPath string) {
		if openPath != path {
			t.Fatalf("secure open path = %q, want %q", openPath, path)
		}
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, path); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { beforeOpen = previousHook })

	if _, err := acquire(path); err == nil {
		t.Fatal("acquire(symlink swap) succeeded")
	}
	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("external target changed after swap: got %q, want %q", got, want)
	}
}

func TestAcquireRejectsNonRegularUnixObject(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state", "LOCK")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := acquire(path); err == nil {
		t.Fatal("acquire(directory) succeeded")
	}
}

func TestAcquireCreatesAndReopensWithoutChangingPermissions(t *testing.T) {
	path := filepath.Join(canonicalTempDir(t), "state", "LOCK")
	first, err := acquire(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := first.Release(); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o640); err != nil {
		t.Fatal(err)
	}

	second, err := acquire(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := second.Release(); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o640 {
		t.Fatalf("LOCK permissions = %#o, want 0640", got)
	}
}

func TestAcquireAllowsSearchOnlyAncestor(t *testing.T) {
	root := canonicalTempDir(t)
	ancestor := filepath.Join(root, "search-only")
	path := filepath.Join(ancestor, "state", "LOCK")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(ancestor, 0o111); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(ancestor, 0o700); err != nil {
			t.Error(err)
		}
	})

	lock, err := acquire(path)
	if err != nil {
		t.Fatalf("acquire(search-only ancestor): %v", err)
	}
	if err := lock.Release(); err != nil {
		t.Fatal(err)
	}
}

func TestBusyLockProbePreservesExistingUnixInodeAndMetadata(t *testing.T) {
	path := filepath.Join(canonicalTempDir(t), "state", "LOCK")
	held, err := acquire(path)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Release()
	beforePayload, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	beforeInfo, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	beforeStat := beforeInfo.Sys().(*syscall.Stat_t)

	if _, err := acquire(path); !errors.Is(err, ErrContended) {
		t.Fatalf("busy acquisition = %v, want ErrContended", err)
	}

	afterPayload, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	afterInfo, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	afterStat := afterInfo.Sys().(*syscall.Stat_t)
	if beforeStat.Ino != afterStat.Ino || beforeInfo.ModTime() != afterInfo.ModTime() || !reflect.DeepEqual(beforePayload, afterPayload) {
		t.Fatalf("busy probe mutated LOCK: inode %d/%d mtime %s/%s", beforeStat.Ino, afterStat.Ino, beforeInfo.ModTime(), afterInfo.ModTime())
	}
}

func TestOpenParentRefusesASymlinkedAncestor(t *testing.T) {
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	real := filepath.Join(base, "real", "store")
	if err := os.MkdirAll(real, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(base, "real"), filepath.Join(base, "alias")); err != nil {
		t.Fatal(err)
	}
	aliased := filepath.Join(base, "alias", "store")

	if _, err := openParent(aliased); err == nil {
		t.Fatal("the root-anchored walk traversed a symlinked ancestor; O_NOFOLLOW protection is gone")
	}

	fd, err := openParent(real)
	if err != nil {
		t.Fatalf("the root-anchored walk refused a fully resolved path: %v", err)
	}
	defer unix.Close(fd)
	if !sameDirectory(t, fd, real) {
		t.Fatal("the root-anchored walk opened the wrong directory")
	}
}

func TestAcquireRefusesARawAliasedDirectory(t *testing.T) {
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(base, "real", "store"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(base, "real"), filepath.Join(base, "alias")); err != nil {
		t.Fatal(err)
	}

	if _, err := acquire(filepath.Join(base, "alias", "store", "LOCK")); err == nil {
		t.Fatal("a lock path with a symlinked ancestor was accepted")
	}
	lock, err := acquire(filepath.Join(base, "real", "store", "LOCK"))
	if err != nil {
		t.Fatalf("the resolved spelling of the same lock path was refused: %v", err)
	}
	if err := lock.Release(); err != nil {
		t.Fatal(err)
	}
}

func TestEnvironmentalRefusalIsNotContention(t *testing.T) {
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(base, "real", "store"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(base, "real"), filepath.Join(base, "alias")); err != nil {
		t.Fatal(err)
	}

	_, err = acquire(filepath.Join(base, "alias", "store", "LOCK"))
	if err == nil {
		t.Fatal("a lock path with a symlinked ancestor was accepted")
	}
	var preAcquisition *PreAcquisitionError
	if !errors.As(err, &preAcquisition) {
		t.Fatalf("environmental refusal = %T %v, want PreAcquisitionError", err, err)
	}
	if errors.Is(err, ErrContended) {
		t.Fatalf("environmental refusal claims contention: %v", err)
	}
}
