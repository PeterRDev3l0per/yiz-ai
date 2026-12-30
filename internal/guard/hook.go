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

// block is what the guard adds to the hook. Without yiz-ai the commit goes on
// with a warning: removing the program must not lock a repository.
const block = blockStart + `
if command -v yiz-ai >/dev/null 2>&1; then
  yiz-ai guardia || exit 1
else
  echo "guardia: yiz-ai no está instalado; este commit no se revisó." >&2
fi
` + blockEnd + "\n"

// hookPath is the pre-commit file git runs in this repository.
func (r *repo) hookPath() (string, error) {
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
	return filepath.Join(dir, "pre-commit"), nil
}

// Status describes the guard of a repository.
type Status struct {
	On     bool
	Hook   string
	Checks []Check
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
	hook, err := r.hookPath()
	if err != nil {
		return Status{}, err
	}
	raw, err := os.ReadFile(hook)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return Status{}, err
	}
	return Status{On: strings.Contains(string(raw), blockStart), Hook: hook, Checks: config.Checks}, nil
}

// Enable turns the guard on: it writes the commands it found, so the project
// keeps them, and adds its lines to the hook without touching what is there.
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
	raw, err := os.ReadFile(status.Hook)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return Status{}, err
	}
	first, rest := "#!/bin/sh\n", string(raw)
	if strings.HasPrefix(rest, "#!") {
		line, after, _ := strings.Cut(rest, "\n")
		if !strings.Contains(line, "sh") {
			return Status{}, fmt.Errorf("%s no es un script de shell. Agrega ahí una llamada a: yiz-ai guardia", status.Hook)
		}
		first, rest = line+"\n", after
	}
	if err := os.MkdirAll(filepath.Dir(status.Hook), 0o755); err != nil {
		return Status{}, err
	}
	if err := writeHook(status.Hook, first+block+rest); err != nil {
		return Status{}, err
	}
	status.On = true
	return status, nil
}

// Disable removes the guard's lines, and the hook when nothing else is left.
// The project's configuration stays.
func Disable(cwd string) error {
	status, err := Inspect(cwd)
	if err != nil || !status.On {
		return err
	}
	raw, err := os.ReadFile(status.Hook)
	if err != nil {
		return err
	}
	before, rest, _ := strings.Cut(string(raw), blockStart)
	_, after, closed := strings.Cut(rest, blockEnd+"\n")
	if !closed {
		return fmt.Errorf("el bloque del guardia en %s está incompleto. Bórralo a mano", status.Hook)
	}
	if strings.TrimSpace(after) == "" && strings.TrimSpace(before) == "#!/bin/sh" {
		return os.Remove(status.Hook)
	}
	return writeHook(status.Hook, before+after)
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
