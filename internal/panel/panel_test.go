package panel

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

var noon = time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)

func put(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func age(t *testing.T, path string, at time.Time) {
	t.Helper()
	if err := os.Chtimes(path, at, at); err != nil {
		t.Fatal(err)
	}
}

func TestUsagePrefersTheNewestReadingAndForgetsRestartedWindows(t *testing.T) {
	home := t.TempDir()
	put(t, filepath.Join(home, ".claude.json"), `{"cachedUsageUtilization":{"fetchedAtMs":1000,"utilization":{"five_hour":{"utilization":90,"resets_at":"2027-01-01T00:00:00Z"},"seven_day":null}}}`)
	if got := latestUsage(home, nil, noon); got.FiveHour == nil || got.FiveHour.Used != 90 {
		t.Fatalf("cached usage = %+v", got)
	}

	raw := `{"session_id":"abc-1","model":{"display_name":"Opus"},"context_window":{"total_input_tokens":500,"used_percentage":12.5},"rate_limits":{"five_hour":{"used_percentage":40,"resets_at":1798560000},"seven_day":{"used_percentage":7,"resets_at":1798999999}}}`
	if err := SaveStatus(home, []byte(raw), noon); err != nil {
		t.Fatal(err)
	}
	seen := statuses(home, noon)
	if s := seen["abc-1"]; s.Tokens != 500 || s.Context == nil || *s.Context != 12.5 {
		t.Fatalf("status = %+v", s)
	}
	if got := latestUsage(home, seen, noon); got.FiveHour.Used != 40 || got.SevenDay.Used != 7 {
		t.Fatalf("usage = %+v", got)
	}
	if got := latestUsage(home, seen, time.Unix(1798560001, 0)); got.FiveHour != nil || got.SevenDay == nil {
		t.Fatalf("a restarted window kept its value: %+v", got)
	}
}

func TestSaveStatusNeverWritesOutsideItsFolder(t *testing.T) {
	home := t.TempDir()
	if err := SaveStatus(home, []byte(`{"session_id":"../../escape"}`), noon); err != nil {
		t.Fatal(err)
	}
	if files, _ := filepath.Glob(filepath.Join(home, "*")); len(files) != 0 {
		t.Fatalf("wrote %v", files)
	}
}

func TestTranscriptNeverLeaksCommandsOrContents(t *testing.T) {
	lines := []string{
		`{"type":"assistant","cwd":"/p","gitBranch":"main","timestamp":"2026-12-29T10:00:00Z","message":{"model":"claude-opus-5-6","usage":{"input_tokens":1,"cache_creation_input_tokens":2,"cache_read_input_tokens":3},"content":[{"type":"tool_use","name":"Bash","input":{"command":"curl -H SECRETO x","description":"Baja el archivo"}}]}}`,
		`{"type":"assistant","cwd":"/p","gitBranch":"main","timestamp":"2026-12-29T10:01:00Z","message":{"content":[{"type":"tool_use","name":"Bash","input":{"command":"echo SECRETO"}},{"type":"tool_use","name":"Write","input":{"file_path":"/p/a.go","content":"SECRETO"}}]}}`,
		`{"type":"assistant","isSidechain":true,"message":{"content":[{"type":"tool_use","name":"Bash","input":{"description":"de un ayudante"}}]}}`,
		`{"type":"assistant","cwd":"/p","gitBranch":"fix/x","timestamp":"2026-12-29T10:02:00Z","message":{"content":[{"type":"tool_use","name":"mcp__yiz-brain__mem_get_observation","input":{"id":42}}]}}`,
	}
	var raw [][]byte
	for _, l := range lines {
		raw = append(raw, []byte(l))
	}
	got := parseTail(raw)
	want := []string{"Consulta la memoria", "Edita a.go", "Corre un comando", "Baja el archivo"}
	if !slices.Equal(got.Steps, want) {
		t.Fatalf("steps = %q", got.Steps)
	}
	if got.Tokens != 6 || got.Model != "claude-opus-5-6" || got.Branch != "fix/x" || len(got.Reads) != 1 || got.Reads[0].Memory != 42 {
		t.Fatalf("tail = %+v", got)
	}
}

func TestQuestionIsOnlyTheClosingOne(t *testing.T) {
	ask := []byte(`{"type":"assistant","message":{"content":[{"type":"text","text":"Quedó.\n\n¿Lo **subo** al repo?"}]}}`)
	if got := parseTail([][]byte{ask}).Ask; got != "¿Lo subo al repo?" {
		t.Fatalf("ask = %q", got)
	}
	work := []byte(`{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Read","input":{"file_path":"/a/b.go"}}]}}`)
	if got := parseTail([][]byte{ask, work}).Ask; got != "" {
		t.Fatalf("a session that went on still asks %q", got)
	}
}

const sheetText = `# Panel

Objective: a local page. More words. Branch ` + "`feature/panel`" + `.
Panel: Panel en vivo

## Tasks

- [x] P1 (S2) Collector: sessions. Inline.
- [ ] P2 (S2) ` + "`yiz-brain graph`" + `. Inline.
`

func TestCardsReadTheTaskSheets(t *testing.T) {
	root := t.TempDir()
	put(t, filepath.Join(root, "odd/tasks/panel.md"), sheetText)
	put(t, filepath.Join(root, "odd/tasks/old.md"), "- [x] T1 uno\n")
	put(t, filepath.Join(root, "odd/tasks/lost.md"), "- [ ] T1 uno\n")
	put(t, filepath.Join(root, "odd/backlog.md"), "- [ ] Zeta\n- [ ] Botones: aprobar desde aquí\n")
	put(t, filepath.Join(root, "openspec/changes/live/proposal.md"), "x")
	put(t, filepath.Join(root, "openspec/changes/archive/2026-01-02-gone/proposal.md"), "x")
	for name, days := range map[string]int{"odd/tasks/panel.md": 0, "odd/tasks/old.md": 2, "odd/tasks/lost.md": 40, "odd/backlog.md": 1, "openspec/changes/live/proposal.md": 1} {
		age(t, filepath.Join(root, name), noon.AddDate(0, 0, -days))
	}
	got := map[string]Card{}
	for _, c := range (dates{}).cards(root, noon) {
		got[strings.TrimPrefix(c.ID, root)] = c
	}
	panel := got["#odd/panel"]
	if panel.Title != "Panel en vivo" || panel.Branch != "feature/panel" || panel.Text != "a local page." || panel.Column != Doing ||
		!slices.Equal(panel.Tasks, []Task{{"Collector: sessions.", true}, {"yiz-brain graph.", false}}) {
		t.Fatalf("panel = %+v", panel)
	}
	if c := got["#odd/old"]; c.Column != Done || !c.Past {
		t.Fatalf("a card done two days ago stays on the board: %+v", c)
	}
	if c := got["#odd/lost"]; c.Column != Backlog || !c.Stale {
		t.Fatalf("a forgotten card stays on the board: %+v", c)
	}
	if c := got["#back/Botones"]; c.Column != Backlog || c.Text != "aprobar desde aquí" {
		t.Fatalf("backlog = %+v", c)
	}
	if !got["#back/Zeta"].Changed.After(got["#back/Botones"].Changed) {
		t.Fatal("the backlog lost the order of its list")
	}
	if c := got["#sdd/live"]; c.Column != Doing || len(c.Tasks) != 5 || c.Tasks[0].Done || !c.Tasks[1].Done {
		t.Fatalf("change = %+v", c)
	}
	if c := got["#sdd/gone"]; c.Column != Done || !c.Past {
		t.Fatalf("archive = %+v", c)
	}
}

func TestCardDateComesFromItsCommit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	root := t.TempDir()
	put(t, filepath.Join(root, "odd/tasks/a.md"), "- [x] T1 uno\n")
	for _, args := range [][]string{{"init", "-q"}, {"add", "."}, {"-c", "user.name=a", "-c", "user.email=a@b", "-c", "commit.gpgsign=false", "commit", "-qm", "x"}} {
		cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_COMMITTER_DATE=2026-01-02T00:00:00Z", "GIT_AUTHOR_DATE=2026-01-02T00:00:00Z")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	seen := dates{}
	for range 2 { // the second answer comes from memory
		if at := seen.changed(root, filepath.Join(root, "odd/tasks/a.md")); !at.Equal(time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)) {
			t.Fatalf("changed = %v", at)
		}
	}
}

