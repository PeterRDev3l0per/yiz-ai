package diagrams

import (
	"context"
	"encoding/xml"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func needNode(t *testing.T) {
	t.Helper()
	if _, err := findNode(context.Background()); err != nil {
		t.Skip(err)
	}
}

// example takes the diagram out of the guide of a type.
func example(t *testing.T, kind Kind) string {
	t.Helper()
	text, err := Guide(kind)
	if err != nil {
		t.Fatal(err)
	}
	_, rest, ok := strings.Cut(text, "```json\n")
	body, _, closed := strings.Cut(rest, "\n```")
	if !ok || !closed {
		t.Fatalf("the guide of %s has no example", kind.Name)
	}
	return body
}

func write(t *testing.T, text string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "d.json")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestEveryGuideDraws(t *testing.T) {
	needNode(t)
	home := t.TempDir()
	if _, err := unpack(home); err != nil {
		t.Fatal(err)
	}
	for _, kind := range Kinds {
		t.Run(kind.Name, func(t *testing.T) {
			t.Parallel()
			text, _ := Guide(kind)
			if len(text) > 2000 {
				t.Errorf("the guide takes %d bytes; keep it under 2000", len(text))
			}
			input := write(t, example(t, kind))
			output := filepath.Join(filepath.Dir(input), "salida", "d.html")
			made, err := Draw(context.Background(), home, input, output, true)
			if err != nil {
				t.Fatal(err)
			}
			if len(made) != 3 {
				t.Fatalf("made = %v", made)
			}
			raw, err := os.ReadFile(output)
			if err != nil {
				t.Fatal(err)
			}
			page := string(raw)
			for _, want := range []string{`<html lang="es"`, `aria-label="yiz-ai"`, "Exportar", "Apache License"} {
				if !strings.Contains(page, want) {
					t.Errorf("the page lacks %q", want)
				}
			}
			for _, image := range made[1:] {
				raw, err := os.ReadFile(image)
				if err != nil {
					t.Fatal(err)
				}
				if err := xml.Unmarshal(raw, new(struct{})); err != nil {
					t.Errorf("%s: %v", filepath.Base(image), err)
				}
			}
			left, _ := filepath.Glob(filepath.Join(filepath.Dir(output), ".*"))
			if len(left) > 0 {
				t.Errorf("leftovers: %v", left)
			}
		})
	}
}

func TestMistakesSayHowToFixThem(t *testing.T) {
	needNode(t)
	home := t.TempDir()
	architecture, _ := Find("arquitectura")
	good := example(t, architecture)
	for name, test := range map[string]struct{ text, want string }{
		"unknown type":  {`{"diagram_type": "mapa"}`, "architecture, workflow"},
		"spanish type":  {`{"diagram_type": "flujo"}`, "architecture, workflow"},
		"broken file":   {`{"diagram_type": `, "no es un JSON válido"},
		"wrong value":   {strings.Replace(good, `"frontend"`, `"servidor"`, 1), "choose one of: frontend, backend"},
		"unknown field": {strings.Replace(good, `"id": "web",`, `"id": "web", "color": "rojo",`, 1), `"color"`},
		"lost end":      {strings.Replace(good, `"to": "base"`, `"to": "bodega"`, 1), "bodega"},
		"logo":          {strings.Replace(good, `"id": "web",`, `"id": "web", "brand": "github",`, 1), "remove /components/0/brand"},
	} {
		t.Run(name, func(t *testing.T) {
			input := write(t, test.text)
			output := filepath.Join(filepath.Dir(input), "d.html")
			_, err := Draw(context.Background(), home, input, output, false)
			var problem Problem
			if !errors.As(err, &problem) || !strings.Contains(problem.Text, test.want) {
				t.Errorf("err = %v; want a problem with %q", err, test.want)
			}
			if err != nil && len(err.Error()) > 1500 {
				t.Errorf("the answer takes %d bytes", len(err.Error()))
			}
			if _, err := os.Stat(output); err == nil {
				t.Error("it left a page of a wrong file")
			}
		})
	}
}

func TestAFailureKeepsThePageThatWasThere(t *testing.T) {
	needNode(t)
	input := write(t, `{"diagram_type": "tree", "meta": {"title": "x"}, "nodes": []}`)
	output := filepath.Join(filepath.Dir(input), "d.html")
	if err := os.WriteFile(output, []byte("antes"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Draw(context.Background(), t.TempDir(), input, output, true); err == nil {
		t.Fatal("it drew an empty tree")
	}
	if raw, _ := os.ReadFile(output); string(raw) != "antes" {
		t.Error("it replaced the page")
	}
}

func TestMessagesNeedNoHeight(t *testing.T) {
	needNode(t)
	input := write(t, `{"diagram_type": "sequence", "meta": {"title": "x", "locale": "en"},
		"participants": [{"id": "a", "type": "frontend", "label": "A"}, {"id": "b", "type": "backend", "label": "B"}],
		"segments": [{"from": "m1", "to": "m2", "label": "Both"}],
		"messages": [{"id": "m1", "from": "a", "to": "b", "label": "one"}, {"id": "m2", "from": "b", "to": "a", "label": "two", "variant": "return"}]}`)
	output := filepath.Join(filepath.Dir(input), "d.html")
	if _, err := Draw(context.Background(), t.TempDir(), input, output, false); err != nil {
		t.Fatal(err)
	}
	if raw, _ := os.ReadFile(output); !strings.Contains(string(raw), `<html lang="en"`) {
		t.Error("it did not keep the language of the file")
	}
}

// The engine has to stay without network and without the brand that it had.
func TestEngineStaysClean(t *testing.T) {
	network := regexp.MustCompile(`node:(net|http|https|http2|dns|tls|dgram)\b|\bfetch\(|XMLHttpRequest|sendBeacon|EventSource|new WebSocket`)
	brand := regexp.MustCompile(`archify\.si|github\.com/tt-a1i|@qq\.com`)
	err := fs.WalkDir(files, "engine", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		raw, err := files.ReadFile(path)
		if err != nil {
			return err
		}
		switch filepath.Ext(path) {
		case ".mjs", ".js", ".html":
			if found := network.Find(raw); found != nil {
				t.Errorf("%s: opens connections: %s", path, found)
			}
		}
		if ext := filepath.Ext(path); ext == ".html" || filepath.Dir(path) == "engine/locales" {
			if found := brand.Find(raw); found != nil {
				t.Errorf("%s: %s", path, found)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"LICENSE", "LICENSE-MIT", "NOTICE", "THIRD_PARTY_NOTICES.md", "CHANGES.md", "assets/JetBrainsMono-OFL.txt"} {
		if _, err := files.Open("engine/" + name); err != nil {
			t.Error(err)
		}
	}
}

func TestUnpackReplacesOldEngines(t *testing.T) {
	home := t.TempDir()
	base := filepath.Join(home, ".yiz-ai", "diagramas")
	old := filepath.Join(base, "0123456789abcdef")
	mine := filepath.Join(base, "mis-notas")
	for _, dir := range []string{old, mine} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	first, err := unpack(home)
	if err != nil {
		t.Fatal(err)
	}
	if second, err := unpack(home); err != nil || second != first {
		t.Errorf("second = %q, %v", second, err)
	}
	if _, err := os.Stat(old); err == nil {
		t.Error("the old engine is still there")
	}
	if _, err := os.Stat(mine); err != nil {
		t.Error("it removed a folder that is not an engine")
	}
}

func TestWithoutNode(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	if _, err := findNode(context.Background()); !errors.Is(err, ErrNoNode) {
		t.Errorf("err = %v", err)
	}
}

func TestCleanEnv(t *testing.T) {
	got := cleanEnv([]string{"HOME=/x", "NODE_OPTIONS=--require=/evil.js", "archify_repo_root=/y", "PATH=/bin"})
	if strings.Join(got, " ") != "HOME=/x PATH=/bin" {
		t.Errorf("env = %v", got)
	}
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is missing; the filter was checked")
	}
}
