package app_test

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// componentPackages returns the directories under internal/components that
// contain Go files, i.e. the component packages.
func componentPackages(t *testing.T) map[string]bool {
	t.Helper()
	root := filepath.Join("..", "components")
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatalf("read %s: %v", root, err)
	}
	packages := map[string]bool{}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		goFiles, err := filepath.Glob(filepath.Join(root, entry.Name(), "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		if len(goFiles) > 0 {
			packages[entry.Name()] = true
		}
	}
	return packages
}

// architectureComponentTree returns the packages listed under `  components/`
// in the docs/arquitectura.md tree: the leading `name/` fields of each deeper
// indented line, skipping blank lines and stopping at the next nonblank
// sibling of components/. Names are taken
// whole, whatever their spelling, so an invented entry is reported instead of
// skipped; a line that does not start with a `name/` field fails the test.
func architectureComponentTree(t *testing.T, content string) []string {
	t.Helper()
	var names []string
	inTree := false
	for _, line := range strings.Split(content, "\n") {
		if !inTree {
			inTree = strings.HasPrefix(line, "  components/")
			continue
		}
		if strings.TrimSpace(line) == "" {
			continue
		}
		if !strings.HasPrefix(line, "    ") {
			break
		}
		fields := strings.Fields(line)
		if len(fields) == 0 || !strings.HasSuffix(fields[0], "/") {
			t.Errorf("docs/arquitectura.md components tree: unrecognized entry %q", strings.TrimSpace(line))
			continue
		}
		for _, field := range fields {
			if !strings.HasSuffix(field, "/") {
				break
			}
			names = append(names, strings.TrimSuffix(field, "/"))
		}
	}
	if !inTree {
		t.Fatal("docs/arquitectura.md: `  components/` tree entry not found")
	}
	return names
}

func diffPackages(listed []string, actual map[string]bool, checkMissing bool) (missing, invented []string) {
	seen := map[string]bool{}
	for _, name := range listed {
		seen[name] = true
		if !actual[name] {
			invented = append(invented, name)
		}
	}
	if checkMissing {
		for name := range actual {
			if !seen[name] {
				missing = append(missing, name)
			}
		}
	}
	sort.Strings(missing)
	sort.Strings(invented)
	return missing, invented
}

func TestComponentTreesMatchPackages(t *testing.T) {
	actual := componentPackages(t)

	read := func(name string) string {
		content, err := os.ReadFile(filepath.Join("..", "..", name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		return string(content)
	}

	// docs/arquitectura.md carries the full package tree: compare 1:1.
	missing, invented := diffPackages(architectureComponentTree(t, read("docs/arquitectura.md")), actual, true)
	if len(missing) > 0 || len(invented) > 0 {
		t.Errorf("docs/arquitectura.md components tree drifted from internal/components\nmissing: %v\ninvented: %v", missing, invented)
	}
}

func TestComponentParsersReportInventedNamesOfAnyShape(t *testing.T) {
	actual := map[string]bool{"communitytool": true, "yiz-brain": true}

	tree := "  components/              Per-component logic\n    yiz-brain/  ghost-pkg/\n    Ghost.Pkg/             Invented\n\n    ghost/                 After a blank line\n  skillregistry/\n"
	_, invented := diffPackages(architectureComponentTree(t, tree), actual, true)
	if got := strings.Join(invented, ","); got != "Ghost.Pkg,ghost,ghost-pkg" {
		t.Fatalf("architecture tree invented = %q, want %q", got, "Ghost.Pkg,ghost,ghost-pkg")
	}
}

func TestArchitectureComponentTreeParsesOnlyComponents(t *testing.T) {
	content := "internal/\n  catalog/                 Registry (agents, skills/)\n  components/              Per-component logic\n" +
		"    yiz-brain/  skills/\n    filemerge/             Marker-based install/inject merging\n    ghost_pkg/             Invented\n  skillregistry/           Refresh\n    nested/\n"
	listed := architectureComponentTree(t, content)
	if got := strings.Join(listed, ","); got != "yiz-brain,skills,filemerge,ghost_pkg" {
		t.Fatalf("architectureComponentTree = %q, want %q", got, "yiz-brain,skills,filemerge,ghost_pkg")
	}
	missing, invented := diffPackages(listed, map[string]bool{"yiz-brain": true, "skills": true, "uninstall": true}, true)
	if strings.Join(missing, ",") != "uninstall" || strings.Join(invented, ",") != "filemerge,ghost_pkg" {
		t.Fatalf("diffPackages missing=%v invented=%v, want [uninstall] [filemerge ghost_pkg]", missing, invented)
	}
}

// componentRef captures the full path segment after internal/components/, up
// to whitespace, a slash or Markdown/prose punctuation.
