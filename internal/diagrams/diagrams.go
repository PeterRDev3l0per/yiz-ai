// Package diagrams draws the diagrams that explain a project. The engine is a
// trimmed copy of Archify that runs on Node, without network; see
// engine/CHANGES.md for its origin and licence. The map of the code, in codemap,
// is a page that Go fills in.
package diagrams

import (
	"bytes"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

//go:embed engine guides
var files embed.FS

// Kind is one type of diagram.
type Kind struct {
	Name    string // as the file writes it in "diagram_type"
	Spanish string // as a person asks for it
	Use     string
}

// Kinds lists every type, from the most to the least used.
var Kinds = []Kind{
	{"architecture", "arquitectura", "partes de un sistema y cómo se hablan"},
	{"workflow", "flujo", "quién hace qué, paso a paso: negocio, B2B, punta a punta"},
	{"sequence", "secuencia", "quién llama a quién, en orden"},
	{"dataflow", "datos", "de dónde sale un dato, cómo cambia y dónde termina"},
	{"erd", "tablas", "tablas, campos y relaciones"},
	{"lifecycle", "estados", "estados de una cosa y qué la mueve"},
	{"class", "clases", "tipos del código y sus contratos"},
	{"tree", "arbol", "qué está dentro de qué"},
	{"timeline", "tiempo", "qué pasó o pasará, y cuándo"},
	{"waterfall", "cascada", "cuánto tarda cada paso"},
}

// Find returns the type with that name, in either language.
func Find(name string) (Kind, bool) {
	name = strings.ReplaceAll(strings.ToLower(strings.TrimSpace(name)), "á", "a")
	i := slices.IndexFunc(Kinds, func(kind Kind) bool { return kind.Name == name || kind.Spanish == name })
	if i < 0 {
		return Kind{}, false
	}
	return Kinds[i], true
}

// Names lists the types as the file has to write them.
func Names() string {
	names := make([]string, len(Kinds))
	for i, kind := range Kinds {
		names[i] = kind.Name
	}
	return strings.Join(names, ", ")
}

// Guide returns how to write one type: a small example and its rules.
func Guide(kind Kind) (string, error) {
	text, err := files.ReadFile("guides/" + kind.Name + ".md")
	return string(text), err
}

// MinNode is the oldest Node that runs the engine.
const MinNode = 18

const timeLimit = 2 * time.Minute

// Problem is a mistake in the file of the diagram, with its correction.
type Problem struct{ Text string }

func (p Problem) Error() string { return p.Text }

// KindOf reads which type a file asks for.
func KindOf(path string) (Kind, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Kind{}, err
	}
	var head struct {
		Type string `json:"diagram_type"`
	}
	if err := json.Unmarshal(raw, &head); err != nil {
		return Kind{}, Problem{fmt.Sprintf("%s no es un JSON válido: %v", filepath.Base(path), err)}
	}
	kind, ok := Find(head.Type)
	if !ok || kind.Name != head.Type {
		return Kind{}, Problem{fmt.Sprintf("\"diagram_type\" es %q; usa uno de estos: %s", head.Type, Names())}
	}
	return kind, nil
}

// Draw makes the page of one file, and its images when they are asked for. It
// returns the files that it wrote.
func Draw(ctx context.Context, home, input, output string, images bool) ([]string, error) {
	kind, err := KindOf(input)
	if err != nil {
		return nil, err
	}
	node, err := findNode(ctx)
	if err != nil {
		return nil, err
	}
	engine, err := unpack(home)
	if err != nil {
		return nil, err
	}
	args := []string{filepath.Join(engine, "dibujar.mjs"), kind.Name, input, output}
	if images {
		args = append(args, "--svg")
	}
	ctx, stop := context.WithTimeout(ctx, timeLimit)
	defer stop()
	cmd := exec.CommandContext(ctx, node, args...)
	cmd.Env = cleanEnv(os.Environ())
	var out, failure bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &failure
	err = cmd.Run()
	if ctx.Err() != nil {
		return nil, fmt.Errorf("el dibujo pasó de %s y se detuvo: %w", timeLimit, ctx.Err())
	}
	var exit *exec.ExitError
	switch {
	case errors.As(err, &exit):
		return nil, Problem{strings.TrimSpace(failure.String())}
	case err != nil:
		return nil, err
	}
	return strings.Split(strings.TrimSpace(out.String()), "\n"), nil
}

// ErrNoNode means that the machine has no Node that runs the engine.
var ErrNoNode = errors.New("no encontré Node")

func findNode(ctx context.Context) (string, error) {
	node, err := exec.LookPath("node")
	if err != nil {
		return "", ErrNoNode
	}
	raw, err := exec.CommandContext(ctx, node, "--version").Output()
	if err != nil {
		return "", fmt.Errorf("node --version: %w", err)
	}
	version := strings.TrimSpace(string(raw))
	major, _, _ := strings.Cut(strings.TrimPrefix(version, "v"), ".")
	if number, err := strconv.Atoi(major); err != nil || number < MinNode {
		return "", fmt.Errorf("%w reciente: tienes %s", ErrNoNode, version)
	}
	return node, nil
}

// cleanEnv takes away what could make Node load code that is not the engine's
// or change what the engine draws.
func cleanEnv(env []string) []string {
	return slices.DeleteFunc(slices.Clone(env), func(entry string) bool {
		name, _, _ := strings.Cut(strings.ToUpper(entry), "=")
		return strings.HasPrefix(name, "NODE_") || strings.HasPrefix(name, "ARCHIFY_")
	})
}

// unpack leaves the engine on disk, once for each version of it, and removes
// the ones that other versions of yiz-ai left.
func unpack(home string) (string, error) {
	base := filepath.Join(home, ".yiz-ai", "diagramas")
	id, err := engineID()
	if err != nil {
		return "", err
	}
	target := filepath.Join(base, id)
	if _, err := os.Stat(filepath.Join(target, "dibujar.mjs")); err == nil {
		return target, nil
	}
	if err := os.MkdirAll(base, 0o755); err != nil {
		return "", err
	}
	draft, err := os.MkdirTemp(base, ".nuevo-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(draft)
	engine, err := fs.Sub(files, "engine")
	if err != nil {
		return "", err
	}
	if err := os.CopyFS(draft, engine); err != nil {
		return "", err
	}
	if err := os.Chmod(draft, 0o755); err != nil {
		return "", err
	}
	if err := os.Rename(draft, target); err != nil {
		// Another run got there first and left the same files.
		if _, there := os.Stat(filepath.Join(target, "dibujar.mjs")); there != nil {
			return "", err
		}
	}
	old, _ := os.ReadDir(base)
	for _, entry := range old {
		if entry.IsDir() && entry.Name() != id && len(entry.Name()) == len(id) {
			_ = os.RemoveAll(filepath.Join(base, entry.Name()))
		}
	}
	return target, nil
}

func engineID() (string, error) {
	sum := sha256.New()
	err := fs.WalkDir(files, "engine", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		raw, err := files.ReadFile(path)
		fmt.Fprintf(sum, "%s %d\n", path, len(raw))
		sum.Write(raw)
		return err
	})
	return hex.EncodeToString(sum.Sum(nil))[:16], err
}
