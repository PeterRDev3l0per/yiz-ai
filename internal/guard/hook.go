package guard

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	blockStart = "# >>> yiz-ai guardia >>>"
	blockEnd   = "# <<< yiz-ai guardia <<<"
)

// hooks are the lines the guard adds to each hook. Without yiz-ai git goes on
// with a warning: removing the program must not lock a repository. The push
// hook gives its input back, because the hook that was there may read it too.
var hooks = []struct{ name, block string }{
	{"pre-commit", blockStart + `
if command -v yiz-ai >/dev/null 2>&1; then
  yiz-ai guardia || exit 1
else
  echo "guardia: yiz-ai no está instalado; este commit no se revisó." >&2
fi
` + blockEnd + "\n"},
	{"pre-push", blockStart + `
if command -v yiz-ai >/dev/null 2>&1; then
  yiz_refs=$(cat)
  printf '%s\n' "$yiz_refs" | yiz-ai guardia push "$@" || exit 1
  if [ -n "$yiz_refs" ]; then
    exec <<YIZ_REFS
$yiz_refs
YIZ_REFS
  else
    exec </dev/null
  fi
else
  echo "guardia: yiz-ai no está instalado; lo que subes no se revisó." >&2
fi
` + blockEnd + "\n"},
}

// hookPath is the file git runs for a hook in this repository.
func (r *repo) hookPath(name string) (string, error) {
	dir, err := r.git("rev-parse", "--git-path", "hooks")
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(r.cwd, dir)
	}
	// Husky writes the files of ".husky/_" again on every install and calls
	// the ones above them.
	if filepath.Base(dir) == "_" && filepath.Base(filepath.Dir(dir)) == ".husky" {
		dir = filepath.Dir(dir)
	}
	return filepath.Join(dir, name), nil
}

// Status describes the guard of a repository.
type Status struct {
	// On is true when both hooks, commit and push, call the guard.
	On bool
	// Partial means that only one of them does; Enable adds the other.
	Partial bool
	Checks  []Check
	// Created says that this call wrote ConfigPath.
	Created bool
}

// Inspect tells whether the guard is on and what it runs.
func Inspect(cwd string) (Status, error) {
	r, err := open(cwd)
	if err != nil {
		return Status{}, err
	}
	config, err := r.config()
	if err != nil {
		return Status{}, err
	}
	status, found := Status{Checks: config.Checks}, 0
	for _, hook := range hooks {
		_, raw, err := r.readHook(hook.name)
		if err != nil {
			return Status{}, err
		}
		if strings.Contains(raw, blockStart) {
			found++
		}
	}
	status.On, status.Partial = found == len(hooks), found > 0 && found < len(hooks)
	return status, nil
}

// readHook returns the path and the content of a hook, empty when it is missing.
func (r *repo) readHook(name string) (string, string, error) {
	path, err := r.hookPath(name)
	if err != nil {
		return "", "", err
	}
	raw, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", "", err
	}
	return path, string(raw), nil
}

// Enable turns the guard on: it writes the commands it found, so the project
// keeps them, and adds its lines to the hooks without touching what is there.
// With nothing found there is no file, and later commits look again.
func Enable(cwd string) (Status, error) {
	status, err := Inspect(cwd)
	if err != nil {
		return Status{}, err
	}
	r, err := open(cwd)
	if err != nil {
		return Status{}, err
	}
	config := filepath.Join(r.root, filepath.FromSlash(ConfigPath))
	if _, err := os.Stat(config); errors.Is(err, os.ErrNotExist) && len(status.Checks) > 0 {
		raw, err := json.MarshalIndent(Config{Checks: status.Checks}, "", "  ")
		if err != nil {
			return Status{}, err
		}
		if err := os.MkdirAll(filepath.Dir(config), 0o755); err != nil {
			return Status{}, err
		}
		if err := os.WriteFile(config, append(raw, '\n'), 0o644); err != nil {
			return Status{}, err
		}
		status.Created = true
	}
	if status.On {
		return status, nil
	}
	pending := map[string]string{}
	for _, hook := range hooks {
		path, content, err := r.readHook(hook.name)
		if err != nil {
			return Status{}, err
		}
		if strings.Contains(content, blockStart) {
			continue
		}
		first, rest := "#!/bin/sh\n", content
		if strings.HasPrefix(rest, "#!") {
			line, after, _ := strings.Cut(rest, "\n")
			if !strings.Contains(line, "sh") {
				return Status{}, fmt.Errorf("%s no es un script de shell. Agrega ahí una llamada a: yiz-ai guardia", path)
			}
			first, rest = line+"\n", after
		}
		pending[path] = first + hook.block + rest
	}
	for path, content := range pending {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return Status{}, err
		}
		if err := writeHook(path, content); err != nil {
			return Status{}, err
		}
	}
	status.On, status.Partial = true, false
	return status, nil
}

// Disable removes the guard's lines, and each hook when nothing else is left.
// The project's configuration stays.
func Disable(cwd string) error {
	r, err := open(cwd)
	if err != nil {
		return err
	}
	for _, hook := range hooks {
		path, content, err := r.readHook(hook.name)
		if err != nil {
			return err
		}
		before, rest, found := strings.Cut(content, blockStart)
		if !found {
			continue
		}
		_, after, closed := strings.Cut(rest, blockEnd+"\n")
		if !closed {
			return fmt.Errorf("el bloque del guardia en %s está incompleto. Bórralo a mano", path)
		}
		if strings.TrimSpace(after) == "" && strings.TrimSpace(before) == "#!/bin/sh" {
			err = os.Remove(path)
		} else {
			err = writeHook(path, before+after)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// writeHook keeps the hook executable; git ignores the ones that are not.
func writeHook(path, content string) error {
	mode := os.FileMode(0o755)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm() | 0o111
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		return err
	}
	return os.Chmod(path, mode)
}
