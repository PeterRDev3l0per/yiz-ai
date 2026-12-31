package brain

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/PeterRDev3l0per/yiz-ai/internal/agents"
	"github.com/PeterRDev3l0per/yiz-ai/internal/agents/claude"
	"github.com/PeterRDev3l0per/yiz-ai/internal/agents/codex"
	"github.com/PeterRDev3l0per/yiz-ai/internal/components/filemerge"
	"github.com/PeterRDev3l0per/yiz-ai/internal/model"
	"github.com/PeterRDev3l0per/yiz-ai/internal/opencode"
	"github.com/PeterRDev3l0per/yiz-ai/internal/system"
)

type InjectionResult struct {
	Changed bool
	Files   []string
	// CodexServiceTier is non-nil only when this injection wrote a new Codex
	// service_tier or retired the managed one; it is the tier yiz-ai owns
	// afterwards ("" = none). Callers record it as the managed tier; nil keeps
	// the previously recorded value.
	CodexServiceTier *string
}

// brainServerJSONWithCmd returns the MCP server config bytes for a specific
// command.
func brainServerJSONWithCmd(cmd string) []byte {
	cfg := map[string]any{
		"command": cmd,
		"args":    []string{"mcp", "--tools=agent"},
	}
	b, _ := json.MarshalIndent(cfg, "", "  ")
	return append(b, '\n')
}

// brainOverlayJSON returns the settings overlay JSON (used for merge-into-settings
// strategies), with the resolved yiz-brain command.
func brainOverlayJSON(agentID model.AgentID, cmd string) []byte {
	var cfg map[string]any
	if agentID == model.AgentOpenCode {
		// OpenCode 1.3.3+ requires command as an array for type:local servers.
		// The separate "args" field is not accepted; all args must be in the
		// command array itself.
		//
		// Use the __replace__ sentinel so that MergeJSONObjects replaces the
		// entire mcp.yiz-brain object atomically instead of deep-merging into it.
		// Without this, users upgrading from v1.11.3 (which had a separate
		// "args" key) would end up with both "args" and the new array "command"
		// in their config, which is invalid for OpenCode 1.3.3.
		cfg = map[string]any{
			"mcp": map[string]any{
				"yiz-brain": map[string]any{
					"__replace__": map[string]any{
						"command": []string{cmd, "mcp", "--tools=agent"},
						"type":    "local",
					},
				},
			},
		}
	} else {
		args := []string{"mcp", "--tools=agent"}
		if agentID == model.AgentAntigravity {
			// It starts one server for every project, outside of them.
			args = append(args, "--workspace=required")
		}
		cfg = map[string]any{
			"mcpServers": map[string]any{
				"yiz-brain": map[string]any{
					"command": cmd,
					"args":    args,
				},
			},
		}
	}
	b, _ := json.MarshalIndent(cfg, "", "  ")
	return append(b, '\n')
}

// InjectOptions carries optional configuration for an Inject call.
// Zero value is always safe — all fields have documented defaults.
type InjectOptions struct {
	// OpenCodeSettingsPath overrides only the OpenCode MCP settings merge target.
	// Empty preserves adapter resolution for other callers and agents.
	OpenCodeSettingsPath string
	// CodexMultiAgent is retained for source compatibility with older callers.
	// Codex now uses agents.enabled; the zero value must not disable existing
	// installations, so this legacy option no longer changes config.toml.
	CodexMultiAgent bool

	// CodexOrchestratorAssignment updates top-level model settings when non-nil.
	// nil preserves the user's existing main-session configuration.
	CodexOrchestratorAssignment *model.CodexOrchestratorAssignment

	// CodexServiceTier writes the top-level service_tier when it is a new,
	// non-empty selection (different from CodexManagedServiceTier).
	CodexServiceTier string
	// CodexManagedServiceTier is the service_tier yiz-ai previously wrote.
	// With no CodexServiceTier selected it is removed only while config.toml
	// still holds exactly that value; any other user value is left untouched.
	CodexManagedServiceTier string

	// CodexCarrilModelAssignments retains saved model choices for ODD workers.
	// Existing legacy carril keys remain readable, but no SDD profiles are written.
	CodexCarrilModelAssignments map[string]string

	// CodexModelAssignments retains saved effort choices for ODD routing.
	CodexModelAssignments map[string]model.CodexEffort
}

