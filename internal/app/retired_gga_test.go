package app

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// yiz-ai has no tools of its own to update: both former commands explain how
// yiz-ai itself is updated, whatever arguments follow them.
func TestUpdateAndUpgradeExplainHowToUpdateFromTheClone(t *testing.T) {
	for _, args := range [][]string{{"update"}, {"upgrade"}, {"upgrade", "--dry-run", "gga"}} {
		var out bytes.Buffer
		if err := RunArgs(args, &out); err != nil {
			t.Fatalf("%v: error = %v", args, err)
		}
		for _, want := range []string{"clon", "git pull", "./scripts/install.sh"} {
			if !strings.Contains(out.String(), want) {
				t.Errorf("%v: output missing %q:\n%s", args, want, out.String())
			}
		}
	}
}

func TestHelpOmitsUpdateAndUpgrade(t *testing.T) {
	var out bytes.Buffer
	printHelp(&out, "test")
	if regexp.MustCompile(`(?m)^\s+(update|upgrade)\b`).MatchString(out.String()) {
		t.Fatalf("help still lists update or upgrade:\n%s", out.String())
	}
}

// The retired component ID is the only mention left: old installs need it to
// drop the component and old backups to be restored.
func TestShippedFilesDoNotMentionGGA(t *testing.T) {
	root := filepath.Join("..", "..")
	mention := regexp.MustCompile(`(?i:\bgga|guardian[ -]angel)|GGA`)
	var found []string
	scan := func(path string) {
		content, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(string(content), "\n") {
			if mention.MatchString(line) {
				found = append(found, filepath.ToSlash(rel)+": "+strings.Join(strings.Fields(line), " "))
			}
		}
	}
	scan(filepath.Join(root, "README.md"))
	for _, dir := range []string{"cmd", "internal", "scripts", "docs", "e2e"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() {
				return err
			}
			// Tests may name what is gone, and media files are not text.
			switch filepath.Ext(path) {
			case ".md", ".sh", ".py", ".ps1", ".cmd", ".toml", ".json", ".js", ".ts", ".tsx", ".html", ".css", "":
			case ".go":
				if strings.HasSuffix(path, "_test.go") {
					return nil
				}
			default:
				return nil
			}
			scan(path)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	want := `internal/model/types.go: const ComponentRetiredReview ComponentID = "gga"`
	if len(found) != 1 || found[0] != want {
		t.Fatalf("mentions = %q, want only %q", found, want)
	}
}
