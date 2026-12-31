// Package panel serves a local page with the live state of the owner's work:
// sessions of Claude Code and Antigravity, projects, their tasks, subscription usage and the
// memories of yiz-brain. It only reads files that are already on the machine.
package panel

import (
	"os"
	"path/filepath"
	"time"
)

// Snapshot is everything the page draws, except the memories themselves.
type Snapshot struct {
	Version  string    `json:"version"`
	Usage    Usage     `json:"usage"`
	Projects []Project `json:"projects"`
	Sessions []Session `json:"sessions"`
	Cards    []Card    `json:"cards"`
	Memory   int       `json:"memory"` // revision; a new number means there is a new graph to read
	Reads    []Read    `json:"reads"`
}

// Usage is the share already used of each subscription limit.
type Usage struct {
	FiveHour *Limit    `json:"five_hour"`
	SevenDay *Limit    `json:"seven_day"`
	At       time.Time `json:"at"`
}

type Limit struct {
	Used     float64   `json:"used"`
	ResetsAt time.Time `json:"resets_at"`
}

type Project struct {
	ID     string    `json:"id"` // main checkout folder
	Name   string    `json:"name"`
	Active time.Time `json:"active"`
}

// Session states.
const (
	Working = "trabaja"
	Waiting = "espera"
	Idle    = "pausa"
)

type Session struct {
	ID         string    `json:"id"`
	Project    string    `json:"project"`
	App        string    `json:"app,omitempty"` // empty for Claude Code
	Name       string    `json:"name"`
	State      string    `json:"state"`
	Alive      bool      `json:"alive"`
	Ask        string    `json:"ask,omitempty"`
	Link       string    `json:"link,omitempty"` // where the owner answers: claude.ai with Remote Control, or the app of Antigravity
	Since      time.Time `json:"since"`
	Background bool      `json:"background"`
	Branch     string    `json:"branch,omitempty"`
	Model      string    `json:"model,omitempty"`
	Tokens     int       `json:"tokens"`
	Context    float64   `json:"context"` // percentage of the way to the next compaction; Antigravity does not tell
	Steps      []string  `json:"steps"`   // newest first
	Card       string    `json:"card,omitempty"`
}

// Board columns.
const (
	Backlog = "back"
	Doing   = "curso"
	Yours   = "toca"
	Done    = "listo"
)

type Card struct {
	ID      string    `json:"id"`
	Project string    `json:"project"`
	Column  string    `json:"column"`
	Title   string    `json:"title"`
	Text    string    `json:"text,omitempty"`
	Branch  string    `json:"branch,omitempty"`
	Source  string    `json:"source,omitempty"`
	Tasks   []Task    `json:"tasks"`
	Changed time.Time `json:"changed"`
	Past    bool      `json:"past,omitempty"`  // done for more than a day: history only
	Stale   bool      `json:"stale,omitempty"` // open but forgotten: kept aside, never deleted
}

type Task struct {
	Text string `json:"text"`
	Done bool   `json:"done"`
}

// Read is one visit of a session to yiz-brain.
type Read struct {
	Session string    `json:"session"`
	Memory  int64     `json:"memory,omitempty"`
	At      time.Time `json:"at"`
}

// doneVisible is how long a finished card stays on the board.
const doneVisible = 24 * time.Hour

// staleAfter is how long an open card may go without a change before it leaves
// the board for the history, where the owner decides.
const staleAfter = 30 * 24 * time.Hour

func dir(home string) string { return filepath.Join(home, ".yiz-ai", "panel") }

// writeFile replaces a file in one step and keeps it private to its owner.
func writeFile(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*") // created 0600
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