func Inject(homeDir string, adapter agents.Adapter) (InjectionResult, error) {
	return injectWithOptions(homeDir, homeDir, adapter, InjectOptions{}, true)
}

// InjectWithOptions is like Inject but accepts additional user-selected model
// and service-tier settings.
func InjectWithOptions(homeDir string, adapter agents.Adapter, opts InjectOptions) (InjectionResult, error) {
	return injectWithOptions(homeDir, homeDir, adapter, opts, true)
}

// InjectWorkspaceWithOptions preserves the existing workspace-scoped delivery.
// Claude's user registry migration is intentionally limited to user scope.
func InjectWorkspaceWithOptions(workspaceDir string, adapter agents.Adapter, opts InjectOptions) (InjectionResult, error) {
	return injectWithOptions(workspaceDir, workspaceDir, adapter, opts, false)
}

func mustJSONString(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(b)
}

func injectWithOptions(configHomeDir, promptDir string, adapter agents.Adapter, opts InjectOptions, userScope bool) (InjectionResult, error) {
	if adapter.Agent() == model.AgentCodex {
		if err := system.ValidateCodexHome(configHomeDir); err != nil {
			return InjectionResult{}, err
		}
	}
	if !adapter.SupportsMCP() {
		return InjectionResult{}, nil
	}

	files := make([]string, 0, 2)
	changed := false
	var codexServiceTier *string

	// 1. Write MCP server config using the adapter's strategy.
	switch adapter.MCPStrategy() {
	case model.StrategySeparateMCPFiles:
		if adapter.Agent() == model.AgentClaudeCode && userScope {
			result, err := injectClaudeUserConfig(configHomeDir)
			changed = changed || result.Changed
			files = append(files, result.Files...)
			if err != nil {
				return InjectionResult{Changed: changed, Files: files}, err
			}
			break
		}
		mcpPath := adapter.MCPConfigPath(configHomeDir, "yiz-brain")
		cmd := stableBrainCommandForMergedConfig(mcpPath, adapter.Agent())
		content := buildSeparateMCPContent(mcpPath, brainServerJSONWithCmd(cmd))
		mcpWrite, err := filemerge.WriteFileAtomic(mcpPath, content, 0o644)
		if err != nil {
			return InjectionResult{}, err
		}
		changed = changed || mcpWrite.Changed
		files = append(files, mcpPath)

	case model.StrategyMCPConfigFile:
		mcpPath := adapter.MCPConfigPath(configHomeDir, "yiz-brain")
		write, err := mergeJSONFile(mcpPath, brainOverlayJSON(adapter.Agent(), stableBrainCommandForMergedConfig(mcpPath, adapter.Agent())))
		if err != nil {
			return InjectionResult{}, err
		}
		changed = changed || write.Changed
		files = append(files, mcpPath)

	case model.StrategyMergeIntoSettings:
		settingsPath := adapter.SettingsPath(configHomeDir)
		if adapter.Agent() == model.AgentOpenCode && opts.OpenCodeSettingsPath != "" {
			settingsPath = opts.OpenCodeSettingsPath
		}
		if settingsPath == "" {
			break
		}
		overlay := brainOverlayJSON(adapter.Agent(), stableBrainCommandForMergedConfig(settingsPath, adapter.Agent()))
		if adapter.Agent() == model.AgentOpenCode {
			var err error
			overlay, err = openCodeBrainOverlay(settingsPath)
			if err != nil {
				return InjectionResult{}, err
			}
		}
		settingsWrite, err := mergeJSONFile(settingsPath, overlay)
		if err != nil {
			return InjectionResult{}, err
		}
		changed = changed || settingsWrite.Changed
		files = append(files, settingsPath)

	case model.StrategyTOMLFile:
		// Codex: upsert [mcp_servers.yiz-brain] block and instruction-file keys
		// in ~/.codex/config.toml, then write instruction files.
		// All TOML mutations are composed in a single pass before writing to
		// ensure idempotency (no intermediate states that differ on re-run).
		configPath := adapter.MCPConfigPath(configHomeDir, "yiz-brain")
		if configPath == "" {
			break
		}
		runtimeErr := codex.ValidateGPT56Runtime()
		if runtimeErr != nil && !codex.IsGPT56RuntimeUnavailable(runtimeErr) {
			return InjectionResult{}, runtimeErr
		}

		// Determine instruction file paths before mutating the config.
		instructionsPath, compactPath, instructionsChanged, instructionFiles, instrErr := writeCodexInstructionFiles(configHomeDir)
		if instrErr != nil {
			return InjectionResult{}, instrErr
		}
		changed = changed || instructionsChanged
		files = append(files, instructionFiles...)

		// Read existing config and apply all mutations in a single pass.
		//
		// Mutation order (matters for idempotency):
		//   1. Migrate the retired [features].multi_agent key to the current
		//      [agents].enabled key, then upsert the [agents] limits. These are
		//      applied FIRST so that the section headers are present before
		//      UpsertTopLevelTOMLString and UpsertCodexBrainBlock run. When
		//      the sections already exist, their keys are replaced in place.
		//   2. UpsertTopLevelTOMLString for instruction-file keys — places
		//      top-level keys before the first [section] header (i.e., before
		//      the first table). Running model→experimental in this order is
		//      self-correcting on re-runs (the pair of calls always produces
		//      the same final ordering).
		//   3. UpsertCodexBrainBlock — strips the [mcp_servers.yiz-brain] block
		//      and re-appends it at EOF on every call. Running last ensures
		//      yiz-brain always ends up at the bottom of the file. On re-runs,
		//      UpsertCodexBrainBlock stops at the next section header after
		//      yiz-brain on disk, so [features] and [agents] are preserved above
		//      yiz-brain — the stable layout is:
		//        model_instructions_file / experimental_compact_prompt_file
		//        [features] / [agents]
		//        [mcp_servers.yiz-brain]
		existing, err := readFileOrEmpty(configPath)
		if err != nil {
			return InjectionResult{}, err
		}

		// Step 1 — current multi-agent ODD delegation keys ([agents]). Remove the
		// deprecated V1 feature key on every sync. A legacy false value migrates
		// to agents.enabled=false only when the user has not already set the
		// current key. Fresh installs use the current default-on switch. The V2
		// feature key, when present, is an explicit user choice and is untouched.
		withAgents := migrateCodexMultiAgentConfig(existing)
		withMaxThreads := upsertCodexTableKeyBeforeMCPServers(withAgents, "agents", "max_threads", "4")
		withMaxDepth := upsertCodexTableKeyBeforeMCPServers(withMaxThreads, "agents", "max_depth", "2")

		// Step 2 — top-level instruction-file keys (before the first section header).
		withInstr := filemerge.UpsertTopLevelTOMLString(withMaxDepth, "model_instructions_file", instructionsPath)
		withCompact := filemerge.UpsertTopLevelTOMLString(withInstr, "experimental_compact_prompt_file", compactPath)
		if opts.CodexOrchestratorAssignment != nil {
			withCompact = filemerge.UpsertTopLevelTOMLString(withCompact, "model", opts.CodexOrchestratorAssignment.Model)
			withCompact = filemerge.UpsertTopLevelTOMLString(withCompact, "model_reasoning_effort", string(opts.CodexOrchestratorAssignment.Effort))
		}
		// Invalid tiers are dropped, and an unchanged selection leaves
		// service_tier exactly as the user keeps it.
		desiredTier, managedTier := validServiceTier(opts.CodexServiceTier), validServiceTier(opts.CodexManagedServiceTier)
		var changedTier *string
		if desiredTier != managedTier {
			if desiredTier != "" {
				withCompact = filemerge.UpsertTopLevelTOMLString(withCompact, "service_tier", desiredTier)
			} else if line, ok := rootCodexServiceTierLine(withCompact, managedTier); ok {
				lines := strings.Split(withCompact, "\n")
				withCompact = strings.Join(append(lines[:line], lines[line+1:]...), "\n")
			}
			changedTier = &desiredTier
		}

		// Step 3 — [mcp_servers.yiz-brain] block (always last; strip+re-append at EOF).
		brainCmd := stableBrainCommandForMergedConfig(configPath, adapter.Agent())
		withMCP := filemerge.UpsertCodexBrainBlock(withCompact, brainCmd)

		tomlWrite, err := filemerge.WriteFileAtomic(configPath, []byte(withMCP), 0o644)
		if err != nil {
			return InjectionResult{}, err
		}
		changed = changed || tomlWrite.Changed
		files = append(files, configPath)
		codexServiceTier = changedTier

		// Retired SDD-only profile files, including user-customized copies, are
		// deliberately neither created nor modified by yiz-brain injection.
	}

	// 2. Inject yiz-brain memory protocol into system prompt (if supported).
	if adapter.SupportsSystemPrompt() {
		switch adapter.SystemPromptStrategy() {
		case model.StrategyMarkdownSections:
			promptPath := adapter.SystemPromptFile(promptDir)
			protocolContent := protocolFull()

			existing, err := readFileOrEmpty(promptPath)
			if err != nil {
				return InjectionResult{}, err
			}

			updated := filemerge.InjectMarkdownSection(withoutFormerProtocol(existing), "brain-protocol", protocolContent)

			mdWrite, err := filemerge.WriteFileAtomic(promptPath, []byte(updated), 0o644)
			if err != nil {
				return InjectionResult{}, err
			}
			changed = changed || mdWrite.Changed
			files = append(files, promptPath)

		default:
			promptPath := adapter.SystemPromptFile(promptDir)
			protocolContent := protocolFull()

			existing, err := readFileOrEmpty(promptPath)
			if err != nil {
				return InjectionResult{}, err
			}

			updated := filemerge.InjectMarkdownSection(withoutFormerProtocol(existing), "brain-protocol", protocolContent)

			mdWrite, err := filemerge.WriteFileAtomic(promptPath, []byte(updated), 0o644)
			if err != nil {
				return InjectionResult{}, err
			}
			changed = changed || mdWrite.Changed
			files = append(files, promptPath)
		}
	}

	return InjectionResult{Changed: changed, Files: files, CodexServiceTier: codexServiceTier}, nil
}

