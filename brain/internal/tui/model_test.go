package tui

import (
	"errors"
	"testing"

	"github.com/PeterRDev3l0per/yiz-ai/brain/internal/setup"
	"github.com/PeterRDev3l0per/yiz-ai/brain/internal/store"
)

type testFixture struct {
	store        *store.Store
	sessionID    string
	obsID        int64
	secondObs    int64
	otherSession string
}

func newTestFixture(t *testing.T) testFixture {
	t.Helper()

	cfg, err := store.DefaultConfig()
	if err != nil {
		t.Fatalf("DefaultConfig: %v", err)
	}
	cfg.DataDir = t.TempDir()

	s, err := store.New(cfg)
	if err != nil {
		t.Fatalf("create store: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })

	if err := s.CreateSession("session-1", "yiz-brain", "/tmp/yiz-brain"); err != nil {
		t.Fatalf("create session-1: %v", err)
	}
	if err := s.CreateSession("session-2", "yiz-brain", "/tmp/yiz-brain"); err != nil {
		t.Fatalf("create session-2: %v", err)
	}

	obsID, err := s.AddObservation(store.AddObservationParams{
		SessionID: "session-1",
		Type:      "bugfix",
		Title:     "Needle observation",
		Content:   "needle content for deterministic search",
		Project:   "yiz-brain",
		Scope:     "project",
	})
	if err != nil {
		t.Fatalf("add first observation: %v", err)
	}

	secondObs, err := s.AddObservation(store.AddObservationParams{
		SessionID: "session-1",
		Type:      "decision",
		Title:     "Second observation",
		Content:   "timeline sibling",
		Project:   "yiz-brain",
		Scope:     "project",
	})
	if err != nil {
		t.Fatalf("add second observation: %v", err)
	}

	return testFixture{store: s, sessionID: "session-1", obsID: obsID, secondObs: secondObs, otherSession: "session-2"}
}

func TestNewInitializesModelDefaults(t *testing.T) {
	m := New(nil, "")

	if m.Screen != ScreenDashboard {
		t.Fatalf("screen = %v, want %v", m.Screen, ScreenDashboard)
	}
	if m.SearchInput.Placeholder != "Busca en tus memorias" {
		t.Fatalf("placeholder = %q", m.SearchInput.Placeholder)
	}
	if m.SearchInput.CharLimit != 256 {
		t.Fatalf("char limit = %d", m.SearchInput.CharLimit)
	}
	if m.SearchInput.Width != 60 {
		t.Fatalf("width = %d", m.SearchInput.Width)
	}
	if m.SetupSpinner.Spinner.Frames == nil {
		t.Fatal("spinner was not initialized")
	}
}

func TestInitReturnsCommand(t *testing.T) {
	m := New(newTestFixture(t).store, "")
	if cmd := m.Init(); cmd == nil {
		t.Fatal("init should return a startup command")
	}
}

func TestInstallAgentCommand(t *testing.T) {
	original := installAgentFn
	t.Cleanup(func() { installAgentFn = original })

	t.Run("success", func(t *testing.T) {
		installAgentFn = func(agentName string) (*setup.Result, error) {
			if agentName != "opencode" {
				t.Fatalf("agentName = %q", agentName)
			}
			return &setup.Result{Agent: agentName, Destination: "/tmp/plugins", Files: 1}, nil
		}

		msg := installAgent("opencode")()
		res, ok := msg.(setupInstallMsg)
		if !ok {
			t.Fatalf("message type = %T", msg)
		}
		if res.err != nil {
			t.Fatalf("unexpected error: %v", res.err)
		}
		if res.result == nil || res.result.Agent != "opencode" {
			t.Fatalf("unexpected result: %+v", res.result)
		}
	})

	t.Run("error", func(t *testing.T) {
		installAgentFn = func(string) (*setup.Result, error) {
			return nil, errors.New("install failed")
		}

		msg := installAgent("claude-code")()
		res, ok := msg.(setupInstallMsg)
		if !ok {
			t.Fatalf("message type = %T", msg)
		}
		if res.err == nil || res.err.Error() != "install failed" {
			t.Fatalf("expected install error, got %v", res.err)
		}
	})
}
