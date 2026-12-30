package preferences

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Guard knows where the owner's files really are. The owner may link ~/yiz, or
// parts of it, to other folders; writing or deleting there would destroy the
// only copy, whatever path leads to it.
type Guard struct{ places []string }

// NewGuard follows every link of the owner's folder. Without that folder the
// guard blocks nothing.
func NewGuard(home string) (Guard, error) {
	var guard Guard
	root := Dir(home)
	folders := []string{root, filepath.Join(root, rulesName), filepath.Join(root, skillsName), filepath.Join(root, skillsName, sharedName)}
	entries, err := os.ReadDir(filepath.Join(root, skillsName))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return Guard{}, err
	}
	for _, entry := range entries {
		folders = append(folders, filepath.Join(root, skillsName, entry.Name()))
	}
	for _, folder := range folders {
		place, err := filepath.EvalSymlinks(folder)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return Guard{}, err
		}
		if guard.holds(place) {
			continue // Already walked with the folder that contains it.
		}
		guard.places = append(guard.places, place)
		err = filepath.WalkDir(place, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() && entry.Name() == ".git" {
				return filepath.SkipDir
			}
			if entry.Type()&fs.ModeSymlink == 0 {
				return nil
			}
			destination, err := filepath.EvalSymlinks(path)
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			if err == nil && !guard.holds(destination) {
				guard.places = append(guard.places, destination)
			}
			return err
		})
		if err != nil {
			return Guard{}, err
		}
	}
	return guard, nil
}

func (g Guard) holds(real string) bool {
	for _, place := range g.places {
		if within(real, place) {
			return true
		}
	}
	return false
}

// Blocks reports whether writing or deleting path would reach the owner's
// files: through a link, or because path contains them.
func (g Guard) Blocks(path string) bool { return g.reached(path) != "" }

// reached returns the owner's place that path leads to.
func (g Guard) reached(path string) string {
	if len(g.places) == 0 {
		return ""
	}
	// A write may follow a final link or replace it; both have to be safe.
	for _, real := range []string{Canonical(path), filepath.Join(Canonical(filepath.Dir(path)), filepath.Base(path))} {
		for _, place := range g.places {
			if within(real, place) || within(place, real) {
				return place
			}
		}
	}
	return ""
}

// Verify fails when any path would reach the owner's files. Callers run it
// before their first write.
func (g Guard) Verify(paths []string) error {
	for _, path := range paths {
		if path != "" && g.Blocks(path) {
			return fmt.Errorf("%s", g.problem(path))
		}
	}
	return nil
}

func (g Guard) problem(path string) Problem {
	return Problem{
		"Un enlace une " + path + " con " + g.reached(path) + ", que es parte de tu carpeta ~/yiz. yiz-ai escribiría sobre tus archivos, así que no cambié nada",
		"Deja tus archivos en ~/yiz, sin enlaces hacia las carpetas de tus programas ni desde ellas, y repite el comando",
	}
}

// Paths lists what the program reads and yiz-ai writes for this target.
func (t Target) Paths() []string {
	paths := []string{t.Prompt}
	if t.Skills != "" {
		paths = append(paths, t.Skills, filepath.Join(t.Skills, sharedName))
	}
	return paths
}

// Canonical resolves links and, on Windows, 8.3 short names in the deepest
// existing ancestor of path and rejoins the rest, so a path that does not exist
// yet still compares against its real location.
func Canonical(path string) string {
	clean := filepath.Clean(path)
	existing := clean
	for {
		if _, err := os.Lstat(existing); err == nil {
			break
		}
		parent := filepath.Dir(existing)
		if parent == existing {
			return clean
		}
		existing = parent
	}
	resolved, err := filepath.EvalSymlinks(existing)
	if err != nil {
		return clean
	}
	rest, err := filepath.Rel(existing, clean)
	if err != nil {
		return clean
	}
	return filepath.Join(resolved, rest)
}

// within reports whether path is dir or lies inside it. Rel is
// case-insensitive on Windows, unlike ==.
func within(path, dir string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
