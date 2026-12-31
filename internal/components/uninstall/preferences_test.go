package uninstall

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/PeterRDev3l0per/yiz-ai/internal/components/preferences"
	"github.com/PeterRDev3l0per/yiz-ai/internal/model"
)

func TestCompleteUninstallDisconnectsPreferencesWithoutTouchingThem(t *testing.T) {
	home := t.TempDir()
	put := func(path, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	own := map[string]string{
		"reglas/una.md":                 "una",
		"skills/vault/SKILL.md":         "vault",
		"skills/skill-creator/SKILL.md": "la mía",
		"skills/_shared/entrega.md":     "entrega",
	}
	for name, text := range own {
		put(filepath.Join(home, "yiz", name), text)
	}
	svc, err := NewService(home, t.TempDir(), "dev")
	if err != nil {
		t.Fatal(err)
	}
	adapter, _ := svc.registry.Get(model.AgentClaudeCode)
	prompt, skillDir := adapter.SystemPromptFile(home), adapter.SkillsDir(home)
	put(prompt, "Texto propio.\n")
	put(filepath.Join(home, "otro", "SKILL.md"), "ajena")
	foreign := filepath.Join(skillDir, "go-testing")
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(home, "otro"), foreign); err != nil {
		t.Fatal(err)
	}
	sameName := filepath.Join(skillDir, "branch-pr", "SKILL.md")
	put(sameName, "la mía, fuera de ~/yiz")
	if _, err := preferences.Connect(home, []preferences.Target{{Prompt: prompt, Skills: skillDir, Imports: true}}); err != nil {
		t.Fatal(err)
	}

	if _, err := svc.CompleteUninstall(); err != nil {
		t.Fatal(err)
	}

	for name, want := range own {
		if got, err := os.ReadFile(filepath.Join(home, "yiz", name)); err != nil || string(got) != want {
			t.Errorf("%s = %q, %v; want %q", name, got, err, want)
		}
	}
	if got, err := os.ReadFile(sameName); err != nil || string(got) != "la mía, fuera de ~/yiz" {
		t.Errorf("the owner's skill with a shipped name = %q, %v", got, err)
	}
	if left := preferences.Links(home, skillDir); len(left) != 0 {
		t.Errorf("links left: %v", left)
	}
	if got, err := os.ReadFile(prompt); err != nil || string(got) != "Texto propio.\n" {
		t.Errorf("prompt = %q, %v", got, err)
	}
	if _, err := os.Readlink(foreign); err != nil {
		t.Errorf("a link to another place is not ours to remove: %v", err)
	}
}
