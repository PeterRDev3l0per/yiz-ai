package skills

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/PeterRDev3l0per/yiz-ai/internal/agents/claude"
	"github.com/PeterRDev3l0per/yiz-ai/internal/model"
)

// A linked skill folder belongs to someone else: installing must not write
// through it.
func TestInjectNeverWritesThroughALinkedSkill(t *testing.T) {
	home, mine := t.TempDir(), t.TempDir()
	adapter := claude.NewAdapter()
	own := filepath.Join(mine, "SKILL.md")
	if err := os.WriteFile(own, []byte("la mía"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(adapter.SkillsDir(home), string(model.SkillCreator))
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(mine, link); err != nil {
		t.Fatal(err)
	}
	if _, err := Inject(home, adapter, []model.SkillID{model.SkillCreator, model.SkillGoTesting}); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(mine)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(own); string(got) != "la mía" || len(entries) != 1 {
		t.Errorf("linked skill was written: %q, %d files", got, len(entries))
	}
	if _, err := os.Stat(SkillPathForAgent(home, adapter, model.SkillGoTesting)); err != nil {
		t.Errorf("the other skill must still be installed: %v", err)
	}
	paths, err := DirectoryPaths(adapter.SkillsDir(home), Unlinked(adapter.SkillsDir(home), []model.SkillID{model.SkillCreator}), "")
	if err != nil || len(paths) != 0 {
		t.Errorf("a linked skill must not enter backups: %v, %v", paths, err)
	}
}