// migrateCodexMultiAgentConfig removes the retired V1 feature switch and
// establishes the current agents.enabled switch without overriding an explicit
// modern value. The narrow bool read intentionally accepts only the simple TOML
// assignment shape that Codex and older yiz-ai versions wrote; ambiguous or
// malformed legacy values are not reinterpreted as an opt-out.
func migrateCodexMultiAgentConfig(content string) string {
	hasModernValue := codexTOMLTableHasKey(content, "agents", "enabled")
	legacyValue, hasValidLegacyValue := codexTOMLTableBool(content, "features", "multi_agent")

	updated := filemerge.RemoveTOMLTableKeys(content, "features", []string{"multi_agent"})
	if hasModernValue {
		return updated
	}

	desired := "true"
	if hasValidLegacyValue && !legacyValue {
		desired = "false"
	}
	return upsertCodexTableKeyBeforeMCPServers(updated, "agents", "enabled", desired)
}

func codexTOMLTableHasKey(content, section, key string) bool {
	var decoded map[string]any
	if _, err := toml.Decode(content, &decoded); err == nil {
		table, ok := decoded[section].(map[string]any)
		if !ok {
			return false
		}
		_, ok = table[key]
		return ok
	}

	// Keep the narrow string fallback for malformed user configuration. It
	// preserves the explicit simple-key form that older injection already
	// recognized instead of silently overwriting it while Codex diagnoses the
	// surrounding parse error.
	normalized := filemerge.RemoveTOMLTableKeys(content, section, nil)
	withoutKey := filemerge.RemoveTOMLTableKeys(content, section, []string{key})
	return normalized != withoutKey
}

