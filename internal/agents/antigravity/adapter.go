// Package antigravity knows where Google Antigravity keeps its configuration.
// The app and the CLI (agy) share ~/.gemini/config; only the settings of the
// CLI live apart.
package antigravity

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/PeterRDev3l0per/yiz-ai/internal/agents/capabilitymanifest"
	"github.com/PeterRDev3l0per/yiz-ai/internal/model"
	"github.com/PeterRDev3l0per/yiz-ai/internal/system"
)

// LookPathOverride lets tests decide which programs exist.
var LookPathOverride = exec.LookPath

type Adapter struct {
	lookPath func(string) (string, error)
}

func NewAdapter() *Adapter { return &Adapter{lookPath: LookPathOverride} }

func (a *Adapter) Agent() model.AgentID    { return model.AgentAntigravity }
func (a *Adapter) Tier() model.SupportTier { return model.TierFull }

// Detect finds the CLI or the app, and the configuration that they share.
func (a *Adapter) Detect(_ context.Context, homeDir string) (bool, string, string, bool, error) {
	configPath := a.GlobalConfigDir(homeDir)
	binary := ""
	for _, name := range []string{"agy", "antigravity"} {
		if path, err := a.lookPath(name); err == nil {
			binary = path
			break
		}
	}
	info, err := os.Stat(configPath)
	if err != nil && !os.IsNotExist(err) {
		return false, "", "", false, err
	}
	return binary != "", binary, configPath, err == nil && info.IsDir(), nil
}

func (a *Adapter) CapabilityManifest() capabilitymanifest.AgentCapabilityManifest {
	return capabilitymanifest.MustForAgent(model.AgentAntigravity)
}

// InstallCommand is empty: Google only publishes a script to pipe into a
// shell, which yiz-ai neither runs nor recommends.
func (a *Adapter) InstallCommand(_ system.PlatformProfile) ([][]string, error) {
	return nil, NotInstallableError{}
}

// NotInstallableError says where to get Antigravity.
type NotInstallableError struct{}

func (NotInstallableError) Error() string {
	// refusal:by-design human-authority: installing Google's app is the user's choice
	return "Antigravity se instala desde https://antigravity.google/download"
}

func (a *Adapter) GlobalConfigDir(homeDir string) string {
	return filepath.Join(homeDir, ".gemini", "config")
}

func (a *Adapter) SystemPromptDir(homeDir string) string { return a.GlobalConfigDir(homeDir) }

// SystemPromptFile is a file of yiz-ai that Antigravity does not load. Every
// writer adds its section here, and antigravityrules publishes them as global
// rules within the size that Antigravity accepts.
func (a *Adapter) SystemPromptFile(homeDir string) string {
	return filepath.Join(a.GlobalConfigDir(homeDir), "yiz-ai", "guidance.md")
}

func (a *Adapter) SkillsDir(homeDir string) string {
	return filepath.Join(a.GlobalConfigDir(homeDir), "skills")
}

// SettingsPath belongs to the CLI. The app keeps its own settings elsewhere
// and the user changes them from its screen.
func (a *Adapter) SettingsPath(homeDir string) string {
	return filepath.Join(homeDir, ".gemini", "antigravity-cli", "settings.json")
}

// HooksPath is where the app and the CLI read the global hooks.
func (a *Adapter) HooksPath(homeDir string) string {
	return filepath.Join(a.GlobalConfigDir(homeDir), "hooks.json")
}

func (a *Adapter) SystemPromptStrategy() model.SystemPromptStrategy {
	return model.StrategyMarkdownSections
}
func (a *Adapter) MCPStrategy() model.MCPStrategy { return model.StrategyMCPConfigFile }

func (a *Adapter) MCPConfigPath(homeDir string, _ string) string {
	return filepath.Join(a.GlobalConfigDir(homeDir), "mcp_config.json")
}

func (a *Adapter) SupportsOutputStyles() bool   { return a.CapabilityManifest().Features.OutputStyles }
func (a *Adapter) OutputStyleDir(string) string { return "" }

func (a *Adapter) SupportsSlashCommands() bool { return a.CapabilityManifest().Features.SlashCommands }
func (a *Adapter) CommandsDir(string) string   { return "" }

func (a *Adapter) SupportsSubAgents() bool { return a.CapabilityManifest().Features.FileSubAgents }
func (a *Adapter) SubAgentsDir(homeDir string) string {
	return filepath.Join(a.GlobalConfigDir(homeDir), "agents")
}
func (a *Adapter) EmbeddedSubAgentsDir() string { return "antigravity/agents" }

func (a *Adapter) SupportsSkills() bool       { return a.CapabilityManifest().Features.Skills }
func (a *Adapter) SupportsSystemPrompt() bool { return a.CapabilityManifest().Features.SystemPrompt }
func (a *Adapter) SupportsMCP() bool          { return a.CapabilityManifest().Features.MCP }
