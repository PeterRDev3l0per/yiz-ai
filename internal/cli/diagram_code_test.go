package cli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fakeCode(t *testing.T, syncError error) *[]string {
	t.Helper()
	calls := &[]string{}
	oldSync, oldFacts := codeSync, codeFacts
	t.Cleanup(func() { codeSync, codeFacts = oldSync, oldFacts })
	codeSync = func(_ context.Context, root string) error { *calls = append(*calls, "sync "+root); return syncError }
	codeFacts = func(_ context.Context, root string) ([]byte, error) {
		*calls = append(*calls, "read "+root)
		return []byte(`{"files":[{"path":"a.py","language":"python","lines":3}]}`), nil
	}
	return calls
}

func codeProject(t *testing.T) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "tienda")
	if err := os.MkdirAll(filepath.Join(root, ".codegraph"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".codegraph", "codegraph.db"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestDiagramCodeDrawsTheProjectOfTheFolder(t *testing.T) {
	root := codeProject(t)
	inside := filepath.Join(root, "src")
	if err := os.Mkdir(inside, 0o755); err != nil {
		t.Fatal(err)
	}
	calls := fakeCode(t, nil)
	var out bytes.Buffer
	if err := RunDiagram([]string{"codigo", inside}, &out); err != nil {
		t.Fatal(err)
	}
	made := filepath.Join(root, "docs", "diagramas", "codigo.html")
	if out.String() != "Listo: "+made+"\n" {
		t.Errorf("out = %q", out.String())
	}
	if page, err := os.ReadFile(made); err != nil || !strings.Contains(string(page), "<title>Código de tienda</title>") {
		t.Errorf("page: %v", err)
	}
	if got := strings.Join(*calls, ","); got != "sync "+root+",read "+root {
		t.Errorf("calls = %s", got)
	}
}

func TestDiagramCodeWarnsWhenTheIndexMayBeOld(t *testing.T) {
	root := codeProject(t)
	fakeCode(t, errors.New("no está"))
	var out bytes.Buffer
	output := filepath.Join(t.TempDir(), "mapa.html")
	if err := RunDiagram([]string{"código", root, output}, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "AVISO: no pude actualizar el índice (no está)") || !strings.Contains(out.String(), "Listo: "+output) {
		t.Errorf("out = %q", out.String())
	}
}

func TestDiagramCodeSaysHowToContinue(t *testing.T) {
	calls := fakeCode(t, nil)
	empty, root := t.TempDir(), codeProject(t)
	for want, args := range map[string][]string{
		"yiz-ai codegraph init --cwd":        {"codigo", empty},
		"no hay una carpeta en":              {"codigo", filepath.Join(empty, "nada")},
		"la salida termina en .html":         {"codigo", root, "mapa.png"},
		"uso: yiz-ai diagrama":               {"codigo", root, "--svg"},
		"diagrama codigo [carpeta] [salida.": {"codigo", root, "a.html", "b.html"},
	} {
		if err := RunDiagram(args, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%v: %v, want %q", args, err, want)
		}
	}
	if len(*calls) != 0 {
		t.Errorf("it called %v", *calls)
	}
}