// codexTOMLTableBool reads only a unique, bare boolean assignment from one
// table. It reuses the shared multiline-string scanner so examples embedded in
// developer instructions are never mistaken for configuration.
func codexTOMLTableBool(content, section, key string) (bool, bool) {
	content = strings.ReplaceAll(content, "\r\n", "\n")
	header := "[" + section + "]"
	inSection := false
	found := false
	value := false
	var multiline byte

	for _, line := range strings.Split(content, "\n") {
		wasInString := multiline != 0
		multiline = filemerge.ScanTOMLMultilineString(line, multiline)
		if wasInString {
			continue
		}

		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
			inSection = trimmed == header
			continue
		}
		if !inSection || !(strings.HasPrefix(trimmed, key+" ") || strings.HasPrefix(trimmed, key+"=")) {
			continue
		}
		if found {
			return false, false
		}
		assignment := strings.TrimSpace(strings.TrimPrefix(trimmed, key))
		if !strings.HasPrefix(assignment, "=") {
			return false, false
		}
		raw := strings.TrimSpace(strings.TrimPrefix(assignment, "="))
		if comment := strings.IndexByte(raw, '#'); comment >= 0 {
			raw = strings.TrimSpace(raw[:comment])
		}
		switch raw {
		case "true":
			value = true
		case "false":
			value = false
		default:
			return false, false
		}
		found = true
	}

	return value, found
}

