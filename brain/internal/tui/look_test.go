package tui

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/PeterRDev3l0per/yiz-ai/brain/internal/setup"
	"github.com/PeterRDev3l0per/yiz-ai/brain/internal/store"
	"github.com/charmbracelet/lipgloss"
)

// sampleScreens returns one model per screen and per visible state, filled
// with more and longer data than a small terminal can hold.
func sampleScreens() map[string]Model {
	project, tool, review := "yiz-brain", "mem_save", "2027-02-03 04:05:06"
	summary := strings.Repeat("resumen de la sesión ", 8)
	observations := make([]store.Observation, 12)
	results := make([]store.SearchResult, 12)
	sessions := make([]store.SessionSummary, 20)
	entries := make([]store.TimelineEntry, 2)
	for i := range observations {
		observations[i] = store.Observation{
			ID: int64(i + 1), Type: "session_summary", SessionID: "session-1", Project: &project, ToolName: &tool,
			Title: strings.Repeat("título largo ", 12), Content: strings.Repeat("contenido largo ", 60),
			CreatedAt: "2026-01-01 10:00:00", ReviewAfter: &review, Pinned: true,
		}
		results[i] = store.SearchResult{Observation: observations[i]}
	}
	for i := range sessions {
		sessions[i] = store.SessionSummary{ID: fmt.Sprintf("session-%d", i), Project: "un-proyecto-con-nombre-largo", StartedAt: "2026-01-01 10:00:00", Summary: &summary, ObservationCount: 120}
	}
	for i := range entries {
		entries[i] = store.TimelineEntry{ID: int64(i + 1), Type: "session_summary", Title: strings.Repeat("título largo ", 12)}
	}

	base := New(nil, "0.1.0")
	base.Stats = &store.Stats{TotalSessions: 12, TotalObservations: 789, TotalPrompts: 340, Projects: []string{"uno", "dos", "tres", "cuatro", "cinco", "seis", "siete"}}
	base.RecentObservations = observations
	base.SearchResults = results
	base.SearchQuery = "tareas"
	base.SessionObservations = observations
	base.Sessions = sessions
	base.SelectedObservation = &observations[0]
	base.Timeline = &store.TimelineResult{
		Focus: observations[0], Before: entries, After: entries, TotalInRange: 5,
		SessionInfo: &store.Session{ID: "session-1", Project: project},
	}
	base.SetupAgents = setup.SupportedAgents()

	screens := map[string]Model{}
	add := func(name string, screen Screen, change func(*Model)) {
		m := base
		m.Screen = screen
		if change != nil {
			change(&m)
		}
		screens[name] = m
	}
	add("dashboard", ScreenDashboard, nil)
	add("dashboard loading", ScreenDashboard, func(m *Model) { m.Stats = nil })
	add("dashboard error", ScreenDashboard, func(m *Model) { m.ErrorMsg = strings.Repeat("falla larga ", 12) })
	add("search", ScreenSearch, nil)
	add("search results", ScreenSearchResults, nil)
	add("no results", ScreenSearchResults, func(m *Model) { m.SearchResults = nil })
	add("recent", ScreenRecent, nil)
	add("recent copied", ScreenRecent, func(m *Model) { m.CopyFeedback = copiedFeedback })
	add("recent empty", ScreenRecent, func(m *Model) { m.RecentObservations = nil })
	add("detail", ScreenObservationDetail, nil)
	add("detail loading", ScreenObservationDetail, func(m *Model) { m.SelectedObservation = nil })
	add("timeline", ScreenTimeline, nil)
	add("timeline loading", ScreenTimeline, func(m *Model) { m.Timeline = nil })
	add("sessions", ScreenSessions, nil)
	add("sessions empty", ScreenSessions, func(m *Model) { m.Sessions = nil })
	add("session delete", ScreenSessions, func(m *Model) {
		m.SessionDeleteState, m.SessionDeleteID, m.SessionDeleteProject = SessionDeleteStatePrompt, "session-1", project
	})
	add("session deleting", ScreenSessions, func(m *Model) {
		m.SessionDeleteState, m.SessionDeleteID = SessionDeleteStateDeleting, "session-1"
	})
	add("session detail", ScreenSessionDetail, nil)
	add("session detail empty", ScreenSessionDetail, func(m *Model) { m.SessionObservations = nil })
	add("session not found", ScreenSessionDetail, func(m *Model) { m.Sessions = nil })
	add("setup", ScreenSetup, nil)
	add("setup installing", ScreenSetup, func(m *Model) { m.SetupInstalling, m.SetupInstallingName = true, "claude-code" })
	add("setup permissions", ScreenSetup, func(m *Model) {
		m.SetupAllowlistPrompt, m.SetupResult = true, &setup.Result{Agent: "claude-code"}
	})
	for _, agent := range []string{"claude-code", "opencode"} {
		add("setup done "+agent, ScreenSetup, func(m *Model) {
			m.SetupDone, m.SetupResult = true, &setup.Result{Agent: agent, Destination: "/tmp/" + strings.Repeat("ruta/", 30), Files: 2}
			m.SetupAllowlistError = "permission denied"
		})
	}
	add("setup failed", ScreenSetup, func(m *Model) { m.SetupDone, m.SetupError = true, strings.Repeat("falla larga ", 12) })
	return screens
}

