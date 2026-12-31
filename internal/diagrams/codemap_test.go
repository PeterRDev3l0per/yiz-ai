package diagrams

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"reflect"
	"strings"
	"testing"
)

func codeFactsOf(t *testing.T, raw string) CodeFacts {
	t.Helper()
	facts, err := ReadCodeFacts([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	return facts
}

func TestCodeMapIsOneSafePageWithoutNetwork(t *testing.T) {
	facts := codeFactsOf(t, `{"files":[{"path":"a/<script>.py","language":"python","lines":9},{"path":"b/x.py","language":"python","lines":120}],
		"functions":[{"file":1,"name":"</script><img src=x>","line":2,"lines":110}],"links":[[0,1]],"packages":[],"tests":4,"guessed":5}`)
	raw, err := CodeMap(`<b>"proyecto"`, facts)
	if err != nil {
		t.Fatal(err)
	}
	page := string(raw)
	for _, want := range []string{"<title>Código de &lt;b&gt;&#34;proyecto&#34;</title>", "yiz-mark", "JetBrains Mono", "Árbol 3D", "Mapa de estrellas", "MIT licence", "default-src 'none'"} {
		if !strings.Contains(page, want) {
			t.Errorf("the page lacks %q", want)
		}
	}
	for _, never := range []string{"{{", "<img src=x>", "a/<script>", "http://", "https://", "fetch(", "XMLHttpRequest"} {
		if strings.Contains(page, never) {
			t.Errorf("the page has %q", never)
		}
	}
	_, rest, _ := strings.Cut(page, `id="data">`)
	data, _, _ := strings.Cut(rest, "</script>")
	var got codePage
	if err := json.Unmarshal([]byte(data), &got); err != nil {
		t.Fatal(err)
	}
	if got.Tests != 4 || got.Guessed != 5 || len(got.Parts) != 2 || got.Functions[0][1] != "</script><img src=x>" {
		t.Errorf("data = %+v", got)
	}
	if _, err := CodeMap("nada", CodeFacts{}); err != ErrNoCode {
		t.Errorf("without files: %v", err)
	}
}

func TestCodeMapScriptIsValid(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	cmd := exec.Command(node, "--check", "-")
	cmd.Stdin = strings.NewReader(codePageJS)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Errorf("%v\n%s", err, out)
	}
}

func TestSplitPartsOpensTheBiggestFoldersAndKeepsEveryFile(t *testing.T) {
	paths, lines := []string{"main.go"}, []int{5}
	for i := range 9 {
		paths, lines = append(paths, fmt.Sprintf("internal/p%d/a.go", i)), append(lines, 100-i)
	}
	paths, lines = append(paths, "web/p0/a.ts", "web/p0/deep/b.ts"), append(lines, 10, 10)

	names := func(limit int) ([]string, []int) {
		parts, of := splitParts(paths, lines, limit)
		list := []string{}
		for _, one := range parts {
			list = append(list, one.Name)
		}
		return list, of
	}
	all, of := names(60)
	if want := []string{"raíz", "internal/p0", "p1", "p2", "p3", "p4", "p5", "p6", "p7", "p8", "web/p0", "deep"}; !reflect.DeepEqual(all, want) {
		t.Errorf("parts = %q, want %q", all, want)
	}
	if of[0] != 0 || of[10] != 10 || of[11] != 11 {
		t.Errorf("places = %v", of)
	}
	few, of := names(6)
	if want := []string{"raíz", "resto de internal", "p0", "p1", "p2", "web"}; !reflect.DeepEqual(few, want) {
		t.Errorf("parts = %q, want %q", few, want)
	}
	if want := []int{0, 2, 3, 4, 1, 1, 1, 1, 1, 1, 5, 5}; !reflect.DeepEqual(of, want) {
		t.Errorf("places = %v, want %v", of, want)
	}
}

func TestCirclesCountFoldersInGoAndFilesElsewhere(t *testing.T) {
	facts := codeFactsOf(t, `{"files":[{"path":"a/1.go","language":"go"},{"path":"a/2.go","language":"go"},{"path":"b/1.go","language":"go"},
		{"path":"w/x.ts","language":"typescript"},{"path":"w/y.ts","language":"typescript"},{"path":"w/z.ts","language":"typescript"},{"path":"w/alone.ts","language":"typescript"}],
		"links":[[0,1],[1,0],[0,2],[3,4],[4,5],[5,3],[6,3]],"packages":[]}`)
	want := []circle{{Names: []string{"w/x.ts", "w/y.ts", "w/z.ts"}, Files: []int{3, 4, 5}}}
	if got := circles(facts); !reflect.DeepEqual(got, want) {
		t.Errorf("circles = %+v, want %+v", got, want)
	}
	facts.Packages = append(facts.Packages, struct {
		File   int    `json:"file"`
		Folder string `json:"folder"`
	}{2, "a"})
	if got := circles(facts); len(got) != 2 || !reflect.DeepEqual(got[1].Names, []string{"a", "b"}) || !reflect.DeepEqual(got[1].Files, []int{0, 1, 2}) {
		t.Errorf("with an import back: %+v", got)
	}
}

func TestReadCodeFactsRejectsPositionsWithoutFile(t *testing.T) {
	for _, raw := range []string{`no`, `{"files":[],"functions":[{"file":0}]}`, `{"files":[{"path":"a"}],"links":[[0,1]]}`, `{"files":[{"path":"a"}],"packages":[{"file":-1}]}`} {
		if _, err := ReadCodeFacts([]byte(raw)); err == nil {
			t.Errorf("%s was accepted", raw)
		}
	}
}