// upsertCodexTableKeyBeforeMCPServers behaves like filemerge.UpsertTOMLTableKey,
// except that a missing table is created before the first [mcp_servers.*]
// table instead of at EOF. Context7 and yiz-brain both strip and re-append their
// MCP block at EOF, so MCP servers must stay contiguous at the end of the file:
// a table appended after an existing MCP block would be reordered by the next
// Context7 upsert, and install and sync would never produce the same bytes.
func upsertCodexTableKeyBeforeMCPServers(content, section, key, rawValue string) string {
	content = strings.ReplaceAll(content, "\r\n", "\n")
	lines := strings.Split(content, "\n")
	firstMCP := -1
	// Table headers are only recognized outside TOML multiline strings, so a
	// developer_instructions value that mentions "[mcp_servers.x]" is text.
	var multiline byte
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		inString := multiline != 0
		multiline = filemerge.ScanTOMLMultilineString(line, multiline)
		if inString {
			continue
		}
		if trimmed == "["+section+"]" {
			return filemerge.UpsertTOMLTableKey(content, section, key, rawValue)
		}
		if firstMCP < 0 && strings.HasPrefix(trimmed, "[mcp_servers.") {
			firstMCP = i
		}
	}
	if firstMCP < 0 {
		return filemerge.UpsertTOMLTableKey(content, section, key, rawValue)
	}
	head := filemerge.UpsertTOMLTableKey(strings.Join(lines[:firstMCP], "\n"), section, key, rawValue)
	return head + "\n" + strings.Join(lines[firstMCP:], "\n")
}

func injectClaudeUserConfig(homeDir string) (InjectionResult, error) {
	command := stableBrainCommandForMergedConfig(claude.UserConfigPath(homeDir), model.AgentClaudeCode)
	writeResult, registryPath, err := claude.MergeUserConfig(homeDir, brainOverlayJSON(model.AgentClaudeCode, command))
	if err != nil {
		return InjectionResult{}, err
	}
	return InjectionResult{Changed: writeResult.Changed, Files: []string{registryPath}}, nil
}

