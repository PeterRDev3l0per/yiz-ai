package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PeterRDev3l0per/yiz-ai/internal/model"
	"github.com/PeterRDev3l0per/yiz-ai/internal/system"
)

// The owner's skill named like a shipped one survives an install and a sync, in
// the assistant's folder and in the shared one, and the report says so.
func TestInstallAndSyncKeepTheOwnersSkillWithTheSameName(t *testing.T) {
	home := preferencesHome(t)
	const mine = "---\nname: branch-pr\nmetadata:\n  author: ana\n---\nmine"
	own := []string{
		filepath.Join(home, ".claude", "skills", "branch-pr", "SKILL.md"),
		filepath.Join(home, ".agents", "skills", "branch-pr", "SKILL.md"),
	}
	for _, path := range own {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(mine), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	check := func(step string, actions []string) {
		t.Helper()
		for _, path := range own {
			if got, err := os.ReadFile(path); err != nil || string(got) != mine {
				t.Errorf("%s: %s = %.60q, %v", step, path, got, err)
			}
			if _, err := os.Stat(filepath.Join(filepath.Dir(filepath.Dir(path)), "go-testing", "SKILL.md")); err != nil {
				t.Errorf("%s: the other skill is missing: %v", step, err)
			}
		}
		if !strings.Contains(strings.Join(actions, "\n"), "Conservé tu skill «branch-pr»") {
			t.Errorf("%s: the report does not name the skill: %q", step, actions)
		}
	}
	installed, err := RunInstall([]string{"--agent", "claude-code", "--component", "skills", "--skill", "branch-pr", "--skill", "go-testing"}, system.DetectionResult{})
	if err != nil {
		t.Fatal(err)
	}
	check("install", installed.ManualActions)
	synced, err := RunSyncWithSelection(home, model.Selection{
		Agents: []model.AgentID{model.AgentClaudeCode}, Components: []model.ComponentID{model.ComponentSkills},
		Skills: []model.SkillID{model.SkillBranchPR, model.SkillGoTesting},
	})
	if err != nil {
		t.Fatal(err)
	}
	check("sync", synced.ManualActions)
}
