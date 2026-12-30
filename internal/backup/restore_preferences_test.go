package backup

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A backup taken before a skill was linked holds paths that now lead into the
// owner's ~/yiz folder. Restoring it must leave that folder alone.
func TestRestoreNeverWritesIntoTheOwnersFolder(t *testing.T) {
	for _, compressed := range []bool{true, false} {
		home := t.TempDir()
		overrideHomeForBackup(t, home)
		skill := filepath.Join(home, ".claude", "skills", "mine")
		old, created := filepath.Join(skill, "SKILL.md"), filepath.Join(skill, "notes.md")
		normal := filepath.Join(home, ".claude", "CLAUDE.md")
		for _, dir := range []string{skill, filepath.Join(home, "yiz", "skills")} {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		put := func(path, text string) {
			if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		put(old, "core")
		put(normal, "before")
		manifest, err := Snapshotter{now: time.Now}.Create(filepath.Join(home, "backups", "one"), []string{old, normal, created})
		if err != nil {
			t.Fatal(err)
		}
		if !compressed {
			extracted := filepath.Join(home, "backups", "plain")
			if _, err := ExtractArchive(filepath.Join(manifest.RootDir, ArchiveFilename), extracted); err != nil {
				t.Fatal(err)
			}
			manifest.Compressed = false
			for i, entry := range manifest.Entries {
				if entry.Existed {
					manifest.Entries[i].SnapshotPath = filepath.Join(extracted, filepath.FromSlash(entry.SnapshotPath))
				}
			}
		}

		mine := filepath.Join(home, "yiz", "skills", "mine")
		if err := os.RemoveAll(skill); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(mine, 0o755); err != nil {
			t.Fatal(err)
		}
		put(filepath.Join(mine, "SKILL.md"), "mine")
		put(filepath.Join(mine, "notes.md"), "my notes")
		put(normal, "after")
		if err := os.Symlink(mine, skill); err != nil {
			t.Fatal(err)
		}

		if err := (RestoreService{}).Restore(manifest); err != nil {
			t.Fatal(err)
		}
		for path, want := range map[string]string{filepath.Join(mine, "SKILL.md"): "mine", filepath.Join(mine, "notes.md"): "my notes", normal: "before"} {
			if got, err := os.ReadFile(path); err != nil || string(got) != want {
				t.Errorf("compressed=%v: %s = %q, %v; want %q", compressed, path, got, err, want)
			}
		}
	}
}
