package panel

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// collector turns the files of one home folder into snapshots. It keeps what
// did not change between two looks; it is not safe for concurrent use.
type collector struct {
	home    string
	version string
	now     func() time.Time
	alive   func(pid int) bool
	graph   func() ([]byte, error)
	waits   func(paths []string) map[string]bool

	tails    map[string]cached[tail]
	roots    map[string]string
	boards   map[string]cached[[]Card]
	branches map[string]cached[string]
	dates    dates
	memory   []byte
	memRev   int
	memMark  string
}

type cached[T any] struct {
	value T
	at    time.Time
}

const (
	boardEvery = 4 * time.Second
	recentAsk  = 72 * time.Hour
	recentRead = 2 * time.Minute
	// What Claude Code uses when no compaction point is set: the whole window of
	// the current models.
	defaultWindow = 1_000_000
)

func newCollector(home, version string) *collector {
	return &collector{home: home, version: version, now: time.Now, alive: pidAlive, graph: readGraph, waits: readWaits,
		tails: map[string]cached[tail]{}, roots: map[string]string{}, boards: map[string]cached[[]Card]{}, branches: map[string]cached[string]{}, dates: dates{}}
}

// liveSession is the file Claude Code keeps while a session is open.
type liveSession struct {
	PID       int    `json:"pid"`
	SessionID string `json:"sessionId"`
	Cwd       string `json:"cwd"`
	Name      string `json:"name"`
	Kind      string `json:"kind"`
	Status    string `json:"status"`
	Since     int64  `json:"statusUpdatedAt"`
	JobID     string `json:"jobId"`
	Bridge    string `json:"bridgeSessionId"` // only while Remote Control is on
}

var bridgeID = regexp.MustCompile(`^session_[A-Za-z0-9]+$`)

// link is the page of claude.ai where the owner answers this session. The panel
// only sends them there, so it never holds a way to approve anything. Claude
// Code does not document the field: without it there is no button.
func (l liveSession) link() string {
	if !bridgeID.MatchString(l.Bridge) {
		return ""
	}
	return "https://claude.ai/code/" + l.Bridge
}

// job is what a background session says about itself.
type job struct {
	SessionID string    `json:"sessionId"`
	Cwd       string    `json:"cwd"`
	Name      string    `json:"name"`
	State     string    `json:"state"`
	Needs     string    `json:"needs"`
	Updated   time.Time `json:"updatedAt"`
}

func readJSON(path string, into any) bool {
	raw, err := os.ReadFile(path)
	return err == nil && json.Unmarshal(raw, into) == nil
}

