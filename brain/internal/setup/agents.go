package setup

import (
	"fmt"
	"os"
	"path/filepath"
)

// agentAdapters returns the full agent registry in display order.
//
// Existing agents with bespoke install needs (embedded plugin, package manager,
// CLI bootstrapping, TOML config) keep their hand-written installers via `custom`.
// Declarative agents only describe where their MCP config and instruction surfaces
// live; the generic injectMCP / writeInstruction machinery in registry.go does the
// rest. Adding a new agent of the declarative kind is just another entry here.
func agentAdapters() []agentAdapter {
	return []agentAdapter{
		{
			slug:        "opencode",
			description: "OpenCode — TypeScript plugin with session tracking, compaction recovery, and Memory Protocol",
			custom:      installOpenCode,
			installDir:  openCodePluginDir,
		},
		{
			slug:        "claude-code",
			description: "Claude Code — Native marketplace plugin (hooks, skills, compaction recovery) plus MCP registration",
			custom:      installClaudeCode,
			installDir:  func() string { return "managed by claude plugin system" },
		},
		{
			slug:        "gemini-cli",
			description: "Gemini CLI — MCP registration plus system prompt compaction recovery",
			custom:      installGeminiCLI,
			installDir:  geminiConfigPath,
			postInstall: []string{
				"Reinicia Gemini CLI para que lea la configuración MCP",
				"Comprueba que ~/.gemini/settings.json tenga mcpServers.yiz-brain",
				"Comprueba que existan ~/.gemini/system.md y ~/.gemini/.env: recuperan la memoria al compactar",
			},
		},
		{
			slug:        "codex",
			description: "Codex — MCP registration, informational instruction files, and plugin (hooks)",
			custom:      installCodex,
			installDir:  codexConfigPath,
			postInstall: []string{
				"Reinicia Codex para que lea la configuración MCP y el plugin",
				"Comprueba que ~/.codex/config.toml tenga [mcp_servers.yiz-brain]",
				"Comprueba que ~/.codex/config.toml NO tenga model_instructions_file ni experimental_compact_prompt_file: reemplazan las instrucciones de Codex",
				"Comprueba el plugin con: codex plugin list",
				"Si no tenías el programa codex, instálalo y ejecuta: codex plugin marketplace add PeterRDev3l0per/yiz-ai --ref main && codex plugin add yiz-brain@yiz-brain",
			},
		},
		{
			slug:        "antigravity-cli",
			description: "Antigravity CLI — MCP registration in the shared ~/.gemini config plus GEMINI.md Memory Protocol",
			mcpPath:     antigravityMCPConfigPath,
			mcpFormat:   mcpServersObject,
			instructions: []instrSurface{
				{path: antigravityContextPath, style: markerBlock, body: memoryProtocolMarkdown},
			},
			postInstall: []string{
				"Reinicia Antigravity para que lea la configuración MCP",
				"Comprueba que ~/.gemini/config/mcp_config.json tenga mcpServers.yiz-brain",
				"Comprueba que ~/.gemini/GEMINI.md tenga el bloque yiz-brain Memory Protocol",
			},
		},
		{
			slug:        "windsurf",
			description: "Windsurf (Cascade) — MCP registration plus global_rules.md Memory Protocol",
			mcpPath:     windsurfMCPPath,
			mcpFormat:   mcpServersObject,
			instructions: []instrSurface{
				{path: windsurfRulesPath, style: markerBlock, body: memoryProtocolMarkdown},
			},
			postInstall: []string{
				"Reinicia Windsurf para que Cascade lea la configuración MCP",
				"Comprueba que ~/.codeium/windsurf/mcp_config.json tenga mcpServers.yiz-brain",
				"Comprueba que ~/.codeium/windsurf/memories/global_rules.md tenga el bloque Memory Protocol",
			},
		},
		{
			slug:        "qwen",
			description: "Qwen Code — MCP registration in ~/.qwen/settings.json plus QWEN.md Memory Protocol",
			mcpPath:     qwenSettingsPath,
			mcpFormat:   mcpServersObject,
			instructions: []instrSurface{
				{path: qwenContextPath, style: markerBlock, body: memoryProtocolMarkdown},
			},
			postInstall: []string{
				"Reinicia Qwen Code para que lea la configuración MCP",
				"Comprueba que ~/.qwen/settings.json tenga mcpServers.yiz-brain",
				"Comprueba que ~/.qwen/QWEN.md tenga el bloque yiz-brain Memory Protocol",
			},
		},
		{
			slug:        "kiro",
			description: "Kiro IDE — MCP registration in ~/.kiro/settings/mcp.json plus steering Memory Protocol",
			mcpPath:     kiroMCPPath,
			mcpFormat:   mcpServersObject,
			instructions: []instrSurface{
				{path: kiroSteeringPath, style: markerBlock, body: memoryProtocolMarkdown},
			},
			postInstall: []string{
				"Reinicia Kiro para que lea la configuración MCP",
				"Comprueba que ~/.kiro/settings/mcp.json tenga mcpServers.yiz-brain",
				"Comprueba que ~/.kiro/steering/yiz-brain.md tenga el bloque Memory Protocol",
			},
		},
		{
			slug:        "cursor",
			description: "Cursor — MCP registration in ~/.cursor/mcp.json plus an informational Memory Protocol file to paste as a User Rule",
			mcpPath:     cursorMCPPath,
			mcpFormat:   mcpServersObject,
			instructions: []instrSurface{
				{path: cursorMemoryProtocolPath, style: wholeFile, body: memoryProtocolMarkdown},
			},
			postInstall: []string{
				"Reinicia Cursor para que lea la configuración MCP",
				"Comprueba que ~/.cursor/mcp.json tenga mcpServers.yiz-brain",
				"NOTA: Cursor no lee reglas globales desde archivos; ignora los .mdc que están fuera de un proyecto",
				"Abre ~/.cursor/yiz-brain-memory-protocol.md y copia su contenido",
				"En Cursor, abre Settings → Rules → User Rules y pégalo",
			},
		},
		{
			slug:        "vscode-copilot",
			description: "VS Code (Copilot) — MCP registration in the User mcp.json plus a Copilot instructions file",
			mcpPath:     vscodeMCPPath,
			mcpFormat:   serversObject,
			instructions: []instrSurface{
				{path: vscodePromptPath, style: wholeFile, body: vscodeInstructionsBody()},
			},
			postInstall: []string{
				"Reinicia VS Code para que Copilot lea la configuración MCP",
				"Comprueba que <VS Code User>/mcp.json tenga servers.yiz-brain",
				"Comprueba que exista <VS Code User>/prompts/yiz-brain.instructions.md",
			},
		},
		{
			slug:        "kilocode",
			description: "Kilo Code — MCP registration in ~/.config/kilo/opencode.json plus AGENTS.md Memory Protocol",
			mcpPath:     kilocodeConfigPath,
			mcpFormat:   opencodeObject,
			instructions: []instrSurface{
				{path: kilocodeAgentsPath, style: markerBlock, body: memoryProtocolMarkdown},
			},
			postInstall: []string{
				"Reinicia Kilo Code para que lea la configuración MCP",
				"Comprueba que ~/.config/kilo/opencode.json tenga mcp.yiz-brain",
				"Comprueba que ~/.config/kilo/AGENTS.md tenga el bloque Memory Protocol",
			},
		},
		{
			slug:        "commandcode",
			description: "CommandCode — MCP registration in ~/.commandcode/mcp.json plus AGENTS.md Memory Protocol",
			mcpPath:     commandcodeMCPPath,
			mcpFormat:   commandCodeObject,
			instructions: []instrSurface{
				{path: commandcodeAgentsPath, style: markerBlock, body: memoryProtocolMarkdown},
			},
			postInstall: []string{
				"Reinicia la sesión de CommandCode para que lea la configuración MCP",
				"Comprueba que ~/.commandcode/mcp.json tenga mcpServers.yiz-brain",
				"Comprueba que ~/.commandcode/AGENTS.md tenga el bloque Memory Protocol",
			},
		},
		{
			slug:        "kimi",
			description: "Kimi Code CLI — MCP registration in ~/.kimi-code/mcp.json plus AGENTS.md Memory Protocol",
			mcpPath:     kimiMCPPath,
			mcpFormat:   mcpServersObject,
			instructions: []instrSurface{
				{path: kimiAgentsPath, style: markerBlock, body: memoryProtocolMarkdown},
			},
			// Built from the resolved paths instead of the default root: an
			// absolute KIMI_CODE_HOME relocates both files, so a hardcoded
			// ~/.kimi-code would send the user to files setup never wrote.
			postInstall: []string{
				"Reinicia Kimi Code para que lea la configuración MCP",
				fmt.Sprintf("Comprueba que %s tenga mcpServers.yiz-brain", kimiMCPPath()),
				fmt.Sprintf("Comprueba que %s tenga el bloque Memory Protocol", kimiAgentsPath()),
			},
		},
	}
}