func TestSessionsMoveTheirCards(t *testing.T) {
	snap := Snapshot{
		Cards: []Card{
			{ID: "new", Project: "p", Column: Backlog, Source: "odd/tasks/new.md", Changed: noon},
			{ID: "old", Project: "p", Column: Doing, Source: "openspec/changes/pay", Changed: noon.AddDate(0, -3, 0), Stale: true},
			{ID: "ready", Project: "q", Column: Done, Source: "odd/tasks/ready.md", Branch: "feature/ready", Changed: noon},
			{ID: "idea", Project: "q", Column: Backlog, Source: "odd/backlog.md", Changed: noon},
		},
		Sessions: []Session{
			{ID: "1", Project: "p", Branch: "main", State: Working},
			{ID: "2", Project: "p", Branch: "plan/pay", State: Waiting},
			{ID: "3", Project: "q", Name: "charla", State: Waiting},
			{ID: "4", Project: "q", State: Idle},
			{ID: "5", Project: "q", Branch: "feature/ready", State: Waiting},
		},
	}
	assign(&snap)
	column := map[string]string{}
	for _, c := range snap.Cards {
		column[c.ID] = c.Column
		if c.Stale {
			t.Fatalf("%s is still set aside with a session on it", c.ID)
		}
	}
	if snap.Sessions[0].Card != "new" || snap.Sessions[1].Card != "old" || snap.Sessions[2].Card != "session#3" || snap.Sessions[3].Card != "" {
		t.Fatalf("sessions = %+v", snap.Sessions)
	}
	if column["new"] != Doing || column["old"] != Yours || column["idea"] != Backlog || column["session#3"] != Yours || column["ready"] != Yours {
		t.Fatalf("columns = %v", column)
	}
}