// writeCodexInstructionFiles writes the yiz-brain memory protocol and compact prompt
// files to the resolved Codex home (honoring CODEX_HOME when the supplied home
// is the real user home — issue #5031) and returns their paths and write results.
func writeCodexInstructionFiles(homeDir string) (instructionsPath, compactPath string, changed bool, files []string, err error) {
	codexDir := system.CodexConfigDir(homeDir)
	instructionsPath = filepath.Join(codexDir, "yiz-brain-instructions.md")
	compactPath = filepath.Join(codexDir, "yiz-brain-compact-prompt.md")

	instrContent := codexInstructions()
	instrWrite, err := filemerge.WriteFileAtomic(instructionsPath, []byte(instrContent), 0o644)
	if err != nil {
		return "", "", false, nil, fmt.Errorf("write codex yiz-brain-instructions.md: %w", err)
	}
	changed = instrWrite.Changed
	files = append(files, instructionsPath)

	compactContent := codexCompact()
	compactWrite, err := filemerge.WriteFileAtomic(compactPath, []byte(compactContent), 0o644)
	if err != nil {
		return "", "", false, nil, fmt.Errorf("write codex yiz-brain-compact-prompt.md: %w", err)
	}
	changed = changed || compactWrite.Changed
	files = append(files, compactPath)

	return instructionsPath, compactPath, changed, files, nil
}

func mergeJSONFile(path string, overlay []byte) (filemerge.WriteResult, error) {
	baseJSON, err := osReadFile(path)
	if err != nil {
		return filemerge.WriteResult{}, err
	}

	merged, err := filemerge.MergeJSONObjectsForPath(path, baseJSON, overlay)
	if err != nil {
		return filemerge.WriteResult{}, err
	}

	return filemerge.WriteFileAtomic(path, merged, filemerge.ExistingFileMode(path, 0o644))
}

var osReadFile = func(path string) ([]byte, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("read json file %q: %w", path, err)
	}

	return content, nil
}

func readFileOrEmpty(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", fmt.Errorf("read file %q: %w", path, err)
	}
	return string(data), nil
}

// stableBrainCommandForMergedConfig keeps the command already in our entry,
// which may be the user's own path, and resolves yiz-brain otherwise.
func stableBrainCommandForMergedConfig(path string, agentID model.AgentID) string {
	raw, err := osReadFile(path)
	if err == nil {
		if cmd, ok := existingMergedBrainCommand(raw, agentID); ok {
			return cmd
		}
	}

	return ConfigCommand()
}

func existingMergedBrainCommand(raw []byte, agentID model.AgentID) (string, bool) {
	if len(raw) == 0 {
		return "", false
	}

	normalized, err := filemerge.MergeJSONObjects(raw, []byte("{}"))
	if err != nil {
		return "", false
	}

	var root map[string]any
	if err := json.Unmarshal(normalized, &root); err != nil {
		return "", false
	}

	var server any
	switch agentID {
	case model.AgentOpenCode:
		server, _ = opencode.MCPEntry(root, "yiz-brain")
	default:
		mcpServers, ok := root["mcpServers"].(map[string]any)
		if !ok {
			return "", false
		}
		server = mcpServers["yiz-brain"]
	}

	serverMap, ok := server.(map[string]any)
	if !ok {
		return "", false
	}

	return executableFromCommandValue(serverMap["command"])
}

func executableFromCommandValue(command any) (string, bool) {
	switch value := command.(type) {
	case string:
		if value == "" {
			return "", false
		}
		return value, true
	case []any:
		if len(value) == 0 {
			return "", false
		}
		first, ok := value[0].(string)
		if !ok || first == "" {
			return "", false
		}
		return first, true
	default:
		return "", false
	}
}

// buildSeparateMCPContent returns the content to write to the MCP server JSON
// file for agents that use the StrategySeparateMCPFiles strategy (e.g. Claude
// Code).
//
// The command already in our entry may be an absolute path the user chose, so
// it is not replaced with the one from defaultBrainServerJSON.
//
// Logic:
//   - If the file does not exist yet, return defaultContent unchanged.
//   - If the file exists but cannot be parsed as JSON, return defaultContent.
//   - If the parsed JSON has a "command" value that is an absolute path to the
//     yiz-brain binary, rebuild the config using that command and the canonical
//     args (["mcp", "--tools=agent"]) so that the absolute path is preserved
//     and the correct flags are always present.
//   - Otherwise (relative command or other value), return defaultContent.
func buildSeparateMCPContent(mcpPath string, defaultContent []byte) []byte {
	raw, err := os.ReadFile(mcpPath)
	if err != nil {
		// File does not exist or is not readable — use the default.
		return defaultContent
	}

	var existing map[string]any
	if err := json.Unmarshal(raw, &existing); err != nil {
		// Malformed JSON — use the default.
		return defaultContent
	}

	cmd, ok := executableFromCommandValue(existing["command"])
	if !ok || !isBrainCommand(cmd) {
		// No command, or not a yiz-brain command — use the default.
		return defaultContent
	}

	// Rebuild with the preserved command and the canonical args (["mcp", "--tools=agent"]).
	rebuilt := map[string]any{
		"command": cmd,
		"args":    []string{"mcp", "--tools=agent"},
	}
	encoded, err := json.MarshalIndent(rebuilt, "", "  ")
	if err != nil {
		// Should be impossible with a plain map — use the default as fallback.
		return defaultContent
	}
	return append(encoded, '\n')
}