// vscodeInstructionsBody wraps the Memory Protocol in the frontmatter VS Code
// Copilot uses for a user-level instructions file that applies to every file.
func vscodeInstructionsBody() string {
	return "---\napplyTo: \"**\"\n---\n\n" + memoryProtocolMarkdown
}

// ─── Antigravity CLI paths ───────────────────────────────────────────────────
//
// Antigravity (CLI and IDE) read MCP servers from the shared ~/.gemini/config/
// mcp_config.json (top-level "mcpServers") and global instructions from
// ~/.gemini/GEMINI.md. These live under ~/.gemini but are distinct from the
// Gemini CLI's own settings.json / system.md surfaces.

func antigravityMCPConfigPath() string {
	home, _ := userHome()
	return filepath.Join(home, ".gemini", "config", "mcp_config.json")
}

func antigravityContextPath() string {
	home, _ := userHome()
	return filepath.Join(home, ".gemini", "GEMINI.md")
}

// ─── Windsurf paths ──────────────────────────────────────────────────────────

func windsurfMCPPath() string {
	home, _ := userHome()
	return filepath.Join(home, ".codeium", "windsurf", "mcp_config.json")
}

func windsurfRulesPath() string {
	home, _ := userHome()
	return filepath.Join(home, ".codeium", "windsurf", "memories", "global_rules.md")
}