// An old worktree keeps its own copies. What the owner deletes or ticks must
// not come back from there, and new work in a worktree must show.
func TestOldWorktreesDoNotBringWorkBack(t *testing.T) {
	root := t.TempDir()
	run := func(folder, when string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", folder, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_COMMITTER_DATE="+when, "GIT_AUTHOR_DATE="+when)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	list := filepath.Join(root, "odd/backlog.md")
	before, after := noon.Add(-2*time.Hour).Format(time.RFC3339), noon.Add(-time.Hour).Format(time.RFC3339)
	run(root, before, "init", "-q", "-b", "main")
	put(t, list, "- [ ] Borrada: ya no va\n- [ ] Hecha: por hacer\n- [ ] Sigue: igual\n")
	for _, name := range []string{"borrada", "sigue", "retomada-ñ"} {
		put(t, filepath.Join(root, "odd/tasks", name+".md"), "Panel: Hoja "+name+"\n- [ ] T1 uno\n")
	}
	run(root, before, "add", ".")
	run(root, before, "commit", "-qm", "list")
	old := filepath.Join(t.TempDir(), "old")
	run(root, before, "worktree", "add", "-q", "-b", "old", old)
	put(t, list, "- [x] Hecha: por hacer\n- [ ] Sigue: igual\n")
	run(root, after, "rm", "-q", "odd/tasks/borrada.md", "odd/tasks/retomada-ñ.md")
	run(root, after, "commit", "-qam", "shorter list")

	titles := func() []string {
		var found []string
		for _, card := range (dates{}).cards(root, noon) {
			found = append(found, card.Title+" "+string(card.Column))
		}
		slices.Sort(found)
		return found
	}
	if got, want := titles(), []string{"Hecha " + string(Done), "Hoja sigue " + string(Backlog), "Sigue " + string(Backlog)}; !slices.Equal(got, want) {
		t.Fatalf("cards = %q, want %q", got, want)
	}

	// Work in progress in a worktree is newer until it reaches the main one.
	for file, text := range map[string]string{"backlog.md": "- [ ] Nueva: apenas\n", "tasks/nueva.md": "Panel: Hoja nueva\n", "tasks/retomada-ñ.md": "Panel: Hoja retomada\n"} {
		put(t, filepath.Join(old, "odd", file), text)
		age(t, filepath.Join(old, "odd", file), noon)
	}
	if got, want := titles(), []string{"Hoja nueva " + string(Backlog), "Hoja retomada " + string(Backlog), "Hoja sigue " + string(Backlog), "Nueva " + string(Backlog)}; !slices.Equal(got, want) {
		t.Fatalf("cards = %q, want %q", got, want)
	}
}

