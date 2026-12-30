package components_test

import (
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"testing"

	"github.com/PeterRDev3l0per/yiz-ai/internal/agents"
	"github.com/PeterRDev3l0per/yiz-ai/internal/agents/claude"
	codexagent "github.com/PeterRDev3l0per/yiz-ai/internal/agents/codex"
	"github.com/PeterRDev3l0per/yiz-ai/internal/agents/gemini"
	"github.com/PeterRDev3l0per/yiz-ai/internal/agents/opencode"
	"github.com/PeterRDev3l0per/yiz-ai/internal/components/brain"
	"github.com/PeterRDev3l0per/yiz-ai/internal/components/mcp"
	"github.com/PeterRDev3l0per/yiz-ai/internal/components/persona"
	"github.com/PeterRDev3l0per/yiz-ai/internal/components/skills"
	"github.com/PeterRDev3l0per/yiz-ai/internal/model"
)

var update = flag.Bool("update", false, "update golden files")

func claudeAdapter() agents.Adapter   { return claude.NewAdapter() }
func opencodeAdapter() agents.Adapter { return opencode.NewAdapter() }

func geminiAdapter() agents.Adapter { return gemini.NewAdapter() }

func codexAdapter() agents.Adapter { return codexagent.NewAdapter() }

// ---------------------------------------------------------------------------
// Existing golden tests (context7 and presets)
// ---------------------------------------------------------------------------

func TestGoldenConfigs(t *testing.T) {
	type presetMapping struct {
		Preset string   `json:"preset"`
		Skills []string `json:"skills"`
	}

	presets := []presetMapping{
		{Preset: "full-gentleman", Skills: toStringSlice(skills.SkillsForPreset("full-gentleman"))},
		{Preset: "ecosystem-only", Skills: toStringSlice(skills.SkillsForPreset("ecosystem-only"))},
		{Preset: "minimal", Skills: toStringSlice(skills.SkillsForPreset("minimal"))},
	}
	presetsJSON, err := json.MarshalIndent(presets, "", "  ")
	if err != nil {
		t.Fatalf("MarshalIndent() error = %v", err)
	}
	presetsJSON = append(presetsJSON, '\n')

	tests := []struct {
		name    string
		path    string
		content []byte
	}{
		{name: "context7 server", path: "context7-server.json", content: mcp.DefaultContext7ServerJSON()},
		{name: "context7 overlay", path: "context7-overlay.json", content: mcp.DefaultContext7OverlayJSON()},
		{name: "skills presets", path: "skills-presets.json", content: presetsJSON},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assertGolden(t, tc.path, tc.content)
		})
	}
}

// ---------------------------------------------------------------------------
// Persona Injector golden tests
// ---------------------------------------------------------------------------

func TestGoldenPersona_Claude_Gentleman(t *testing.T) {
	home := t.TempDir()

	result, err := persona.Inject(home, claudeAdapter(), model.PersonaGentleman)
	if err != nil {
		t.Fatalf("persona.Inject(claude, gentleman) error = %v", err)
	}
	if !result.Changed {
		t.Fatalf("persona.Inject(claude, gentleman) changed = false")
	}

	claudeMD := readTestFile(t, filepath.Join(home, ".claude", "CLAUDE.md"))
	assertGolden(t, "persona-claude-gentleman.golden", claudeMD)

	outputStyle := readTestFile(t, filepath.Join(home, ".claude", "output-styles", "gentleman.md"))
	assertGolden(t, "persona-claude-gentleman-outputstyle.golden", outputStyle)

	settingsJSON := readTestFile(t, filepath.Join(home, ".claude", "settings.json"))
	assertGolden(t, "persona-claude-gentleman-settings.golden", settingsJSON)
}

