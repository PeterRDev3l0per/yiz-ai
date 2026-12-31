package main

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// codeMap is what the code of a project has and which file uses which, read
// from the index that CodeGraph keeps. Positions point into Files.
type codeMap struct {
	Files     []codeFile     `json:"files"`
	Functions []codeFunction `json:"functions"`
	Links     [][2]int       `json:"links"`
	Packages  []codePackage  `json:"packages"` // folders imported without a known file
	Tests     int            `json:"tests"`    // files left out
	Guessed   int            `json:"guessed"`  // pairs of files joined only by a name
}

type codeFile struct {
	Path     string `json:"path"`
	Language string `json:"language"`
	Lines    int    `json:"lines"`
}

type codeFunction struct {
	File  int    `json:"file"`
	Name  string `json:"name"`
	Line  int    `json:"line"`
	Lines int    `json:"lines"`
}

type codePackage struct {
	File   int    `json:"file"`
	Folder string `json:"folder"`
}

var (
	aside     = regexp.MustCompile(`(?i)(_test\.\w+|\.(test|spec)\.\w+|[a-z]Tests?\.(java|kt|cs|swift)|\.min\.(js|css))$|(^|/)test_[^/]+\.py$|(^|/)(tests?|testdata|__tests__|e2e|fixtures|vendor|node_modules)/`)
	goModule  = regexp.MustCompile(`(?m)^module\s+"?([^\s"]+)`)
	byPackage = []string{"go", "java", "kotlin", "csharp", "scala"} // files of one folder see each other without importing
)

func cmdCodeMap() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "uso: yiz-brain code-map <carpeta>")
		exitFunc(2)
		return
	}
	if err := writeCodeMap(context.Background(), os.Args[2], os.Stdout); err != nil {
		fatal(err)
	}
}

// writeCodeMap reads the index and never changes it. CodeGraph joins many calls
// by the name alone, so a call to the push of a list may end in an unrelated
// function called push. Only the pairs that the code itself backs are links: an
// import, or two files of the same package.
func writeCodeMap(ctx context.Context, root string, out io.Writer) error {
	root, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	index := filepath.Join(root, ".codegraph", "codegraph.db")
	if _, err := os.Stat(index); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("no hay índice de CodeGraph en %s", root)
		}
		return err
	}
	db, err := openReadOnly(index, 3*time.Second)
	if err != nil {
		return err
	}
	defer db.Close()

	result := codeMap{Files: []codeFile{}, Functions: []codeFunction{}, Links: [][2]int{}, Packages: []codePackage{}}
	place, folders := map[string]int{}, map[string]bool{}
	err = each(ctx, db, `SELECT f.path, f.language, COALESCE(MAX(n.end_line), 0) FROM files f LEFT JOIN nodes n ON n.file_path = f.path GROUP BY f.path ORDER BY f.path`, func(rows *sql.Rows) error {
		var file codeFile
		if err := rows.Scan(&file.Path, &file.Language, &file.Lines); err != nil {
			return err
		}
		if aside.MatchString(file.Path) {
			result.Tests++
			return nil
		}
		place[file.Path] = len(result.Files)
		folders[path.Dir(file.Path)] = true
		result.Files = append(result.Files, file)
		return nil
	})
	if err != nil {
		return err
	}
	err = each(ctx, db, `SELECT file_path, qualified_name, start_line, end_line FROM nodes WHERE kind IN ('function', 'method') ORDER BY file_path, start_line, qualified_name`, func(rows *sql.Rows) error {
		var file string
		var function codeFunction
		if err := rows.Scan(&file, &function.Name, &function.Line, &function.Lines); err != nil {
			return err
		}
		if i, ok := place[file]; ok {
			function.File, function.Lines = i, function.Lines-function.Line+1
			result.Functions = append(result.Functions, function)
		}
		return nil
	})
	if err != nil {
		return err
	}

	// Go imports a folder, so it needs the name of each module.
	modules := goModules(root, folders)
	imported := map[codePackage]bool{}
	err = each(ctx, db, `SELECT DISTINCT file_path, name FROM nodes WHERE kind = 'import' AND language = 'go'`, func(rows *sql.Rows) error {
		var file, name string
		if err := rows.Scan(&file, &name); err != nil {
			return err
		}
		if i, ok := place[file]; ok {
			if folder, ok := modules.folder(name); ok && folders[folder] {
				imported[codePackage{i, folder}] = true
			}
		}
		return nil
	})
	if err != nil {
		return err
	}

	links, seen := map[[2]int]bool{}, map[[2]int]bool{}
	err = each(ctx, db, `SELECT DISTINCT a.file_path, b.file_path, e.kind, COALESCE(json_extract(e.metadata, '$.resolvedBy'), '')
		FROM edges e JOIN nodes a ON a.id = e.source JOIN nodes b ON b.id = e.target
		WHERE a.file_path <> b.file_path AND e.kind IN ('calls', 'references', 'instantiates', 'extends', 'implements', 'imports')`, func(rows *sql.Rows) error {
		var from, to, kind, how string
		if err := rows.Scan(&from, &to, &kind, &how); err != nil {
			return err
		}
		a, known := place[from]
		b, alsoKnown := place[to]
		if !known || !alsoKnown {
			return nil
		}
		pair := [2]int{a, b}
		seen[pair] = true
		language, folder := result.Files[a].Language, path.Dir(to)
		switch {
		case path.Dir(from) == folder && language == result.Files[b].Language && slices.Contains(byPackage, language),
			language == "go" && imported[codePackage{a, folder}],
			language != "go" && (how == "import" || how == "file-path"):
			links[pair] = true
		}
		return nil
	})
	if err != nil {
		return err
	}
	for pair := range seen {
		if links[pair] {
			result.Links = append(result.Links, pair)
			delete(imported, codePackage{pair[0], path.Dir(result.Files[pair[1]].Path)})
		} else {
			result.Guessed++
		}
	}
	slices.SortFunc(result.Links, func(a, b [2]int) int { return cmp.Or(a[0]-b[0], a[1]-b[1]) })
	for use := range imported {
		if path.Dir(result.Files[use.File].Path) != use.Folder {
			result.Packages = append(result.Packages, use)
		}
	}
	slices.SortFunc(result.Packages, func(a, b codePackage) int {
		return cmp.Or(a.File-b.File, strings.Compare(a.Folder, b.Folder))
	})
	return json.NewEncoder(out).Encode(result)
}

func each(ctx context.Context, db *sql.DB, query string, read func(*sql.Rows) error) error {
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := read(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

type goModuleList []struct{ name, folder string }

// goModules finds the go.mod files at the folders that have code and above.
func goModules(root string, folders map[string]bool) goModuleList {
	var found goModuleList
	looked := map[string]bool{}
	for folder := range folders {
		for ; !looked[folder]; folder = path.Dir(folder) {
			looked[folder] = true
			raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(folder), "go.mod"))
			if err != nil {
				continue
			}
			if name := goModule.FindSubmatch(raw); name != nil {
				found = append(found, struct{ name, folder string }{string(name[1]), folder})
			}
		}
	}
	return found
}

// folder is where the project keeps an imported package. The longest module
// name wins, because one module may live inside another.
func (m goModuleList) folder(name string) (string, bool) {
	best, where := -1, ""
	for _, module := range m {
		if rest, ok := strings.CutPrefix(name+"/", module.name+"/"); ok && len(module.name) > best {
			best, where = len(module.name), path.Join(module.folder, rest)
		}
	}
	return where, best >= 0
}
