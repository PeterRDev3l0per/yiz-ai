package update

import (
	"context"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/gentleman-programming/gentle-ai/v5/internal/state"
	"github.com/gentleman-programming/gentle-ai/v5/internal/statecoord"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
)

func TestCheckAllWithCooldown_ConcurrentStateWritePreservesIt(t *testing.T) {
	home := t.TempDir()
	now := time.Date(2026, 6, 14, 12, 0, 0, 0, time.UTC)
	stale := now.Add(-7 * time.Hour)
	if err := state.Write(home, state.InstallState{
		LastUpdateCheck: &stale,
	}); err != nil {
		t.Fatalf("state.Write initial state: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	persistReached := make(chan struct{}, 1)
	releasePersist := make(chan struct{})
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(releasePersist) }) }
	t.Cleanup(release)
	actorADone := make(chan struct{})

	go func() {
		defer close(actorADone)
		checkAllWithCooldown(
			ctx,
			"1.0.0",
			system.PlatformProfile{OS: "darwin", PackageManager: "brew"},
			home,
			6*time.Hour,
			func() time.Time { return now },
			func(context.Context, string, system.PlatformProfile) []UpdateResult {
				return []UpdateResult{{Status: UpToDate}}
			},
			func(homeDir string, timestamp time.Time) error {
				persistReached <- struct{}{}
				select {
				case <-releasePersist:
					return persistLastUpdateCheck(homeDir, timestamp)
				case <-ctx.Done():
					return ctx.Err()
				}
			},
		)
	}()

	awaitSignal(t, ctx, persistReached, "actor A did not reach timestamp persistence before actor B writes state")

	if err := writePersonaUnderLock(home, "concurrent"); err != nil {
		t.Fatalf("actor B state write failed: %v", err)
	}

	intermediate, err := state.Read(home)
	if err != nil {
		t.Fatalf("state.Read after actor B: %v", err)
	}
	if intermediate.Persona != "concurrent" {
		t.Fatalf("actor B did not persist its write while actor A was blocked: got %q, want concurrent", intermediate.Persona)
	}
	if intermediate.LastUpdateCheck == nil || !intermediate.LastUpdateCheck.Equal(stale) {
		t.Fatalf("actor B changed the timestamp while writing state: got %v, want %v", intermediate.LastUpdateCheck, stale)
	}

	release()
	awaitSignal(t, ctx, actorADone, "actor A did not complete after its write boundary was released")

	final, err := state.Read(home)
	if err != nil {
		t.Fatalf("state.Read after actor A: %v", err)
	}
	if final.LastUpdateCheck == nil || !final.LastUpdateCheck.Equal(now) {
		t.Fatalf("last_update_check = %v, want %v after actor A writes", final.LastUpdateCheck, now)
	}
	if final.Persona != "concurrent" {
		t.Fatalf("stale cooldown write reverted actor B's persisted value: got %q, want concurrent", final.Persona)
	}
}

func TestCheckAllWithCooldown_ContendedPersistenceRejectsStateWrite(t *testing.T) {
	home := t.TempDir()
	now := time.Date(2026, 6, 14, 12, 0, 0, 0, time.UTC)
	stale := now.Add(-7 * time.Hour)
	initial := state.InstallState{
		LastUpdateCheck: &stale,
	}
	if err := state.Write(home, initial); err != nil {
		t.Fatalf("state.Write initial state: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	writerEntered := make(chan struct{}, 1)
	releaseWriter := make(chan struct{})
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(releaseWriter) }) }
	t.Cleanup(release)
	actorADone := make(chan struct{})

	go func() {
		defer close(actorADone)
		checkAllWithCooldown(
			ctx,
			"1.0.0",
			system.PlatformProfile{OS: "darwin", PackageManager: "brew"},
			home,
			6*time.Hour,
			func() time.Time { return now },
			func(context.Context, string, system.PlatformProfile) []UpdateResult {
				return []UpdateResult{{Status: UpToDate}}
			},
			func(homeDir string, timestamp time.Time) error {
				return persistLastUpdateCheckWithWriter(homeDir, timestamp, func(homeDir string, updated state.InstallState) error {
					writerEntered <- struct{}{}
					select {
					case <-releaseWriter:
						return state.WriteReconciled(homeDir, updated)
					case <-ctx.Done():
						return ctx.Err()
					}
				})
			},
		)
	}()

	awaitSignal(t, ctx, writerEntered, "actor A did not hold the install-state lock after updating the timestamp")
	before, err := state.Read(home)
	if err != nil {
		t.Fatalf("state.Read before contended actor B: %v", err)
	}

	if err := writePersonaUnderLock(home, "concurrent"); err == nil {
		t.Fatal("actor B unexpectedly wrote state while cooldown held the lock")
	}

	afterAttempt, err := state.Read(home)
	if err != nil {
		t.Fatalf("state.Read after contended actor B: %v", err)
	}
	if !reflect.DeepEqual(before, afterAttempt) {
		t.Fatalf("contended actor B changed persisted state: before %#v, after %#v", before, afterAttempt)
	}

	release()
	awaitSignal(t, ctx, actorADone, "actor A did not complete after its write boundary was released")

	afterActorA, err := state.Read(home)
	if err != nil {
		t.Fatalf("state.Read after actor A: %v", err)
	}
	if afterActorA.Persona != "" || afterActorA.LastUpdateCheck == nil || !afterActorA.LastUpdateCheck.Equal(now) {
		t.Fatalf("actor A state = %#v, want no persona with timestamp %v", afterActorA, now)
	}

	if err := writePersonaUnderLock(home, "concurrent"); err != nil {
		t.Fatalf("actor B retry state write failed: %v", err)
	}

	final, err := state.Read(home)
	if err != nil {
		t.Fatalf("state.Read after actor B retry: %v", err)
	}
	if final.Persona != "concurrent" || final.LastUpdateCheck == nil || !final.LastUpdateCheck.Equal(now) {
		t.Fatalf("final state = %#v, want the persona with timestamp %v", final, now)
	}
}

func awaitSignal(t *testing.T, ctx context.Context, signal <-chan struct{}, message string) {
	t.Helper()
	select {
	case <-signal:
	case <-ctx.Done():
		t.Fatalf("%s: %v", message, ctx.Err())
	}
}

// writePersonaUnderLock is the competing writer: it mutates one field under the
// canonical install-state lock, as every other state writer does.
func writePersonaUnderLock(home, persona string) error {
	return statecoord.WithLock(home, func() error {
		current, err := state.Read(home)
		if err != nil {
			return err
		}
		current.Persona = persona
		return state.Write(home, current)
	})
}
