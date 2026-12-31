package cli

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/PeterRDev3l0per/yiz-ai/internal/system"
)

var (
	codeGraphGitTopLevel = defaultCodeGraphGitTopLevel
	codeGraphInit        = func(name string, args ...string) error {
		cmd := exec.Command(name, args...)
		system.EnsureCommandDir(cmd)
		return cmd.Run()
	}
	codeGraphUserHomeDir = os.UserHomeDir
	codeGraphTempDir     = os.TempDir
	codeGraphWarnings    = io.Writer(os.Stderr)
)

// RunCodeGraph exposes the safe, yiz-ai-owned initialization boundary used
// by generated agent guidance. It intentionally accepts no raw CodeGraph args.
func RunCodeGraph(args []string, stdout io.Writer) error {
	if len(args) == 0 ||
		(len(args) == 1 && (args[0] == "init" || args[0] == "--help" || args[0] == "-h")) ||
		(len(args) == 2 && args[0] == "init" && (args[1] == "--help" || args[1] == "-h")) {
		_, _ = io.WriteString(stdout, codeGraphHelp)
		return nil
	}
	if len(args) != 3 || args[0] != "init" || args[1] != "--cwd" || strings.TrimSpace(args[2]) == "" {
		return fmt.Errorf("uso: yiz-ai codegraph init --cwd <proyecto>")
	}
	root, err := canonicalCodeGraphProjectRoot(args[2])
	if err != nil {
		return err
	}
	if err := codeGraphInit("codegraph", "init", root); err != nil {
		return fmt.Errorf("crear el mapa del código en %q: %w", root, err)
	}
	if err := excludeCodeGraphIndexLocally(root); err != nil {
		_, _ = fmt.Fprintf(codeGraphWarnings, "AVISO: no pude pedirle a Git que ignore .codegraph/ en tu equipo: %v\n", err)
	}
	_, _ = fmt.Fprintf(stdout, "Mapa del código creado: %s\n", root)
	return nil
}

const codeGraphExcludeEntry = ".codegraph/"