func TestSnapshotOfAHome(t *testing.T) {
	home := t.TempDir()
	project := filepath.Join(home, "work", "tienda")
	put(t, filepath.Join(project, "odd/tasks/cobro.md"), "- [x] T1 uno\n- [ ] T2 dos\n")
	put(t, filepath.Join(home, ".claude/settings.json"), `{"autoCompactWindow":400000}`)
	put(t, filepath.Join(home, ".claude/sessions/10.json"), `{"pid":10,"sessionId":"viva","cwd":`+quoted(project)+`,"name":"cobros","status":"busy","statusUpdatedAt":1798545600000,"bridgeSessionId":"session_01Ab"}`)
	put(t, filepath.Join(home, ".claude/sessions/11.json"), `{"pid":11,"sessionId":"cortada","cwd":`+quoted(project)+`,"name":"b","status":"busy","statusUpdatedAt":1798545600000}`)
	put(t, filepath.Join(home, ".claude/sessions/12.json"), `{"pid":12,"sessionId":"cerrada","cwd":`+quoted(project)+`,"name":"c","status":"idle","statusUpdatedAt":1798545600000}`)
	put(t, filepath.Join(home, ".claude/projects", notInFolder.ReplaceAllString(project, "-"), "viva.jsonl"),
		`{"type":"assistant","cwd":`+quoted(project)+`,"timestamp":"2026-12-29T10:00:00Z","message":{"model":"claude-opus-5-6","usage":{"input_tokens":100000},"content":[]}}`+"\n")
	// A project from long ago is still a project.
	old := filepath.Join(home, "work", "vieja")
	put(t, filepath.Join(old, "odd/tasks/cobro.md"), "Panel: Cobro\n- [x] T1 uno\n")
	put(t, filepath.Join(old, "odd/backlog.md"), "- [x] Cobro: ya tiene hoja\n- [ ] Otra: sin hoja\n")
	talk := filepath.Join(home, ".claude/projects/vieja/x.jsonl")
	put(t, talk, `{"type":"assistant","cwd":`+quoted(old)+`,"timestamp":"2025-01-02T10:00:00Z","message":{"content":[]}}`+"\n")
	age(t, talk, noon.AddDate(-2, 0, 0))

	c := newCollector(home, "v")
	c.now = func() time.Time { return noon }
	c.alive = func(pid int) bool { return pid == 10 }
	c.graph = func() ([]byte, error) { return []byte(`{"memories":[],"links":[]}`), nil }
	snap := c.snapshot()

	if len(snap.Sessions) != 2 {
		t.Fatalf("sessions = %+v", snap.Sessions)
	}
	dead, live := snap.Sessions[0], snap.Sessions[1]
	if live.Link != "https://claude.ai/code/session_01Ab" || dead.Link != "" {
		t.Errorf("links = %q and %q", live.Link, dead.Link)
	}
	if live.State != Working || live.Context != 25 || live.Model != "Opus 5.6" || live.Project != project {
		t.Fatalf("live = %+v", live)
	}
	if dead.State != Waiting || dead.Alive || dead.Ask == "" {
		t.Fatalf("dead = %+v", dead)
	}
	if len(snap.Projects) != 2 || snap.Projects[0].Name != "tienda" || snap.Projects[1].Name != "vieja" {
		t.Fatalf("projects = %+v", snap.Projects)
	}
	var titles []string
	for _, card := range snap.Cards {
		if card.Project == old {
			titles = append(titles, card.Title)
		}
	}
	slices.Sort(titles)
	if !slices.Equal(titles, []string{"Cobro", "Otra"}) {
		t.Fatalf("cards = %q, want one per piece of work", titles)
	}
}

func TestLinkOnlyLeadsToTheSessionInClaude(t *testing.T) {
	for id, want := range map[string]string{
		"session_01Ab":            "https://claude.ai/code/session_01Ab",
		"":                        "",
		"cse_01Ab":                "",
		"session_":                "",
		"session_1/../../logout":  "",
		"session_1?x=1":           "",
		"session_1\nsession_2":    "",
		"javascript:alert(1)":     "",
		"session_1\" onclick=\"x": "",
	} {
		if got := (liveSession{Bridge: id}).link(); got != want {
			t.Errorf("link of %q = %q, want %q", id, got, want)
		}
	}
}

func TestModelName(t *testing.T) {
	for id, want := range map[string]string{"claude-opus-5-6": "Opus 5.6", "claude-opus-5-6[1m]": "Opus 5.6", "claude-haiku-4-5-20251001": "Haiku 4.5", "claude-opus-5": "Opus 5", "": ""} {
		if got := modelName(id); got != want {
			t.Errorf("modelName(%q) = %q, want %q", id, got, want)
		}
	}
}

// quoted writes a path as JSON does, because those of Windows have backslashes.
func quoted(path string) string {
	raw, _ := json.Marshal(path)
	return string(raw)
}
