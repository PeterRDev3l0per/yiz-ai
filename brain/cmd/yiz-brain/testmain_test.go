package main

import (
	"fmt"
	"os"
	"sync"
	"testing"
)

// TestMain keeps host bindings and legacy database recovery away from the
// developer's real data.
func TestMain(m *testing.M) {
	// Test subprocesses must never recover a developer's drive-root database.
	// Migration dispatch assertions install their own seam.
	migrateOrphanedDatabase = func(string) {}

	// Unrelated CLI subprocesses may deliberately have no writable temp root.
	// Retain the suite's temp root before individual tests change their env.
	tempRoot := os.TempDir()
	compatibilityBinary = newCompatibilityBinaryFixture(tempRoot)
	var dir string
	var once sync.Once
	hostBindingDataDir = func() string {
		once.Do(func() {
			var err error
			dir, err = os.MkdirTemp(tempRoot, "yiz-brain-hostbind-test-")
			if err != nil {
				fmt.Fprintf(os.Stderr, "create host binding dir: %v\n", err)
				os.Exit(1)
			}
		})
		return dir
	}
	code := m.Run()
	if err := compatibilityBinary.close(); err != nil {
		fmt.Fprintf(os.Stderr, "remove CLI fixture: %v\n", err)
		code = 1
	}
	if dir != "" {
		_ = os.RemoveAll(dir)
	}
	os.Exit(code)
}
