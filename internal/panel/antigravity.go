package panel

import (
	"cmp"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Antigravity keeps no public record of its sessions, so its hooks leave a
// notice for the panel. The notices are enough on their own; the state that
// Antigravity saves for each step only tells when a question was answered.

// AntigravityEvent is what every hook of Antigravity receives.
type AntigravityEvent struct {
	ID         string   `json:"conversationId"`
	Folders    []string `json:"workspacePaths"`
	Transcript string   `json:"transcriptPath"`
	Model      string   `json:"modelName"`
}

type notice struct {
	App    string    `json:"app,omitempty"` // its folder in ~/.gemini
	PID    int       `json:"pid,omitempty"`
	Folder string    `json:"folder"`
	Model  string    `json:"model,omitempty"`
	State  string    `json:"state"`
	Ask    string    `json:"ask,omitempty"`
	Steps  []string  `json:"steps,omitempty"`
	Since  time.Time `json:"since"`
	At     time.Time `json:"at"`
}

const (
	antigravityName = "Antigravity"
	// A conversation is never closed, so it leaves the page after a while.
	pausedVisible = 3 * time.Hour
	// silentAfter is for a turn whose end was never told.
	silentAfter = time.Hour
	noticeKept  = 30 * 24 * time.Hour
	genericAsk  = "Te pide permiso para seguir."
)

// antigravityLinks brings the desktop app forward, where the owner answers. The
// address has no route on purpose: "open?prompt=" would hand it a text, and the
// panel gives no orders. The terminal and the editor do not answer to it.
var antigravityLinks = map[string]string{"antigravity": "antigravity://"}

var antigravityApp = regexp.MustCompile(`[\\/]\.gemini[\\/](antigravity[a-z-]*)[\\/]brain[\\/]`)

func noticePath(home, id string) string { return filepath.Join(dir(home), "antigravity", id+".json") }

// SaveAntigravityTurn records that the model is about to think, or that the
// turn ended.
func SaveAntigravityTurn(home string, event AntigravityEvent, working bool, now time.Time) error {
	return saveNotice(home, event, now, func(n *notice) {
		state := Idle
		if working {
			state, n.PID = Working, findApp()
		}
		if n.State != state {
			n.State, n.Since = state, now
		}
		n.Ask = ""
	})
}

// SaveAntigravityTool records what a tool is about to do, in the words of
// Antigravity or with the name of its file. ask is why yiz-ai asks first.
func SaveAntigravityTool(home string, event AntigravityEvent, tool string, args map[string]any, ask string, now time.Time) error {
	return saveNotice(home, event, now, func(n *notice) {
		if n.State != Working {
			n.State, n.Since = Working, now
		}
		n.Ask = clean(ask)
		if s := antigravityStep(tool, args); len(n.Steps) == 0 || n.Steps[0] != s {
			n.Steps = append([]string{s}, n.Steps...)
			n.Steps = n.Steps[:min(len(n.Steps), maxSteps)]
		}
	})
}

func saveNotice(home string, event AntigravityEvent, now time.Time, change func(*notice)) error {
	if !safeID.MatchString(event.ID) || len(event.Folders) == 0 || event.Folders[0] == "" || !Enabled(home) {
		return nil
	}
	var n notice
	readJSON(noticePath(home, event.ID), &n)
	n.Folder, n.Model, n.At = filepath.Clean(event.Folders[0]), cmp.Or(event.Model, n.Model), now
	if match := antigravityApp.FindStringSubmatch(event.Transcript); match != nil {
		n.App = match[1]
	}
	change(&n)
	data, err := json.Marshal(n)
	if err != nil {
		return err
	}
	return writeFile(noticePath(home, event.ID), data)
}

// antigravityStep never repeats a command or a content.
func antigravityStep(tool string, args map[string]any) string {
	str := func(name string) string { s, _ := args[name].(string); return s }
	if summary := clean(str("toolSummary")); summary != "" {
		return summary
	}
	if tool == "run_command" {
		return "Corre un comando"
	}
	verb := "Lee "
	if strings.Contains(tool, "write") || strings.Contains(tool, "edit") || strings.Contains(tool, "replace") {
		verb = "Edita "
	}
	file := cmp.Or(str("Path"), str("AbsolutePath"), str("TargetFile"), str("File"))
	if file == "" {
		return verb + "un archivo"
	}
	return verb + clean(file[strings.LastIndexAny(file, `/\`)+1:])
}

// antigravity adds the sessions of Antigravity and says which folders it worked
// in.
func (c *collector) antigravity(now time.Time, touch func(root string, at time.Time)) []Session {
	notices := map[string]notice{}
	files, _ := filepath.Glob(filepath.Join(dir(c.home), "antigravity", "*.json"))
	for _, file := range files {
		var n notice
		if !readJSON(file, &n) || n.Folder == "" {
			continue
		}
		if now.Sub(n.At) > noticeKept {
			_ = os.Remove(file)
			continue
		}
		touch(c.root(n.Folder), n.At)
		if c.alive(n.PID) || (n.PID == 0 && now.Sub(n.At) < silentAfter) {
			notices[strings.TrimSuffix(filepath.Base(file), ".json")] = n
		}
	}

	// Only a session at work may be waiting, so nothing else is read.
	var paths []string
	database := func(id string, n notice) string {
		return filepath.Join(c.home, ".gemini", n.App, "conversations", id+".db")
	}
	for id, n := range notices {
		if n.State == Working && n.App != "" {
			if _, err := os.Stat(database(id, n)); err == nil {
				paths = append(paths, database(id, n))
			}
		}
	}
	waits := map[string]bool{}
	if len(paths) > 0 {
		waits = c.waits(paths)
	}

	var found []Session
	perProject := map[string]int{}
	for id, n := range notices {
		s := Session{ID: id, App: antigravityName, Project: c.root(n.Folder), Name: antigravityName, State: n.State, Alive: true, Link: antigravityLinks[n.App],
			Since: n.Since, Branch: c.branch(n.Folder, now), Model: modelName(n.Model), Steps: n.Steps}
		if s.State == Working {
			waiting, known := waits[database(id, n)]
			switch {
			case waiting:
				s.State, s.Ask, s.Since = Waiting, cmp.Or(n.Ask, genericAsk), n.At
			case !known && n.Ask != "":
				s.State, s.Ask, s.Since = Waiting, n.Ask, n.At
			case now.Sub(n.At) > silentAfter:
				s.State, s.Since = Idle, n.At
			}
		}
		if s.State == Idle && now.Sub(n.At) > pausedVisible {
			continue
		}
		perProject[s.Project]++
		found = append(found, s)
	}
	for i := range found {
		if perProject[found[i].Project] > 1 { // two conversations need two names
			found[i].Name += " " + found[i].ID[:min(4, len(found[i].ID))]
		}
	}
	return found
}

func (c *collector) branch(folder string, now time.Time) string {
	if b, ok := c.branches[folder]; ok && now.Sub(b.at) < boardEvery {
		return b.value
	}
	name := git(folder, "branch", "--show-current")
	c.branches[folder] = cached[string]{name, now}
	return name
}

// readWaits asks yiz-brain, which already reads SQLite, whether a step of each
// conversation waits for its owner. A file that it cannot read has no answer.
func readWaits(paths []string) map[string]bool {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	found := map[string]bool{}
	if out, err := brain(ctx, append([]string{"antigravity-waiting"}, paths...)...).Output(); err == nil {
		_ = json.Unmarshal(out, &found)
	}
	return found
}

type process struct {
	parent int
	name   string
}

// climb goes from a process to the one of Antigravity that started it, which
// ends with the app. Zero means that it is not there.
func climb(pid int, look func(pid int) (process, bool)) int {
	for range 8 {
		p, ok := look(pid)
		if !ok {
			return 0
		}
		name := strings.TrimSuffix(strings.ToLower(p.name), ".exe")
		if strings.Contains(name, "language_server") || strings.Contains(name, "antigravity") || name == "agy" {
			return pid
		}
		pid = p.parent
	}
	return 0
}
