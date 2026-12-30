package statusline

import (
	"encoding/json"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

var ansi = regexp.MustCompile("\x1b\\[[0-9;]*m")

const sample = `{"model":{"id":"claude-opus-5-6","display_name":"Opus 5.6"},"effort":{"level":"high"},
"context_window":{"total_input_tokens":161000,"context_window_size":1000000,"used_percentage":23},
"rate_limits":{"five_hour":{"used_percentage":23.5,"resets_at":1738425600},"seven_day":{"used_percentage":91.2,"resets_at":1738857600}}}`

func plain(raw string, ready bool, width int) string {
	now := time.Unix(1738425600-3600, 0).UTC()
	return ansi.ReplaceAllString(Render([]byte(raw), ready, width, now), "")
}

func TestRenderShowsStateModelContextAndLimits(t *testing.T) {
	want := "yiz-ai: listo  │  Opus 5.6 alto  │  contexto ▰▰▱▱▱▱▱▱▱▱ 23% (161k)  │  5 h 24% hasta 16:00  │  semana 91%"
	if got := plain(sample, true, 0); got != want {
		t.Errorf("line = %q\nwant  %q", got, want)
	}
}

func TestRenderFitsTheTerminal(t *testing.T) {
	previous := 1 << 30
	for _, width := range []int{200, 100, 80, 64, 60} {
		got := plain(sample, true, width)
		if n := utf8.RuneCountInString(got); n > width-4 || n > previous {
			t.Errorf("width %d: %d columns: %q", width, n, got)
		} else {
			previous = n
		}
		for _, essential := range []string{"yiz-ai: listo", "Opus 5.6", "contexto", "23%", "5 h 24%"} {
			if !strings.Contains(got, essential) {
				t.Errorf("width %d lost %q: %q", width, essential, got)
			}
		}
	}
}

func TestRenderWithoutData(t *testing.T) {
	for _, raw := range []string{"", "{", "null", `{"context_window":{"used_percentage":null}}`} {
		if got := plain(raw, true, 80); got != "yiz-ai: listo" {
			t.Errorf("Render(%q) = %q", raw, got)
		}
	}
	if got := plain("{}", false, 80); got != "yiz-ai: sin instalar" {
		t.Errorf("not installed = %q", got)
	}
}

func object(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	var value map[string]any
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatalf("%v: %s", err, raw)
	}
	return value
}

func TestInstallAndRemoveRespectTheUsersLine(t *testing.T) {
	const mine = `{"model":"opus"}`
	installed, changed, kept, err := Install([]byte(mine))
	if err != nil || !changed || kept {
		t.Fatalf("Install = %v, %v, %v", changed, kept, err)
	}
	if _, changed, kept, err := Install(installed); err != nil || changed || kept {
		t.Errorf("second Install changed=%v kept=%v err=%v", changed, kept, err)
	}
	removed, changed, err := Remove(installed)
	if err != nil || !changed || !reflect.DeepEqual(object(t, removed), object(t, []byte(mine))) {
		t.Errorf("Remove = %s, %v, %v", removed, changed, err)
	}

	const other = `{"statusLine":{"type":"command","command":"~/mine.sh"}}`
	if got, changed, kept, err := Install([]byte(other)); err != nil || changed || !kept || string(got) != other {
		t.Errorf("Install over another line = %s, %v, %v, %v", got, changed, kept, err)
	}
	if got, changed, err := Remove([]byte(other)); err != nil || changed || string(got) != other {
		t.Errorf("Remove of another line = %s, %v, %v", got, changed, err)
	}
	if _, _, _, err := Install([]byte("{broken")); err == nil {
		t.Error("Install accepted a broken file")
	}
}

func TestSetCompactPercent(t *testing.T) {
	const before = `{"modelSettings":{"a":{"effortLevel":"high","autoCompactWindow":700000},"b":{"autoCompactWindow":300000}},"mine":1}`
	set, changed, err := SetCompactPercent([]byte(before), 60)
	if err != nil || !changed {
		t.Fatalf("set: %v, %v", changed, err)
	}
	want := `{"autoCompactWindow":600000,"modelSettings":{"a":{"effortLevel":"high"}},"mine":1}`
	if !reflect.DeepEqual(object(t, set), object(t, []byte(want))) {
		t.Errorf("settings = %s, want %s", set, want)
	}
	if percent, err := CompactPercent(set); err != nil || percent != 60 {
		t.Errorf("CompactPercent = %d, %v", percent, err)
	}
	if _, changed, err := SetCompactPercent(set, 60); err != nil || changed {
		t.Errorf("same value changed=%v err=%v", changed, err)
	}
	auto, changed, err := SetCompactPercent(set, 0)
	if err != nil || !changed {
		t.Fatalf("auto: %v, %v", changed, err)
	}
	if percent, _ := CompactPercent(auto); percent != 0 || strings.Contains(string(auto), "autoCompactWindow") {
		t.Errorf("auto = %s", auto)
	}
	for _, bad := range []int{-1, 5, 101} {
		if _, _, err := SetCompactPercent([]byte("{}"), bad); err == nil {
			t.Errorf("SetCompactPercent accepted %d", bad)
		}
	}
}
