package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDiagramGuides(t *testing.T) {
	var list, one bytes.Buffer
	if err := RunDiagram([]string{"guia"}, &list); err != nil || strings.Count(list.String(), "\n") != 11 {
		t.Errorf("list = %v\n%s", err, list.String())
	}
	if err := RunDiagram([]string{"guia", "Árbol"}, &one); err != nil || !strings.HasPrefix(one.String(), "# tree") {
		t.Errorf("guide = %v\n%s", err, one.String())
	}
	if err := RunDiagram([]string{"guia", "mapa"}, &one); err == nil || !strings.Contains(err.Error(), "yiz-ai diagrama guia") {
		t.Errorf("err = %v", err)
	}
}

func TestDiagramArguments(t *testing.T) {
	input := filepath.Join(t.TempDir(), "d.json")
	if err := os.WriteFile(input, []byte(`{"diagram_type":"nada"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, test := range map[string]struct {
		args []string
		want string
	}{
		"nothing":      {nil, "uso:"},
		"option":       {[]string{input, "--png"}, "uso:"},
		"too many":     {[]string{input, "a.html", "b.html"}, "uso:"},
		"not a page":   {[]string{input, "d.png"}, "d.html"},
		"wrong type":   {[]string{input}, "Corrige el archivo y repite: yiz-ai diagrama"},
		"missing file": {[]string{input + "x"}, "d.json"},
	} {
		if err := RunDiagram(test.args, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("%s: err = %v; want %q", name, err, test.want)
		}
	}
}
