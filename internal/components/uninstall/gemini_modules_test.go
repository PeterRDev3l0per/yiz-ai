package uninstall

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/assets"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/filemerge"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/geminimodules"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/state"
)

func geminiUninstallService(t *testing.T, files map[string]string) (*Service, string) {
	t.Helper()
	home := t.TempDir()
	for rel, content := range files {
		path := filepath.Join(home, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := state.Write(home, state.InstallState{InstalledAgents: []string{"gemini-cli"}}); err != nil {
		t.Fatal(err)
	}
	svc, err := NewService(home, t.TempDir(), "dev")
	if err != nil {
		t.Fatal(err)
	}
	svc.snapshotter = stubSnapshotter{}
	return svc, home
}

func TestPartialUninstallGeminiRemovesModulesAndImportBlock(t *testing.T) {
	staging := filemerge.InjectMarkdownSection(assets.MustRead("generic/persona-gentleman.md"), "engram-protocol", "engram\n")
	svc, home := geminiUninstallService(t, map[string]string{".gemini/gentle-ai/guidance.md": staging, ".gemini/GEMINI.md": geminiUserContent})
	if _, err := geminimodules.Publish(home); err != nil {
		t.Fatal(err)
	}

	if _, err := svc.PartialUninstall([]model.AgentID{model.AgentGeminiCLI}, []model.ComponentID{model.ComponentPersona, model.ComponentEngram}); err != nil {
		t.Fatalf("PartialUninstall() error = %v", err)
	}

	if got := readTestFile(t, geminimodules.RootPath(home)); got != geminiUserContent {
		t.Fatalf("GEMINI.md = %q, want only the user content", got)
	}
	for _, path := range []string{geminimodules.StagingPath(home), geminimodules.ModulesDir(home)} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("%s kept; stat err = %v", path, err)
		}
	}
}

const geminiUserContent = "# Personal Gemini rules\n\nPrefer tables.\n"
