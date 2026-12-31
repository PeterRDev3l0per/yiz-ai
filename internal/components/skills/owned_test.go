package skills

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/PeterRDev3l0per/yiz-ai/internal/agents/claude"
	"github.com/PeterRDev3l0per/yiz-ai/internal/assets"
	"github.com/PeterRDev3l0per/yiz-ai/internal/model"
)

func TestInjectKeepsTheOwnersSkillWithTheSameName(t *testing.T) {
	shipped := assets.MustRead("skills/branch-pr/SKILL.md")
	older := strings.Replace(shipped, "## ", "## Old ", 1)
	for name, test := range map[string]struct {
		text string
		kept bool
	}{
		"another author":            {"---\nname: branch-pr\nmetadata:\n  author: ana\n---\nmine", true},
		"no author":                 {"---\nname: branch-pr\n---\nauthor: gentleman-programming", true},
		"no header":                 {"mine", true},
		"an older one from yiz-ai":  {older, false},
		"older with Windows breaks": {strings.ReplaceAll(older, "\n", "\r\n"), false},
		"empty":                     {" \n", false},
	} {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			adapter := claude.NewAdapter()
			path := SkillPathForAgent(home, adapter, model.SkillBranchPR)
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(test.text), 0o644); err != nil {
				t.Fatal(err)
			}
			result, err := Inject(home, adapter, []model.SkillID{model.SkillBranchPR, model.SkillGoTesting})
			if err != nil {
				t.Fatal(err)
			}
			want := shipped
			if test.kept {
				want = test.text
			}
			if got, _ := os.ReadFile(path); string(got) != want {
				t.Errorf("skill = %.60q, want %.60q", got, want)
			}
			if slices.Contains(result.Kept, path) != test.kept {
				t.Errorf("Kept = %v, want the skill there: %v", result.Kept, test.kept)
			}
			if _, err := os.Stat(SkillPathForAgent(home, adapter, model.SkillGoTesting)); err != nil {
				t.Errorf("the other skill must still be installed: %v", err)
			}
		})
	}
}

// Every shipped skill names its author: without that line yiz-ai could not
// tell its own copy from the owner's, and would stop updating it.
func TestEveryShippedSkillNamesItsAuthor(t *testing.T) {
	for _, id := range AllSkillIDs() {
		if IsSDDSkill(id) {
			continue
		}
		if author(assets.MustRead("skills/"+string(id)+"/SKILL.md")) == "" {
			t.Errorf("%s has no author in its header", id)
		}
	}
}
