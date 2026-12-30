package cli

import (
	"fmt"
	"io"
	"os"
	"slices"
	"sort"
	"strings"

	"github.com/PeterRDev3l0per/yiz-ai/internal/catalog"
	"github.com/PeterRDev3l0per/yiz-ai/internal/model"
	"github.com/PeterRDev3l0per/yiz-ai/internal/system"
)

type InstallInput struct {
	Selection model.Selection
	Scope     InstallScope
	DryRun    bool

	// ClaudeOrchestratorModules opts a global install that selects Claude into
	// the user-global module pilot (#5256).
	ClaudeOrchestratorModules bool
}

func NormalizeInstallFlags(flags InstallFlags, detection system.DetectionResult) (InstallInput, error) {
	selection := model.Selection{}

	agents := defaultAgentsFromDetection(detection)
	if len(flags.Agents) > 0 {
		parsed, err := asAgentIDs(flags.Agents)
		if err != nil {
			return InstallInput{}, err
		}
		agents = parsed
	}
	selection.Agents = unique(agents)

	persona, personaRemapped, err := normalizePersona(flags.Persona)
	if err != nil {
		return InstallInput{}, err
	}
	if personaRemapped {
		fmt.Fprintln(personaNoticeWriter, personaAliasRemapNotice)
	}
	selection.Persona = persona

	preset, err := normalizePreset(flags.Preset)
	if err != nil {
		return InstallInput{}, err
	}
	selection.Preset = preset

	components, err := normalizeComponents(flags.Components, selection.Preset, selection.Persona)
	if err != nil {
		return InstallInput{}, err
	}
	selection.Components = components

	skills, err := normalizeSkills(flags.Skills)
	if err != nil {
		return InstallInput{}, err
	}
	selection.Skills = skills

	sddMode, err := normalizeSDDMode(flags.SDDMode)
	if err != nil {
		return InstallInput{}, err
	}
	selection.SDDMode = sddMode

	scope, err := ResolveInstallScope(flags.Scope)
	if err != nil {
		return InstallInput{}, err
	}
	// Rejected here, before the runtime is created or anything is written.
	if flags.ClaudeOrchestratorModules {
		hasClaude := containsAgent(selection.Agents, model.AgentClaudeCode)
		if scope != ScopeGlobal || !hasClaude {
			// --agent selects installation targets here, not the runtime calling
			// review. Preserve the caller's selection in the corrected command.
			agentNames := make([]string, 0, len(selection.Agents)+1)
			for _, agent := range selection.Agents {
				agentNames = append(agentNames, string(agent))
			}
			if !hasClaude {
				agentNames = append(agentNames, string(model.AgentClaudeCode))
			}
			agents := strings.Join(agentNames, ",")
			if scope != ScopeGlobal {
				return InstallInput{}, fmt.Errorf("--claude-orchestrator-modules requiere --scope global, se recibió %q; vuelve a ejecutar yiz-ai install --agent %s --scope global --claude-orchestrator-modules", scope, agents)
			}
			return InstallInput{}, fmt.Errorf("--claude-orchestrator-modules requiere el agente claude-code en la selección; vuelve a ejecutar yiz-ai install --agent %s --scope global --claude-orchestrator-modules", agents)
		}
	}

	return InstallInput{Selection: selection, Scope: scope, DryRun: flags.DryRun, ClaudeOrchestratorModules: flags.ClaudeOrchestratorModules}, nil
}

