package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/components/filemerge"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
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

// TestOpenCodeUpgradeRemovesOwnedReviewAgentsAndKeepsUserOnes seeds the review
// agents an earlier release wrote to OpenCode in the managed shape, next to a
// user's own review agent under an RDD name, and proves install and sync
// remove only Gentle AI's entries and their orchestrator task permissions.
func TestOpenCodeUpgradeRemovesOwnedReviewAgentsAndKeepsUserOnes(t *testing.T) {
	for _, tc := range []struct {
		name string
		run  func(t *testing.T)
	}{
		{"install", func(t *testing.T) {
			t.Helper()
			if _, err := RunInstall([]string{"--agent", "opencode", "--preset", "full-gentleman"}, system.DetectionResult{}); err != nil {
				t.Fatal(err)
			}
		}},
		{"sync", func(t *testing.T) {
			t.Helper()
			if _, err := RunSync([]string{"--agent", "opencode"}); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := installTestHome(t)
			path := openCodeInstallSettingsPath(home)
			if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
				t.Fatal(err)
			}

			agents := map[string]any{}
			task := map[string]any{}
			for _, name := range openCodeInstallRetiredReviewAgentNames {
				shape, ok := retiredReviewShape(t, name)
				if !ok {
					t.Fatalf("no managed shape for %q", name)
				}
				agents[name] = shape
				task[name] = "allow"
			}
			// A user's model choice on a managed entry does not make it theirs.
			withModel := agents["review-risk"].(map[string]any)
			withModel["model"] = "user/risk"
			// A user's own agent under an RDD name is never ours.
			agents["review-readability"] = map[string]any{"mode": "subagent", "prompt": "My own readability reviewer", "model": "user/readability"}
			agents["gentle-orchestrator"] = map[string]any{"model": "user/orchestrator", "permission": map[string]any{"task": task}}
			seed, err := json.MarshalIndent(map[string]any{"agent": agents}, "", "  ")
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, seed, 0o600); err != nil {
				t.Fatal(err)
			}

			tc.run(t)
			first, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			after := openCodeInstallAgents(t, first)
			for _, name := range []string{"review-risk", "review-reliability", "review-resilience", "review-refuter", "review-validator"} {
				if _, ok := after[name]; ok {
					t.Errorf("owned OpenCode review agent %q survived: %#v", name, after[name])
				}
			}
			user, _ := after["review-readability"].(map[string]any)
			if user["prompt"] != "My own readability reviewer" || user["model"] != "user/readability" {
				t.Errorf("user-owned review-readability changed: %#v", after["review-readability"])
			}
			orchestrator, _ := after["gentle-orchestrator"].(map[string]any)
			permission, _ := orchestrator["permission"].(map[string]any)
			gotTask, _ := permission["task"].(map[string]any)
			for _, name := range []string{"review-risk", "review-reliability", "review-resilience", "review-refuter", "review-validator"} {
				if _, ok := gotTask[name]; ok {
					t.Errorf("task permission for removed %q survived: %#v", name, gotTask)
				}
			}
			if gotTask["review-readability"] != "allow" {
				t.Errorf("task permission for the user's own review-readability was dropped: %#v", gotTask)
			}
			for _, name := range openCodeInstallParityAgentNames {
				if gotTask[name] != "allow" {
					t.Errorf("OpenCode gentle-orchestrator does not allow delegating to %q: %#v", name, gotTask)
				}
			}
			if orchestrator["model"] != "user/orchestrator" {
				t.Errorf("gentle-orchestrator lost the user model: %#v", orchestrator)
			}
			tc.run(t)
			if second, _ := os.ReadFile(path); !bytes.Equal(first, second) {
				t.Errorf("second %s changed settings bytes:\nfirst:\n%s\nsecond:\n%s", tc.name, first, second)
			}
		})
	}
}

