package tui

import (
	"strings"
	"testing"

	"github.com/PeterRDev3l0per/yiz-ai/internal/catalog"
	"github.com/PeterRDev3l0per/yiz-ai/internal/model"
	"github.com/PeterRDev3l0per/yiz-ai/internal/state"
	"github.com/PeterRDev3l0per/yiz-ai/internal/system"
	"github.com/PeterRDev3l0per/yiz-ai/internal/tui/screens"
	tea "github.com/charmbracelet/bubbletea"
)

func offerOnlyClaude(t *testing.T) {
	t.Helper()
	t.Cleanup(catalog.OfferAgentsForTest(model.AgentClaudeCode))
}

func enterAt(t *testing.T, m Model, cursor int) Model {
	t.Helper()
	m.Cursor = cursor
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	return next.(Model)
}

func escape(t *testing.T, m Model) Model {
	t.Helper()
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	return next.(Model)
}

func TestSingleOfferedAgentSkipsAgentChoices(t *testing.T) {
	offerOnlyClaude(t)
	start := NewModel(system.DetectionResult{}, "dev")

	detection := enterAt(t, start, 0)
	persona := enterAt(t, detection, 0)
	if persona.Screen != ScreenPersona {
		t.Fatalf("after detection: screen %v, want persona", persona.Screen)
	}
	if got := escape(t, persona).Screen; got != ScreenDetection {
		t.Errorf("esc on persona: screen %v, want detection", got)
	}
	if got := enterAt(t, persona, len(screens.PersonaOptions())).Screen; got != ScreenDetection {
		t.Errorf("back on persona: screen %v, want detection", got)
	}

	models := enterAt(t, start, 2)
	if models.Screen != ScreenClaudeModelPicker {
		t.Fatalf("models: screen %v, want the Claude picker", models.Screen)
	}
	back := enterAt(t, models, screens.ClaudeModelPickerOptionCount(models.ClaudeModelPicker)-1)
	if back.Screen != ScreenWelcome {
		t.Errorf("back on the Claude picker: screen %v, want welcome", back.Screen)
	}

	start.Screen = ScreenUninstallMode
	components := enterAt(t, start, 0)
	if components.Screen != ScreenUninstallComponents {
		t.Fatalf("partial uninstall: screen %v, want components", components.Screen)
	}
	if got := escape(t, components).Screen; got != ScreenUninstallMode {
		t.Errorf("esc on uninstall components: screen %v, want mode", got)
	}
}

// Another agent on this machine, or in the saved state, is never selected
// while it is not offered.
func TestOnlyOfferedAgentsAreSelected(t *testing.T) {
	offerOnlyClaude(t)
	detection := system.DetectionResult{Configs: []system.ConfigState{
		{Agent: string(model.AgentOpenCode), Exists: true},
		{Agent: string(model.AgentCodex), Exists: true},
	}}
	for name, saved := range map[string]state.InstallState{
		"detected": {},
		"saved":    {InstalledAgents: []string{string(model.AgentCodex)}},
	} {
		t.Run(name, func(t *testing.T) {
			m := NewModel(detection, "dev", saved)
			for _, got := range [][]model.AgentID{m.Selection.Agents, m.UninstallAgents} {
				if len(got) != 1 || got[0] != model.AgentClaudeCode {
					t.Errorf("selected agents = %v, want only Claude Code", got)
				}
			}
		})
	}
}

func TestHiddenAgentsAreNotNamedInTheMenus(t *testing.T) {
	offerOnlyClaude(t)
	detection := system.DetectionResult{Configs: []system.ConfigState{
		{Agent: string(model.AgentClaudeCode), Exists: true},
		{Agent: string(model.AgentOpenCode), Exists: true},
		{Agent: string(model.AgentCodex)},
	}}
	m := NewModel(detection, "dev")
	for _, screen := range []Screen{
		ScreenWelcome, ScreenDetection, ScreenPersona, ScreenPreset, ScreenDependencyTree, ScreenSkillPicker,
		ScreenReview, ScreenClaudeModelPicker, ScreenUninstallMode, ScreenUninstallComponents, ScreenSync, ScreenComplete,
	} {
		m.Screen = screen
		view := strings.ToLower(m.View())
		for _, name := range []string{"opencode", "gemini", "codex"} {
			if strings.Contains(view, name) {
				t.Errorf("screen %v names %s:\n%s", screen, name, view)
			}
		}
	}
}

func TestEveryScreenGetsTheFrameWhenItFits(t *testing.T) {
	m := NewModel(system.DetectionResult{}, "dev")
	m.Screen = ScreenPersona
	m.Width, m.Height = 100, 40
	if !strings.HasPrefix(m.View(), "╭") {
		t.Error("persona has no frame on a 100x40 terminal")
	}
	for _, size := range [][2]int{{50, 40}, {100, 8}, {0, 0}} {
		m.Width, m.Height = size[0], size[1]
		if strings.HasPrefix(m.View(), "╭") {
			t.Errorf("persona has a frame that does not fit on %v", size)
		}
	}
}