// validateInstallModifierConsumers checks explicit payloads against the final plan,
// after dependency expansion. Implicit defaults and custom persona opt-out do not
// request a component payload.
func validateInstallModifierConsumers(flags InstallFlags, selection model.Selection, components []model.ComponentID) error {
	modifiers := []struct {
		flag     string
		explicit bool
		consumer model.ComponentID
	}{
		{"--persona", strings.TrimSpace(flags.Persona) != "" && selection.Persona != model.PersonaCustom, model.ComponentPersona},
		{"--skill/--skills", len(flags.Skills) > 0, model.ComponentSkills},
	}
	for _, modifier := range modifiers {
		if !modifier.explicit {
			continue
		}
		found := false
		for _, component := range components {
			if component == modifier.consumer {
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("%s requiere el componente %s en el plan de instalación; vuelve a ejecutar yiz-ai install agregando --component %s a tu lista de componentes, o quita %s", modifier.flag, modifier.consumer, modifier.consumer, modifier.flag)
		}
	}
	return nil
}

// personaAliasRemapNotice is printed whenever the legacy
// gentleman-neutral-artifacts alias is remapped to the neutral persona.
const personaAliasRemapNotice = "\"gentleman-neutral-artifacts\" ahora equivale a \"neutral\". Para conversar en español de México usa --persona mexicana."

// personaNoticeWriter is swappable in tests.
var personaNoticeWriter io.Writer = os.Stderr

// normalizePersona resolves a --persona flag or persisted state value.
// The second return is true when the legacy gentleman-neutral-artifacts
// alias was remapped to neutral: its name promised a neutral tone, so the
// name now wins; users who want a regional voice have --persona mexicana. The
// former name gentleman resolves silently: it is the same choice.
func normalizePersona(value string) (model.PersonaID, bool, error) {
	if strings.TrimSpace(value) == "" {
		return model.PersonaMexicana, false, nil
	}

	switch persona := model.PersonaID(value).Canonical(); persona {
	case model.PersonaMexicana, model.PersonaNeutral, model.PersonaCustom:
		return persona, model.PersonaID(value) == model.PersonaGentlemanNeutralArtifacts, nil
	default:
		return "", false, fmt.Errorf("persona no soportada %q", value)
	}
}

func normalizePreset(value string) (model.PresetID, error) {
	if strings.TrimSpace(value) == "" {
		return model.PresetFullYiz, nil
	}

	switch preset := model.PresetID(value).Canonical(); preset {
	case model.PresetFullYiz, model.PresetEcosystemOnly, model.PresetMinimal, model.PresetCustom:
		return preset, nil
	default:
		return "", fmt.Errorf("paquete no soportado %q", value)
	}
}

func normalizeComponents(values []string, preset model.PresetID, persona model.PersonaID) ([]model.ComponentID, error) {
	if len(values) == 0 {
		return componentsForPreset(preset, persona), nil
	}

	allowed := map[model.ComponentID]struct{}{}
	for _, component := range catalog.MVPComponents() {
		allowed[component.ID] = struct{}{}
	}

	components := []model.ComponentID{}
	for _, raw := range values {
		component := model.ComponentID(raw)
		if _, ok := allowed[component]; !ok {
			return nil, fmt.Errorf("componente no soportado %q", raw)
		}
		components = append(components, component)
	}

	return unique(components), nil
}

func normalizeSkills(values []string) ([]model.SkillID, error) {
	if len(values) == 0 {
		return nil, nil
	}

	allowed := map[model.SkillID]struct{}{}
	for _, skill := range catalog.MVPSkills() {
		allowed[skill.ID] = struct{}{}
	}

	skills := []model.SkillID{}
	for _, raw := range values {
		skill := model.SkillID(raw)
		if _, ok := allowed[skill]; !ok {
			return nil, fmt.Errorf("skill no soportada %q", raw)
		}
		skills = append(skills, skill)
	}

	return unique(skills), nil
}

func normalizeSDDMode(value string) (model.SDDModeID, error) {
	if strings.TrimSpace(value) == "" {
		return "", nil
	}

	switch model.SDDModeID(value) {
	case model.SDDModeSingle, model.SDDModeMulti:
		return model.SDDModeID(value), nil
	default:
		return "", fmt.Errorf("sdd-mode no soportado %q (válidos: single, multi)", value)
	}
}

func componentsForPreset(preset model.PresetID, persona model.PersonaID) []model.ComponentID {
	return model.ComponentsForPreset(preset, persona)
}

func defaultAgentsFromDetection(detection system.DetectionResult) []model.AgentID {
	agents := []model.AgentID{}
	for _, state := range detection.Configs {
		if !state.Exists {
			continue
		}

		switch strings.TrimSpace(state.Agent) {
		case string(model.AgentClaudeCode):
			agents = append(agents, model.AgentClaudeCode)
		case string(model.AgentOpenCode):
			agents = append(agents, model.AgentOpenCode)
		case string(model.AgentGeminiCLI):
			agents = append(agents, model.AgentGeminiCLI)
		case string(model.AgentCodex):
			agents = append(agents, model.AgentCodex)
		case string(model.AgentAntigravity):
			agents = append(agents, model.AgentAntigravity)
		}
	}

	agents = slices.DeleteFunc(agents, func(id model.AgentID) bool { return !catalog.IsOfferedAgent(id) })
	if len(agents) > 0 {
		return agents
	}

	catalogAgents := catalog.OfferedAgents()
	agents = make([]model.AgentID, 0, len(catalogAgents))
	for _, agent := range catalogAgents {
		agents = append(agents, agent.ID)
	}

	return agents
}

// asAgentIDs converts raw --agent/--agents flag values into model.AgentID,
// rejecting any value that is not a real, supported agent. The valid set is
// derived from catalog.AllAgents() -- the same canonical agent registry used
// by internal/app/app.go's default agent list -- so it can never drift from
// a hand-written list (install/sync surface audit finding 3: an unknown
// value like `cluade` previously converted silently and was later dropped
// without any error, so `yiz-ai sync --agent cluade` reported success
// having synced nothing).
func asAgentIDs(values []string) ([]model.AgentID, error) {
	supported := catalog.AllAgents()
	allowed := make(map[model.AgentID]struct{}, len(supported))
	names := make([]string, 0, len(supported))
	for _, agent := range supported {
		allowed[agent.ID] = struct{}{}
		names = append(names, string(agent.ID))
	}
	sort.Strings(names)

	agents := make([]model.AgentID, 0, len(values))
	for _, value := range values {
		id := model.AgentID(value)
		if _, ok := allowed[id]; !ok {
			return nil, fmt.Errorf("agente no soportado %q (válidos: %s)", value, strings.Join(names, ", "))
		}
		agents = append(agents, id)
	}

	return agents, nil
}

func unique[T comparable](items []T) []T {
	seen := make(map[T]struct{}, len(items))
	result := make([]T, 0, len(items))
	for _, item := range items {
		if _, ok := seen[item]; ok {
			continue
		}
		seen[item] = struct{}{}
		result = append(result, item)
	}

	return result
}
