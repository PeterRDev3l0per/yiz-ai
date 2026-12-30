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

// orchestratorAsset selects the embedded orchestrator for one runtime.
func orchestratorAsset(agent model.AgentID) string {
	switch agent {
	case model.AgentClaudeCode:
		return "claude/orchestrator.md"
	case model.AgentGeminiCLI:
		return "gemini/orchestrator.md"
	case model.AgentCodex:
		return "codex/orchestrator.md"
	case model.AgentOpenCode:
		return "opencode/orchestrator.md"
	default:
		return ""
	}
}

// RenderOrchestrator composes the orchestrator instructions one runtime
// installs: its asset with the shared ODD sections expanded and no template
// tokens.
func RenderOrchestrator(agent model.AgentID) (string, error) {
	return renderOrchestrator(agent, false)
}

// renderOrchestrator is the single render path. annotate keeps the shared
// module fragment markers for the internal core/module construction; the
// public render always strips those exact marker lines.
func renderOrchestrator(agent model.AgentID, annotate bool) (string, error) {
	if _, err := capabilitymanifest.ForAgent(agent); err != nil {
		return "", fmt.Errorf("render orchestrator for %q: %w", agent, err)
	}

	path := orchestratorAsset(agent)
	content, err := assets.Read(path)
	if err != nil {
		return "", fmt.Errorf("render orchestrator for %q: %w", agent, err)
	}

	content, err = expandSharedOrchestratorSections(content, annotate && agent != model.AgentClaudeCode)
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
