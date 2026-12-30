package cli

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/components/filemerge"
)

// openCodeInstallParityAgentNames is the OpenCode agent set: the v3.7.0 Judgment Day roles
// (#4471). OpenCode never received review-validator (it hosts no provider relay)
// nor the gentle-ai-* ODD trio (its orchestrator routes to native
// delegation), and it receives no review agent at all because receipt-driven
// development ships only to its own runtimes.
var openCodeInstallParityAgentNames = []string{
	"jd-judge-a", "jd-judge-b", "jd-fix-agent",
}

// openCodeInstallRetiredReviewAgentNames are the RDD agents earlier releases installed on
// OpenCode; upgrades remove the entries Gentle AI owns.
var openCodeInstallRetiredReviewAgentNames = []string{
	"review-risk", "review-readability", "review-reliability", "review-resilience",
	"review-refuter", "review-validator",
}

func openCodeInstallSettingsPath(home string) string {
	return filepath.Join(home, ".config", "opencode", "opencode.json")
}

func openCodeInstallAgents(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	root, err := filemerge.UnmarshalJSONObject(raw)
	if err != nil {
		t.Fatalf("decode OpenCode settings: %v", err)
	}
	agents, _ := root["agent"].(map[string]any)
	return agents
}

func assertOpenCodeParityAgents(t *testing.T, agents map[string]any) {
	t.Helper()
	for _, name := range openCodeInstallParityAgentNames {
		entry, ok := agents[name].(map[string]any)
		if !ok {
			t.Fatalf("OpenCode settings missing agent %q; got %v", name, agents)
		}
		if entry["mode"] != "subagent" || entry["hidden"] != true {
			t.Fatalf("OpenCode agent %q missing mode/hidden: %#v", name, entry)
		}
		if prompt, _ := entry["prompt"].(string); strings.TrimSpace(prompt) == "" || strings.Contains(prompt, "obsolete") {
			t.Fatalf("OpenCode agent %q has no current prompt: %#v", name, entry)
		}
		if _, ok := entry["permission"].(map[string]any); !ok {
			t.Fatalf("OpenCode agent %q missing permission: %#v", name, entry)
		}
	}
	for _, name := range append([]string{"gentle-ai-explore", "gentle-ai-verify", "gentle-ai-worker"}, openCodeInstallRetiredReviewAgentNames...) {
		if _, ok := agents[name]; ok {
			t.Fatalf("OpenCode must not install %q", name)
		}
	}
	for name, raw := range agents {
		entry, _ := raw.(map[string]any)
		if _, marked := entry["__managed_by"]; marked {
			t.Fatalf("OpenCode agent %q still carries __managed_by (#4471): %#v", name, entry)
		}
	}
	orchestrator, _ := agents["gentle-orchestrator"].(map[string]any)
	permission, _ := orchestrator["permission"].(map[string]any)
	// OpenCode shares the OpenCode permission defaults and the orchestrator prompt
	// that relays blocking prompts through the native question tool (#4816).
	if permission["question"] != "allow" {
		t.Fatalf("OpenCode gentle-orchestrator permission.question = %#v, want \"allow\"", permission["question"])
	}
	task, _ := permission["task"].(map[string]any)
	for _, name := range openCodeInstallParityAgentNames {
		if task[name] != "allow" {
			t.Fatalf("OpenCode gentle-orchestrator does not allow delegating to %q: %#v", name, task)
		}
	}
	for _, name := range openCodeInstallRetiredReviewAgentNames {
		if _, ok := task[name]; ok {
			t.Fatalf("OpenCode gentle-orchestrator still delegates to RDD agent %q: %#v", name, task)
		}
	}
}
