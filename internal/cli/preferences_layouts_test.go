package cli

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/PeterRDev3l0per/yiz-ai/internal/backup"
	"github.com/PeterRDev3l0per/yiz-ai/internal/components/uninstall"
	"github.com/PeterRDev3l0per/yiz-ai/internal/model"
	"github.com/PeterRDev3l0per/yiz-ai/internal/state"
	"github.com/PeterRDev3l0per/yiz-ai/internal/system"
)

// relocate moves a path and leaves a link in its place.
func relocate(t *testing.T, path, destination string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path, destination); err != nil {
		t.Fatal(err)
	}
	linkTo(t, destination, path)
}

func linkTo(t *testing.T, destination, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(destination, path); err != nil {
		t.Fatal(err)
	}
}

// However the owner arranges links between ~/yiz and a program, nothing that
// yiz-ai does may change what the owner's folder holds.
func TestNothingChangesTheOwnersFilesWhateverTheLinks(t *testing.T) {
	own := []string{"reglas/evidencia.md", "skills/vault/SKILL.md", "skills/skill-creator/SKILL.md", "skills/_shared/entrega.md", "archivo/viejo/nota.md"}
	layouts := map[string]func(t *testing.T, yiz, claude, home string){
		"plain":                     func(*testing.T, string, string, string) {},
		"skill kept in the program": func(t *testing.T, yiz, claude, _ string) { relocate(t, yiz+"/skills/vault", claude+"/skills/vault") },
		"core name kept in program": func(t *testing.T, yiz, claude, _ string) {
			relocate(t, yiz+"/skills/skill-creator", claude+"/skills/skill-creator")
		},
		"shared file kept in program": func(t *testing.T, yiz, claude, _ string) {
			relocate(t, yiz+"/skills/_shared/entrega.md", claude+"/skills/_shared/entrega.md")
		},
		"skills kept in the program": func(t *testing.T, yiz, claude, _ string) { relocate(t, yiz+"/skills", claude+"/skills") },
		"program skills link here":   func(t *testing.T, yiz, claude, _ string) { linkTo(t, yiz+"/skills", claude+"/skills") },
		"relative link here":         func(t *testing.T, _, claude, _ string) { linkTo(t, "../yiz/skills", claude+"/skills") },
		"program shared links here":  func(t *testing.T, yiz, claude, _ string) { linkTo(t, yiz+"/skills/_shared", claude+"/skills/_shared") },
		"whole program links here":   func(t *testing.T, yiz, claude, _ string) { linkTo(t, yiz+"/skills", claude) },
		"core name kept elsewhere": func(t *testing.T, yiz, _, home string) {
			relocate(t, yiz+"/skills/skill-creator", home+"/dot/skill-creator")
		},
		"skills kept elsewhere": func(t *testing.T, yiz, _, home string) { relocate(t, yiz+"/skills", home+"/dot/skills") },
		"folder kept elsewhere": func(t *testing.T, yiz, _, home string) { relocate(t, yiz, home+"/dot/yiz") },
		"instructions are a rule": func(t *testing.T, yiz, claude, _ string) {
			relocate(t, yiz+"/reglas/evidencia.md", claude+"/CLAUDE.md")
		},
		"link behind another link": func(t *testing.T, yiz, claude, home string) {
			relocate(t, yiz+"/archivo", home+"/dot/archivo")
			relocate(t, home+"/dot/archivo/viejo", claude+"/skills/go-testing")
		},
		"links that lead nowhere": func(t *testing.T, yiz, _, _ string) {
			linkTo(t, "loop", yiz+"/skills/vault/loop")
			linkTo(t, "SKILL.md/x", yiz+"/skills/vault/through-a-file")
			linkTo(t, "missing", yiz+"/reglas/missing")
		},
		"shared root is the owner's": func(t *testing.T, yiz, _, home string) { relocate(t, yiz+"/skills", home+"/.agents/skills") },
	}
	// These links stay away from the programs, so everything must work.
	valid := []string{"plain", "links that lead nowhere", "core name kept elsewhere", "skills kept elsewhere", "folder kept elsewhere"}
	for name, arrange := range layouts {
		// "early" links exist before the first install; "late" ones appear
		// after it, when backups already hold the program's own files.
		for _, late := range []bool{false, true} {
			t.Run(name+map[bool]string{false: "/early", true: "/late"}[late], func(t *testing.T) {
				home := preferencesHome(t)
				yiz, claude := filepath.Join(home, "yiz"), filepath.Join(home, ".claude")
				outcome := func(action string, err error) {
					t.Helper()
					if works := slices.Contains(valid, name); works != (err == nil) && (works || strings.Contains(action, "sync")) {
						t.Errorf("%s: works = %v, error = %v", action, works, err)
					}
				}
				install := func() {
					_, err := RunInstall([]string{"--agent", "claude-code", "--component", "persona", "--component", "skills"}, system.DetectionResult{})
					outcome("install", err)
				}
				selection := model.Selection{Agents: []model.AgentID{model.AgentClaudeCode}, Components: []model.ComponentID{model.ComponentPersona, model.ComponentSkills}, Skills: []model.SkillID{model.SkillCreator, model.SkillGoTesting}, Persona: model.PersonaMexicana}
				if late {
					if err := os.Rename(yiz, home+"/later"); err != nil {
						t.Fatal(err)
					}
					install()
					if err := os.Rename(home+"/later", yiz); err != nil {
						t.Fatal(err)
					}
					for _, path := range []string{claude, home + "/.agents"} {
						if err := os.RemoveAll(path); err != nil {
							t.Fatal(err)
						}
					}
				}
				arrange(t, yiz, claude, home)

				want := map[string]string{}
				for _, file := range own {
					want[file] = readString(t, filepath.Join(yiz, file))
				}
				count := func() int {
					real, err := filepath.EvalSymlinks(filepath.Join(yiz, "skills"))
					if err != nil {
						t.Fatal(err)
					}
					entries, err := os.ReadDir(real)
					if err != nil {
						t.Fatal(err)
					}
					shared, _ := os.ReadDir(filepath.Join(real, "_shared"))
					return len(entries) + len(shared)
				}
				entries := count()
				check := func(after string) {
					t.Helper()
					for file, text := range want {
						if got, err := os.ReadFile(filepath.Join(yiz, file)); err != nil || string(got) != text {
							t.Errorf("after %s: %s = %.40q, %v", after, file, got, err)
						}
					}
					if got := count(); got != entries {
						t.Errorf("after %s: the skills folder went from %d to %d entries", after, entries, got)
					}
				}

				install()
				check("install")
				for range 2 {
					_, err := RunSyncWithSelection(home, selection)
					outcome("sync", err)
					check("sync")
				}
				backups, _ := filepath.Glob(filepath.Join(home, ".yiz-ai", "backups", "*", backup.ManifestFilename))
				for _, path := range backups {
					manifest, err := backup.ReadManifest(path)
					if err != nil {
						t.Fatal(err)
					}
					t.Log("restore:", backup.RestoreService{}.Restore(manifest))
					check("restore")
				}
				if err := state.Write(home, state.InstallState{InstalledAgents: []string{"claude-code"}, SelectionConfigured: true}); err != nil {
					t.Fatal(err)
				}
				_, err := uninstall.CompleteUninstall(home, t.TempDir(), "dev")
				outcome("uninstall", err)
				check("uninstall")
			})
		}
	}
}
