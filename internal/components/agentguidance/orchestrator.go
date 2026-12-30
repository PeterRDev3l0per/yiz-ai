package agentguidance

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents/capabilitymanifest"
	"github.com/gentleman-programming/gentle-ai/v5/internal/assets"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/filemerge"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// OrchestratorSectionID is the managed marker section that owns the
// orchestrator instructions (coordinator role, lossless blocking prompts,
// and delegation and verification gates).
//
// The ODD protocol itself is owned by the routing section: every orchestrator
// asset points at `## Implementation Routing` instead of restating it, so the
// two sections together carry the protocol exactly once.
const OrchestratorSectionID = "orchestrator"

// legacyOrchestratorSectionID is the marker v3.7.0 installed the same
// orchestrator under, when the retired SDD component owned it. Upgrades convert
// that block in place so a prompt never carries two orchestrators.
const legacyOrchestratorSectionID = "sdd-orchestrator"

const (
	sharedOrchestratorSectionsAsset = "skills/_shared/odd-orchestrator-sections.md"
)

// sharedOrchestratorSectionPlaceholder matches one {{GENTLE_AI_ODD_SECTION:<name>}}.
var sharedOrchestratorSectionPlaceholder = regexp.MustCompile(`\{\{GENTLE_AI_ODD_SECTION:([^}]*)\}\}`)

// orchestratorAsset selects the embedded orchestrator for one runtime. It
// mirrors the v3.7.0 selection exactly: runtime-specific assets win, Kilo shares
// the OpenCode asset, and every other runtime receives the generic asset.
func orchestratorAsset(agent model.AgentID) string {
	switch agent {
	case model.AgentClaudeCode:
		return "claude/orchestrator.md"
	case model.AgentGeminiCLI:
		return "gemini/orchestrator.md"
	case model.AgentCodex:
		return "codex/orchestrator.md"
	case model.AgentAntigravity:
		return "antigravity/orchestrator.md"
	case model.AgentWindsurf:
		return "windsurf/orchestrator.md"
	case model.AgentCursor:
		return "cursor/orchestrator.md"
	case model.AgentKimi:
		return "kimi/orchestrator.md"
	case model.AgentQwenCode:
		return "qwen/orchestrator.md"
	case model.AgentKiroIDE:
		return "kiro/orchestrator.md"
	case model.AgentHermes:
		return "hermes/orchestrator.md"
	case model.AgentOpenCode, model.AgentKilocode:
		return "opencode/orchestrator.md"
	default:
		return "generic/orchestrator.md"
	}
}

// selectGenericOrchestrator selects instruction text, never an execution model.
// Validate both shipped sections before replacing either so malformed assets
// fail closed rather than silently losing common surrounding content.
func selectGenericOrchestrator(content, capability string) (string, error) {
	selected := "capable"
	if capability == "small" {
		selected = "small"
	}
	type section struct {
		start, end int
		body, name string
	}
	var sections []section
	for _, name := range []string{"capable", "small"} {
		open := "<!-- section:model-" + name + " -->"
		close := "<!-- /section:model-" + name + " -->"
		start, end := strings.Index(content, open), strings.Index(content, close)
		if strings.Count(content, open) != 1 || strings.Count(content, close) != 1 || end < start+len(open) {
			return "", fmt.Errorf("invalid generic orchestrator model-%s section", name)
		}
		sections = append(sections, section{start, end + len(close), content[start+len(open) : end], name})
	}
	if sections[0].end > sections[1].start {
		return "", fmt.Errorf("generic orchestrator model sections overlap or are out of order")
	}
	for i := len(sections) - 1; i >= 0; i-- {
		s := sections[i]
		body := ""
		if s.name == selected {
			body = s.body
		}
		content = content[:s.start] + body + content[s.end:]
	}
	return content, nil
}

