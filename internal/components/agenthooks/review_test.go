package agenthooks

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PeterRDev3l0per/yiz-ai/internal/agents/claude"
)

func TestInstallReviewKeepsWhatIsThere(t *testing.T) {
	home := t.TempDir()
	path := filepath.Join(home, ".claude", "settings.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"model":"x","hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"echo mio"}]}]}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	adapter := claude.NewAdapter()
	if result, err := InstallReview(home, adapter); err != nil || !result.Changed {
		t.Fatalf("%+v %v", result, err)
	}
	first, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(first), ReviewCommand) != 3 || !strings.Contains(string(first), "echo mio") || !strings.Contains(string(first), `"model": "x"`) {
		t.Fatalf("%s", first)
	}
	if result, err := InstallReview(home, adapter); err != nil || result.Changed {
		t.Fatalf("second time: %+v %v", result, err)
	}
	if err := os.WriteFile(path, []byte(`{"hooks":{"PreToolUse":{}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := InstallReview(home, adapter); err == nil {
		t.Fatal("an unknown shape was accepted")
	}
}
