package tui

import (
	"strings"
	"testing"

	"github.com/PeterRDev3l0per/yiz-ai/internal/system"
	"github.com/PeterRDev3l0per/yiz-ai/internal/tui/screens"
	tea "github.com/charmbracelet/bubbletea"
)

// The welcome menu dispatches by cursor index, so every option is walked to
// prove it still opens its own screen.
func TestWelcomeMenu_EveryOptionOpensItsOwnScreen(t *testing.T) {
	want := []struct {
		label  string
		screen Screen
	}{
		{"Instalar", ScreenDetection},
		{"Actualizar herramientas", ScreenUpgrade},
		{"Sincronizar", ScreenSync},
		{"Actualizar y sincronizar", ScreenUpgradeSync},
		{"Modelos", ScreenModelConfig},
		{"Agentes propios", ScreenCustomAgents},
		{"Respaldos", ScreenBackups},
		{"Desinstalar", ScreenUninstallMode},
		{"Herramientas extra", ScreenCommunityTools},
		{"Compactación", ScreenCompact},
		{"Salir", ScreenWelcome},
	}

	m := NewModel(system.DetectionResult{}, "dev")
	options := screens.WelcomeOptions(m.UpdateResults, m.UpdateCheckDone, m.hasAgentBuilderEngines())
	if len(options) != len(want) {
		t.Fatalf("welcome options = %v, want %d entries", options, len(want))
	}
	for cursor, tc := range want {
		t.Run(tc.label, func(t *testing.T) {
			if !strings.HasPrefix(options[cursor], tc.label) {
				t.Fatalf("option %d = %q, want %q", cursor, options[cursor], tc.label)
			}
			m := NewModel(system.DetectionResult{}, "dev")
			m.Screen = ScreenWelcome
			m.Cursor = cursor

			updated, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
			if got := updated.(Model).Screen; got != tc.screen {
				t.Fatalf("cursor %d (%s): screen = %v, want %v", cursor, tc.label, got, tc.screen)
			}
			if tc.label == "Salir" {
				if cmd == nil {
					t.Fatal("Quit returned no command")
				}
				if _, ok := cmd().(tea.QuitMsg); !ok {
					t.Fatal("Quit did not quit")
				}
			}
		})
	}
}
