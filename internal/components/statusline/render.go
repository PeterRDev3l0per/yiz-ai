// Package statusline draws the yiz-ai line under the Claude Code chat box and
// manages the two Claude Code settings behind it: the status line and the point
// where a conversation is compacted.
package statusline

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// input is the part of the Claude Code status line data that the line shows.
// https://code.claude.com/docs/en/statusline#available-data
type input struct {
	Model struct {
		DisplayName string `json:"display_name"`
	} `json:"model"`
	Effort struct {
		Level string `json:"level"`
	} `json:"effort"`
	Context struct {
		Tokens int      `json:"total_input_tokens"`
		Size   int      `json:"context_window_size"`
		Used   *float64 `json:"used_percentage"`
	} `json:"context_window"`
	Limits struct {
		FiveHour *limit `json:"five_hour"`
		SevenDay *limit `json:"seven_day"`
	} `json:"rate_limits"`
}

type limit struct {
	Used     float64 `json:"used_percentage"`
	ResetsAt int64   `json:"resets_at"`
}

const (
	steel = "\x1b[38;2;134;169;207m"
	text  = "\x1b[38;2;219;232;245m"
	dim   = "\x1b[38;2;142;163;186m"
	alert = "\x1b[1;38;2;247;251;255m"
	high  = "\x1b[1;38;2;217;138;148m"
	reset = "\x1b[0m"
)

const separator = "  │  "

var efforts = map[string]string{"low": "bajo", "medium": "medio", "high": "alto", "xhigh": "muy alto", "max": "máximo"}

// Render draws the line for a terminal width; zero means unknown. The status
// line must never break a session, so bad data still gives a line.
func Render(raw []byte, ready bool, width int, now time.Time) string {
	var in input
	_ = json.Unmarshal(raw, &in)

	name := segment{{text, "yiz-ai: listo"}}
	if !ready {
		name = segment{{high, "yiz-ai: sin instalar"}}
	}

	// From the most complete line to the shortest one that still says the
	// essentials; the first that fits wins.
	var line []segment
	for _, detail := range []int{3, 2, 1, 0} {
		line = []segment{name}
		if in.Model.DisplayName != "" {
			model := in.Model.DisplayName
			if effort := efforts[in.Effort.Level]; effort != "" && detail >= 2 {
				model += " " + effort
			}
			line = append(line, segment{{steel, model}})
		}
		if used, ok := contextUsed(in); ok {
			line = append(line, contextSegment(used, in.Context.Tokens, detail))
		}
		if in.Limits.FiveHour != nil {
			line = append(line, limitSegment("5 h", *in.Limits.FiveHour, detail >= 3, "15:04", now))
		}
		if in.Limits.SevenDay != nil && detail >= 1 {
			line = append(line, limitSegment("semana", *in.Limits.SevenDay, false, "", now))
		}
		if width <= 0 || length(line) <= width-4 {
			break
		}
	}
	parts := make([]string, len(line))
	for i, seg := range line {
		parts[i] = seg.color()
	}
	return strings.Join(parts, dim+separator+reset)
}

type span struct{ color, text string }

type segment []span

func (s segment) color() string {
	var b strings.Builder
	for _, part := range s {
		b.WriteString(part.color + part.text + reset)
	}
	return b.String()
}

func length(line []segment) int {
	total := (len(line) - 1) * utf8.RuneCountInString(separator)
	for _, seg := range line {
		for _, part := range seg {
			total += utf8.RuneCountInString(part.text)
		}
	}
	return total
}

// contextUsed is the share of the way to the next compaction, which Claude Code
// reports itself. Before the first answer there is none.
func contextUsed(in input) (float64, bool) {
	if in.Context.Used != nil {
		return *in.Context.Used, true
	}
	return 0, false
}

func contextSegment(used float64, tokens, detail int) segment {
	seg := segment{{dim, "contexto "}}
	if detail >= 2 {
		const cells = 10
		full := min(cells, max(0, int(used/100*cells+0.5)))
		seg = append(seg, span{level(used), strings.Repeat("▰", full)}, span{dim, strings.Repeat("▱", cells-full) + " "})
	}
	seg = append(seg, span{level(used), percent(used)})
	if detail >= 1 && tokens > 0 {
		seg = append(seg, span{dim, " (" + thousands(tokens) + ")"})
	}
	return seg
}

func limitSegment(name string, l limit, showReset bool, layout string, now time.Time) segment {
	seg := segment{{dim, name + " "}, {level(l.Used), percent(l.Used)}}
	if resets := time.Unix(l.ResetsAt, 0).In(now.Location()); showReset && resets.After(now) {
		seg = append(seg, span{dim, " hasta " + resets.Format(layout)})
	}
	return seg
}

func level(used float64) string {
	switch {
	case used >= 90:
		return high
	case used >= 70:
		return alert
	}
	return text
}

func percent(value float64) string { return fmt.Sprintf("%.0f%%", value) }

func thousands(tokens int) string {
	if tokens < 1000 {
		return fmt.Sprint(tokens)
	}
	return fmt.Sprintf("%dk", (tokens+500)/1000)
}
