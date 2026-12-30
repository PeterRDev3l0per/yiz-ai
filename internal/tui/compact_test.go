package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PeterRDev3l0per/yiz-ai/internal/system"
	"github.com/PeterRDev3l0per/yiz-ai/internal/tui/screens"
)

func TestCompactScreenSavesTheChoice(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	path := filepath.Join(home, ".claude", "settings.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"autoCompactWindow":700000,"mine":1}`), 0o600); err != nil {
		t.Fatal(err)
	}

	m := enterAt(t, NewModel(system.DetectionResult{}, "dev"), 9)
	if m.Screen != ScreenCompact || screens.CompactPercents[m.Cursor] != 70 {
		t.Fatalf("screen %v, cursor %d; want the saved 70%% selected", m.Screen, m.Cursor)
	}
	m = enterAt(t, m, 2)
	raw, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(raw), `"autoCompactWindow": 400000`) || !strings.Contains(string(raw), `"mine": 1`) {
		t.Fatalf("settings = %s, %v", raw, err)
	}
	if !strings.Contains(m.View(), "Guardado") {
		t.Errorf("the screen does not confirm the change:\n%s", m.View())
	}
	m = enterAt(t, m, 0)
	if raw, _ := os.ReadFile(path); strings.Contains(string(raw), "autoCompactWindow") {
		t.Errorf("automatic left a value: %s", raw)
	}
	if back := enterAt(t, m, len(screens.CompactPercents)); back.Screen != ScreenWelcome {
		t.Errorf("back: screen %v", back.Screen)
	}
}
