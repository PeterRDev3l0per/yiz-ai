package opencodeagents

import (
	"maps"
	"strings"
	"testing"
)

func TestShapeVerifierOwnership(t *testing.T) {
	cur, err := Entry(parity[1]) // gentle-ai-verify
	if err != nil {
		t.Fatal(err)
	}
	mod, _ := Entry(parity[1])
	mod["prompt"] = strings.Replace(cur["prompt"].(string), "You", "We", 1)
	for _, tc := range []struct {
		name string
		e    map[string]any
		want bool
	}{
		{"current", cur, true}, {"modified", mod, false},
	} {
		if got, err := Shape("gentle-ai-verify", tc.e); err != nil || got != tc.want {
			t.Fatalf("%s: %v, %v", tc.name, got, err)
		}
	}
	for name, mutate := range map[string]func(map[string]any){
		"trailing whitespace": func(e map[string]any) { e["prompt"] = e["prompt"].(string) + " " },
		"added line":          func(e map[string]any) { e["prompt"] = e["prompt"].(string) + "\n" },
		"permission map": func(e map[string]any) {
			e["permission"] = map[string]any{"write": "allow", "edit": "deny", "task": "deny"}
		},
		"body without header": func(e map[string]any) { e["prompt"] = "For behavior changes" },
	} {
		e, _ := Entry(parity[1])
		mutate(e)
		if got, err := Shape("gentle-ai-verify", e); err != nil || got {
			t.Fatalf("%s: %v, %v", name, got, err)
		}
	}
	for _, s := range parity {
		if s.Name != "gentle-ai-verify" {
			if e, err := Entry(s); err != nil {
				t.Fatal(err)
			} else if got, err := Shape(s.Name, e); err != nil || !got {
				t.Fatalf("%s: %v, %v", s.Name, got, err)
			}
		}
	}
}

func TestEntryEmitsExpectedVisibility(t *testing.T) {
	for _, spec := range Parity() {
		entry, err := Entry(spec)
		if err != nil {
			t.Fatalf("Entry(%q): %v", spec.Name, err)
		}
		if entry["mode"] != "subagent" {
			t.Fatalf("%s mode = %#v, want \"subagent\"", spec.Name, entry["mode"])
		}
		wantHidden := !strings.HasPrefix(spec.Name, "gentle-ai-")
		if entry["hidden"] != wantHidden {
			t.Fatalf("%s hidden = %#v, want %v", spec.Name, entry["hidden"], wantHidden)
		}
	}
}

func TestShapeRequiresTheInstalledVisibility(t *testing.T) {
	for _, spec := range Parity() {
		cur, err := Entry(spec)
		if err != nil {
			t.Fatalf("Entry(%q): %v", spec.Name, err)
		}
		if got, err := Shape(spec.Name, cur); err != nil || !got {
			t.Fatalf("%s current Shape = (%v, %v), want (true, nil)", spec.Name, got, err)
		}
		pinned := maps.Clone(cur)
		pinned["model"], pinned["variant"] = "user/model", "high"
		if got, err := Shape(spec.Name, pinned); err != nil || !got {
			t.Fatalf("%s pinned Shape = (%v, %v), want (true, nil)", spec.Name, got, err)
		}
		flipped := maps.Clone(cur)
		flipped["hidden"] = !cur["hidden"].(bool)
		missing := maps.Clone(cur)
		delete(missing, "hidden")
		text := maps.Clone(cur)
		text["hidden"] = "false"
		for name, entry := range map[string]map[string]any{"flipped": flipped, "missing": missing, "non-bool": text} {
			if got, err := Shape(spec.Name, entry); err != nil || got {
				t.Fatalf("%s %s hidden Shape = (%v, %v), want (false, nil)", spec.Name, name, got, err)
			}
		}
	}
}
