package tui

import (
	"strings"
	"testing"

	"github.com/PeterRDev3l0per/yiz-ai/internal/model"
	"github.com/PeterRDev3l0per/yiz-ai/internal/system"
	"github.com/PeterRDev3l0per/yiz-ai/internal/tui/screens"
	tea "github.com/charmbracelet/bubbletea"
)

type flowAction struct {
	key       tea.KeyMsg
	cursor    int
	setCursor bool
	prepare   func(Model) Model
	runCmd    bool
}

func TestOpenCodePresetSkipsExternalPlugins(t *testing.T) {
	for _, preset := range []model.PresetID{model.PresetMinimal, model.PresetFullGentleman, model.PresetEcosystemOnly} {
		t.Run(string(preset), func(t *testing.T) {
			m := NewModel(system.DetectionResult{}, "dev")
			m.Screen, m.Selection.Agents = ScreenPreset, []model.AgentID{model.AgentOpenCode}
			m.Cursor = presetCursor(t, preset)
			state := applyFlowAction(t, m, flowAction{key: tea.KeyMsg{Type: tea.KeyEnter}})
			if state.Screen != ScreenDependencyTree {
				t.Fatalf("preset reached %v, want install plan", state.Screen)
			}
		})
	}
}

func TestPresetSelectionNextScreenFlowMatrix(t *testing.T) {
	for _, tt := range []struct {
		name   string
		agents []model.AgentID
		preset model.PresetID
		want   Screen
	}{
		{"full OpenCode", []model.AgentID{model.AgentOpenCode}, model.PresetFullGentleman, ScreenDependencyTree},
		{"ecosystem OpenCode", []model.AgentID{model.AgentOpenCode}, model.PresetEcosystemOnly, ScreenDependencyTree},
		{"minimal OpenCode", []model.AgentID{model.AgentOpenCode}, model.PresetMinimal, ScreenDependencyTree},
		{"custom OpenCode", []model.AgentID{model.AgentOpenCode}, model.PresetCustom, ScreenDependencyTree},
		{"minimal Gemini", []model.AgentID{model.AgentGeminiCLI}, model.PresetMinimal, ScreenDependencyTree},

		{"full picker agents", []model.AgentID{model.AgentClaudeCode, model.AgentCodex, model.AgentOpenCode}, model.PresetFullGentleman, ScreenDependencyTree},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m := NewModel(system.DetectionResult{}, "dev")
			m.Screen, m.Selection.Agents = ScreenPreset, tt.agents
			m.Cursor = presetCursor(t, tt.preset)
			state := applyFlowAction(t, m, flowAction{key: tea.KeyMsg{Type: tea.KeyEnter}})
			if state.Screen != tt.want {
				t.Fatalf("screen = %v, want %v", state.Screen, tt.want)
			}
			title := "Plan de instalación"
			if tt.preset == model.PresetCustom {
				title = "Elige las piezas"
			}
			assertInstallerView(t, state, title)
			if tt.want == ScreenDependencyTree && tt.preset != model.PresetCustom {
				assertViewSections(t, state.View(), "Se va a instalar", "  1. ", "Continuar", "Volver")
			}
			if tt.preset == model.PresetCustom {
				assertInstallerSnapshot(t, state, customComponentsSnapshot)
			} else if tt.preset == model.PresetMinimal && tt.agents[0] == model.AgentGeminiCLI {
				assertInstallerSnapshot(t, state, minimalPlanSnapshot)
			}
			state = applyFlowAction(t, state, flowAction{key: tea.KeyMsg{Type: tea.KeyEsc}})
			if state.Screen != ScreenPreset {
				t.Fatalf("back screen = %v, want Preset", state.Screen)
			}
		})
	}
}

func TestCustomPresetPostComponentFlowMatrix(t *testing.T) {
	for _, tt := range []struct {
		name       string
		agent      model.AgentID
		components []model.ComponentID
		want       Screen
	}{
		{"OpenCode yiz-brain", model.AgentOpenCode, []model.ComponentID{model.ComponentBrain}, ScreenReview},
		{"OpenCode Skills", model.AgentOpenCode, []model.ComponentID{model.ComponentSkills}, ScreenSkillPicker},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m := NewModel(system.DetectionResult{}, "dev")
			m.Screen, m.Selection.Preset = ScreenDependencyTree, model.PresetCustom
			m.Selection.Agents, m.Selection.Components = []model.AgentID{tt.agent}, tt.components
			m.Cursor = len(screens.AllComponents())
			state := applyFlowAction(t, m, flowAction{key: tea.KeyMsg{Type: tea.KeyEnter}})
			if state.Screen != tt.want {
				t.Fatalf("screen = %v, want %v", state.Screen, tt.want)
			}
			if tt.want == ScreenSkillPicker {
				assertInstallerSnapshot(t, state, skillPickerSnapshot)
			}
			state = applyFlowAction(t, state, flowAction{key: tea.KeyMsg{Type: tea.KeyEsc}})
			if state.Screen != ScreenDependencyTree {
				t.Fatalf("back screen = %v, want DependencyTree", state.Screen)
			}
		})
	}
}

