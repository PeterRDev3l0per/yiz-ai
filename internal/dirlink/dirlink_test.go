package dirlink

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLinksLeadToTheFolder(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "a & b", "skill")
	if err := os.MkdirAll(source, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(source, "SKILL.md")
	if err := os.WriteFile(file, []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, link := range map[string]func(string, string) error{"made": Make, "junction": Junction} {
		path := filepath.Join(root, name)
		if err := link(source, path); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !Is(path) {
			t.Errorf("%s is not recognised as a link", name)
		}
		if to, err := os.Readlink(path); err != nil || to != source {
			t.Errorf("%s leads to %q, %v, want %q", name, to, err, source)
		}
		want, err := Resolve(file)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := Resolve(filepath.Join(path, "SKILL.md")); err != nil || got != want {
			t.Errorf("%s really leads to %q, %v, want %q", name, got, err, want)
		}
		if data, err := os.ReadFile(filepath.Join(path, "SKILL.md")); err != nil || string(data) != "mine" {
			t.Errorf("%s: %q, %v", name, data, err)
		}
		if err := os.Remove(path); err != nil {
			t.Error(err)
		}
	}
	if Is(source) || Is(file) || Is(filepath.Join(root, "none")) {
		t.Error("something that is not a link counts as one")
	}
	if _, err := os.Stat(file); err != nil {
		t.Errorf("removing the link touched the folder: %v", err)
	}
}
