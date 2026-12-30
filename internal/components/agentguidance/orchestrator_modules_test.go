package agentguidance

import (
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/assets"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// #5256 T2a proves only the lossless construction of a Claude core plus
// on-demand modules. Separate tests cover installation; nothing here
// proves that a model reads a module when its pointer fires.

const testModuleDir = "~/.claude/gentle-ai/orchestrator"

// earlierClaudeModules stands for what an earlier release installed for Claude.
var earlierClaudeModules = []orchestratorModule{
	{name: "verification", file: orchestratorModuleFile("verification"), content: "# Earlier verification module\n"},
}

// buildClaudeTestModules is the current Claude core beside the modules an
// earlier release installed, which the current build no longer produces.
func buildClaudeTestModules(t *testing.T) orchestratorModuleBundle {
	t.Helper()
	bundle := buildTestModules(t, model.AgentClaudeCode)
	bundle.modules = earlierClaudeModules
	return bundle
}

func buildTestModules(t *testing.T, agent model.AgentID) orchestratorModuleBundle {
	t.Helper()
	bundle, err := buildOrchestratorModules(agent, testModuleDir)
	if err != nil {
		t.Fatalf("buildOrchestratorModules(%s) error = %v", agent, err)
	}
	return bundle
}

func TestClaudeBuildsNoModuleAndKeepsTheFullRender(t *testing.T) {
	bundle := buildTestModules(t, model.AgentClaudeCode)
	public, err := RenderOrchestrator(model.AgentClaudeCode, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(bundle.modules) != 0 || len(bundle.fragments) != 0 || bundle.core != public {
		t.Fatalf("Claude bundle = %d modules, %d fragments, %d-byte core; want only the %d-byte public render",
			len(bundle.modules), len(bundle.fragments), len(bundle.core), len(public))
	}
}

// The production render splits and rebuilds without losing a byte.
func TestOrchestratorModulesRebuildProductionRender(t *testing.T) {
	for _, agent := range []model.AgentID{model.AgentClaudeCode, model.AgentCodex} {
		bundle, err := buildOrchestratorModules(agent, testModuleDir)
		if err != nil {
			t.Fatal(err)
		}
		public, err := RenderOrchestrator(agent, "")
		if err != nil {
			t.Fatal(err)
		}
		if got, err := bundle.reconstruct(); err != nil || got != public {
			t.Errorf("%s: core plus modules rebuild %d bytes, %v; want the %d-byte public render", agent, len(got), err, len(public))
		}
	}
}

func TestOrchestratorModulesCarryCanonicalBodies(t *testing.T) {
	bundle := buildTestModules(t, model.AgentCodex)
	modules := map[string]orchestratorModule{}
	for _, module := range bundle.modules {
		modules[module.name] = module
	}
	for _, fragment := range bundle.fragments {
		module := modules[fragment.module]
		if module.file != "orchestrator-"+fragment.module+".md" {
			t.Errorf("%s module file = %q", fragment.id, module.file)
		}
		if strings.Count(module.content, fragment.body) != 1 {
			t.Errorf("%s body appears %d times in %s, want 1", fragment.id, strings.Count(module.content, fragment.body), module.file)
		}
	}
	writer := modules["writer"].content
	if !strings.HasPrefix(writer, "# Gentle AI Orchestrator — Writer Module\n") {
		t.Errorf("writer module heading = %q", strings.SplitN(writer, "\n", 2)[0])
	}
	for _, module := range bundle.modules {
		if strings.Contains(module.content, orchestratorFragmentMarkerToken) || strings.Contains(module.content, "{{GENTLE_AI_") {
			t.Errorf("%s carries a marker or template token", module.file)
		}
	}
}

// gentle-ai#6067 (GS-03): every writer launch carries its edit surfaces and a
// rejected launch is never repeated unchanged; the two sentences Gentle Shell
// removed as redundant stay out. Claude keeps this text in its core.
func TestWriterModuleCarriesEditSurfacesOnEveryLaunch(t *testing.T) {
	writer := buildClaudeTestModules(t).core
	for _, want := range []string{
		"Every new writer launch carries the section (a continuation inherits it); after a rejected launch, repair what the rejection names once, never relaunch the same prompt unchanged.",
		"A bounded writer refuses to write outside the exact allowed edit surfaces and stops for interaction when they are missing. The parent owns that input.",
		"If the surface genuinely cannot be derived, do not launch the writer, and do not ask the human to author paths.",
		"present that enumerated list as an approve/decline choice under the Lossless Blocking Prompts rules.",
		"Adjudicate a writer's edit-surface request yourself first",
	} {
		if !strings.Contains(writer, want) {
			t.Errorf("writer module is missing %q", want)
		}
	}
	for _, removed := range []string{
		"Deriving it is part of planning the delegation",
		"is never a valid escalation",
	} {
		if strings.Contains(writer, removed) {
			t.Errorf("writer module still carries %q", removed)
		}
	}
}

func TestOrchestratorModuleCoreKeepsAuthorityAndSafety(t *testing.T) {
	core := buildClaudeTestModules(t).core
	for _, required := range []string{
		"### Identity Contract", "### Lossless Blocking Prompts (MANDATORY)",
		"When delegating, forward this contract",
		"#### Delegation Triggers", "#### Delegated Verification Gate (MANDATORY)", // S9 C4 renamed the heading
		"#### Native Checking Contract",
		"#### 1. Inline Direct", "Inline evidence uses one parallel batch", "#### 2. Simple Delegation",
		"### Allowed edit surfaces (MANDATORY)", "### Delivery strategy",
		"### Safety", "Ask before destructive git operations", "### Skill Registry Protocol",
		"Before launching a bounded writer through", "Discovery order:", "The parent resolves skills once per session",
	} {
		if strings.Count(core, required) != 1 {
			t.Errorf("core carries %q %d times, want 1", required, strings.Count(core, required))
		}
	}
}

// Until a model is proved to read a module when its pointer fires, policy
// that decides prelaunch verification and handoff,
// mandatory delegation and incident handling must stay always loaded. The
// canonical bodies are compared whole, so no part of them can move behind a
// pointer; the clauses only prove that the derived bodies still carry them.
func TestOrchestratorModuleCoreKeepsCriticalPolicy(t *testing.T) {
	bundle := buildTestModules(t, model.AgentCodex)
	shared, err := assets.Read(sharedOrchestratorSectionsAsset)
	if err != nil {
		t.Fatal(err)
	}
	routing := sharedOrchestratorSection(shared, "Orchestrator Routing and Delivery")
	start := strings.Index(routing, "#### 2. Simple Delegation")
	end := strings.Index(routing, "Allowed edit surfaces (MANDATORY)")
	if start < 0 || end <= start {
		t.Fatal("canonical Simple Delegation block is not bounded by Allowed edit surfaces")
	}
	end = strings.LastIndex(routing[:end], "\n") + 1

	for _, tc := range []struct {
		name, body string
		clauses    []string
	}{
		{"Delegated Verification Gate", sharedOrchestratorSection(shared, "Delegated Verification Gate (MANDATORY)"), []string{
			"**Passive**", "**Verify handoff**", "The writer receives `## Verification`",
		}},
		{"Simple Delegation", strings.TrimSpace(routing[start:end]), []string{
			"The delegation trigger stays mandatory", "requires one read-only explorer", "parent-context backstop",
			"After tooling/worktree incident:",
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, clause := range tc.clauses {
				if !strings.Contains(tc.body, clause) {
					t.Fatalf("canonical body no longer carries %q", clause)
				}
			}
			if got := strings.Count(bundle.core, tc.body); got != 1 {
				t.Errorf("core carries the whole canonical body %d times, want 1", got)
			}
			for _, block := range strings.Split(tc.body, "\n\n") {
				for _, module := range bundle.modules {
					if strings.Contains(module.content, block) {
						t.Errorf("%s carries core block %q", module.file, strings.SplitN(block, "\n", 2)[0])
					}
				}
			}
		})
	}
}

func TestBuildOrchestratorModulesAcceptsNativeAbsoluteBinding(t *testing.T) {
	dir := filepath.Join(t.TempDir(), ".claude", "gentle-ai", "orchestrator")
	bundle, err := buildOrchestratorModules(model.AgentClaudeCode, dir)
	if err != nil {
		t.Fatalf("buildOrchestratorModules(native absolute path) error = %v", err)
	}
	for _, fragment := range bundle.fragments {
		want := "read `" + filepath.Join(dir, orchestratorModuleFile(fragment.module)) + "`"
		if !strings.Contains(fragment.pointer, want) {
			t.Errorf("pointer = %q, want reference %q", fragment.pointer, want)
		}
	}
}

func TestBuildOrchestratorModulesRejectsUnsupportedBindings(t *testing.T) {
	for _, tc := range []struct {
		name  string
		agent model.AgentID
		dir   string
		want  error
	}{
		{"pi runtime", model.AgentPi, testModuleDir, errOrchestratorModulesUnsupported},
		{"empty binding", model.AgentClaudeCode, "", errInvalidOrchestratorModuleDir},
		{"blank binding", model.AgentClaudeCode, "   ", errInvalidOrchestratorModuleDir},
		{"project-relative binding", model.AgentClaudeCode, ".claude/gentle-ai/orchestrator", errInvalidOrchestratorModuleDir},
		{"dot-relative binding", model.AgentClaudeCode, "./orchestrator", errInvalidOrchestratorModuleDir},
		{"drive-relative binding", model.AgentClaudeCode, `C:orchestrator`, errInvalidOrchestratorModuleDir},
		{"root-relative Windows binding", model.AgentClaudeCode, `\.claude\gentle-ai\orchestrator`, errInvalidOrchestratorModuleDir},
		{"padded Windows binding", model.AgentClaudeCode, ` C:\home\.claude\gentle-ai\orchestrator`, errInvalidOrchestratorModuleDir},
		{"backtick Windows binding", model.AgentClaudeCode, "C:\\home\\.claude\\`orchestrator`", errInvalidOrchestratorModuleDir},
		{"current-volume binding", model.AgentClaudeCode, `\orchestrator`, errInvalidOrchestratorModuleDir},
		{"import binding", model.AgentClaudeCode, "@~/.claude/gentle-ai/orchestrator", errInvalidOrchestratorModuleDir},
		{"multiline binding", model.AgentClaudeCode, "~/.claude\n/orchestrator", errInvalidOrchestratorModuleDir},
		{"backtick binding", model.AgentClaudeCode, "~/.claude/`x`", errInvalidOrchestratorModuleDir},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bundle, err := buildOrchestratorModules(tc.agent, tc.dir)
			if !errors.Is(err, tc.want) {
				t.Fatalf("error = %v, want %v", err, tc.want)
			}
			if !reflect.DeepEqual(bundle, orchestratorModuleBundle{}) {
				t.Fatal("rejected binding returned a partial bundle")
			}
		})
	}
}

