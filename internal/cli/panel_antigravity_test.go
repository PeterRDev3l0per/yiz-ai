package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAntigravityNoticesNeverStopIt(t *testing.T) {
	home := t.TempDir()
	notice := filepath.Join(home, ".yiz-ai", "panel", "antigravity", "abc.json")
	if err := os.MkdirAll(filepath.Dir(notice), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".yiz-ai", "panel", "on"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	common := `"conversationId":"abc","workspacePaths":["/work/x"],"transcriptPath":"/h/.gemini/antigravity/brain/abc/t.jsonl","modelName":"auto"`
	for _, in := range []string{"", "not json", `{` + common + `}`} {
		var out bytes.Buffer
		if err := noteAntigravityTurn(home, "trabaja", strings.NewReader(in), &out); err != nil || strings.TrimSpace(out.String()) != "{}" {
			t.Errorf("notice of %q = %q, %v", in, out.String(), err)
		}
	}
	read := func() string {
		raw, err := os.ReadFile(notice)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	if !strings.Contains(read(), `"trabaja"`) {
		t.Errorf("notice = %s", read())
	}

	var out bytes.Buffer
	call := `{` + common + `,"toolCall":{"id":"1","name":"run_command","args":{"CommandLine":"rm -r viejos","toolSummary":"Borrar viejos"}}}`
	if err := runReviewHook(home, strings.NewReader(call), &out); err != nil || !strings.Contains(out.String(), `"ask"`) {
		t.Fatalf("answer = %s, %v", out.String(), err)
	}
	if got := read(); !strings.Contains(got, `"ask"`) || !strings.Contains(got, "Borrar viejos") || strings.Contains(got, "rm -r") {
		t.Errorf("notice of a question = %s", got)
	}
}