func TestGoldenPersona_Claude_Neutral(t *testing.T) {
	home := t.TempDir()

	result, err := persona.Inject(home, claudeAdapter(), model.PersonaNeutral)
	if err != nil {
		t.Fatalf("persona.Inject(claude, neutral) error = %v", err)
	}
	if !result.Changed {
		t.Fatalf("persona.Inject(claude, neutral) changed = false")
	}

	claudeMD := readTestFile(t, filepath.Join(home, ".claude", "CLAUDE.md"))
	assertGolden(t, "persona-claude-neutral.golden", claudeMD)

	// Locks the reconciled Neutral output style (Decision 4) — no golden
	// existed for this file before the canonical-channel change.
	outputStyle := readTestFile(t, filepath.Join(home, ".claude", "output-styles", "neutral.md"))
	assertGolden(t, "persona-claude-neutral-outputstyle.golden", outputStyle)
}

func TestGoldenPersona_OpenCode_Gentleman(t *testing.T) {
	home := t.TempDir()

	result, err := persona.Inject(home, opencodeAdapter(), model.PersonaGentleman)
	if err != nil {
		t.Fatalf("persona.Inject(opencode, gentleman) error = %v", err)
	}
	if !result.Changed {
		t.Fatalf("persona.Inject(opencode, gentleman) changed = false")
	}

	agentsMD := readTestFile(t, filepath.Join(home, ".config", "opencode", "AGENTS.md"))
	assertGolden(t, "persona-opencode-gentleman.golden", agentsMD)
}

func TestGoldenPersona_OpenCode_Neutral(t *testing.T) {
	home := t.TempDir()

	result, err := persona.Inject(home, opencodeAdapter(), model.PersonaNeutral)
	if err != nil {
		t.Fatalf("persona.Inject(opencode, neutral) error = %v", err)
	}
	if !result.Changed {
		t.Fatalf("persona.Inject(opencode, neutral) changed = false")
	}

	agentsMD := readTestFile(t, filepath.Join(home, ".config", "opencode", "AGENTS.md"))
	assertGolden(t, "persona-opencode-neutral.golden", agentsMD)
}

func TestGoldenPersona_Claude_Custom(t *testing.T) {
	home := t.TempDir()

	result, err := persona.Inject(home, claudeAdapter(), model.PersonaCustom)
	if err != nil {
		t.Fatalf("persona.Inject(claude, custom) error = %v", err)
	}
	// Custom persona does nothing — no files written.
	if result.Changed {
		t.Fatalf("persona.Inject(claude, custom) changed = true, want false")
	}
	if len(result.Files) != 0 {
		t.Fatalf("persona.Inject(claude, custom) returned files %v, want none", result.Files)
	}
}

func TestGoldenPersona_OpenCode_Custom(t *testing.T) {
	home := t.TempDir()

	result, err := persona.Inject(home, opencodeAdapter(), model.PersonaCustom)
	if err != nil {
		t.Fatalf("persona.Inject(opencode, custom) error = %v", err)
	}
	// Custom persona does nothing — no files written.
	if result.Changed {
		t.Fatalf("persona.Inject(opencode, custom) changed = true, want false")
	}
	if len(result.Files) != 0 {
		t.Fatalf("persona.Inject(opencode, custom) returned files %v, want none", result.Files)
	}
}

// ---------------------------------------------------------------------------
// yiz-brain Injector golden tests
// ---------------------------------------------------------------------------

func TestGoldenBrain_Claude(t *testing.T) {
	home := t.TempDir()

	brain.SetLookPathForTest(t, "/opt/homebrew/bin/yiz-brain", "")

	// Pin the yiz-brain binary version above the Decision 1 floor (v1.4.0) so
	// this golden reflects the SLIM CLAUDE.md section — the MCP `instructions`
	// channel + SessionStart hook are the verified redundant channels for
	// Claude Code (design.md Decision 1). "1.18.0" matches the live evidence
	// cited in design.md.
	result, err := brain.InjectWithOptions(home, claudeAdapter(), brain.InjectOptions{})
	if err != nil {
		t.Fatalf("brain.InjectWithOptions(claude) error = %v", err)
	}
	if !result.Changed {
		t.Fatalf("brain.InjectWithOptions(claude) changed = false")
	}

	// Claude user MCP registry, the supported user-scope location.
	mcpJSON := readTestFile(t, claude.UserConfigPath(home))
	assertGolden(t, "brain-claude-mcp.golden", mcpJSON)

	// CLAUDE.md with brain-protocol section (slim, per Decision 1).
	claudeMD := readTestFile(t, filepath.Join(home, ".claude", "CLAUDE.md"))
	assertGolden(t, "brain-claude-claudemd.golden", claudeMD)
}