func (c *collector) snapshot() Snapshot {
	now := c.now()
	seen := statuses(c.home, now)
	snap := Snapshot{Version: c.version, Usage: latestUsage(c.home, seen, now), Projects: []Project{}, Sessions: []Session{}, Cards: []Card{}, Reads: []Read{}}

	active := c.workedProjects()
	touch := func(root string, at time.Time) {
		if at.After(active[root]) {
			active[root] = at
		}
	}

	jobs := map[string]job{}
	files, _ := filepath.Glob(filepath.Join(c.home, ".claude", "jobs", "*", "state.json"))
	for _, file := range files {
		var j job
		if readJSON(file, &j) && j.SessionID != "" {
			jobs[j.SessionID] = j
		}
	}

	window := c.windows()
	open, died := map[string]bool{}, map[string]liveSession{}
	files, _ = filepath.Glob(filepath.Join(c.home, ".claude", "sessions", "*.json"))
	for _, file := range files {
		var l liveSession
		if !readJSON(file, &l) || l.SessionID == "" {
			continue
		}
		if !c.alive(l.PID) {
			if l.Status == "busy" && now.Sub(time.UnixMilli(l.Since)) < recentAsk {
				died[l.SessionID] = l
			}
			continue
		}
		open[l.SessionID] = true
		t := c.tail(l.Cwd, l.SessionID)
		s := Session{ID: l.SessionID, Project: c.root(l.Cwd), Name: l.Name, State: Idle, Alive: true, Link: l.link(), Since: time.UnixMilli(l.Since),
			Background: l.Kind == "bg", Branch: t.Branch, Model: modelName(t.Model), Tokens: t.Tokens, Steps: t.Steps}
		if s.Name == "" {
			s.Name = filepath.Base(l.Cwd)
		}
		switch ask := clean(jobs[l.SessionID].Needs); {
		case l.Status == "busy":
			s.State = Working
		case l.Status != "idle" && l.Status != "":
			s.State, s.Ask = Waiting, "Te pide permiso para seguir."
		case ask != "":
			s.State, s.Ask = Waiting, ask
		case t.Ask != "":
			s.State, s.Ask = Waiting, t.Ask
		}
		s.Context = 100 * float64(t.Tokens) / float64(window(t.Model))
		if st, ok := seen[l.SessionID]; ok && !st.At.Before(t.At) {
			s.Tokens = st.Tokens
			if st.Model != "" {
				s.Model = st.Model
			}
			if st.Context != nil {
				s.Context = *st.Context
			}
		}
		s.Context = min(100, s.Context)
		for _, r := range t.Reads {
			if now.Sub(r.At) < recentRead {
				r.Session = s.ID
				snap.Reads = append(snap.Reads, r)
			}
		}
		snap.Sessions = append(snap.Sessions, s)
		touch(s.Project, s.Since)
	}
	// A session that closed with a question still waits for its owner.
	for id, j := range jobs {
		if open[id] || j.Needs == "" || j.State != "blocked" || now.Sub(j.Updated) > recentAsk {
			continue
		}
		t := c.tail(j.Cwd, id)
		snap.Sessions = append(snap.Sessions, Session{ID: id, Project: c.root(j.Cwd), Name: j.Name, State: Waiting, Ask: clean(j.Needs), Since: j.Updated,
			Background: true, Branch: t.Branch, Model: modelName(t.Model), Tokens: t.Tokens, Context: min(100, 100*float64(t.Tokens)/float64(window(t.Model))), Steps: t.Steps})
		touch(c.root(j.Cwd), j.Updated)
	}
	// A session leaves its file as busy only when it was cut off.
	for id, l := range died {
		if open[id] || hasID(snap.Sessions, id) {
			continue
		}
		t := c.tail(l.Cwd, id)
		snap.Sessions = append(snap.Sessions, Session{ID: id, Project: c.root(l.Cwd), Name: l.Name, State: Waiting, Ask: "Se cerró a medio trabajo.", Since: time.UnixMilli(l.Since),
			Background: l.Kind == "bg", Branch: t.Branch, Model: modelName(t.Model), Tokens: t.Tokens, Context: min(100, 100*float64(t.Tokens)/float64(window(t.Model))), Steps: t.Steps})
		touch(c.root(l.Cwd), time.UnixMilli(l.Since))
	}
	snap.Sessions = append(snap.Sessions, c.antigravity(now, touch)...)
	slices.SortFunc(snap.Sessions, func(a, b Session) int { return strings.Compare(a.ID, b.ID) })
	for i := range snap.Sessions {
		if snap.Sessions[i].Steps == nil {
			snap.Sessions[i].Steps = []string{}
		}
	}

	for root, at := range active {
		if info, err := os.Stat(root); err != nil || !info.IsDir() || root == c.home || (container(root, active) && !hasSession(snap.Sessions, root)) {
			continue
		}
		snap.Projects = append(snap.Projects, Project{ID: root, Name: filepath.Base(root), Active: at})
		snap.Cards = append(snap.Cards, c.board(root, now)...)
	}
	slices.SortFunc(snap.Projects, func(a, b Project) int {
		if order := b.Active.Compare(a.Active); order != 0 {
			return order
		}
		return strings.Compare(a.ID, b.ID)
	})
	assign(&snap)
	slices.SortStableFunc(snap.Cards, func(a, b Card) int {
		if order := b.Changed.Compare(a.Changed); order != 0 {
			return order
		}
		return strings.Compare(a.ID, b.ID)
	})

	c.refreshMemory()
	snap.Memory = c.memRev
	return snap
}

