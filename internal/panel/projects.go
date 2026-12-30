package panel

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

func git(folder string, args ...string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", folder, "--no-optional-locks"}, args...)...)
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// projectRoot is the main checkout of the repository a folder belongs to, so
// every worktree counts for the same project. A folder without git is itself.
func projectRoot(folder string) string {
	common := git(folder, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if filepath.Base(common) == ".git" {
		return filepath.Dir(common)
	}
	if common != "" { // bare repository
		return common
	}
	return folder
}

func worktrees(root string) []string {
	var found []string
	for _, line := range strings.Split(git(root, "worktree", "list", "--porcelain"), "\n") {
		if path, ok := strings.CutPrefix(line, "worktree "); ok {
			found = append(found, path)
		}
	}
	if len(found) == 0 {
		return []string{root}
	}
	return found
}

const backlogFile = "odd/backlog.md"

var (
	taskLine  = regexp.MustCompile(`^\s*[-*] \[([ xX])\] (.+)$`)
	taskID    = regexp.MustCompile(`^(?:\*\*)?[A-Z]{1,3}\d+[a-z]?(?:\*\*)?[.:]?\s*(?:\([^)]*\)\s*)?`)
	routeTail = regexp.MustCompile(`\s*(?:Inline|Delegated)(?: direct)?\.(?:\s*Commits?\b.*)?$`)
	branchRef = regexp.MustCompile("(?i)branch:? `([^`]+)`")
	dated     = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2})-(.+)$`)
)

// cards reads the task sheets of a project in all its worktrees, odd/tasks and
// openspec/changes, and its backlog. The same sheet in two worktrees is one
// card, the one that got further.
func (d dates) cards(root string, now time.Time) []Card {
	best := map[string]Card{}
	trees := worktrees(root)
	deleted := deletedSheets(root)
	for _, tree := range trees {
		for _, card := range d.treeCards(root, tree, now) {
			if at, gone := deleted[card.Source]; gone && !card.Changed.After(at) {
				continue // An old worktree still has what the project deleted.
			}
			if old, ok := best[card.ID]; !ok || further(card, old) {
				best[card.ID] = card
			}
		}
	}
	sheets := map[string]bool{}
	found := make([]Card, 0, len(best))
	for _, card := range best {
		sheets[strings.ToLower(card.Title)] = true
		found = append(found, card)
	}
	// An item of the backlog that already has its own sheet is the same work.
	for _, card := range d.backlog(root, trees, now) {
		if title := strings.ToLower(card.Title); !sheets[title] {
			sheets[title] = true
			found = append(found, card)
		}
	}
	slices.SortFunc(found, func(a, b Card) int {
		if c := b.Changed.Compare(a.Changed); c != 0 {
			return c
		}
		return strings.Compare(a.ID, b.ID)
	})
	return found
}

// deletedSheets says when the main checkout deleted each task sheet it no longer
// has.
func deletedSheets(root string) map[string]time.Time {
	deleted := map[string]time.Time{}
	var at time.Time
	log := git(root, "-c", "core.quotePath=false", "log", "--no-renames", "--diff-filter=D", "--name-only", "--format=@%ct", "--", "odd/tasks")
	for _, line := range strings.Split(log, "\n") { // newest first
		if seconds, ok := strings.CutPrefix(line, "@"); ok {
			n, _ := strconv.ParseInt(seconds, 10, 64)
			at = time.Unix(n, 0)
			continue
		}
		if _, seen := deleted[line]; seen || line == "" {
			continue
		}
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(line))); err != nil {
			deleted[line] = at
		}
	}
	return deleted
}

func further(a, b Card) bool {
	if a.Past != b.Past {
		return a.Past
	}
	if a.Stale != b.Stale {
		return b.Stale
	}
	da, db := doneTasks(a), doneTasks(b)
	if da != db {
		return da > db
	}
	return a.Changed.After(b.Changed)
}

func doneTasks(c Card) int {
	n := 0
	for _, t := range c.Tasks {
		if t.Done {
			n++
		}
	}
	return n
}

func (d dates) treeCards(root, tree string, now time.Time) []Card {
	var found []Card
	sheets, _ := filepath.Glob(filepath.Join(tree, "odd", "tasks", "*.md"))
	for _, path := range sheets {
		raw, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		name := strings.TrimSuffix(filepath.Base(path), ".md")
		card := sheet(string(raw), name)
		card.ID, card.Project, card.Source = root+"#odd/"+name, root, "odd/tasks/"+name+".md"
		found = append(found, finish(card, d.changed(tree, path), now))
	}

	changes, _ := os.ReadDir(filepath.Join(tree, "openspec", "changes"))
	for _, entry := range changes {
		if !entry.IsDir() || entry.Name() == "archive" {
			continue
		}
		found = append(found, d.change(root, tree, entry.Name(), now))
	}
	archived, _ := os.ReadDir(filepath.Join(tree, "openspec", "changes", "archive"))
	for _, entry := range archived {
		if match := dated.FindStringSubmatch(entry.Name()); match != nil && entry.IsDir() {
			at, _ := time.ParseInLocation("2006-01-02", match[1], time.Local)
			found = append(found, Card{ID: root + "#sdd/" + match[2], Project: root, Column: Done, Title: human(match[2]), Tasks: []Task{},
				Source: "openspec/changes/archive/" + entry.Name(), Changed: at, Past: now.Sub(at) > doneVisible+24*time.Hour})
		}
	}

	return found
}

// backlog reads the odd/backlog.md that changed last. It is one list, not one per
// worktree: an old copy must not bring back what the owner deleted.
func (d dates) backlog(root string, trees []string, now time.Time) []Card {
	var newest string
	var at time.Time
	for _, tree := range trees {
		path := filepath.Join(tree, filepath.FromSlash(backlogFile))
		if t := d.changed(tree, path); t.After(at) {
			newest, at = path, t
		}
	}
	raw, err := os.ReadFile(newest)
	if err != nil {
		return nil
	}
	var found []Card
	for i, line := range strings.Split(string(raw), "\n") {
		if match := taskLine.FindStringSubmatch(line); match != nil {
			title, text, _ := strings.Cut(match[2], ": ")
			card := Card{ID: root + "#back/" + title, Project: root, Title: clean(title), Text: clean(text), Source: backlogFile,
				Tasks: []Task{}, Column: Backlog, Changed: at.Add(-time.Duration(i) * time.Millisecond)} // keeps the order of the list
			if match[1] != " " {
				card.Column, card.Past = Done, now.Sub(at) > doneVisible
			}
			found = append(found, card)
		}
	}
	return found
}

// sheet reads an ODD task sheet. An optional "Panel: ..." line gives the card a
// title in the owner's words.
func sheet(text, name string) Card {
	card := Card{Title: human(name), Tasks: tasks(text)}
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, "## ") {
			break
		}
		if title, ok := strings.CutPrefix(line, "Panel: "); ok {
			card.Title = clean(title)
		}
		if goal, ok := strings.CutPrefix(line, "Objective: "); ok {
			first, _, _ := strings.Cut(goal, ". ")
			card.Text = clean(strings.TrimSuffix(first, ".") + ".")
		}
		if match := branchRef.FindStringSubmatch(line); match != nil && card.Branch == "" {
			card.Branch = match[1]
		}
	}
	return card
}

func tasks(text string) []Task {
	found := []Task{}
	for _, line := range strings.Split(text, "\n") {
		if match := taskLine.FindStringSubmatch(line); match != nil {
			label := routeTail.ReplaceAllString(taskID.ReplaceAllString(match[2], ""), "")
			found = append(found, Task{Text: clean(label), Done: match[1] != " "})
		}
	}
	return found
}

// change reads an open SDD change: its phases count as steps until it has a
// task list, and then the tasks do.
func (d dates) change(root, tree, name string, now time.Time) Card {
	folder := filepath.Join(tree, "openspec", "changes", name)
	card := Card{ID: root + "#sdd/" + name, Project: root, Title: human(name), Source: "openspec/changes/" + name}
	at := time.Time{}
	exists := func(file string) bool {
		path := filepath.Join(folder, file)
		if _, err := os.Stat(path); err != nil {
			return false
		}
		if t := d.changed(tree, path); t.After(at) {
			at = t
		}
		return true
	}
	for _, phase := range [][2]string{{"exploration.md", "Explorar"}, {"proposal.md", "Proponer"}, {"specs", "Especificar"}, {"design.md", "Diseñar"}, {"tasks.md", "Repartir tareas"}} {
		card.Tasks = append(card.Tasks, Task{Text: phase[1], Done: exists(phase[0])})
	}
	if raw, err := os.ReadFile(filepath.Join(folder, "tasks.md")); err == nil {
		if list := tasks(string(raw)); len(list) > 0 {
			card.Tasks = list
		}
	}
	card = finish(card, at, now)
	if card.Column == Done { // an SDD change is done when it is archived
		card.Column, card.Past = Doing, false
	}
	return card
}

// finish places a card by its tasks alone; sessions may move it later.
func finish(card Card, at, now time.Time) Card {
	card.Changed = at
	switch done := doneTasks(card); {
	case len(card.Tasks) > 0 && done == len(card.Tasks):
		card.Column, card.Past = Done, now.Sub(at) > doneVisible
	case done > 0:
		card.Column = Doing
	default:
		card.Column = Backlog
	}
	card.Stale = card.Column != Done && now.Sub(at) > staleAfter
	return card
}

// dates remembers when each file last changed, so git answers once per version
// of a file and not once per look.
type dates map[string]stamp

type stamp struct{ disk, real time.Time }

// changed is when a file last changed: its last commit, or the disk when it has
// changes of its own. A fresh checkout must not make old work look new.
func (d dates) changed(tree, path string) time.Time {
	info, err := os.Stat(path)
	if err != nil {
		return time.Time{}
	}
	if s, ok := d[path]; ok && s.disk.Equal(info.ModTime()) {
		return s.real
	}
	at := info.ModTime()
	if git(tree, "status", "--porcelain", "--", path) == "" {
		if seconds, err := strconv.ParseInt(git(tree, "log", "-1", "--format=%ct", "--", path), 10, 64); err == nil {
			at = time.Unix(seconds, 0)
		}
	}
	d[path] = stamp{info.ModTime(), at}
	return at
}

func human(name string) string {
	name = strings.TrimSpace(strings.NewReplacer("-", " ", "_", " ").Replace(name))
	if name == "" {
		return name
	}
	r := []rune(name)
	return strings.ToUpper(string(r[0])) + string(r[1:])
}
