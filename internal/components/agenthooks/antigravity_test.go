package agenthooks

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func hookFile(t *testing.T, path string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	root := map[string]any{}
	if err := json.Unmarshal(data, &root); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestAntigravityReviewKeepsOtherHooks(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config", "hooks.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	mine := `{"mine":{"Stop":[{"command":"echo hi"}]},"yiz-ai":{"enabled":false,"PostToolUse":[]}}`
	if err := os.WriteFile(path, []byte(mine), 0o600); err != nil {
		t.Fatal(err)
	}
	if result, err := installAntigravityReview(path, "linux"); err != nil || !result.Changed {
		t.Fatalf("install = %+v, %v", result, err)
	}
	root := hookFile(t, path)
	if root["mine"] == nil {
		t.Error("the hook of the user is gone")
	}
	entry := root["yiz-ai"].(map[string]any)
	if entry["enabled"] != false {
		t.Error("a hook that the user turned off came back on")
	}
	if entry["PostToolUse"] != nil {
		t.Error("the old events stayed")
	}
	for _, event := range []string{"PreInvocation", "Stop"} { // these take the handlers directly
		if list, _ := entry[event].([]any); len(list) != 1 || list[0].(map[string]any)["command"] == nil {
			t.Errorf("%s = %v, want one handler", event, entry[event])
		}
	}
	if result, err := installAntigravityReview(path, "linux"); err != nil || result.Changed {
		t.Errorf("second install = %+v, %v, want no change", result, err)
	}
}

// Antigravity lets a command pass when a hook fails, so the command itself must
// answer with a question.
func TestAntigravityReviewAsksWhenYizAIFails(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs sh")
	}
	home := t.TempDir()
	bin := filepath.Join(home, ".local", "bin")
	run := func() string {
		cmd := exec.Command("/bin/sh", "-c", antigravityReviewCommand("linux"))
		cmd.Env = []string{"HOME=" + home, "PATH=/nowhere"}
		out, _ := cmd.Output()
		var answer struct{ Decision string }
		if err := json.Unmarshal(out, &answer); err != nil {
			t.Fatalf("answer %q is not JSON: %v", out, err)
		}
		return answer.Decision
	}
	if _, err := os.Stat("/usr/local/bin/yiz-ai"); err != nil {
		if got := run(); got != "force_ask" {
			t.Errorf("without yiz-ai = %q, want force_ask", got)
		}
	}
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	for body, want := range map[string]string{"exit 3": "force_ask", `echo "{}"`: ""} {
		if err := os.WriteFile(filepath.Join(bin, "yiz-ai"), []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		if got := run(); got != want {
			t.Errorf("yiz-ai that does %q = %q, want %q", body, got, want)
		}
	}
	if !strings.Contains(antigravityReviewCommand("windows"), ReviewCommand) {
		t.Error("windows does not run the review")
	}
}