// container is a plain folder that holds other projects, such as ~/Projects.
func container(root string, active map[string]time.Time) bool {
	if _, err := os.Stat(filepath.Join(root, ".git")); err == nil {
		return false
	}
	for other := range active {
		if strings.HasPrefix(other, root+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

func hasSession(sessions []Session, root string) bool {
	return slices.ContainsFunc(sessions, func(s Session) bool { return s.Project == root })
}

func hasID(sessions []Session, id string) bool {
	return slices.ContainsFunc(sessions, func(s Session) bool { return s.ID == id })
}

// assign gives every session its card. The branch decides, also for a finished
// card: if its session still works or asks, it is not over yet. Without a match the
// session is on the open sheet its project changed last. A session without a
// sheet is its own card, so nothing in progress is missing from the board.
func assign(snap *Snapshot) {
	taken := map[string]bool{}
	claim := func(s *Session, fits func(Card) bool) bool {
		pick := -1
		for i, card := range snap.Cards {
			if card.Project == s.Project && !card.Past && card.Source != "odd/backlog.md" && !taken[card.ID] && fits(card) &&
				(pick < 0 || card.Changed.After(snap.Cards[pick].Changed)) {
				pick = i
			}
		}
		if pick < 0 {
			return false
		}
		card := &snap.Cards[pick]
		taken[card.ID], s.Card, card.Stale = true, card.ID, false
		switch s.State {
		case Waiting:
			card.Column = Yours
		case Working:
			card.Column = Doing
		}
		return true
	}
	for i := range snap.Sessions {
		s := &snap.Sessions[i]
		if s.Branch != "" {
			claim(s, func(c Card) bool {
				return c.Branch == s.Branch || strings.HasSuffix(s.Branch, "/"+filepath.Base(c.Source))
			})
		}
	}
	for i := range snap.Sessions {
		s := &snap.Sessions[i]
		if s.Card != "" || s.State == Idle || claim(s, func(c Card) bool { return !c.Stale && c.Column != Done }) {
			continue
		}
		card := Card{ID: "session#" + s.ID, Project: s.Project, Column: Doing, Title: human(s.Name), Text: "Sesión sin hoja de tareas.", Branch: s.Branch, Tasks: []Task{}, Changed: s.Since}
		if s.State == Waiting {
			card.Column = Yours
		}
		s.Card = card.ID
		snap.Cards = append(snap.Cards, card)
	}
}

func (c *collector) root(folder string) string {
	if root, ok := c.roots[folder]; ok {
		return root
	}
	c.roots[folder] = projectRoot(folder)
	return c.roots[folder]
}

func (c *collector) board(root string, now time.Time) []Card {
	if b, ok := c.boards[root]; ok && now.Sub(b.at) < boardEvery {
		return slices.Clone(b.value)
	}
	found := c.dates.cards(root, now)
	c.boards[root] = cached[[]Card]{found, now}
	return slices.Clone(found)
}

var notInFolder = regexp.MustCompile(`[^A-Za-z0-9]`)

// tail reads the transcript of a session again only when it changed.
func (c *collector) tail(cwd, id string) tail {
	if !safeID.MatchString(id) {
		return tail{}
	}
	path := filepath.Join(c.home, ".claude", "projects", notInFolder.ReplaceAllString(cwd, "-"), id+".jsonl")
	if _, err := os.Stat(path); err != nil {
		found, _ := filepath.Glob(filepath.Join(c.home, ".claude", "projects", "*", id+".jsonl"))
		if len(found) == 0 {
			return tail{}
		}
		path = found[0]
	}
	return c.tailOf(path)
}

func (c *collector) tailOf(path string) tail {
	info, err := os.Stat(path)
	if err != nil {
		return tail{}
	}
	if t, ok := c.tails[path]; ok && t.at.Equal(info.ModTime()) {
		return t.value
	}
	t, err := readTail(path)
	if err != nil {
		return tail{}
	}
	c.tails[path] = cached[tail]{t, info.ModTime()}
	return t
}

// workedProjects finds every project with a conversation, by the newest one of
// each folder.
func (c *collector) workedProjects() map[string]time.Time {
	found := map[string]time.Time{}
	folders, _ := os.ReadDir(filepath.Join(c.home, ".claude", "projects"))
	for _, folder := range folders {
		files, _ := os.ReadDir(filepath.Join(c.home, ".claude", "projects", folder.Name()))
		newest, at := "", time.Time{}
		for _, file := range files {
			if info, err := file.Info(); err == nil && strings.HasSuffix(file.Name(), ".jsonl") && info.ModTime().After(at) {
				newest, at = file.Name(), info.ModTime()
			}
		}
		if newest == "" {
			continue
		}
		t := c.tailOf(filepath.Join(c.home, ".claude", "projects", folder.Name(), newest))
		if t.Cwd == "" {
			continue
		}
		if root := c.root(t.Cwd); t.At.After(found[root]) {
			found[root] = t.At
		}
	}
	return found
}

// windows answers how many tokens a model takes before Claude Code compacts.
func (c *collector) windows() func(model string) int {
	var settings struct {
		General int `json:"autoCompactWindow"`
		Models  map[string]struct {
			Window int `json:"autoCompactWindow"`
		} `json:"modelSettings"`
	}
	readJSON(filepath.Join(c.home, ".claude", "settings.json"), &settings)
	return func(model string) int {
		if w := settings.Models[model].Window; w > 0 {
			return w
		}
		if settings.General > 0 {
			return settings.General
		}
		return defaultWindow
	}
}

var version = regexp.MustCompile(`-(\d+)(?:-(\d{1,2}))?(?:-\d{6,})?(?:\[.*\])?$`)

func modelName(id string) string {
	name := strings.TrimPrefix(id, "claude-")
	if match := version.FindStringSubmatchIndex(name); match != nil {
		number := name[match[2]:match[3]]
		if match[4] >= 0 {
			number += "." + name[match[4]:match[5]]
		}
		name = name[:match[0]] + " " + number
	}
	return human(name)
}

// refreshMemory reads the graph again only when the database changed.
func (c *collector) refreshMemory() {
	mark := ""
	for _, name := range []string{"yiz-brain.db", "yiz-brain.db-wal"} {
		if info, err := os.Stat(filepath.Join(c.home, ".yiz-brain", name)); err == nil {
			mark += info.ModTime().String() + "/"
		}
	}
	if c.memory != nil && mark == c.memMark {
		return
	}
	data, err := c.graph()
	if err != nil {
		if c.memory == nil {
			c.memory = []byte(`{"memories":[],"links":[]}`)
		}
		return
	}
	c.memMark = mark
	if string(data) != string(c.memory) {
		c.memory, c.memRev = data, c.memRev+1
	}
}

func readGraph() ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return brain(ctx, "graph").Output()
}

// brain runs yiz-brain, preferring the one installed next to this program.
func brain(ctx context.Context, args ...string) *exec.Cmd {
	name := "yiz-brain"
	if self, err := os.Executable(); err == nil {
		if near, err := exec.LookPath(filepath.Join(filepath.Dir(self), name)); err == nil {
			name = near
		}
	}
	return exec.CommandContext(ctx, name, args...)
}
