package cli

import (
	"fmt"

	"github.com/PeterRDev3l0per/yiz-ai/internal/agents/antigravity"
	"github.com/PeterRDev3l0per/yiz-ai/internal/components/antigravityrules"
	"github.com/PeterRDev3l0per/yiz-ai/internal/model"
	"github.com/PeterRDev3l0per/yiz-ai/internal/pipeline"
)

// antigravityRulesSteps runs after every prompt writer: it publishes the staged
// guidance as the global rules that Antigravity loads.
func antigravityRulesSteps(id, homeDir, workspaceDir string, scope InstallScope, agentIDs []model.AgentID, changedFiles *[]string) []pipeline.Step {
	if !containsAgent(agentIDs, model.AgentAntigravity) {
		return nil
	}
	baseDir := ResolveAgentConfigDir(scope, homeDir, workspaceDir)
	return []pipeline.Step{&publishedGuidanceStep{
		id:           id,
		dir:          antigravityrules.RulesDir(baseDir),
		paths:        func() []string { return antigravityrules.ManagedPaths(baseDir) },
		changedFiles: changedFiles,
		publish: func() ([]string, error) {
			files, err := antigravityrules.Publish(baseDir)
			if err != nil {
				return files, fmt.Errorf("publish Antigravity rules: %w", err)
			}
			return files, nil
		},
	}}
}

// antigravityBackupPaths lists the rules and the hooks file, which no component
// declares.
func antigravityBackupPaths(homeDir, workspaceDir string, scope InstallScope, agentIDs []model.AgentID) []string {
	if !containsAgent(agentIDs, model.AgentAntigravity) {
		return nil
	}
	baseDir := ResolveAgentConfigDir(scope, homeDir, workspaceDir)
	return append(antigravityrules.ManagedPaths(baseDir), antigravity.NewAdapter().HooksPath(homeDir))
}