// RenderOrchestrator composes the orchestrator instructions one runtime
// installs: its asset with the shared ODD sections expanded and no template
// tokens. capability selects the generic instruction variant: "small" selects
// the small-model text and any other value, including empty, selects capable.
//
// Pi is rejected: its prompt is owned by the Gentle Shell package.
func RenderOrchestrator(agent model.AgentID, capability string) (string, error) {
	return renderOrchestrator(agent, capability, false)
}

// renderOrchestrator is the single render path. annotate keeps the shared
// module fragment markers for the internal core/module construction; the
// public render always strips those exact marker lines.
func renderOrchestrator(agent model.AgentID, capability string, annotate bool) (string, error) {
	if agent == model.AgentPi {
		return "", fmt.Errorf("render orchestrator for %q: the Pi prompt is owned by Gentle Shell", agent)
	}
	if _, err := capabilitymanifest.ForAgent(agent); err != nil {
		return "", fmt.Errorf("render orchestrator for %q: %w", agent, err)
	}

	path := orchestratorAsset(agent)
	content, err := assets.Read(path)
	if err != nil {
		return "", fmt.Errorf("render orchestrator for %q: %w", agent, err)
	}

	if path == "generic/orchestrator.md" {
		content, err = selectGenericOrchestrator(content, capability)
		if err != nil {
			return "", fmt.Errorf("render orchestrator for %q: %w", agent, err)
		}
	}

	content, err = expandSharedOrchestratorSections(content, annotate && agent != model.AgentClaudeCode)
	if err != nil {
		return "", fmt.Errorf("render orchestrator for %q: %w", agent, err)
	}

	content, err = replaceKiloNativeDelegationRoute(content, agent)
	if err != nil {
		return "", fmt.Errorf("render orchestrator for %q: %w", agent, err)
	}

	if strings.Contains(content, "{{GENTLE_AI_") {
		return "", fmt.Errorf("render orchestrator for %q: unresolved template placeholder in %s", agent, path)
	}
	if !annotate && strings.Contains(content, orchestratorFragmentMarkerToken) {
		return "", fmt.Errorf("render orchestrator for %q: malformed module fragment marker survived the render", agent)
	}
	return strings.TrimSpace(content) + "\n", nil
}

// expandSharedOrchestratorSections resolves every shared-section placeholder in
// one pass. A canonical body is literal text, so a placeholder inside one is not
// a nested reference. An unknown section fails rather than shipping a prompt
// with a literal template token in it. annotate keeps the module fragment
// markers inside the canonical bodies.
func expandSharedOrchestratorSections(content string, annotate bool) (string, error) {
	shared, err := assets.Read(sharedOrchestratorSectionsAsset)
	if err != nil {
		return "", err
	}
	var missing []string
	expanded := sharedOrchestratorSectionPlaceholder.ReplaceAllStringFunc(content, func(match string) string {
		name := sharedOrchestratorSectionPlaceholder.FindStringSubmatch(match)[1]
		section := sharedOrchestratorSection
		if annotate {
			section = annotatedSharedOrchestratorSection
		}
		body := section(shared, name)
		if body == "" {
			missing = append(missing, name)
			return match
		}
		return body
	})
	if len(missing) > 0 {
		return "", fmt.Errorf("shared orchestrator sections %q have no canonical body", missing)
	}
	return expanded, nil
}

// sharedOrchestratorSection returns a canonical body without its module
// fragment marker lines, byte for byte the body before the markers existed.
func sharedOrchestratorSection(shared, name string) string {
	return strings.TrimSpace(stripOrchestratorFragmentMarkers(rawSharedOrchestratorSection(shared, name)))
}

func annotatedSharedOrchestratorSection(shared, name string) string {
	return strings.TrimSpace(rawSharedOrchestratorSection(shared, name))
}

func rawSharedOrchestratorSection(shared, name string) string {
	open := "<!-- odd-orchestrator-section:" + name + ":start -->"
	closing := "<!-- odd-orchestrator-section:" + name + ":end -->"
	start := strings.Index(shared, open)
	end := strings.Index(shared, closing)
	if start < 0 || end < start {
		return ""
	}
	return shared[start+len(open) : end]
}