// The marker grammar cases live in TestDecodeOrchestratorFragmentsFailsClosed;
// this test covers module assembly and that decoder errors propagate whole.
func TestSplitOrchestratorModulesFailsClosed(t *testing.T) {
	fragment, valid := markedTestFragment, testFragmentDoc
	specs := []orchestratorFragmentSpec{
		{id: "delegation.a", title: "A", reason: "a fires"},
		{id: "skills.c", title: "C", reason: "c fires"},
		{id: "delegation.b", title: "B", reason: "b fires"},
	}

	t.Run("valid", func(t *testing.T) {
		bundle, err := splitOrchestratorModules(valid, specs, testModuleDir)
		if err != nil {
			t.Fatalf("split error = %v", err)
		}
		pointer := func(module, title, reason string) string {
			return "On demand: when " + reason + ", read `" + testModuleDir + "/orchestrator-" + module + ".md`, section \"" + title + "\".\n"
		}
		wantCore := "# Core\n\n" + pointer("delegation", "A", "a fires") + "\nmid\n\n" + pointer("skills", "C", "c fires") +
			"\n" + pointer("delegation", "B", "b fires") + "\ntail\n"
		if bundle.core != wantCore {
			t.Fatalf("core = %q, want %q", bundle.core, wantCore)
		}
		wantModules := []orchestratorModule{
			{name: "delegation", file: "orchestrator-delegation.md", content: "# Gentle AI Orchestrator — Delegation Module\n\n" +
				orchestratorModuleIntro + "\n## A\n\nA body\n\n## B\n\nB body\n\n```text\ncode\n```\n"},
			{name: "skills", file: "orchestrator-skills.md", content: "# Gentle AI Orchestrator — Skills Module\n\n" +
				orchestratorModuleIntro + "\n## C\n\nC body\n"},
		}
		if !reflect.DeepEqual(bundle.modules, wantModules) {
			t.Fatalf("modules = %#v, want %#v", bundle.modules, wantModules)
		}
		got, err := bundle.reconstruct()
		if err != nil || got != stripOrchestratorFragmentMarkers(valid) || strings.Contains(got, orchestratorFragmentMarkerToken) {
			t.Fatalf("reconstruct() = %q, %v", got, err)
		}
	})

	for _, tc := range []struct {
		name, doc, want string
		specs           []orchestratorFragmentSpec
	}{
		{name: "decoder rejects a duplicate fragment", doc: valid + fragment("delegation.a", "again\n"), want: "duplicate"},
		{name: "decoder rejects a missing fragment", doc: "# Core\n" + fragment("delegation.a", "A\n") + fragment("delegation.b", "B\n"), want: "missing"},
		{name: "unresolved placeholder", doc: valid + "{{GENTLE_AI_ODD_SECTION:X}}\n", want: "unresolved"},
		{name: "unknown module", doc: valid, specs: append(append([]orchestratorFragmentSpec{}, specs...), orchestratorFragmentSpec{id: "bogus.x", title: "X", reason: "x"}), want: "unknown module"},
		{name: "duplicate spec", doc: valid, specs: append(append([]orchestratorFragmentSpec{}, specs...), specs[0]), want: "duplicate or incomplete"},
		{name: "spec without reason", doc: valid, specs: []orchestratorFragmentSpec{specs[0], specs[1], {id: "delegation.b", title: "B"}}, want: "duplicate or incomplete"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			use := specs
			if tc.specs != nil {
				use = tc.specs
			}
			bundle, err := splitOrchestratorModules(tc.doc, use, testModuleDir)
			if !errors.Is(err, errInvalidOrchestratorFragments) || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want %v containing %q", err, errInvalidOrchestratorFragments, tc.want)
			}
			if !reflect.DeepEqual(bundle, orchestratorModuleBundle{}) {
				t.Fatal("rejected fragments returned a partial bundle")
			}
		})
	}
}