func TestInstallNavigationRoundTrips(t *testing.T) {
	for _, tt := range []struct {
		name       string
		agent      model.AgentID
		preset     model.PresetID
		components []model.ComponentID
		forward    []Screen
		reverse    []Screen
	}{

		{"minimal OpenCode", model.AgentOpenCode, model.PresetMinimal, nil, []Screen{ScreenDependencyTree}, []Screen{ScreenPreset}},
		{"full OpenCode", model.AgentOpenCode, model.PresetFullGentleman, nil, []Screen{ScreenDependencyTree}, []Screen{ScreenPreset}},

		{"custom OpenCode Skills", model.AgentOpenCode, model.PresetCustom, []model.ComponentID{model.ComponentSDD, model.ComponentSkills}, []Screen{ScreenSkillPicker}, []Screen{ScreenDependencyTree}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m := NewModel(system.DetectionResult{}, "dev")
			m.Selection.Agents = []model.AgentID{tt.agent}
			m.Selection.Preset, m.Selection.Components = tt.preset, tt.components
			if tt.preset == model.PresetCustom {
				m.Screen, m.Cursor = ScreenDependencyTree, len(screens.AllComponents())
			} else {
				m.Screen, m.Cursor = ScreenPreset, presetCursor(t, tt.preset)
			}
			for i, want := range tt.forward {
				m = applyFlowAction(t, m, flowAction{key: tea.KeyMsg{Type: tea.KeyEnter}})
				if m.Screen != want {
					t.Fatalf("forward %d = %v, want %v", i, m.Screen, want)
				}
				if want == ScreenSkillPicker {
					assertInstallerSnapshot(t, m, skillPickerSnapshot)
				}
			}
			for i, want := range tt.reverse {
				m = applyFlowAction(t, m, flowAction{key: tea.KeyMsg{Type: tea.KeyEsc}})
				if m.Screen != want {
					t.Fatalf("back %d = %v, want %v", i, m.Screen, want)
				}
			}
		})
	}
}

func applyFlowAction(t *testing.T, state Model, action flowAction) Model {
	t.Helper()
	if action.prepare != nil {
		state = action.prepare(state)
	}
	if action.setCursor {
		state.Cursor = action.cursor
	}
	updated, cmd := state.Update(action.key)
	state = updated.(Model)
	if action.runCmd && cmd != nil {
		updated, _ = state.Update(cmd())
		state = updated.(Model)
	}
	return state
}

// These snapshots inline representative screens; the TUI keeps no golden
// fixture files.
const customComponentsSnapshot = `Elige las piezas

Marca o desmarca con espacio o enter.

▸ [ ] Memoria
    Recuerda decisiones y hallazgos entre sesiones, solo en tu equipo (yiz-brain)
  [ ] Skills
    Commits, revisión adversarial, documentación, issues y más
  [ ] Documentación al día
    Consulta la versión actual de cada librería (Context7)
  [ ] Persona
    El tono con el que te habla
  [ ] Permisos
    Claude trabaja solo y te pregunta en lo delicado; bloquea llaves y contraseñas
  [ ] Barra de estado
    Modelo, contexto y uso de tu suscripción, bajo la caja de texto
  [ ] Revisión con GGA
    Revisa tus cambios antes de cada commit
  [ ] Tema de OpenCode
    Colores para OpenCode
  [ ] Temas yiz-ai
    Acero y Cromo, dos temas de color para Claude Code
  [ ] Logo de OpenCode
    Cambia el logo de inicio de OpenCode

  Continuar
  Volver

↑↓ mover   espacio marcar   esc volver
`

const minimalPlanSnapshot = `Plan de instalación

Se va a instalar
  1. Persona
     El tono con el que te habla
  2. Memoria
     Recuerda decisiones y hallazgos entre sesiones, solo en tu equipo (yiz-brain)

▸ Continuar
  Volver

↑↓ mover   enter elegir   esc volver
`

const skillPickerSnapshot = `Elige las skills

Vienen todas marcadas. Marca o desmarca con espacio o enter.

De revisión
▸ [x] Judgment Day

De trabajo diario
  [x] Pruebas en Go
  [x] Crear skills
  [x] Mejorar skills
  [x] Ramas y PR
  [x] Crear issues
  [x] Índice de skills
  [x] PR encadenados
  [x] Documentación clara
  [x] Redactar comentarios
  [x] Commits por unidad de trabajo
  [x] Triage de issues

  Continuar
  Volver

↑↓ mover   espacio marcar   esc volver
`

func assertInstallerSnapshot(t *testing.T, state Model, want string) {
	t.Helper()
	if got := state.View(); got != strings.TrimSuffix(want, "\n") {
		t.Fatalf("screen %v rendering changed:\nwant:\n%s\ngot:\n%s", state.Screen, want, got)
	}
}

func assertViewSections(t *testing.T, view string, sections ...string) {
	t.Helper()
	for _, section := range sections {
		if !strings.Contains(view, section) {
			t.Fatalf("rendering missing %q:\n%s", section, view)
		}
	}
}

func assertInstallerView(t *testing.T, state Model, title string) {
	t.Helper()
	view := state.View()
	if !strings.Contains(view, title) || strings.Contains(view, "STRICT TDD MODE") {
		t.Fatalf("installer view for %v missing %q or retained obsolete choice:\n%s", state.Screen, title, view)
	}
}

func presetCursor(t *testing.T, preset model.PresetID) int {
	t.Helper()
	for idx, option := range screens.PresetOptions() {
		if option == preset {
			return idx
		}
	}
	t.Fatalf("preset %q not found", preset)
	return 0
}