func TestGoldenBrain_OpenCode(t *testing.T) {
	home := t.TempDir()

	// Mock brainLookPath so the resolved command matches the golden file regardless
	// of whether yiz-brain is installed at /opt/homebrew/bin/yiz-brain on the current machine.
	brain.SetLookPathForTest(t, "/opt/homebrew/bin/yiz-brain", "")

	result, err := brain.Inject(home, opencodeAdapter())
	if err != nil {
		t.Fatalf("brain.Inject(opencode) error = %v", err)
	}
	if !result.Changed {
		t.Fatalf("brain.Inject(opencode) changed = false")
	}

	configJSON := readTestFile(t, filepath.Join(home, ".config", "opencode", "opencode.json"))
	assertGolden(t, "brain-opencode-settings.golden", configJSON)
}

// TestGoldenBrain_Codex captures the rendered Codex model_instructions_file
// and experimental_compact_prompt_file output after the canonical-asset
// consolidation (design.md Decision 3). These goldens catch the content
// growth from consolidating onto the canonical `full` text: the old
// codex/yiz-brain-instructions.md (6 "WHEN TO SAVE" bullets, no self-check line)
// is replaced by the fuller canonical text (12 "PROACTIVE SAVE TRIGGERS"
// bullets + a self-check line) concatenated with the unchanged PASSIVE
// CAPTURE section.
func TestGoldenBrain_Codex(t *testing.T) {
	home := t.TempDir()
	restore := codexagent.SetRuntimeVersionCommandForTest("codex-cli 0.144.0", nil)
	t.Cleanup(restore)

	brain.SetLookPathForTest(t, "/opt/homebrew/bin/yiz-brain", "")

	result, err := brain.Inject(home, codexAdapter())
	if err != nil {
		t.Fatalf("brain.Inject(codex) error = %v", err)
	}
	if !result.Changed {
		t.Fatalf("brain.Inject(codex) changed = false")
	}

	instructions := readTestFile(t, filepath.Join(home, ".codex", "yiz-brain-instructions.md"))
	assertGolden(t, "brain-codex-instructions.golden", instructions)

	compactPrompt := readTestFile(t, filepath.Join(home, ".codex", "yiz-brain-compact-prompt.md"))
	assertGolden(t, "brain-codex-compact-prompt.golden", compactPrompt)
}

// ---------------------------------------------------------------------------
// Skills Injector golden tests
// ---------------------------------------------------------------------------

func TestGoldenSkills_Claude(t *testing.T) {
	home := t.TempDir()

	skillIDs := []model.SkillID{model.SkillGoTesting, model.SkillCreator}
	result, err := skills.Inject(home, claudeAdapter(), skillIDs)
	if err != nil {
		t.Fatalf("skills.Inject(claude) error = %v", err)
	}
	if !result.Changed {
		t.Fatalf("skills.Inject(claude) changed = false")
	}

	goTestingSkill := readTestFile(t, filepath.Join(home, ".claude", "skills", "go-testing", "SKILL.md"))
	assertGolden(t, "skills-claude-go-testing.golden", goTestingSkill)

	skillCreator := readTestFile(t, filepath.Join(home, ".claude", "skills", "skill-creator", "SKILL.md"))
	assertGolden(t, "skills-claude-skill-creator.golden", skillCreator)
}

