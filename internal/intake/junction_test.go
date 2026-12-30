package intake

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/PeterRDev3l0per/yiz-ai/internal/dirlink"
)

// In Windows a folder is linked with a junction, which Go does not follow.
func TestInstalledReadsASkillBehindAJunction(t *testing.T) {
	home := t.TempDir()
	real, skills := filepath.Join(home, "real"), filepath.Join(home, "skills")
	for _, dir := range []string{real, skills} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(real, "SKILL.md"), []byte("---\nname: x\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := dirlink.Junction(real, filepath.Join(skills, "x")); err != nil {
		t.Fatal(err)
	}
	where, err := dirlink.Resolve(real)
	if err != nil {
		t.Fatal(err)
	}
	found, err := Installed(home, []string{skills}, func(*Extension) bool { return false })
	if err != nil || len(found) != 1 || found[0].Path != where || found[0].Unreadable {
		t.Fatalf("%+v %v, want the skill in %s", found, err, where)
	}
	if err := dirlink.Junction(t.TempDir(), filepath.Join(real, "out")); err != nil {
		t.Fatal(err)
	}
	if !Loose(filepath.Join(skills, "x")) {
		t.Error("a link that leads out of the skill was not noticed")
	}
}
