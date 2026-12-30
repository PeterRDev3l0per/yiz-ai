package cli

import (
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestPanelRejectsUnknownActions(t *testing.T) {
	for _, args := range [][]string{{"abrir"}, {"on", "off"}} {
		if err := RunPanel(args, "1", io.Discard); err == nil || err.Error() != panelUsage {
			t.Errorf("RunPanel(%v) = %v", args, err)
		}
	}
}

func TestPanelStaysWhileAnAgentUsesIt(t *testing.T) {
	home := t.TempDir()
	mark := filepath.Join(home, ".yiz-ai", "panel", "off")
	for _, dir := range []string{filepath.Dir(mark)} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for path, text := range map[string]string{mark: "", filepath.Join(home, ".yiz-ai", "state.json"): `{"installed_agents":["claude-code"]}`} {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := RemovePanelIfUnused(home); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(mark); err != nil {
		t.Fatal("the panel went away with an agent installed")
	}
	if err := os.Remove(filepath.Join(home, ".yiz-ai", "state.json")); err != nil {
		t.Fatal(err)
	}
	if err := RemovePanelIfUnused(home); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Dir(mark)); err == nil {
		t.Fatal("the panel stayed after the last agent left")
	}
}
