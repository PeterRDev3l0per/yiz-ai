// Package opencoderuntimeplugins owns the names and eligibility of managed
// OpenCode runtime plugins. Filesystem lifecycle remains with callers.
package opencoderuntimeplugins

import "github.com/gentleman-programming/gentle-ai/v5/internal/model"

// ManagedOpenCodePluginNames returns the versioned OpenCode runtime inventory.
func ManagedOpenCodePluginNames() []string { return ManagedPluginNames(model.AgentOpenCode) }

// ManagedPluginNames returns the plugins installed for an eligible agent.
func ManagedPluginNames(agent model.AgentID) []string {
	switch agent {
	case model.AgentOpenCode:
		return []string{"model-variants.ts", "skill-registry.ts"}
	default:
		return nil
	}
}

// AgentReceivesManagedOpenCodePlugins identifies the runtimes that get them.
func AgentReceivesManagedOpenCodePlugins(agent model.AgentID) bool {
	return agent == model.AgentOpenCode
}
