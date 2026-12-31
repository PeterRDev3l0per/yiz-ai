package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/PeterRDev3l0per/yiz-ai/internal/components/brain"
	"github.com/PeterRDev3l0per/yiz-ai/internal/diagrams"
)

// These two start other programs, so the tests replace them.
var (
	codeSync = func(ctx context.Context, root string) error {
		return exec.CommandContext(ctx, "codegraph", "sync", "-q", root).Run()
	}
	codeFacts = func(ctx context.Context, root string) ([]byte, error) {
		program, ok := brain.Find()
		if !ok {
			return nil, errors.New("no encuentro yiz-brain; repáralo con: yiz-ai sync")
		}
		var out, problem bytes.Buffer
		cmd := exec.CommandContext(ctx, program, "code-map", root)
		cmd.Stdout, cmd.Stderr = &out, &problem
		if err := cmd.Run(); err != nil {
			return nil, fmt.Errorf("yiz-brain no pudo leer el índice: %w\n%s", err, strings.TrimSpace(problem.String()))
		}
		return out.Bytes(), nil
	}
)

// diagramCode draws how the code of a project connects, from the index that
// CodeGraph keeps. No model writes anything and nothing leaves the computer.
func diagramCode(args []string, stdout io.Writer) error {
	folder := "."
	if len(args) > 0 {
		folder = args[0]
	}
	asked, err := filepath.Abs(folder)
	if err != nil {
		return err
	}
	if info, err := os.Stat(asked); err != nil || !info.IsDir() {
		return fmt.Errorf("no hay una carpeta en %s; se usa así: yiz-ai diagrama codigo [carpeta] [salida.html]", asked)
	}
	root := asked
	for {
		if _, err := os.Stat(filepath.Join(root, ".codegraph", "codegraph.db")); err == nil {
			break
		}
		if filepath.Dir(root) == root {
			return fmt.Errorf("falta el índice del código de %s; créalo y repite: yiz-ai codegraph init --cwd %q", asked, asked)
		}
		root = filepath.Dir(root)
	}
	output := filepath.Join(root, "docs", "diagramas", "codigo.html")
	if len(args) == 2 {
		output = args[1]
	}
	if !strings.EqualFold(filepath.Ext(output), ".html") {
		return fmt.Errorf("la salida termina en .html: yiz-ai diagrama codigo %s %s.html", folder, strings.TrimSuffix(output, filepath.Ext(output)))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	if err := codeSync(ctx, root); err != nil {
		fmt.Fprintf(stdout, "AVISO: no pude actualizar el índice (%v); el dibujo puede no traer tus últimos cambios.\n", err)
	}
	raw, err := codeFacts(ctx, root)
	if err != nil {
		return err
	}
	facts, err := diagrams.ReadCodeFacts(raw)
	if err != nil {
		return err
	}
	page, err := diagrams.CodeMap(filepath.Base(root), facts)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(output), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(output, page, 0o644); err != nil {
		return err
	}
	fmt.Fprintln(stdout, "Listo:", output)
	return nil
}
