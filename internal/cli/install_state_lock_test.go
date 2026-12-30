package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/filelock"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/state"
	"github.com/gentleman-programming/gentle-ai/v5/internal/statecoord"
)

func TestPersistSyncManagedAssetStateReReadsLatestStateAfterLockContention(t *testing.T) {
	home := t.TempDir()
	held, err := filelock.Acquire(mustInstallStateLockPath(t, home))
	if err != nil {
		t.Fatal(err)
	}
	if err := persistSyncManagedAssetStateWithBackground(home, model.Selection{}, "sha256:current-writer", "", ""); err == nil || !strings.Contains(err.Error(), "acquire install state lock") {
		t.Fatalf("contended sync state persistence error = %v", err)
	}
	if err := state.Write(home, state.InstallState{Persona: "concurrent"}); err != nil {
		t.Fatal(err)
	}
	if err := held.Release(); err != nil {
		t.Fatal(err)
	}
	if err := persistSyncManagedAssetStateWithBackground(home, model.Selection{CommunityTools: []model.CommunityToolID{model.CommunityToolCodeGraph}}, "sha256:current-writer", "", ""); err != nil {
		t.Fatal(err)
	}
	got, err := state.Read(home)
	if err != nil || got.Persona != "concurrent" || got.ManagedAssetDigest != "sha256:current-writer" || !got.CommunityToolsConfigured || len(got.CommunityTools) != 1 || got.CommunityTools[0] != string(model.CommunityToolCodeGraph) {
		t.Fatalf("persisted sync state = %#v, err = %v", got, err)
	}
}

func TestPersistSyncManagedAssetStateRefusesCorruptLatestState(t *testing.T) {
	home := t.TempDir()
	if err := state.Write(home, state.InstallState{}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(state.Path(home), []byte("{not valid json\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := persistSyncManagedAssetStateWithBackground(home, model.Selection{}, "sha256:current-writer", "", ""); err == nil || !strings.Contains(err.Error(), "run `gentle-ai install`") {
		t.Fatalf("corrupt sync state persistence error = %v", err)
	}
}

func TestPersistInstallStateMergesExplicitAgentsFromLatestState(t *testing.T) {
	home := t.TempDir()
	held, err := filelock.Acquire(mustInstallStateLockPath(t, home))
	if err != nil {
		t.Fatal(err)
	}
	if err := state.Write(home, state.InstallState{InstalledAgents: []string{"opencode"}, Persona: "concurrent"}); err != nil {
		t.Fatal(err)
	}
	if err := held.Release(); err != nil {
		t.Fatal(err)
	}
	if err := persistInstallState(home, state.InstallState{InstalledAgents: []string{"codex"}}, []string{"codex"}, InstallFlags{Agents: []string{"codex"}}, "sha256:current-writer"); err != nil {
		t.Fatal(err)
	}
	got, err := state.Read(home)
	if err != nil || len(got.InstalledAgents) != 2 || got.InstalledAgents[0] != "opencode" || got.InstalledAgents[1] != "codex" || got.Persona != "concurrent" || got.ManagedAssetDigest != "sha256:current-writer" {
		t.Fatalf("persisted install state = %#v, err = %v", got, err)
	}
}

// TestInstallStateLockAcceptsSymlinkedHome is the proof for #3926: a home whose
// path crosses a symlink (macOS `/var` -> `/private/var`, a `mktemp -d` HOME)
// must take the lock on the resolved real path, so the no-follow walk still
// holds and the state lands under the real directory.
func TestInstallStateLockAcceptsSymlinkedHome(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("directory symlinks need elevated privileges on Windows")
	}
	real := t.TempDir()
	link := filepath.Join(t.TempDir(), "home-link")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	if err := persistInstallState(link, state.InstallState{InstalledAgents: []string{"codex"}}, []string{"codex"}, InstallFlags{Agents: []string{"codex"}}, "sha256:current-writer"); err != nil {
		t.Fatalf("persist under a symlinked home: %v", err)
	}
	persisted, err := state.Read(real)
	if err != nil {
		t.Fatalf("read state under the real home: %v", err)
	}
	if persisted.ManagedAssetDigest != "sha256:current-writer" {
		t.Fatalf("symlinked-home write did not persist under the real home: %#v", persisted)
	}
}

func mustInstallStateLockPath(t *testing.T, home string) string {
	t.Helper()
	lockPath, err := statecoord.LockPath(home)
	if err != nil {
		t.Fatalf("install state lock path: %v", err)
	}
	return lockPath
}

// The lock is a function of the resolved home alone, not of filesystem state.
func TestInstallStateLockPathIsStableAcrossStateDirectoryCreation(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("directory symlinks need elevated privileges on Windows")
	}
	real := t.TempDir()
	resolvedReal, err := filepath.EvalSymlinks(real)
	if err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "home-link")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	before := mustInstallStateLockPath(t, link)
	if err := os.MkdirAll(filepath.Dir(state.Path(real)), 0o755); err != nil {
		t.Fatal(err)
	}
	if after := mustInstallStateLockPath(t, link); after != before || after != state.Path(resolvedReal)+".lock" {
		t.Fatalf("lock path depends on filesystem state: before %s, after %s", before, after)
	}
	if _, err := statecoord.LockPath(filepath.Join(real, "missing-home")); err == nil {
		t.Fatal("a home that does not resolve must fail closed instead of guessing a lock path")
	}
}