// reconstruct is the test oracle that puts every fragment body back in place of its pointer, which
// yields the public monolithic render the bundle was split from.
func (b orchestratorModuleBundle) reconstruct() (string, error) {
	var out strings.Builder
	cursor := 0
	for _, fragment := range b.fragments {
		if fragment.offset < cursor || fragment.offset > len(b.core) || !strings.HasPrefix(b.core[fragment.offset:], fragment.pointer) {
			return "", fmt.Errorf("%w: fragment %q pointer is not at offset %d", errInvalidOrchestratorFragments, fragment.id, fragment.offset)
		}
		out.WriteString(b.core[cursor:fragment.offset])
		out.WriteString(fragment.body)
		cursor = fragment.offset + len(fragment.pointer)
	}
	out.WriteString(b.core[cursor:])
	return out.String(), nil
}

// gentle-ai#5682 follow-up: the ODD gate summarizes the high-risk list, and a
// literal reader must not find a broader item 1 there than in the routing list.
func TestOrchestratorODDGateKeepsItemOneRebuildCondition(t *testing.T) {
	shared, err := assets.Read(sharedOrchestratorSectionsAsset)
	if err != nil {
		t.Fatal(err)
	}
	gate := sharedOrchestratorSection(shared, "Delegated Verification Gate (MANDATORY)")
	if gate == "" {
		t.Fatal("Delegated Verification Gate section is missing")
	}
	if want := "changing or deleting existing stored data that cannot be rebuilt"; !strings.Contains(gate, want) {
		t.Fatalf("gate high-risk summary is missing %q", want)
	}
	if old := "changing or deleting existing stored data or other irreversible effects"; strings.Contains(gate, old) {
		t.Fatalf("ODD gate keeps the broader summary %q", old)
	}
}
