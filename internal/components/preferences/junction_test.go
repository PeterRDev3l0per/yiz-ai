package preferences

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/PeterRDev3l0per/yiz-ai/internal/dirlink"
)

// In Windows a folder is linked with a junction, which Go does not follow.
func TestGuardFollowsJunctions(t *testing.T) {
	home, away := t.TempDir(), t.TempDir()
	skill := filepath.Join(Dir(home), "skills", "mine")
	links := filepath.Join(home, ".claude", "skills")
	for _, dir := range []string{skill, links, filepath.Join(away, "more")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for path, source := range map[string]string{
		filepath.Join(links, "mine"):                  skill,
		filepath.Join(Dir(home), "skills", "outside"): filepath.Join(away, "more"),
	} {
		if err := dirlink.Junction(source, path); err != nil {
			t.Fatal(err)
		}
	}
	guard, err := NewGuard(home)
	if err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]bool{
		filepath.Join(links, "mine", "SKILL.md"):  true,
		filepath.Join(links, "mine"):              true,
		filepath.Join(away, "more", "SKILL.md"):   true,
		filepath.Join(links, "other", "SKILL.md"): false,
	} {
		if got := guard.Blocks(path); got != want {
			t.Errorf("Blocks(%s) = %v, want %v", path, got, want)
		}
	}
}
