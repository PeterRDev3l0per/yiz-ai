// Package opencodeagents defines the OpenCode-compatible agents owned by gentle-ai.
package opencodeagents

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/assets"
)

type Spec struct {
	Name        string
	Description string
	Permission  map[string]any
}

var parity = []Spec{
	{"gentle-ai-explore", "Read-only exploration and mapping for generic ODD work.", map[string]any{"write": "deny", "edit": "deny", "task": "deny"}},
	{"gentle-ai-verify", "Read-only technical verification for generic ODD work.", map[string]any{"write": "deny", "edit": "deny", "task": "deny"}},
	{"gentle-ai-worker", "Scoped package-owned implementation writer for bounded ODD work. Edits code, runs focused tests, and returns review-ready evidence without committing.", map[string]any{"task": "deny"}},
	{"jd-judge-a", "Judgment Day blind adversarial reviewer A. Read-only; reports findings and does not fix code.", map[string]any{"write": "deny", "edit": "deny", "task": "deny"}},
	{"jd-judge-b", "Judgment Day blind adversarial reviewer B. Read-only; independently reports findings and does not fix code.", map[string]any{"write": "deny", "edit": "deny", "task": "deny"}},
	{"jd-fix-agent", "Judgment Day surgical fix agent for confirmed findings. Can edit code and run focused tests.", map[string]any{"task": "deny"}},
}

func Parity() []Spec { return append([]Spec(nil), parity...) }

func Roles() []string {
	var names []string
	for _, spec := range parity {
		names = append(names, spec.Name)
	}
	return names
}

func Entry(spec Spec) (map[string]any, error) {
	prompt, err := assets.Read("opencode/agents/" + spec.Name + ".md")
	if err != nil {
		return nil, fmt.Errorf("read embedded prompt for %q: %w", spec.Name, err)
	}
	if spec.Name == "gentle-ai-verify" {
		// Inline carriers must work even when no skills component is selected.
		method, err := assets.Read("skills/_shared/verify-method.md")
		if err != nil {
			return nil, fmt.Errorf("read shared verification method: %w", err)
		}
		prompt = strings.ReplaceAll(prompt, "{{GENTLE_AI_VERIFY_METHOD}}", method)
	}
	return map[string]any{"mode": "subagent", "hidden": !strings.HasPrefix(spec.Name, "gentle-ai-"), "description": spec.Description, "prompt": prompt, "permission": spec.Permission}, nil
}

// GentlemanShape recognizes the persona overlay, without
// claiming a user-modified agent under the same name.
func GentlemanShape(entry map[string]any) (bool, error) {
	want := map[string]any{"mode": "primary", "description": "Senior Architect mentor - helpful first, challenging when it matters", "prompt": "{file:./AGENTS.md}"}
	comparable := make(map[string]any, len(entry))
	for k, v := range entry {
		if k != "model" && k != "variant" {
			comparable[k] = v
		}
	}
	got, err := json.Marshal(comparable)
	if err != nil {
		return false, err
	}
	expected, err := json.Marshal(want)
	if err != nil {
		return false, err
	}
	return bytes.Equal(got, expected), nil
}

// Shape reports whether entry is exactly the role this program installs under
// name. It accepts a user-selected model and variant, but no other deviations.
func Shape(name string, entry map[string]any) (bool, error) {
	var want map[string]any
	for _, spec := range parity {
		if spec.Name == name {
			var err error
			want, err = Entry(spec)
			if err != nil {
				return false, err
			}
			break
		}
	}
	if want == nil {
		return false, nil
	}
	comparable := make(map[string]any, len(entry))
	for k, v := range entry {
		if k != "model" && k != "variant" {
			comparable[k] = v
		}
	}
	got, err := json.Marshal(comparable)
	if err != nil {
		return false, err
	}
	expected, err := json.Marshal(want)
	if err != nil {
		return false, err
	}
	return bytes.Equal(got, expected), nil
}
