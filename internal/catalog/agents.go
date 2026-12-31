package catalog

import (
	"slices"

	"github.com/PeterRDev3l0per/yiz-ai/internal/model"
)

type Agent struct {
	ID         model.AgentID
	Name       string
	Tier       model.SupportTier
	ConfigPath string
}

var allAgents = []Agent{
	{ID: model.AgentClaudeCode, Name: "Claude Code", Tier: model.TierFull, ConfigPath: "~/.claude"},
	{ID: model.AgentOpenCode, Name: "OpenCode", Tier: model.TierFull, ConfigPath: "~/.config/opencode"},
	{ID: model.AgentGeminiCLI, Name: "Gemini CLI", Tier: model.TierFull, ConfigPath: "~/.gemini"},
	{ID: model.AgentCodex, Name: "Codex", Tier: model.TierFull, ConfigPath: "~/.codex"},
	{ID: model.AgentAntigravity, Name: "Antigravity", Tier: model.TierFull, ConfigPath: "~/.gemini/config"},
}

// mvpAgents are the original MVP agents (Claude Code, OpenCode).
var mvpAgents = []Agent{
	{ID: model.AgentClaudeCode, Name: "Claude Code", Tier: model.TierFull, ConfigPath: "~/.claude"},
	{ID: model.AgentOpenCode, Name: "OpenCode", Tier: model.TierFull, ConfigPath: "~/.config/opencode"},
}

// offeredAgents are the agents yiz-ai offers today. The rest keep their code
// and tests; adding an ID here shows it in the installer. odd/backlog.md says
// what each one still lacks.
var offeredAgents = []model.AgentID{model.AgentClaudeCode, model.AgentAntigravity}

// OfferedAgents returns the agents the menus show and the commands use when
// no agent is named.
func OfferedAgents() []Agent {
	agents := make([]Agent, 0, len(offeredAgents))
	for _, agent := range allAgents {
		if IsOfferedAgent(agent.ID) {
			agents = append(agents, agent)
		}
	}
	return agents
}

func IsOfferedAgent(agent model.AgentID) bool {
	return slices.Contains(offeredAgents, agent)
}

// OfferAgentsForTest replaces the offered agents and returns the undo.
func OfferAgentsForTest(agents ...model.AgentID) func() {
	previous := offeredAgents
	offeredAgents = agents
	return func() { offeredAgents = previous }
}

func AllAgents() []Agent {
	agents := make([]Agent, len(allAgents))
	copy(agents, allAgents)
	return agents
}

func MVPAgents() []Agent {
	agents := make([]Agent, len(mvpAgents))
	copy(agents, mvpAgents)
	return agents
}

func IsMVPAgent(agent model.AgentID) bool {
	for _, current := range mvpAgents {
		if current.ID == agent {
			return true
		}
	}

	return false
}

func IsSupportedAgent(agent model.AgentID) bool {
	for _, current := range allAgents {
		if current.ID == agent {
			return true
		}
	}

	return false
}
