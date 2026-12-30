package cli

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PeterRDev3l0per/yiz-ai/internal/system"
)

// yiz-ai lives next to the program it was forked from: installing and
// uninstalling never reads, rewrites or deletes what gentle-ai 5.4.0 owns.
func TestInstallAndUninstallLeaveGentleAIUntouched(t *testing.T) {
	home := installTestHome(t)
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Chdir(t.TempDir())

	// Built at run time so that renaming the program never rewrites it.
	owner := "gentle-" + "ai"
	block := "<!-- " + owner + ":persona -->\nold persona\n<!-- /" + owner + ":persona -->\n"
	original := block + "\n# My notes\n"
	hook := `"command": "` + owner + ` skill-registry refresh --quiet"`
	files := map[string]string{
		filepath.Join(".claude", "CLAUDE.md"):                 original,
		filepath.Join(".claude", "settings.json"):             "{\n  \"hooks\": {\n    \"SessionStart\": [\n      {\n        \"hooks\": [\n          {\n            \"type\": \"command\",\n            " + hook + "\n          }\n        ]\n      }\n    ]\n  }\n}\n",
		filepath.Join("."+owner, "state.json"):                `{"installed_agents":["claude-code"]}`,
		filepath.Join(".config", owner, "custom-agents.json"): `{"agents":[]}`,
	}
	for name, content := range files {
		mustWriteFile(t, filepath.Join(home, name), []byte(content))
	}

	check := func(phase string) {
		t.Helper()
		for name, content := range files {
			got := readTextFile(t, filepath.Join(home, name))
			switch name {
			case filepath.Join(".claude", "CLAUDE.md"):
				if !strings.Contains(got, block) || !strings.Contains(got, "# My notes") {
					t.Fatalf("%s changed the %s block or the user notes:\n%s", phase, owner, got)
				}
			case filepath.Join(".claude", "settings.json"):
				if !strings.Contains(got, hook) {
					t.Fatalf("%s removed the %s hook:\n%s", phase, owner, got)
				}
			default:
				if got != content {
					t.Fatalf("%s changed %s: %q", phase, name, got)
				}
			}
		}
		for _, dir := range []string{"." + owner, filepath.Join(".config", owner)} {
			entries, err := os.ReadDir(filepath.Join(home, dir))
			if err != nil || len(entries) != 1 {
				t.Fatalf("%s changed the contents of %s: %v, %v", phase, dir, entries, err)
			}
		}
	}

	if _, err := RunInstall([]string{"--agent", "claude-code", "--component", "persona,skills,permissions"}, system.DetectionResult{}); err != nil {
		t.Fatalf("RunInstall() error = %v", err)
	}
	check("install")
	if _, err := RunSync([]string{"--agent", "claude-code"}); err != nil {
		t.Fatalf("RunSync() error = %v", err)
	}
	check("sync")
	if _, err := RunUninstall([]string{"--agent", "claude-code", "--yes"}, io.Discard); err != nil {
		t.Fatalf("RunUninstall() error = %v", err)
	}
	check("uninstall")
}
