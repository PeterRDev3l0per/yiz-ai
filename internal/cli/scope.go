package cli

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/PeterRDev3l0per/yiz-ai/internal/model"
)

// InstallScope controls where agent-scoped config files (system prompts, skills/, agents/, etc.) are written.
// ScopeGlobal writes to the user's global config root for each selected agent.
// ScopeWorkspace writes to the current workspace config root for each selected agent.
type InstallScope string

const (
	// ScopeGlobal writes to the global agent config dir (default, backward-compatible).
	ScopeGlobal InstallScope = "global"
	// ScopeWorkspace writes to the current workspace config root for each selected agent.
	ScopeWorkspace InstallScope = "workspace"

	// scopeEnvVar is the environment variable that controls install scope.
	scopeEnvVar = "YIZ_AI_INSTALL_SCOPE"
)

// ResolveInstallScope resolves the install scope from the flag value and env var.
// Priority: explicit flag > env var > default (global).
// An empty flagValue means the flag was not set.
func ResolveInstallScope(flagValue string) (InstallScope, error) {
	raw := strings.TrimSpace(flagValue)
	if raw == "" {
		raw = strings.TrimSpace(os.Getenv(scopeEnvVar))
	}
	if raw == "" {
		return ScopeGlobal, nil
	}
	return parseInstallScope(raw)
}

func parseInstallScope(raw string) (InstallScope, error) {
	switch InstallScope(raw) {
	case ScopeGlobal, ScopeWorkspace:
		return InstallScope(raw), nil
	default:
		return "", fmt.Errorf("alcance no soportado %q; usa global o workspace, por ejemplo: yiz-ai install --scope=global", raw)
	}
}

// checkScope refuses an agent that would not read what yiz-ai writes in a
// project.
func checkScope(scope InstallScope, ids []model.AgentID) error {
	if scope != ScopeWorkspace || !slices.Contains(ids, model.AgentAntigravity) {
		return nil
	}
	return errors.New("Antigravity solo se configura para todo tu equipo, no para un proyecto. Aquí elige --agent claude-code, y a Antigravity instálalo con: yiz-ai install --agent antigravity --scope global")
}

// ResolveAgentConfigDir returns the directory to use as the agent config root.
// When scope is ScopeWorkspace, workspaceDir is returned; otherwise homeDir is used.
// Both homeDir and workspaceDir must be non-empty absolute paths.
func ResolveAgentConfigDir(scope InstallScope, homeDir, workspaceDir string) string {
	if scope == ScopeWorkspace && strings.TrimSpace(workspaceDir) != "" {
		return workspaceDir
	}
	return homeDir
}
