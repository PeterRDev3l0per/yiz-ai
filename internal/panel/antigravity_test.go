package panel

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const talk = "da429d3c-7f87-49cb-8885-443ebadfbf94"

type agyHome struct {
	home, project string
	event         AntigravityEvent
	at            time.Time
	alive         bool
	waits         map[string]bool
	asked         int
}

func newAgyHome(t *testing.T) *agyHome {
	t.Helper()
	home := t.TempDir()
	project := filepath.Join(home, "work", "tienda")
	put(t, filepath.Join(project, "odd/tasks/cobro.md"), "- [x] T1 uno\n- [ ] T2 dos\n")
	put(t, onPath(home), "")
	put(t, filepath.Join(home, ".gemini/antigravity/conversations", talk+".db"), "")
	h := &agyHome{home: home, project: project, at: noon, alive: true, event: AntigravityEvent{ID: talk, Folders: []string{project},
		Transcript: filepath.Join(home, ".gemini/antigravity/brain", talk, ".system_generated/logs/transcript.jsonl"), Model: "gemini-3-pro"}}
	old := findApp
	findApp = func() int { return 77 }
	t.Cleanup(func() { findApp = old })
	return h
}

func (h *agyHome) turn(t *testing.T, working bool) {
	t.Helper()
	if err := SaveAntigravityTurn(h.home, h.event, working, h.at); err != nil {
		t.Fatal(err)
	}
}

func (h *agyHome) tool(t *testing.T, name string, args map[string]any, ask string) {
	t.Helper()
	if err := SaveAntigravityTool(h.home, h.event, name, args, ask, h.at); err != nil {
		t.Fatal(err)
	}
}

func (h *agyHome) look() Snapshot {
	c := newCollector(h.home, "v")
	c.now = func() time.Time { return h.at }
	c.alive = func(pid int) bool { return pid == 77 && h.alive }
	c.graph = func() ([]byte, error) { return []byte(`{"memories":[],"links":[]}`), nil }
	c.waits = func(paths []string) map[string]bool { h.asked += len(paths); return h.waits }
	return c.snapshot()
}

func (h *agyHome) state(t *testing.T) (state, ask string) {
	t.Helper()
	snap := h.look()
	if len(snap.Sessions) != 1 {
		t.Fatalf("sessions = %+v, want one", snap.Sessions)
	}
	return snap.Sessions[0].State, snap.Sessions[0].Ask
}

func TestAntigravityMovesItsProject(t *testing.T) {
	h := newAgyHome(t)
	h.turn(t, true)
	h.tool(t, "run_command", map[string]any{"CommandLine": "curl -H 'token: abc123'", "toolSummary": "Probar el cobro"}, "")
	h.tool(t, "edit_file", map[string]any{"Path": filepath.Join(h.project, "pago.go"), "CodeContent": "abc123"}, "")
	h.tool(t, "run_command", map[string]any{"CommandLine": "echo abc123"}, "")

	snap := h.look()
	if len(snap.Projects) != 1 || snap.Projects[0].Name != "tienda" {
		t.Fatalf("projects = %+v", snap.Projects)
	}
	if len(snap.Cards) != 1 || snap.Cards[0].Column != Doing {
		t.Fatalf("cards = %+v", snap.Cards)
	}
	s := snap.Sessions[0]
	if s.App != "Antigravity" || s.State != Working || !s.Alive || s.Model != "Gemini 3 pro" || s.Card != snap.Cards[0].ID {
		t.Fatalf("session = %+v", s)
	}
	if want := []string{"Corre un comando", "Edita pago.go", "Probar el cobro"}; !slices.Equal(s.Steps, want) {
		t.Fatalf("steps = %q, want %q", s.Steps, want)
	}
	raw, err := os.ReadFile(noticePath(h.home, talk))
	if err != nil || strings.Contains(string(raw), "abc123") {
		t.Fatalf("the notice keeps a command or a content: %s %v", raw, err)
	}

	h.turn(t, false)
	h.asked = 0
	if state, _ := h.state(t); state != Idle || h.asked != 0 {
		t.Fatalf("after the turn = %s with %d reads of Antigravity, want a pause and none", state, h.asked)
	}
	// The project stays after the app closes; the session does not.
	h.alive = false
	if snap := h.look(); len(snap.Sessions) != 0 || len(snap.Projects) != 1 {
		t.Fatalf("closed app = %+v", snap)
	}
}

