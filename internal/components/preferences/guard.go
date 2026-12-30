package preferences

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/PeterRDev3l0per/yiz-ai/internal/dirlink"
)

// Guard knows where the owner's files really are. The owner may link ~/yiz, or
// parts of it, to other folders; writing or deleting there would destroy the
// only copy, whatever path leads to it.
type Guard struct{ places []held }

// held is a real location, and the link of the owner's folder that leads
// there; link is empty when ~/yiz itself is a plain folder.
type held struct{ real, link string }

// NewGuard follows every link of the owner's folder, and the links behind
// them. Without that folder the guard blocks nothing.
func NewGuard(home string) (Guard, error) {
	var guard Guard
	follow := func(path string) error {
		real, err := dirlink.Resolve(path)
		if errors.Is(err, fs.ErrPermission) {
			return err
		}
		// A link that leads nowhere holds no files.
		if err == nil && !guard.holds(real) {
			found := held{real: real}
			if dirlink.Is(path) {
				found.link = path
			}
			guard.places = append(guard.places, found)
		}
		return nil
	}
	if err := follow(Dir(home)); err != nil {
		return Guard{}, err
	}
	for i := 0; i < len(guard.places); i++ { // It grows while it is walked.
		if within(Canonical(home), guard.places[i].real) {
			break // It holds the whole home: everything is blocked already.
		}
		err := filepath.WalkDir(guard.places[i].real, func(path string, entry fs.DirEntry, err error) error {
			switch {
			case err != nil:
				return err
			case entry.IsDir() && entry.Name() == ".git":
				return filepath.SkipDir
			case !entry.IsDir() && !entry.Type().IsRegular() && dirlink.Is(path):
				return follow(path)
			}
			return nil
		})
		if err != nil {
			return Guard{}, err
		}
	}
	return guard, nil
}

func (g Guard) holds(real string) bool {
	for _, place := range g.places {
		if within(real, place.real) {
			return true
		}
	}
	return false
}

// Blocks reports whether writing or deleting path would reach the owner's
// files: through a link, or because path contains them.
func (g Guard) Blocks(path string) bool {
	_, blocked := g.reached(path)
	return blocked
}

// reached returns the owner's place that path leads to.
func (g Guard) reached(path string) (held, bool) {
	if len(g.places) == 0 {
		return held{}, false
	}
	// A write may follow a final link or replace it; both have to be safe.
	for _, real := range []string{Canonical(path), filepath.Join(Canonical(filepath.Dir(path)), filepath.Base(path))} {
		for _, place := range g.places {
			if within(real, place.real) || within(place.real, real) {
				return place, true
			}
		}
	}
	return held{}, false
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
	if found, _ := g.reached(path); found.link != "" {
		return Problem{
			"El enlace " + found.link + " lleva a " + found.real + ", y yiz-ai también escribe ahí, en " + path + ". Para no dañar tus archivos, no cambié nada",
			"Cambia ese enlace por los archivos a los que lleva y repite el comando",
		}
	}
	return Problem{
		"La ruta " + path + " lleva por un enlace a tu carpeta ~/yiz, y yiz-ai escribiría ahí. Para no dañar tus archivos, no cambié nada",
		"Quita el enlace de esa ruta, sin borrar su contenido, y repite el comando",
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
	resolved, err := dirlink.Resolve(existing)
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
