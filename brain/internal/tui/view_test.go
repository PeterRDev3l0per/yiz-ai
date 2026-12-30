package tui

import (
	"strings"
	"testing"

	"github.com/PeterRDev3l0per/yiz-ai/brain/internal/setup"
	"github.com/PeterRDev3l0per/yiz-ai/brain/internal/store"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func TestTruncateStr(t *testing.T) {
	tests := []struct {
		name string
		in   string
		max  int
		want string
	}{
		{name: "unchanged", in: "short", max: 10, want: "short"},
		{name: "replaces newlines", in: "a\nb", max: 10, want: "a b"},
		{name: "truncated", in: "abcdefghijklmnopqrstuvwxyz", max: 5, want: "abcde..."},
		{name: "spanish accents", in: "Decisión de arquitectura", max: 8, want: "Decisión..."},
		{name: "emoji", in: "🐛🔧🚀✨🎉💡", max: 3, want: "🐛🔧🚀..."},
		{name: "mixed ascii and multibyte", in: "café☕latte", max: 5, want: "café☕..."},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := truncateStr(tt.in, tt.max)
			if got != tt.want {
				t.Fatalf("truncateStr() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRenderObservationListItem(t *testing.T) {
	m := New(nil, "")
	m.Cursor = 1
	project := "yiz-brain"

	line := m.renderObservationListItem(
		1,
		42,
		"bugfix",
		"Title here",
		"content line 1\ncontent line 2",
		"2026-01-01",
		&project,
		"active",
		nil,
		true,
	)

	if !strings.Contains(line, "▸") {
		t.Fatal("selected item should include cursor marker")
	}
	if !strings.Contains(line, "Title here") {
		t.Fatal("line should include title")
	}
	if !strings.Contains(line, "content line 1 content line 2") {
		t.Fatal("content preview should be rendered on second line")
	}
	if !strings.Contains(line, "yiz-brain") {
		t.Fatal("project label should be rendered when project is set")
	}
	if !strings.Contains(line, "pinned") {
		t.Fatal("pinned item should include pin indicator")
	}

	reviewAfter := "2026-01-01 00:00:00"
	staleLine := m.renderObservationListItem(0, 43, "decision", "Needs review", "content", "2026-01-01", &project, "needs_review", &reviewAfter, false)
	if !strings.Contains(staleLine, "needs_review") {
		t.Fatal("stale item should include needs_review badge")
	}
}

func TestViewRouterAndErrorRendering(t *testing.T) {
	m := New(nil, "")
	m.Screen = Screen(999)
	m.ErrorMsg = "boom"

	out := m.View()
	if !strings.Contains(out, "Unknown screen") {
		t.Fatal("unknown screen fallback text missing")
	}
	if !strings.Contains(out, "Error: boom") {
		t.Fatal("error message should be appended to view")
	}
}

func TestAppStyleUsesDarkBaseBackground(t *testing.T) {
	if got := appStyle.GetBackground(); got != colorBase {
		t.Fatalf("appStyle background = %v, want %v", got, colorBase)
	}
}

func TestViewSearchResultsAndScrollIndicator(t *testing.T) {
	m := New(nil, "")
	m.Screen = ScreenSearchResults
	m.Height = 14
	m.SearchQuery = "needle"
	m.SearchResults = []store.SearchResult{
		{Observation: store.Observation{ID: 1, Type: "bugfix", Title: "one", Content: "a", CreatedAt: "2026-01-01"}},
		{Observation: store.Observation{ID: 2, Type: "bugfix", Title: "two", Content: "b", CreatedAt: "2026-01-01"}},
		{Observation: store.Observation{ID: 3, Type: "bugfix", Title: "three", Content: "c", CreatedAt: "2026-01-01"}},
		{Observation: store.Observation{ID: 4, Type: "bugfix", Title: "four", Content: "d", CreatedAt: "2026-01-01"}},
	}

	out := m.viewSearchResults()
	if !strings.Contains(out, "Search: \"needle\"") {
		t.Fatal("search header missing")
	}
	if !strings.Contains(out, "showing 1-3 of 4") {
		t.Fatal("scroll indicator missing for overflowing list")
	}

	m.SearchResults = nil
	out = m.viewSearchResults()
	if !strings.Contains(out, "No memories found") {
		t.Fatal("empty result state missing")
	}
}

func TestViewSetupBranches(t *testing.T) {
	m := New(nil, "")
	m.Screen = ScreenSetup

	m.SetupInstalling = true
	m.SetupInstallingName = "opencode"
	out := m.viewSetup()
	if !strings.Contains(out, "Installing opencode plugin") {
		t.Fatal("installing state should render progress line")
	}

	m.SetupInstalling = false
	m.SetupDone = true
	m.SetupResult = &setup.Result{Agent: "opencode", Destination: "/tmp/plugins", Files: 2}
	out = m.viewSetup()
	if !strings.Contains(out, "Installed opencode plugin") {
		t.Fatal("success state should render install result")
	}
	if !strings.Contains(out, "Next Steps") {
		t.Fatal("success state should render post-install instructions")
	}

	m.SetupResult = nil
	m.SetupError = "permission denied"
	out = m.viewSetup()
	if !strings.Contains(out, "Installation failed") {
		t.Fatal("error state should render failure message")
	}
}

func TestViewObservationDetailTimelineSessionsAndSessionDetail(t *testing.T) {
	m := New(nil, "")
	m.Height = 40

	out := m.viewObservationDetail()
	if !strings.Contains(out, "Loading") {
		t.Fatal("detail view should render loading state when observation is nil")
	}

	tool := "bash"
	project := "yiz-brain"
	m.SelectedObservation = &store.Observation{
		ID:        42,
		Type:      "decision",
		Title:     "Architecture decision",
		SessionID: "session-1",
		CreatedAt: "2026-01-01",
		ToolName:  &tool,
		Project:   &project,
		Content:   strings.Repeat("line\n", 20),
		Pinned:    true,
	}
	reviewAfter := "2027-02-03 04:05:06"
	m.SelectedObservation.ReviewAfter = &reviewAfter
	m.DetailScroll = 99
	out = m.viewObservationDetail()
	if !strings.Contains(out, "Observation #42") || !strings.Contains(out, "Content") {
		t.Fatal("detail view should render metadata and content section")
	}
	if !strings.Contains(out, "State:") || !strings.Contains(out, "active") || !strings.Contains(out, "Review:") || !strings.Contains(out, "2027-02-03") {
		t.Fatal("detail view should render lifecycle state and review date")
	}
	if !strings.Contains(out, "Pinned:") || !strings.Contains(out, "true") {
		t.Fatal("detail view should render pinned state")
	}
	if !strings.Contains(out, "line") {
		t.Fatal("detail view should render content lines")
	}

	out = m.viewTimeline()
	if !strings.Contains(out, "Loading") {
		t.Fatal("timeline should render loading state when nil")
	}

	m.Timeline = &store.TimelineResult{
		Focus:        store.Observation{ID: 42, Type: "decision", Title: "focus", Content: "focus content"},
		Before:       []store.TimelineEntry{{ID: 40, Type: "bugfix", Title: "before title"}},
		After:        []store.TimelineEntry{{ID: 43, Type: "pattern", Title: "after title"}},
		SessionInfo:  &store.Session{ID: "session-1", Project: "yiz-brain"},
		TotalInRange: 3,
	}
	out = m.viewTimeline()
	if !strings.Contains(out, "Timeline") || !strings.Contains(out, "Before") || !strings.Contains(out, "After") {
		t.Fatal("timeline should render focus and before/after sections")
	}

	m.Sessions = nil
	out = m.viewSessions()
	if !strings.Contains(out, "No sessions yet") {
		t.Fatal("sessions view should render empty state")
	}

	summary := "session summary"
	m.Height = 14
	m.Sessions = []store.SessionSummary{
		{ID: "s1", Project: "yiz-brain", StartedAt: "2026-01-01", Summary: &summary, ObservationCount: 2},
		{ID: "s2", Project: "yiz-brain", StartedAt: "2026-01-02", ObservationCount: 1},
		{ID: "s3", Project: "yiz-brain", StartedAt: "2026-01-03", ObservationCount: 1},
		{ID: "s4", Project: "yiz-brain", StartedAt: "2026-01-04", ObservationCount: 1},
		{ID: "s5", Project: "yiz-brain", StartedAt: "2026-01-05", ObservationCount: 1},
		{ID: "s6", Project: "yiz-brain", StartedAt: "2026-01-06", ObservationCount: 1},
		{ID: "s7", Project: "yiz-brain", StartedAt: "2026-01-07", ObservationCount: 1},
	}
	out = m.viewSessions()
	if !strings.Contains(out, "Sessions") || !strings.Contains(out, "showing 1-6 of 7") {
		t.Fatal("sessions view should render list and scroll indicator")
	}

	// Force minimum visible items branch
	m.Height = 2
	out = m.viewSessions()
	if !strings.Contains(out, "Sessions") {
		t.Fatal("sessions view should render when height is very small")
	}

	m.SelectedSessionIdx = 99
	out = m.viewSessionDetail()
	if !strings.Contains(out, "Session not found") {
		t.Fatal("session detail should guard invalid index")
	}

	m.SelectedSessionIdx = 0
	m.SessionObservations = nil
	out = m.viewSessionDetail()
	if !strings.Contains(out, "No observations in this session") {
		t.Fatal("session detail should render empty observations state")
	}

	m.Height = 16
	m.SessionObservations = []store.Observation{
		{ID: 1, Type: "bugfix", Title: "one", Content: "a", CreatedAt: "2026-01-01"},
		{ID: 2, Type: "bugfix", Title: "two", Content: "b", CreatedAt: "2026-01-01"},
		{ID: 3, Type: "bugfix", Title: "three", Content: "c", CreatedAt: "2026-01-01"},
		{ID: 4, Type: "bugfix", Title: "four", Content: "d", CreatedAt: "2026-01-01"},
	}
	out = m.viewSessionDetail()
	if !strings.Contains(out, "Observations (4)") {
		t.Fatal("session detail should show observations heading")
	}
}

func TestViewSessionsDeletePrompt(t *testing.T) {
	m := New(nil, "")
	m.Screen = ScreenSessions
	m.Sessions = []store.SessionSummary{{ID: "session-1", Project: "yiz-brain", StartedAt: "2026-01-01"}}
	m.SessionDeleteState = SessionDeleteStatePrompt
	m.SessionDeleteID = "session-1"
	m.SessionDeleteProject = "yiz-brain"

	out := m.viewSessions()
	if !strings.Contains(out, "Confirm Session Delete") {
		t.Fatal("delete prompt should render heading")
	}
	if !strings.Contains(out, "session-1") || !strings.Contains(out, "yiz-brain") {
		t.Fatal("delete prompt should render selected session context")
	}
	if !strings.Contains(out, "[y] Delete") || !strings.Contains(out, "[n] Cancel") || !strings.Contains(out, "[esc] Cancel") {
		t.Fatal("delete prompt should render y/n/esc options")
	}

	m.SessionDeleteState = SessionDeleteStateDeleting
	out = m.viewSessions()
	if !strings.Contains(out, "Deleting Session") || !strings.Contains(out, "session-1") {
		t.Fatal("deleting state should render selected session context")
	}
}

func TestViewSetupRemainingBranches(t *testing.T) {
	m := New(nil, "")
	m.Screen = ScreenSetup
	m.SetupAgents = []setup.Agent{
		{Name: "claude-code", Description: "Claude Code", InstallDir: "/tmp/claude"},
		{Name: "opencode", Description: "OpenCode", InstallDir: "/tmp/opencode"},
	}

	out := m.viewSetup()
	if !strings.Contains(out, "Select an agent to set up") || !strings.Contains(out, "Install to") {
		t.Fatal("setup selection mode should render options and install paths")
	}

	m.SetupInstalling = true
	m.SetupInstallingName = "claude-code"
	out = m.viewSetup()
	if !strings.Contains(out, "Running claude plugin marketplace add + install") {
		t.Fatal("setup installing should render claude-code specific progress text")
	}

	m.SetupInstalling = false
	m.SetupDone = true
	m.SetupError = ""
	m.SetupResult = &setup.Result{Agent: "claude-code", Destination: "/tmp/claude", Files: 0}
	out = m.viewSetup()
	if !strings.Contains(out, "Verify with: claude plugin list") {
		t.Fatal("setup success for claude-code should render next steps")
	}

	m.SetupResult = nil
	m.SetupError = ""
	out = m.viewSetup()
	if !strings.Contains(out, "enter/esc back to dashboard") {
		t.Fatal("setup done without result/error should still render return help")
	}
}

func TestViewSetupAllowlistPrompt(t *testing.T) {
	t.Run("renders allowlist prompt", func(t *testing.T) {
		m := New(nil, "")
		m.Screen = ScreenSetup
		m.SetupAllowlistPrompt = true
		m.SetupResult = &setup.Result{Agent: "claude-code", Destination: "claude plugin system"}

		out := m.viewSetup()
		if !strings.Contains(out, "Installed claude-code plugin") {
			t.Fatal("prompt should show install success")
		}
		if !strings.Contains(out, "Permissions Allowlist") {
			t.Fatal("prompt should show allowlist heading")
		}
		if !strings.Contains(out, "settings.json") {
			t.Fatal("prompt should mention settings.json")
		}
		if !strings.Contains(out, "[y] Yes") || !strings.Contains(out, "[n] No") {
			t.Fatal("prompt should show y/n options")
		}
	})

	t.Run("renders applied state", func(t *testing.T) {
		m := New(nil, "")
		m.Screen = ScreenSetup
		m.SetupDone = true
		m.SetupResult = &setup.Result{Agent: "claude-code", Destination: "claude plugin system"}
		m.SetupAllowlistApplied = true

		out := m.viewSetup()
		if !strings.Contains(out, "tools added to allowlist") {
			t.Fatal("should show allowlist success")
		}
	})

	t.Run("renders error state", func(t *testing.T) {
		m := New(nil, "")
		m.Screen = ScreenSetup
		m.SetupDone = true
		m.SetupResult = &setup.Result{Agent: "claude-code", Destination: "claude plugin system"}
		m.SetupAllowlistError = "permission denied"

		out := m.viewSetup()
		if !strings.Contains(out, "Allowlist update failed") {
			t.Fatal("should show allowlist error")
		}
		if !strings.Contains(out, "permission denied") {
			t.Fatal("should show error message")
		}
	})
}

func TestObservationDetailScrollStopsAtContentBottom(t *testing.T) {
	m := New(nil, "")
	m.Screen = ScreenObservationDetail
	m.Width = 80
	m.Height = 24
	m.SelectedObservation = &store.Observation{
		ID:        1,
		Type:      "artifact",
		Title:     "Long observation",
		SessionID: "session-1",
		CreatedAt: "2026-01-01",
		Content:   strings.Repeat("scrollable line\n", 141),
	}

	maxScroll := m.observationDetailMaxScroll()
	if maxScroll == 0 {
		t.Fatal("long observation should overflow the detail viewport")
	}
	for range maxScroll + 10 {
		updatedModel, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("j")})
		m = updatedModel.(Model)
	}
	if m.DetailScroll != maxScroll {
		t.Fatalf("detail scroll = %d, want maximum %d", m.DetailScroll, maxScroll)
	}

	updatedModel, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("k")})
	m = updatedModel.(Model)
	if m.DetailScroll != maxScroll-1 {
		t.Fatalf("first up after bottom = %d, want %d", m.DetailScroll, maxScroll-1)
	}
	out := m.View()
	if got := lipgloss.Height(out); got > m.Height {
		t.Fatalf("render height = %d, terminal height = %d", got, m.Height)
	}
	if !strings.Contains(out, "j/k scroll") {
		t.Fatal("detail help should remain visible in an 80x24 terminal")
	}

	m.DetailScroll = 999
	updatedModel, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	m = updatedModel.(Model)
	if m.DetailScroll != m.observationDetailMaxScroll() {
		t.Fatalf("resized detail scroll = %d, want maximum %d", m.DetailScroll, m.observationDetailMaxScroll())
	}
}

