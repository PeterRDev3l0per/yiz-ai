package cli

import (
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/PeterRDev3l0per/yiz-ai/internal/model"
	"github.com/PeterRDev3l0per/yiz-ai/internal/system"
)

func treeOf(t *testing.T, root string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err == nil && entry.Type().IsRegular() {
			files[path] = readString(t, path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// Installing, updating and removing yiz-ai leaves the files of the user as they
// were, and the rules of the owner reach Antigravity in between.
func TestAntigravityLifecycle(t *testing.T) {
	home := stubGeminiHome(t)
	config := filepath.Join(home, ".gemini", "config")
	rule := filepath.Join(home, "yiz", "reglas", "01-mine.md")
	write := func(path, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(rule, "## Mine\n\nThe first rule of the owner.\n")
	write(filepath.Join(config, "config.json"), `{"userSettings":{"globalPermissionGrants":{"allow":["command(ls)"]}}}`)
	write(filepath.Join(config, "mcp_config.json"), "{\n  \"mcpServers\": {\n    \"context7\": {\n      \"command\": \"my-own\"\n    },\n    \"mine\": {\n      \"command\": \"mine\"\n    }\n  }\n}\n")
	write(filepath.Join(config, "hooks.json"), "{\n  \"mine\": {\n    \"enabled\": true\n  }\n}\n")
	write(filepath.Join(config, "rules", "mine.md"), "---\ntrigger: always_on\n---\nmine\n")
	write(filepath.Join(home, ".gemini", "antigravity-cli", "settings.json"), `{"theme":"mine","permissions":{"allow":["command(ls)"]}}`)
	before := treeOf(t, filepath.Join(home, ".gemini"))

	if _, err := RunInstall([]string{"--agent", "antigravity"}, system.DetectionResult{}); err != nil {
		t.Fatalf("RunInstall() error = %v", err)
	}
	loaded := func() string {
		text := ""
		for path, body := range treeOf(t, filepath.Join(config, "rules")) {
			if strings.HasPrefix(filepath.Base(path), "yiz-ai-") && strings.Contains(body, "trigger: always_on") {
				text += body
			}
		}
		return text
	}
	if text := loaded(); !strings.Contains(text, "The first rule of the owner.") || !strings.Contains(text, "## Secrets and security") {
		t.Error("the rules of the owner or the security ones are not always loaded")
	}
	servers := readString(t, filepath.Join(config, "mcp_config.json"))
	// Antigravity starts one memory server for every project.
	for _, want := range []string{`"my-own"`, `"mine"`, `"yiz-brain"`, `"--workspace=required"`} {
		if !strings.Contains(servers, want) {
			t.Errorf("mcp_config.json has no %s: %s", want, servers)
		}
	}
	if hooks := readString(t, filepath.Join(config, "hooks.json")); !strings.Contains(hooks, "yiz-ai revisar --gancho") || !strings.Contains(hooks, `"mine"`) {
		t.Errorf("hooks.json = %s", hooks)
	}
	for _, path := range []string{"skills/diagrams/SKILL.md", "agents/jd-judge-a.md"} {
		if _, err := os.Stat(filepath.Join(config, filepath.FromSlash(path))); err != nil {
			t.Error(err)
		}
	}

	if result, err := RunSync(nil); err != nil || len(result.ChangedFiles) != 0 {
		t.Fatalf("RunSync() changed %v, %v, want nothing", result.ChangedFiles, err)
	}
	hooksPath := filepath.Join(config, "hooks.json")
	write(hooksPath, strings.Replace(readString(t, hooksPath), "revisar --gancho", "revisar --viejo", 1))
	if result, err := RunSync(nil); err != nil || !slices.Contains(result.ChangedFiles, hooksPath) || !strings.Contains(readString(t, hooksPath), "revisar --gancho") {
		t.Errorf("RunSync() changed %v, %v, want the repaired %s", result.ChangedFiles, err, hooksPath)
	}
	write(rule, "## Mine\n\nThe second rule of the owner.\n")
	if _, err := RunSync(nil); err != nil {
		t.Fatal(err)
	}
	if text := loaded(); !strings.Contains(text, "The second rule of the owner.") || strings.Contains(text, "The first rule of the owner.") {
		t.Error("sync did not bring the changed rule")
	}

	if _, err := RunUninstall([]string{"--agent", string(model.AgentAntigravity), "--yes"}, io.Discard); err != nil {
		t.Fatalf("RunUninstall() error = %v", err)
	}
	after := treeOf(t, filepath.Join(home, ".gemini"))
	for path, text := range before {
		if after[path] != text {
			t.Errorf("%s = %q, want %q", path, after[path], text)
		}
		delete(after, path)
	}
	for path := range after {
		t.Errorf("uninstall left %s", path)
	}
}

// Antigravity reads the settings of a project from other places, so a copy
// there would look installed and do nothing.
func TestAntigravityRefusesWorkspaceScope(t *testing.T) {
	stubGeminiHome(t)
	workspace := t.TempDir()
	t.Chdir(workspace)
	args := []string{"--agent", "antigravity", "--scope", "workspace"}
	if _, err := RunInstall(args, system.DetectionResult{}); err == nil || !strings.Contains(err.Error(), "--scope global") {
		t.Errorf("RunInstall() error = %v, want how to correct it", err)
	}
	if _, err := RunSync(args); err == nil || !strings.Contains(err.Error(), "--scope global") {
		t.Errorf("RunSync() error = %v, want how to correct it", err)
	}
	if files := treeOf(t, workspace); len(files) != 0 {
		t.Errorf("wrote %v", files)
	}
}
