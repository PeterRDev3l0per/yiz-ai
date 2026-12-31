package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// codeIndex writes the part of an index of CodeGraph that the map reads.
func codeIndex(t *testing.T, root string, files map[string]string, statements string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(root, ".codegraph"), 0o755); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(filepath.Join(root, ".codegraph", "codegraph.db")))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE files (path TEXT PRIMARY KEY, language TEXT NOT NULL);
		CREATE TABLE nodes (id TEXT PRIMARY KEY, kind TEXT, name TEXT, qualified_name TEXT, file_path TEXT, language TEXT, start_line INTEGER, end_line INTEGER);
		CREATE TABLE edges (source TEXT, target TEXT, kind TEXT, metadata TEXT);`); err != nil {
		t.Fatal(err)
	}
	for path, language := range files {
		if _, err := db.Exec(`INSERT INTO files VALUES (?, ?)`, path, language); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO nodes VALUES (?, 'function', 'f', ?, ?, ?, 3, 12)`, path, "F."+path, path, language); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(statements); err != nil {
		t.Fatal(err)
	}
}

func TestCodeMapDrawsOnlyWhatTheCodeBacks(t *testing.T) {
	root := t.TempDir()
	for name, text := range map[string]string{"go.mod": "module example.com/app\n", "inner/go.mod": "// one\nmodule \"example.com/app/inner\"\n"} {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	codeIndex(t, root, map[string]string{
		"cmd/a.go": "go", "cmd/b.go": "go", "cmd/a_test.go": "go", "inner/lib/c.go": "go", "store/d.go": "go", "quiet/e.go": "go",
		"web/m.ts": "typescript", "web/n.ts": "typescript", "web/n.test.ts": "typescript", "py/test_x.py": "python",
	}, `INSERT INTO nodes VALUES
		('i1', 'import', 'example.com/app/inner/lib', '', 'cmd/a.go', 'go', 1, 1),
		('i2', 'import', 'example.com/app/quiet', '', 'cmd/a.go', 'go', 1, 1),
		('i3', 'import', 'fmt', '', 'cmd/a.go', 'go', 1, 1);
	INSERT INTO edges VALUES
		('cmd/a.go', 'inner/lib/c.go', 'calls', '{"resolvedBy":"exact-match"}'),
		('cmd/a.go', 'cmd/b.go', 'calls', '{"resolvedBy":"exact-match"}'),
		('cmd/b.go', 'store/d.go', 'calls', '{"resolvedBy":"instance-method"}'),
		('cmd/a_test.go', 'store/d.go', 'calls', '{"resolvedBy":"exact-match"}'),
		('web/m.ts', 'web/n.ts', 'imports', '{"resolvedBy":"file-path"}'),
		('web/n.ts', 'web/m.ts', 'calls', '{"resolvedBy":"exact-match"}'),
		('web/m.ts', 'store/d.go', 'calls', NULL),
		('web/m.ts', 'store/d.go', 'contains', NULL);`)

	var out bytes.Buffer
	if err := writeCodeMap(context.Background(), root, &out); err != nil {
		t.Fatal(err)
	}
	var got codeMap
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	name := func(i int) string { return got.Files[i].Path }
	links := []string{}
	for _, link := range got.Links {
		links = append(links, name(link[0])+" > "+name(link[1]))
	}
	if want := []string{"cmd/a.go > cmd/b.go", "cmd/a.go > inner/lib/c.go", "web/m.ts > web/n.ts"}; !reflect.DeepEqual(links, want) {
		t.Errorf("links = %q, want %q", links, want)
	}
	if len(got.Packages) != 1 || name(got.Packages[0].File) != "cmd/a.go" || got.Packages[0].Folder != "quiet" {
		t.Errorf("packages = %+v, want only cmd/a.go > quiet", got.Packages)
	}
	if got.Guessed != 3 || got.Tests != 3 || len(got.Files) != 7 || len(got.Functions) != 7 {
		t.Errorf("guessed %d, tests %d, files %d, functions %d", got.Guessed, got.Tests, len(got.Files), len(got.Functions))
	}
	if f := got.Functions[0]; f.Name != "F.cmd/a.go" || f.Line != 3 || f.Lines != 10 || got.Files[f.File].Lines != 12 {
		t.Errorf("function = %+v in %+v", f, got.Files[f.File])
	}
}

func TestCodeMapNeedsAnIndexAndNeverCreatesIt(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	err := writeCodeMap(context.Background(), ".", &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "no hay índice de CodeGraph en ") || !strings.HasSuffix(err.Error(), filepath.Base(root)) {
		t.Errorf("err = %v", err)
	}
	if left, _ := os.ReadDir(root); len(left) != 0 {
		t.Errorf("it left %v", left)
	}
	codeIndex(t, root, map[string]string{"a.py": "python"}, "")
	var out bytes.Buffer
	if err := writeCodeMap(context.Background(), ".", &out); err != nil || !strings.Contains(out.String(), `"a.py"`) {
		t.Errorf("a relative folder: %v %s", err, out.String())
	}
}
