package panel

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// status is what the yiz-ai status line leaves for the panel on every redraw.
type status struct {
	Model   string    `json:"model"`
	Tokens  int       `json:"tokens"`
	Context *float64  `json:"context"`
	Usage   Usage     `json:"usage"`
	At      time.Time `json:"at"`
}

var safeID = regexp.MustCompile(`^[A-Za-z0-9-]{1,80}$`)

// SaveStatus keeps the data Claude Code gave to the status line. It is the
// freshest source of context and limits, and it costs nothing.
func SaveStatus(home string, raw []byte, now time.Time) error {
	type limit struct {
		Used     float64 `json:"used_percentage"`
		ResetsAt int64   `json:"resets_at"`
	}
	var in struct {
		SessionID string `json:"session_id"`
		Model     struct {
			DisplayName string `json:"display_name"`
		} `json:"model"`
		Context struct {
			Tokens int      `json:"total_input_tokens"`
			Used   *float64 `json:"used_percentage"`
		} `json:"context_window"`
		Limits struct {
			FiveHour *limit `json:"five_hour"`
			SevenDay *limit `json:"seven_day"`
		} `json:"rate_limits"`
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		return err
	}
	if !safeID.MatchString(in.SessionID) {
		return nil
	}
	convert := func(l *limit) *Limit {
		if l == nil {
			return nil
		}
		return &Limit{Used: l.Used, ResetsAt: time.Unix(l.ResetsAt, 0)}
	}
	out := status{Model: in.Model.DisplayName, Tokens: in.Context.Tokens, Context: in.Context.Used, At: now,
		Usage: Usage{FiveHour: convert(in.Limits.FiveHour), SevenDay: convert(in.Limits.SevenDay), At: now}}
	data, err := json.Marshal(out)
	if err != nil {
		return err
	}
	return writeFile(filepath.Join(dir(home), "status", in.SessionID+".json"), data)
}

// statuses reads what the status lines left and drops what is over a week old.
func statuses(home string, now time.Time) map[string]status {
	found := map[string]status{}
	files, _ := filepath.Glob(filepath.Join(dir(home), "status", "*.json"))
	for _, file := range files {
		raw, err := os.ReadFile(file)
		var s status
		if err != nil || json.Unmarshal(raw, &s) != nil {
			continue
		}
		if now.Sub(s.At) > 7*24*time.Hour {
			_ = os.Remove(file)
			continue
		}
		found[strings.TrimSuffix(filepath.Base(file), ".json")] = s
	}
	return found
}

// cachedUsage is the copy that Claude Code keeps of its own /usage screen.
func cachedUsage(home string) Usage {
	type window struct {
		Used     float64   `json:"utilization"`
		ResetsAt time.Time `json:"resets_at"`
	}
	var file struct {
		Cached struct {
			FetchedAt int64 `json:"fetchedAtMs"`
			Values    struct {
				FiveHour *window `json:"five_hour"`
				SevenDay *window `json:"seven_day"`
			} `json:"utilization"`
		} `json:"cachedUsageUtilization"`
	}
	raw, err := os.ReadFile(filepath.Join(home, ".claude.json"))
	if err != nil || json.Unmarshal(raw, &file) != nil || file.Cached.FetchedAt == 0 {
		return Usage{}
	}
	convert := func(w *window) *Limit {
		if w == nil {
			return nil
		}
		return &Limit{Used: w.Used, ResetsAt: w.ResetsAt}
	}
	return Usage{FiveHour: convert(file.Cached.Values.FiveHour), SevenDay: convert(file.Cached.Values.SevenDay), At: time.UnixMilli(file.Cached.FetchedAt)}
}

// latestUsage prefers the newest reading. A window that already restarted has
// an unknown value, not the old one.
func latestUsage(home string, seen map[string]status, now time.Time) Usage {
	latest := cachedUsage(home)
	for _, s := range seen {
		if s.Usage.FiveHour != nil && s.At.After(latest.At) {
			latest = s.Usage
		}
	}
	current := func(l *Limit) *Limit {
		if l == nil || (!l.ResetsAt.IsZero() && now.After(l.ResetsAt)) {
			return nil
		}
		return l
	}
	latest.FiveHour, latest.SevenDay = current(latest.FiveHour), current(latest.SevenDay)
	return latest
}