// isBrainCommand reports whether cmd is either a relative "yiz-brain" command
// or an absolute path pointing to a yiz-brain binary.
func isBrainCommand(cmd string) bool {
	if cmd == "" {
		return false
	}
	base := filepath.Base(cmd)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(base, "yiz-brain.exe") || strings.EqualFold(base, "yiz-brain")
	}
	return base == "yiz-brain"
}

// openCodeBrainOverlay refuses a locked selected settings file, then returns
// the yiz-brain overlay in the format the file already uses.
func openCodeBrainOverlay(settingsPath string) ([]byte, error) {
	if err := filemerge.RefuseLockedSettingsFile(settingsPath); err != nil {
		return nil, err
	}
	overlay := brainOverlayJSON(model.AgentOpenCode, stableBrainCommandForMergedConfig(settingsPath, model.AgentOpenCode))
	return nativeOpenCodeBrainOverlay(settingsPath, overlay)
}

// nativeOpenCodeBrainOverlay updates only the managed server in its existing
// format, preserving native disabled, environment, and timeout settings.
func nativeOpenCodeBrainOverlay(path string, overlay []byte) ([]byte, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return overlay, nil
	}
	if err != nil {
		return nil, err
	}
	root, err := filemerge.UnmarshalJSONObject(data)
	if err != nil {
		return nil, fmt.Errorf("parse OpenCode settings %q; fix their syntax or move the file away, then retry: %w", path, err)
	}
	mcp, _ := root["mcp"].(map[string]any)
	if _, native := mcp["servers"]; !native && !opencode.NativeConfig(root) {
		return overlay, nil
	}
	patch, err := filemerge.UnmarshalJSONObject(overlay)
	if err != nil {
		return nil, err
	}
	patchMCP, _ := patch["mcp"].(map[string]any)
	server, _ := patchMCP["yiz-brain"].(map[string]any)
	if replacement, ok := server["__replace__"].(map[string]any); ok {
		server = replacement
	}
	patch["mcp"] = map[string]any{"servers": map[string]any{"yiz-brain": server}}
	return json.Marshal(patch)
}

func validServiceTier(tier string) string {
	if !model.ValidCodexServiceTier(tier) {
		return ""
	}
	return tier
}

// rootCodexServiceTierLine finds the root-scope line that is byte-for-byte the
// service_tier assignment yiz-ai writes for tier. Lines inside multiline
// strings are content, not assignments, and never match.
func rootCodexServiceTierLine(content, tier string) (int, bool) {
	if tier == "" {
		return 0, false
	}
	want := fmt.Sprintf("service_tier = %q", tier)
	var multilineQuote byte
	for i, line := range strings.Split(content, "\n") {
		trimmed := strings.TrimSpace(line)
		if multilineQuote == 0 {
			if strings.HasPrefix(trimmed, "[") {
				return 0, false
			}
			if trimmed == want {
				return i, true
			}
		}
		multilineQuote = filemerge.ScanTOMLMultilineString(line, multilineQuote)
	}
	return 0, false
}

// formerProtocolSection is the section yiz-ai wrote when its memory component
// still used another engine. It is yiz-ai's own, so it is replaced.
const formerProtocolSection = "engram-protocol"

func withoutFormerProtocol(content string) string {
	return filemerge.InjectMarkdownSection(content, formerProtocolSection, "")
}
