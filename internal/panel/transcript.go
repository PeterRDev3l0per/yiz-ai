package panel

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

// tail is what the last part of a transcript says about its session.
type tail struct {
	Cwd, Branch, Model, Ask string
	Tokens                  int
	Steps                   []string
	Reads                   []Read
	At                      time.Time
}

const (
	tailBytes = 512 << 10
	maxSteps  = 6
	maxText   = 220
)

type record struct {
	Type      string    `json:"type"`
	Timestamp time.Time `json:"timestamp"`
	Cwd       string    `json:"cwd"`
	Branch    string    `json:"gitBranch"`
	Side      bool      `json:"isSidechain"`
	Message   struct {
		Model   string          `json:"model"`
		Content json.RawMessage `json:"content"`
		Usage   *struct {
			Input  int `json:"input_tokens"`
			Create int `json:"cache_creation_input_tokens"`
			Read   int `json:"cache_read_input_tokens"`
		} `json:"usage"`
	} `json:"message"`
}

type block struct {
	Type  string                     `json:"type"`
	Text  string                     `json:"text"`
	Name  string                     `json:"name"`
	Input map[string]json.RawMessage `json:"input"`
}

func readTail(path string) (tail, error) {
	file, err := os.Open(path)
	if err != nil {
		return tail{}, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return tail{}, err
	}
	from := max(0, info.Size()-tailBytes)
	raw, err := io.ReadAll(io.NewSectionReader(file, from, info.Size()-from))
	if err != nil {
		return tail{}, err
	}
	lines := bytes.Split(raw, []byte("\n"))
	if from > 0 {
		lines = lines[1:] // the first one is cut
	}
	return parseTail(lines), nil
}

func parseTail(lines [][]byte) tail {
	var t tail
	for i := len(lines) - 1; i >= 0; i-- {
		var r record
		if len(lines[i]) == 0 || json.Unmarshal(lines[i], &r) != nil || r.Side || (r.Type != "assistant" && r.Type != "user") {
			continue
		}
		if t.At.IsZero() {
			t.At, t.Cwd = r.Timestamp, r.Cwd
			if r.Branch != "HEAD" { // no branch checked out
				t.Branch = r.Branch
			}
		}
		if r.Type != "assistant" {
			continue
		}
		if t.Model == "" && r.Message.Usage != nil && !strings.HasPrefix(r.Message.Model, "<") {
			u := r.Message.Usage
			t.Model, t.Tokens = r.Message.Model, u.Input+u.Create+u.Read
		}
		var blocks []block
		_ = json.Unmarshal(r.Message.Content, &blocks)
		for j := len(blocks) - 1; j >= 0; j-- {
			b := blocks[j]
			switch b.Type {
			case "text":
				if t.Ask == "" && len(t.Steps) == 0 {
					t.Ask = question(b.Text)
				}
			case "tool_use":
				if s := step(b); s != "" && len(t.Steps) < maxSteps && (len(t.Steps) == 0 || t.Steps[len(t.Steps)-1] != s) {
					t.Steps = append(t.Steps, s)
				}
				if strings.HasPrefix(b.Name, "mcp__yiz-brain__mem_get_observation") || strings.HasPrefix(b.Name, "mcp__yiz-brain__mem_search") {
					var id json.Number
					_ = json.Unmarshal(b.Input["id"], &id)
					number, _ := id.Int64()
					t.Reads = append(t.Reads, Read{Memory: number, At: r.Timestamp})
				}
			}
		}
	}
	return t
}

// question returns the closing paragraph of a message when it asks something.
func question(text string) string {
	parts := strings.Split(strings.TrimSpace(text), "\n\n")
	last := strings.TrimSpace(parts[len(parts)-1])
	if !strings.Contains(last, "?") {
		return ""
	}
	return clean(last)
}

func clean(s string) string {
	s = strings.Join(strings.Fields(strings.NewReplacer("**", "", "`", "").Replace(s)), " ")
	if utf8.RuneCountInString(s) > maxText {
		s = strings.TrimSpace(string([]rune(s)[:maxText-1])) + "…"
	}
	return s
}

// step says in a few words what a tool call does. Commands and file contents
// never reach the page, only their description or the file name.
func step(b block) string {
	str := func(key string) string {
		var s string
		_ = json.Unmarshal(b.Input[key], &s)
		return s
	}
	file := func(verb string) string {
		if name := filepath.Base(filepath.ToSlash(str("file_path"))); name != "." && name != "/" {
			return verb + " " + clean(name)
		}
		return ""
	}
	switch b.Name {
	case "Bash":
		if d := str("description"); d != "" {
			return clean(d)
		}
		return "Corre un comando"
	case "Edit", "Write", "NotebookEdit":
		return file("Edita")
	case "Read":
		return file("Lee")
	case "Agent", "Task":
		return clean("Manda un ayudante: " + str("description"))
	case "Skill":
		return clean("Usa la skill " + str("skill"))
	case "WebSearch", "WebFetch":
		return "Busca en internet"
	case "AskUserQuestion":
		return "Te hace una pregunta"
	}
	switch {
	case strings.Contains(b.Name, "__mem_save"), strings.Contains(b.Name, "__mem_session_summary"):
		return "Guarda en la memoria"
	case strings.Contains(b.Name, "__mem_"):
		return "Consulta la memoria"
	}
	return ""
}