func TestObservationDetailScrollsInShortViewport(t *testing.T) {
	m := New(nil, "")
	m.Screen = ScreenObservationDetail
	m.Width = 80
	m.Height = 16
	m.SelectedObservation = &store.Observation{
		ID:        1,
		Type:      "artifact",
		Title:     "Long observation",
		SessionID: "session-1",
		CreatedAt: "2026-01-01",
		Content:   strings.Repeat("scrollable line\n", 141),
	}

	if got := m.observationDetailViewport(); got < 1 {
		t.Fatalf("short detail viewport = %d, want at least one content line", got)
	}
	maxScroll := m.observationDetailMaxScroll()
	if maxScroll == 0 {
		t.Fatal("long observation should overflow the short detail viewport")
	}
	for range maxScroll + 10 {
		updatedModel, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("j")})
		m = updatedModel.(Model)
	}
	if m.DetailScroll != maxScroll {
		t.Fatalf("detail scroll = %d, want maximum %d", m.DetailScroll, maxScroll)
	}
	updatedModel, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("k")})
	m = updatedModel.(Model)
	if m.DetailScroll != maxScroll-1 {
		t.Fatalf("first up after bottom = %d, want %d", m.DetailScroll, maxScroll-1)
	}
	out := m.View()
	if got := lipgloss.Height(out); got > m.Height {
		t.Fatalf("render height = %d, terminal height = %d", got, m.Height)
	}
	if !strings.Contains(out, "scrollable line") || !strings.Contains(out, "j/k scroll") {
		t.Fatal("short detail view should show content and scroll help")
	}
}
