package app

import (
	"bytes"
	"strings"
	"testing"
)

// The help text pins the full contract, including the local Git exclusion
// init adds so the index never leaks into diffs (C7).
func TestRunArgsCodeGraphHelp(t *testing.T) {
	const want = `yiz-ai codegraph: crea el mapa del código de un proyecto con CodeGraph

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
	for _, args := range [][]string{
		{"codegraph"},
		{"codegraph", "init"},
		{"codegraph", "--help"},
		{"codegraph", "-h"},
		{"codegraph", "init", "--help"},
		{"codegraph", "init", "-h"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			var output bytes.Buffer
			if err := RunArgs(args, &output); err != nil {
				t.Fatalf("RunArgs(%v) error = %v", args, err)
			}
			if output.String() != want {
				t.Fatalf("stdout = %q, want %q", output.String(), want)
			}
		})
	}
}