// ─── Qwen Code paths ─────────────────────────────────────────────────────────

func qwenSettingsPath() string {
	home, _ := userHome()
	return filepath.Join(home, ".qwen", "settings.json")
}

func qwenContextPath() string {
	home, _ := userHome()
	return filepath.Join(home, ".qwen", "QWEN.md")
}

// ─── Kiro IDE paths ──────────────────────────────────────────────────────────
//
// Kiro uses a split layout: MCP config and steering both live under ~/.kiro/
// regardless of where the IDE keeps its app settings.

func kiroMCPPath() string {
	home, _ := userHome()
	return filepath.Join(home, ".kiro", "settings", "mcp.json")
}

func kiroSteeringPath() string {
	home, _ := userHome()
	return filepath.Join(home, ".kiro", "steering", "yiz-brain.md")
}

// ─── Cursor paths ────────────────────────────────────────────────────────────

func cursorMCPPath() string {
	home, _ := userHome()
	return filepath.Join(home, ".cursor", "mcp.json")
}

// cursorMemoryProtocolPath returns the path to the informational Memory Protocol
// file for Cursor. Cursor does not read global rule files from the filesystem;
// .mdc files with alwaysApply outside a project are silently ignored. This file
// is intended to be opened by the user and its contents pasted into
// Settings → Rules → User Rules inside Cursor.
func cursorMemoryProtocolPath() string {
	home, _ := userHome()
	return filepath.Join(home, ".cursor", "yiz-brain-memory-protocol.md")
}

// ─── VS Code (Copilot) paths ─────────────────────────────────────────────────

// vscodeUserDir returns the platform-specific VS Code "User" config directory.
func vscodeUserDir() string {
	home, _ := userHome()
	switch runtimeGOOS {
	case "windows":
		if appData := os.Getenv("APPDATA"); appData != "" && filepath.IsAbs(appData) {
			return filepath.Join(appData, "Code", "User")
		}
		return filepath.Join(home, "AppData", "Roaming", "Code", "User")
	case "darwin":
		return filepath.Join(home, "Library", "Application Support", "Code", "User")
	default:
		if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" && filepath.IsAbs(xdg) {
			return filepath.Join(xdg, "Code", "User")
		}
		return filepath.Join(home, ".config", "Code", "User")
	}
}

func vscodeMCPPath() string {
	return filepath.Join(vscodeUserDir(), "mcp.json")
}

func vscodePromptPath() string {
	return filepath.Join(vscodeUserDir(), "prompts", "yiz-brain.instructions.md")
}

// ─── Kilo Code paths ─────────────────────────────────────────────────────────
//
// Kilo Code follows OpenCode's config model (top-level "mcp" object) but under
// its own ~/.config/kilo/ root.

func kilocodeConfigDir() string {
	home, _ := userHome()
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" && filepath.IsAbs(xdg) {
		return filepath.Join(xdg, "kilo")
	}
	return filepath.Join(home, ".config", "kilo")
}

func kilocodeConfigPath() string {
	return filepath.Join(kilocodeConfigDir(), "opencode.json")
}

func kilocodeAgentsPath() string {
	return filepath.Join(kilocodeConfigDir(), "AGENTS.md")
}

// ─── CommandCode paths ───────────────────────────────────────────────────────
//
// CommandCode stores user-scope MCP servers in ~/.commandcode/mcp.json
// (top-level "mcpServers") and user-tier memory in ~/.commandcode/AGENTS.md,
// which is re-read every request alongside project and subdirectory tiers.

func commandcodeDir() string {
	home, _ := userHome()
	return filepath.Join(home, ".commandcode")
}

func commandcodeMCPPath() string {
	return filepath.Join(commandcodeDir(), "mcp.json")
}

func commandcodeAgentsPath() string {
	return filepath.Join(commandcodeDir(), "AGENTS.md")
}

// ─── Kimi Code paths ─────────────────────────────────────────────────────────
//
// Kimi Code keeps all user-level data under KIMI_CODE_HOME (default
// ~/.kimi-code on every platform, including Windows). MCP servers are declared
// in mcp.json (top-level "mcpServers") and global agent instructions in
// AGENTS.md; both live directly under the data root. Like the XDG/APPDATA
// helpers above, only an absolute KIMI_CODE_HOME is honored — a relative value
// falls back to the default root instead of writing under the working directory.

func kimiCodeHome() string {
	if dir := os.Getenv("KIMI_CODE_HOME"); dir != "" && filepath.IsAbs(dir) {
		return dir
	}
	home, _ := userHome()
	return filepath.Join(home, ".kimi-code")
}

func kimiMCPPath() string {
	return filepath.Join(kimiCodeHome(), "mcp.json")
}

func kimiAgentsPath() string {
	return filepath.Join(kimiCodeHome(), "AGENTS.md")
}