func TestEveryScreenFitsTheTerminalAndLooksLikeYizAI(t *testing.T) {
	sizes := []struct{ width, height int }{{140, 40}, {80, 24}, {64, 24}, {45, 24}}
	for name, m := range sampleScreens() {
		for _, size := range sizes {
			t.Run(fmt.Sprintf("%s %dx%d", name, size.width, size.height), func(t *testing.T) {
				m.Width, m.Height = size.width, size.height
				out := m.View()
				if got := lipgloss.Width(out); got > size.width {
					t.Errorf("width = %d, terminal = %d\n%s", got, size.width, out)
				}
				if got := lipgloss.Height(out); size.width >= 80 && got > size.height {
					t.Errorf("height = %d, terminal = %d\n%s", got, size.height, out)
				}
				if size.width >= 80 && !strings.HasPrefix(out, "╭") {
					t.Errorf("screen should have the yiz-ai rounded frame\n%s", out)
				}
				if strings.Contains(strings.ToLower(out), "engram") {
					t.Errorf("screen mentions Engram\n%s", out)
				}
			})
		}
	}
}

func TestDashboardLogoFallsBackLikeTheInstaller(t *testing.T) {
	large, compact := logoLines[4], compactLogoLines[3]
	for _, tt := range []struct {
		width, height int
		want          string
	}{
		{0, 0, large}, {140, 40, large}, {80, 40, large}, {66, 40, compact}, {80, 24, ""}, {45, 40, ""},
	} {
		m := sampleScreens()["dashboard"]
		m.Width, m.Height = tt.width, tt.height
		out := m.View()
		for _, line := range []string{large, compact} {
			if got := strings.Contains(out, line); got != (line == tt.want) {
				t.Errorf("%dx%d: logo line %q shown = %t\n%s", tt.width, tt.height, line, got, out)
			}
		}
		for _, text := range []string{"yiz-brain 0.1.0", "789", "Menú", "▸ Buscar memorias", "Salir", "q salir"} {
			if !strings.Contains(out, text) {
				t.Errorf("%dx%d: dashboard should show %q\n%s", tt.width, tt.height, text, out)
			}
		}
	}
}

// The logo and the palette are copies: this module cannot import the
// installer's packages.
func TestLogoAndPaletteMatchTheInstaller(t *testing.T) {
	logo, err := os.ReadFile("../../../internal/tui/styles/logo.go")
	if os.IsNotExist(err) {
		t.Skip("the installer sources are not next to this module")
	}
	if err != nil {
		t.Fatal(err)
	}
	palette, err := os.ReadFile("../../../internal/tui/styles/styles.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range append(append([]string{}, logoLines...), compactLogoLines...) {
		if !strings.Contains(string(logo), `"`+line+`"`) {
			t.Errorf("logo line %q is not in the installer", line)
		}
	}
	for _, color := range chrome {
		if !strings.Contains(string(logo), string(color)) {
			t.Errorf("logo color %s is not in the installer", color)
		}
	}
	for _, color := range []lipgloss.Color{colorOverlay, colorText, colorSubtext, colorLavender, colorGreen, colorRed, colorBlue, colorMauve} {
		if !strings.Contains(string(palette), string(color)) {
			t.Errorf("color %s is not in the installer palette", color)
		}
	}
}