const openCodeInstalledAgentRoute = "Route read-only mapping to the installed `gentle-ai-explore` agent, implementation or command execution to the installed `gentle-ai-worker` agent, and read-only technical verification to the installed `gentle-ai-verify` agent."

const kiloNativeDelegationRoute = "Use Kilo's native subagent delegation for delegated-direct work. Summarize any needed handoff explicitly."

// replaceKiloNativeDelegationRoute routes Kilo's delegated-direct work to its
// native subagents: Kilo shares the OpenCode asset but never installs the
// gentle-ai-* agents that asset names (#5254).
func replaceKiloNativeDelegationRoute(content string, agent model.AgentID) (string, error) {
	if agent != model.AgentKilocode {
		return content, nil
	}
	if count := strings.Count(content, openCodeInstalledAgentRoute); count != 1 {
		return "", fmt.Errorf("OpenCode installed-agent route clause count = %d, want 1", count)
	}
	return strings.Replace(content, openCodeInstalledAgentRoute, kiloNativeDelegationRoute, 1), nil
}

// injectOrchestratorSection merges the orchestrator block into existing
// guidance, keeping the v3.7.0 layout: the orchestrator sits ahead of the
// routing block it points to, and a legacy SDD-owned block is converted where
// it stands. Content outside managed markers is never touched.
func injectOrchestratorSection(existing, orchestrator string) string {
	existing = migrateLegacyOrchestratorSection(existing)

	open := managedOpenMarker(OrchestratorSectionID)
	if strings.Contains(existing, open) {
		return filemerge.InjectMarkdownSection(existing, OrchestratorSectionID, orchestrator)
	}

	routing := lineStartIndex(existing, managedOpenMarker(RoutingSectionID))
	if routing < 0 {
		return filemerge.InjectMarkdownSection(existing, OrchestratorSectionID, orchestrator)
	}
	block := open + "\n" + strings.TrimRight(orchestrator, "\n") + "\n" + managedCloseMarker(OrchestratorSectionID) + "\n\n"
	return existing[:routing] + block + existing[routing:]
}

// migrateLegacyOrchestratorSection renames the first well-formed v3.7.0
// sdd-orchestrator block to the current marker so the fresh orchestrator is
// injected in its place, then drops every remaining legacy copy.
func migrateLegacyOrchestratorSection(existing string) string {
	legacyOpen := managedOpenMarker(legacyOrchestratorSectionID)
	legacyClose := managedCloseMarker(legacyOrchestratorSectionID)
	if !strings.Contains(existing, legacyOpen) && !strings.Contains(existing, legacyClose) {
		return existing
	}

	if !strings.Contains(existing, managedOpenMarker(OrchestratorSectionID)) {
		openIdx := strings.Index(existing, legacyOpen)
		closeIdx := strings.Index(existing, legacyClose)
		if openIdx >= 0 && closeIdx > openIdx {
			existing = existing[:openIdx] + managedOpenMarker(OrchestratorSectionID) +
				existing[openIdx+len(legacyOpen):closeIdx] + managedCloseMarker(OrchestratorSectionID) +
				existing[closeIdx+len(legacyClose):]
		}
	}
	return filemerge.InjectMarkdownSection(existing, legacyOrchestratorSectionID, "")
}

func managedOpenMarker(sectionID string) string  { return "<!-- gentle-ai:" + sectionID + " -->" }
func managedCloseMarker(sectionID string) string { return "<!-- /gentle-ai:" + sectionID + " -->" }

// lineStartIndex returns the first index of needle that starts a line.
func lineStartIndex(content, needle string) int {
	offset := 0
	for {
		idx := strings.Index(content[offset:], needle)
		if idx < 0 {
			return -1
		}
		abs := offset + idx
		if abs == 0 || content[abs-1] == '\n' {
			return abs
		}
		offset = abs + 1
	}
}