// excludeCodeGraphIndexLocally keeps the index out of git status. CodeGraph's
// own .codegraph/.gitignore un-ignores itself, so the directory would
// otherwise stay untracked and leak into diffs. Only the worktree's local
// exclude file changes; tracked files and .gitignore are never edited.
func excludeCodeGraphIndexLocally(root string) error {
	output, err := exec.Command("git", "-C", root, "rev-parse", "--is-inside-work-tree", "--show-toplevel", "--git-path", "info/exclude").Output()
	if err != nil {
		return fmt.Errorf("buscar la lista local de archivos ignorados: %w", err)
	}
	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	if len(lines) != 3 || lines[0] != "true" {
		// refusal:by-design world-action: only a warning; initialization continues and there is no worktree whose exclude file could change.
		return fmt.Errorf("%q no es una carpeta de trabajo de Git", root)
	}
	if topLevel, err := filepath.EvalSymlinks(lines[1]); err != nil || topLevel != root {
		// refusal:by-design world-action: only a warning; initialization continues and an enclosing repository's exclude file must not change.
		return fmt.Errorf("%q no es la raíz del proyecto de Git", root)
	}
	exclude := lines[2]
	if !filepath.IsAbs(exclude) {
		exclude = filepath.Join(root, exclude)
	}

	content, err := os.ReadFile(exclude)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	for _, line := range strings.Split(string(content), "\n") {
		switch strings.TrimSpace(line) {
		case ".codegraph", ".codegraph/", "/.codegraph", "/.codegraph/":
			return nil
		}
	}
	entry := codeGraphExcludeEntry + "\n"
	if len(content) > 0 && content[len(content)-1] != '\n' {
		entry = "\n" + entry
	}
	if err := os.MkdirAll(filepath.Dir(exclude), 0o755); err != nil {
		return err
	}
	file, err := os.OpenFile(exclude, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err := file.WriteString(entry); err != nil {
		_ = file.Close()
		return err
	}
	return file.Close()
}

const codeGraphHelp = `yiz-ai codegraph: crea el mapa del código de un proyecto con CodeGraph

USO
  yiz-ai codegraph init --cwd <proyecto>

OPCIONES
  --cwd <proyecto>  Carpeta de un proyecto con Git; es obligatoria para crear el mapa
  --help, -h        Muestra esta ayuda sin crear nada

'yiz-ai codegraph' y 'yiz-ai codegraph init' sin más datos muestran esta ayuda.
Solo existe 'init --cwd <proyecto>'; los demás comandos de CodeGraph se usan con su propio programa.
Al crear el mapa, .codegraph/ se agrega a los archivos que Git ignora solo en tu equipo, nunca a
.gitignore. Si eso falla, se avisa y el mapa se crea de todos modos.
`

func canonicalCodeGraphProjectRoot(candidate string) (string, error) {
	canonicalCandidate, err := filepath.EvalSymlinks(candidate)
	if err != nil {
		return "", fmt.Errorf("abrir la carpeta %q: %w", candidate, err)
	}
	canonicalCandidate, err = filepath.Abs(canonicalCandidate)
	if err != nil {
		return "", fmt.Errorf("abrir la carpeta %q: %w", candidate, err)
	}
	if isUnsafeCodeGraphRoot(canonicalCandidate) {
		return "", fmt.Errorf("%q no sirve para el mapa del código: no puede ser tu carpeta personal, una temporal ni una subcarpeta. Usa la raíz de un proyecto: yiz-ai codegraph init --cwd <proyecto>", candidate)
	}
	gitRoot, err := codeGraphGitTopLevel(canonicalCandidate)
	if err != nil {
		return "", fmt.Errorf("%q no es un proyecto de Git: %w", candidate, err)
	}
	canonicalRoot, err := filepath.EvalSymlinks(strings.TrimSpace(gitRoot))
	if err != nil {
		return "", fmt.Errorf("abrir la raíz del proyecto %q: %w", gitRoot, err)
	}
	canonicalRoot, err = filepath.Abs(canonicalRoot)
	if err != nil {
		return "", fmt.Errorf("abrir la raíz del proyecto %q: %w", gitRoot, err)
	}
	if canonicalRoot != canonicalCandidate || isUnsafeCodeGraphRoot(canonicalRoot) {
		return "", fmt.Errorf("%q no sirve para el mapa del código: no puede ser tu carpeta personal, una temporal ni una subcarpeta. Usa la raíz de un proyecto: yiz-ai codegraph init --cwd <proyecto>", candidate)
	}
	return canonicalRoot, nil
}

func isUnsafeCodeGraphRoot(root string) bool {
	if volume := filepath.VolumeName(root); root == volume+string(filepath.Separator) {
		return true
	}
	home := canonicalCodeGraphRestrictedPath(codeGraphHomeDir())
	if home != "" && root == home {
		return true
	}
	temp := canonicalCodeGraphRestrictedPath(codeGraphTempDir())
	if temp != "" && pathIsWithin(temp, root) {
		return true
	}
	return false
}

func canonicalCodeGraphRestrictedPath(path string) string {
	if path == "" {
		return ""
	}
	canonical, err := filepath.EvalSymlinks(path)
	if err != nil {
		canonical = path
	}
	canonical, err = filepath.Abs(canonical)
	if err != nil {
		return ""
	}
	return canonical
}

func codeGraphHomeDir() string {
	home, err := codeGraphUserHomeDir()
	if err != nil {
		return ""
	}
	return home
}

func pathIsWithin(parent, child string) bool {
	rel, err := filepath.Rel(parent, child)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func defaultCodeGraphGitTopLevel(path string) (string, error) {
	output, err := exec.Command("git", "-C", path, "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(output)), nil
}
