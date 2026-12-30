package guard

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// ConfigPath is where a project keeps what the guard runs, inside the project.
const ConfigPath = ".yiz-ai/guardia.json"

// Check is one command of the project that must end well.
type Check struct {
	Name string `json:"name"`
	Run  string `json:"run"`
	// Dir is relative to the repository; empty is its root.
	Dir string `json:"dir,omitempty"`
	// Files limits the check to commits that touch these patterns.
	Files []string `json:"files,omitempty"`
	// Fix is a command that corrects the problem, shown when the check fails.
	Fix string `json:"fix,omitempty"`
}

// Config is the content of ConfigPath.
type Config struct {
	Checks []Check `json:"checks"`
	// AllowSecrets lists files whose sample keys are not secrets.
	AllowSecrets []string `json:"allow_secrets,omitempty"`
}

// load returns the project's own configuration, or the one found in its files.
func load(root string, files []string) (Config, error) {
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(ConfigPath)))
	if errors.Is(err, os.ErrNotExist) {
		return Config{Checks: detect(root, files)}, nil
	}
	if err != nil {
		return Config{}, err
	}
	var config Config
	if err := json.Unmarshal(raw, &config); err != nil {
		return Config{}, fmt.Errorf("%s no se puede leer: %w", ConfigPath, err)
	}
	for _, check := range config.Checks {
		if check.Run == "" || check.Name == "" {
			return Config{}, fmt.Errorf("%s: cada revisión necesita \"name\" y \"run\"", ConfigPath)
		}
	}
	return config, nil
}

// detect finds the test command of every module, two folders deep at most.
func detect(root string, files []string) []Check {
	var checks []Check
	has := func(name string) bool { return slices.Contains(files, name) }
	add := func(name, run, dir string) {
		if dir != "" {
			name += " (" + dir + ")"
		}
		checks = append(checks, Check{Name: name, Run: run, Dir: dir})
	}
	workspace := false
	for _, file := range slices.Sorted(slices.Values(files)) {
		if strings.Count(file, "/") > 2 || slices.ContainsFunc(strings.Split(path.Dir(file), "/"), func(dir string) bool {
			return dir == "testdata" || dir == "fixtures" || dir == "node_modules" || dir == "vendor"
		}) {
			continue
		}
		dir := path.Dir(file)
		if dir == "." {
			dir = ""
		}
		switch path.Base(file) {
		case "go.mod":
			add("Pruebas de Go", "go test ./...", dir)
		case "Cargo.toml":
			if dir == "" || !has("Cargo.toml") {
				add("Pruebas de Rust", "cargo test", dir)
			}
		case "pyproject.toml", "pytest.ini":
			raw, _ := os.ReadFile(filepath.Join(root, filepath.FromSlash(file)))
			if name := "Pruebas de Python"; strings.Contains(string(raw), "pytest") && !slices.ContainsFunc(checks, func(c Check) bool { return c.Dir == dir && strings.HasPrefix(c.Name, name) }) {
				add(name, python+" -m pytest -q", dir)
			}
		}
	}
	// The root package goes first: with workspaces its test covers the others.
	for _, file := range slices.SortedFunc(slices.Values(files), func(a, b string) int {
		if d := strings.Count(a, "/") - strings.Count(b, "/"); d != 0 {
			return d
		}
		return strings.Compare(a, b)
	}) {
		if path.Base(file) != "package.json" || strings.Count(file, "/") > 2 || strings.Contains(file, "node_modules/") || strings.Contains(file, "testdata/") || strings.Contains(file, "fixtures/") {
			continue
		}
		var manifest struct {
			Scripts    map[string]string `json:"scripts"`
			Workspaces json.RawMessage   `json:"workspaces"`
		}
		raw, _ := os.ReadFile(filepath.Join(root, filepath.FromSlash(file)))
		if json.Unmarshal(raw, &manifest) != nil {
			continue
		}
		dir := strings.TrimSuffix(path.Dir(file), ".")
		if dir != "" && workspace {
			continue
		}
		test := manifest.Scripts["test"]
		if test == "" || strings.Contains(test, "no test specified") {
			continue
		}
		workspace = workspace || dir == "" && (len(manifest.Workspaces) > 0 || has("pnpm-workspace.yaml"))
		add("Pruebas", manager(has, dir)+" test", dir)
	}
	return checks
}

// manager is the package manager of a folder, by its lock file or the root's.
func manager(has func(string) bool, dir string) string {
	for _, at := range []string{dir, ""} {
		for _, lock := range [][2]string{{"pnpm-lock.yaml", "pnpm"}, {"yarn.lock", "yarn"}, {"bun.lock", "bun run"}, {"bun.lockb", "bun run"}, {"package-lock.json", "npm"}} {
			if has(path.Join(at, lock[0])) {
				return lock[1]
			}
		}
	}
	return "npm"
}

// touches reports whether a check applies to the files of a commit.
func (c Check) touches(files []string) bool {
	for _, file := range files {
		if c.Dir != "" {
			inside, found := strings.CutPrefix(file, strings.Trim(c.Dir, "/")+"/")
			if !found {
				continue
			}
			file = inside
		}
		if len(c.Files) == 0 || matches(c.Files, file) {
			return true
		}
	}
	return false
}

// matches compares a file with patterns: "*.go" is any folder, "docs/" is
// everything inside, and "src/*.ts" is exactly that folder.
func matches(patterns []string, file string) bool {
	for _, pattern := range patterns {
		if strings.HasSuffix(pattern, "/") && strings.HasPrefix(file, pattern) {
			return true
		}
		name := file
		if !strings.Contains(pattern, "/") {
			name = path.Base(file)
		}
		if ok, _ := path.Match(pattern, name); ok {
			return true
		}
	}
	return false
}