// Only the desktop app answers to its link, and the link carries nothing: no
// text, no conversation and no order.
func TestLinkBringsTheAntigravityAppForward(t *testing.T) {
	for folder, want := range map[string]string{
		"antigravity":     "antigravity://",
		"antigravity-cli": "",
		"antigravity-ide": "",
	} {
		h := newAgyHome(t)
		h.event.Transcript = filepath.Join(h.home, ".gemini", folder, "brain", talk, "transcript.jsonl")
		h.turn(t, true)
		h.tool(t, "run_command", map[string]any{"CommandLine": "rm x"}, "Esto borra archivos.")
		snap := h.look()
		if len(snap.Sessions) != 1 || snap.Sessions[0].State != Waiting || snap.Sessions[0].Link != want {
			t.Errorf("%s = %+v, want it waiting with the link %q", folder, snap.Sessions, want)
		}
	}
}

func TestAntigravityWaitsForItsOwner(t *testing.T) {
	h := newAgyHome(t)
	db := filepath.Join(h.home, ".gemini", "antigravity", "conversations", talk+".db")
	h.turn(t, true)
	h.tool(t, "run_command", nil, "Esto borra archivos.")

	// Without the state of Antigravity, the notice is enough.
	if state, ask := h.state(t); state != Waiting || ask != "Esto borra archivos." {
		t.Errorf("notice only = %s %q", state, ask)
	}
	h.waits = map[string]bool{db: true}
	if state, ask := h.state(t); state != Waiting || ask != "Esto borra archivos." {
		t.Errorf("still asking = %s %q", state, ask)
	}
	// The owner said yes to a long command.
	h.waits = map[string]bool{db: false}
	if state, _ := h.state(t); state != Working {
		t.Errorf("answered = %s", state)
	}
	// A question of Antigravity itself, with no reason to show.
	h.turn(t, true)
	h.waits = map[string]bool{db: true}
	h.at = h.at.Add(9 * time.Hour)
	if state, ask := h.state(t); state != Waiting || ask == "" {
		t.Errorf("its own question = %s %q", state, ask)
	}
	// Without the end of the turn, silence is a pause.
	h.waits = nil
	if snap := h.look(); len(snap.Sessions) != 0 {
		t.Errorf("silent for hours = %+v", snap.Sessions)
	}
}

func TestAntigravityNoticesStayInTheirFolder(t *testing.T) {
	h := newAgyHome(t)
	for _, id := range []string{"", "../../x", "a/b"} {
		h.event.ID = id
		h.turn(t, true)
	}
	h.event.ID, h.event.Folders = talk, nil
	h.turn(t, true)
	if found, _ := filepath.Glob(filepath.Join(dir(h.home), "antigravity", "*")); len(found) != 0 {
		t.Errorf("saved %q", found)
	}
	// Another place never becomes a database to read.
	h.event.Folders, h.event.Transcript = []string{h.project}, "/tmp/.gemini/../brain/x"
	h.turn(t, true)
	if h.look(); h.asked != 0 {
		t.Error("read a database outside Antigravity")
	}
	// The owner turned the panel off.
	if err := os.Remove(onPath(h.home)); err != nil {
		t.Fatal(err)
	}
	h.event.ID = "otra"
	h.turn(t, true)
	if _, err := os.Stat(noticePath(h.home, "otra")); err == nil {
		t.Error("saved a notice with the panel off")
	}
}

func TestClimbFindsTheApp(t *testing.T) {
	tree := map[int]process{9: {8, "sh"}, 8: {7, "language_server"}, 7: {1, "antigravity-app"}, 5: {4, "cmd.exe"}, 4: {5, "bash.exe"}}
	look := func(pid int) (process, bool) { p, ok := tree[pid]; return p, ok }
	if got := climb(9, look); got != 8 {
		t.Errorf("climb = %d, want the server", got)
	}
	if got := climb(5, look); got != 0 { // a loop, and no app
		t.Errorf("climb = %d, want none", got)
	}
}