func TestRetireOpenCodeReviewAgentsPreservesSettingsMode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "opencode.json")
	shape, ok := retiredReviewShape(t, "review-risk")
	if !ok {
		t.Fatal("no managed shape for review-risk")
	}
	seed, err := json.Marshal(map[string]any{"agent": map[string]any{
		"review-risk":         shape,
		"gentle-orchestrator": map[string]any{"permission": map[string]any{"task": map[string]any{"review-risk": "allow", "jd-judge-a": "allow"}}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, seed, 0o600); err != nil {
		t.Fatal(err)
	}
	changed, err := retireOpenCodeFamilyReviewAgents(path, "opencode", nil)
	if err != nil || !changed {
		t.Fatalf("retireOpenCodeFamilyReviewAgents = %v, %v; want a change", changed, err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("settings mode = %v, want 0600 preserved", info.Mode().Perm())
	}
	raw, _ := os.ReadFile(path)
	agents := openCodeInstallAgents(t, raw)
	if _, ok := agents["review-risk"]; ok {
		t.Fatalf("managed review-risk survived: %s", raw)
	}
	task := agents["gentle-orchestrator"].(map[string]any)["permission"].(map[string]any)["task"].(map[string]any)
	if _, ok := task["review-risk"]; ok || task["jd-judge-a"] != "allow" {
		t.Fatalf("task permissions = %#v, want only review-risk dropped", task)
	}
	if changed, err := retireOpenCodeFamilyReviewAgents(path, "opencode", nil); err != nil || changed {
		t.Fatalf("OpenCode keeps its review agents: changed=%v err=%v", changed, err)
	}
}

// TestOpenCodeReviewTaskPermissionCleanupRequiresOwnershipProof proves install and
// sync drop an orchestrator task permission for a review agent only when this
// run removed that agent as Gentle AI's: in the managed shape, or under the
// v3.7.0 __managed_by marker. A permission whose agent was already absent is the
// user's and survives.
func TestOpenCodeReviewTaskPermissionCleanupRequiresOwnershipProof(t *testing.T) {
	runs := []struct {
		name string
		run  func(t *testing.T)
	}{
		{"install", func(t *testing.T) {
			t.Helper()
			if _, err := RunInstall([]string{"--agent", "opencode", "--preset", "full-gentleman"}, system.DetectionResult{}); err != nil {
				t.Fatal(err)
			}
		}},
		{"sync", func(t *testing.T) {
			t.Helper()
			if _, err := RunSync([]string{"--agent", "opencode"}); err != nil {
				t.Fatal(err)
			}
		}},
	}
	managedRisk, ok := retiredReviewShape(t, "review-risk")
	if !ok {
		t.Fatal("no managed shape for review-risk")
	}
	for _, tc := range []struct {
		name      string
		agents    map[string]any
		wantTask  bool
		wantAgent bool
	}{
		{"user permission without agent entry survives", map[string]any{}, true, false},
		{"managed entry and its permission are removed", map[string]any{"review-risk": managedRisk}, false, false},
		{"legacy marked entry and its permission are removed", map[string]any{
			"review-risk": map[string]any{"__managed_by": "gentle-ai/sdd", "mode": "subagent", "prompt": "legacy"},
		}, false, false},
	} {
		for _, run := range runs {
			t.Run(tc.name+"/"+run.name, func(t *testing.T) {
				home := installTestHome(t)
				path := openCodeInstallSettingsPath(home)
				if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
					t.Fatal(err)
				}
				agents := map[string]any{
					"gentle-orchestrator": map[string]any{"permission": map[string]any{"task": map[string]any{"review-risk": "allow"}}},
				}
				for name, entry := range tc.agents {
					agents[name] = entry
				}
				seed, err := json.MarshalIndent(map[string]any{"agent": agents}, "", "  ")
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, seed, 0o600); err != nil {
					t.Fatal(err)
				}

				run.run(t)
				first, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				after := openCodeInstallAgents(t, first)
				if _, got := after["review-risk"]; got != tc.wantAgent {
					t.Errorf("review-risk agent present = %v, want %v:\n%s", got, tc.wantAgent, first)
				}
				orchestrator, _ := after["gentle-orchestrator"].(map[string]any)
				permission, _ := orchestrator["permission"].(map[string]any)
				task, _ := permission["task"].(map[string]any)
				if _, got := task["review-risk"]; got != tc.wantTask {
					t.Errorf("review-risk task permission present = %v, want %v:\n%s", got, tc.wantTask, first)
				}
				run.run(t)
				if second, _ := os.ReadFile(path); !bytes.Equal(first, second) {
					t.Errorf("second %s changed settings bytes:\nfirst:\n%s\nsecond:\n%s", run.name, first, second)
				}
			})
		}
	}
}

var retiredReviewAgentsFixtureDir, _ = filepath.Abs("testdata")

// retiredReviewShape returns the OpenCode family entry an earlier release
// wrote for one retired review agent.
func retiredReviewShape(t *testing.T, name string) (map[string]any, bool) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(retiredReviewAgentsFixtureDir, "retired-review-agents.json"))
	if err != nil {
		t.Fatal(err)
	}
	var entries map[string]map[string]any
	if err := json.Unmarshal(data, &entries); err != nil {
		t.Fatal(err)
	}
	entry, ok := entries[name]
	return entry, ok
}