func TestGoldenSkills_OpenCode(t *testing.T) {
	home := t.TempDir()

	skillIDs := []model.SkillID{model.SkillGoTesting, model.SkillCreator}
	result, err := skills.Inject(home, opencodeAdapter(), skillIDs)
	if err != nil {
		t.Fatalf("skills.Inject(opencode) error = %v", err)
	}
	if !result.Changed {
		t.Fatalf("skills.Inject(opencode) changed = false")
	}

	goTestingSkill := readTestFile(t, filepath.Join(home, ".config", "opencode", "skills", "go-testing", "SKILL.md"))
	assertGolden(t, "skills-opencode-go-testing.golden", goTestingSkill)

	skillCreator := readTestFile(t, filepath.Join(home, ".config", "opencode", "skills", "skill-creator", "SKILL.md"))
	assertGolden(t, "skills-opencode-skill-creator.golden", skillCreator)
}

// ---------------------------------------------------------------------------
// Combined injection golden test (multiple components writing to same CLAUDE.md)
// ---------------------------------------------------------------------------

func TestGoldenCombined_Claude(t *testing.T) {
	home := t.TempDir()

	brain.SetLookPathForTest(t, "/opt/homebrew/bin/yiz-brain", "")

	// Combine retained persona and yiz-brain sections in CLAUDE.md.
	if _, err := persona.Inject(home, claudeAdapter(), model.PersonaGentleman); err != nil {
		t.Fatalf("persona.Inject error = %v", err)
	}
	// Pin the yiz-brain version above the Decision 1 floor so the combined
	// CLAUDE.md reflects the slim brain-protocol section, matching
	// TestGoldenBrain_Claude above.
	if _, err := brain.InjectWithOptions(home, claudeAdapter(), brain.InjectOptions{}); err != nil {
		t.Fatalf("brain.InjectWithOptions error = %v", err)
	}

	claudeMD := readTestFile(t, filepath.Join(home, ".claude", "CLAUDE.md"))
	assertGolden(t, "combined-claude-claudemd.golden", claudeMD)
}

// ---------------------------------------------------------------------------
// Antigravity golden tests
// ---------------------------------------------------------------------------

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func goldenDir(t *testing.T) string {
	t.Helper()
	return filepath.Join("..", "..", "testdata", "golden")
}

func toStringSlice(ids []model.SkillID) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = string(id)
	}
	return out
}

func readTestFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile(%q) error = %v", path, err)
	}
	return data
}

func assertGolden(t *testing.T, name string, actual []byte) {
	t.Helper()
	goldenPath := filepath.Join(goldenDir(t), name)

	if *update {
		if err := os.MkdirAll(filepath.Dir(goldenPath), 0o755); err != nil {
			t.Fatalf("MkdirAll for golden dir: %v", err)
		}
		if err := os.WriteFile(goldenPath, actual, 0o644); err != nil {
			t.Fatalf("WriteFile(%q) error = %v", goldenPath, err)
		}
		t.Logf("updated golden file: %s", goldenPath)
		return
	}

	expected, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatalf("ReadFile(%q) error = %v\n\nRun with -update to generate golden files:\n  go test ./internal/components/ -run %s -update", goldenPath, err, t.Name())
	}

	if string(actual) != string(expected) {
		// Show first difference for easier debugging.
		diffIdx := firstDiffIndex(string(expected), string(actual))
		context := 80
		start := diffIdx - context
		if start < 0 {
			start = 0
		}

		t.Fatalf("golden mismatch for %s (first diff at byte %d)\n\nexpected[%d:%d]:\n%s\n\nactual[%d:%d]:\n%s\n\nRun with -update to regenerate:\n  go test ./internal/components/ -run %s -update",
			name, diffIdx,
			start, min(diffIdx+context, len(string(expected))), string(expected)[start:min(diffIdx+context, len(string(expected)))],
			start, min(diffIdx+context, len(string(actual))), string(actual)[start:min(diffIdx+context, len(string(actual)))],
			t.Name(),
		)
	}
}

func firstDiffIndex(a, b string) int {
	maxLen := len(a)
	if len(b) < maxLen {
		maxLen = len(b)
	}
	for i := 0; i < maxLen; i++ {
		if a[i] != b[i] {
			return i
		}
	}
	if len(a) != len(b) {
		return maxLen
	}
	return -1
}
