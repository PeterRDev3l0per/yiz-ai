package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PeterRDev3l0per/yiz-ai/internal/state"
	"github.com/PeterRDev3l0per/yiz-ai/internal/system"
)

// seedFormerPersonaInstall leaves home as a version whose persona was still
// called gentleman did, plus an output style of the user's own.
func seedFormerPersonaInstall(t *testing.T, home string) (former, userStyle string) {
	t.Helper()
	styles := filepath.Join(home, ".claude", "output-styles")
	former, userStyle = filepath.Join(styles, "gentleman.md"), filepath.Join(styles, "mine.md")
	mustWriteFile(t, former, []byte("---\nname: Gentleman\n---\n"))
	mustWriteFile(t, userStyle, []byte("mine\n"))
	mustWriteFile(t, filepath.Join(home, ".claude", "settings.json"), []byte(`{"outputStyle":"Gentleman","permissions":{"allow":["Read"]}}`))
	mustWriteFile(t, filepath.Join(home, ".claude", "CLAUDE.md"), []byte("# My notes\n\n<!-- yiz-ai:persona -->\nold persona\n<!-- /yiz-ai:persona -->\n"))
	mustWriteFile(t, state.Path(home), []byte(`{"installed_agents":["claude-code"],"persona":"gentleman","selection_configured":true,"components":["persona"],"preset":"full-gentleman"}`))
	return former, userStyle
}

func assertPersonaReplaced(t *testing.T, home, former, userStyle string) {
	t.Helper()
	if _, err := os.Stat(former); !os.IsNotExist(err) {
		t.Errorf("the former output style is still there, stat err = %v", err)
	}
	for path, wants := range map[string][]string{
		filepath.Join(home, ".claude", "output-styles", "yiz.md"): {"name: Yiz"},
		filepath.Join(home, ".claude", "settings.json"):           {`"outputStyle": "Yiz"`, `"Read"`},
		filepath.Join(home, ".claude", "CLAUDE.md"):               {"# My notes", "**Yiz**"},
		userStyle: {"mine\n"},
	} {
		content, err := os.ReadFile(path)
		if err != nil {
			t.Errorf("read %s: %v", path, err)
			continue
		}
		for _, want := range wants {
			if !strings.Contains(string(content), want) {
				t.Errorf("%s misses %q:\n%s", path, want, content)
			}
		}
		if strings.Contains(string(content), "old persona") {
			t.Errorf("%s keeps the old persona:\n%s", path, content)
		}
	}
	saved, err := state.Read(home)
	if err != nil || saved.Persona != "mexicana" {
		t.Errorf("saved persona = %q, err = %v; want mexicana", saved.Persona, err)
	}
}

func TestSyncReplacesTheFormerPersona(t *testing.T) {
	home := t.TempDir()
	setSyncTestHome(t, home)
	former, userStyle := seedFormerPersonaInstall(t, home)

	if _, err := RunSync(nil); err != nil {
		t.Fatalf("RunSync() error = %v", err)
	}
	assertPersonaReplaced(t, home, former, userStyle)

	again, err := RunSync(nil)
	if err != nil || again.FilesChanged != 0 {
		t.Fatalf("second RunSync() changed %d files, err = %v; want none", again.FilesChanged, err)
	}
}

func TestReinstallReplacesTheFormerPersona(t *testing.T) {
	home := installTestHome(t)
	former, userStyle := seedFormerPersonaInstall(t, home)

	if _, err := RunInstall([]string{"--agent", "claude-code", "--component", "persona"}, system.DetectionResult{}); err != nil {
		t.Fatalf("RunInstall() error = %v", err)
	}
	assertPersonaReplaced(t, home, former, userStyle)
}
