package theme

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/PeterRDev3l0per/yiz-ai/internal/agents"
	"github.com/PeterRDev3l0per/yiz-ai/internal/components/filemerge"
	"github.com/PeterRDev3l0per/yiz-ai/internal/model"
)

type InjectionResult struct {
	Changed bool
	Files   []string
}

var themeOverlayJSON = []byte("{\n  \"theme\": \"gentleman\"\n}\n")

// noThemeOverlayJSON is what an adapter without gentleman theme assets gets:
// nothing merged in, so no theme key is ever written or selected.
var noThemeOverlayJSON = []byte("{}\n")

type claudeTheme struct {
	Name      string            `json:"name"`
	Base      string            `json:"base"`
	Overrides map[string]string `json:"overrides"`
}

type openCodeTheme struct {
	Schema string            `json:"$schema"`
	Theme  map[string]string `json:"theme"`
}

const openCodeThemeSchema = "https://opencode.ai/theme.json"

func palette(pairs ...string) map[string]string {
	colors := make(map[string]string, len(pairs)/2)
	for i := 0; i < len(pairs); i += 2 {
		colors[pairs[i]] = pairs[i+1]
	}
	return colors
}

// aceroClaudeTheme is steel blue on black, the default look of yiz-ai.
var aceroClaudeTheme = claudeTheme{
	Name: "yiz-ai Acero", Base: "dark",
	Overrides: palette(
		"claude", "#86a9cf", "claudeShimmer", "#dbe8f5", "text", "#dbe8f5", "inverseText", "#05080e", "inactive", "#8ea3ba",
		"inactiveShimmer", "#b3c7dc", "subtle", "#4d6480", "suggestion", "#a9c9ec", "permission", "#86a9cf", "permissionShimmer", "#dbe8f5",
		"remember", "#b3c7dc", "success", "#9ccbe6", "error", "#e08b96", "warning", "#a9c9ec", "warningShimmer", "#f7fbff",
		"merged", "#b3c7dc", "promptBorder", "#5f87b5", "promptBorderShimmer", "#a9c9ec", "planMode", "#b3c7dc", "autoAccept", "#a9c9ec",
		"bashBorder", "#dbe8f5", "ide", "#86a9cf", "fastMode", "#f7fbff", "fastModeShimmer", "#a9c9ec", "effortUltra", "#f7fbff",
		"diffAdded", "#12293f", "diffRemoved", "#3a1a22", "diffAddedDimmed", "#0e1e2e", "diffRemovedDimmed", "#29151a", "diffAddedWord", "#24527c",
		"diffRemovedWord", "#74323f", "userMessageBackground", "#0e1825", "userMessageBackgroundHover", "#16263a", "bashMessageBackgroundColor", "#0b1320", "memoryBackgroundColor", "#101c2b",
		"selectionBg", "#24436a", "composerSidebarBackground", "#0a111b", "rate_limit_fill", "#86a9cf", "rate_limit_empty", "#1b2a3c", "briefLabelYou", "#f7fbff",
		"briefLabelClaude", "#86a9cf", "red_FOR_SUBAGENTS_ONLY", "#e08b96", "blue_FOR_SUBAGENTS_ONLY", "#7fa6d0", "green_FOR_SUBAGENTS_ONLY", "#8fc3b5", "yellow_FOR_SUBAGENTS_ONLY", "#d6c79a",
		"purple_FOR_SUBAGENTS_ONLY", "#a99fd6", "orange_FOR_SUBAGENTS_ONLY", "#dba888", "pink_FOR_SUBAGENTS_ONLY", "#d3a3c4", "cyan_FOR_SUBAGENTS_ONLY", "#8fd0e0", "rainbow_red", "#f7fbff",
		"rainbow_red_shimmer", "#ffffff", "rainbow_orange", "#dbe8f5", "rainbow_orange_shimmer", "#f7fbff", "rainbow_yellow", "#b3c7dc", "rainbow_yellow_shimmer", "#dbe8f5",
		"rainbow_green", "#86a9cf", "rainbow_green_shimmer", "#b3c7dc", "rainbow_blue", "#7fa6d0", "rainbow_blue_shimmer", "#a9c9ec", "rainbow_indigo", "#b3c7dc",
		"rainbow_indigo_shimmer", "#dbe8f5", "rainbow_violet", "#e6f0fa", "rainbow_violet_shimmer", "#ffffff",
	),
}

// cromoClaudeTheme is black, silver and white; only errors have a hue.
var cromoClaudeTheme = claudeTheme{
	Name: "yiz-ai Cromo", Base: "dark",
	Overrides: palette(
		"claude", "#e6e9ed", "claudeShimmer", "#ffffff", "text", "#e6e9ed", "inverseText", "#0a0b0d", "inactive", "#99a1aa",
		"inactiveShimmer", "#c9cfd6", "subtle", "#59616b", "suggestion", "#ffffff", "permission", "#c9cfd6", "permissionShimmer", "#ffffff",
		"remember", "#c9cfd6", "success", "#d3d9df", "error", "#e2919a", "warning", "#ffffff", "warningShimmer", "#aab2bb",
		"merged", "#aab2bb", "promptBorder", "#7d868f", "promptBorderShimmer", "#e6e9ed", "planMode", "#aab2bb", "autoAccept", "#ffffff",
		"bashBorder", "#e6e9ed", "ide", "#aab2bb", "fastMode", "#ffffff", "fastModeShimmer", "#aab2bb", "effortUltra", "#ffffff",
		"diffAdded", "#22272d", "diffRemoved", "#38191e", "diffAddedDimmed", "#191d21", "diffRemovedDimmed", "#281418", "diffAddedWord", "#4a545f",
		"diffRemovedWord", "#74343c", "userMessageBackground", "#15181c", "userMessageBackgroundHover", "#20252a", "bashMessageBackgroundColor", "#111316", "memoryBackgroundColor", "#181c20",
		"selectionBg", "#3b434c", "composerSidebarBackground", "#0e1012", "rate_limit_fill", "#c9cfd6", "rate_limit_empty", "#262b30", "briefLabelYou", "#ffffff",
		"briefLabelClaude", "#aab2bb", "red_FOR_SUBAGENTS_ONLY", "#e2919a", "blue_FOR_SUBAGENTS_ONLY", "#a3b4c6", "green_FOR_SUBAGENTS_ONLY", "#a9c0b4", "yellow_FOR_SUBAGENTS_ONLY", "#d2c9ae",
		"purple_FOR_SUBAGENTS_ONLY", "#b7b0cc", "orange_FOR_SUBAGENTS_ONLY", "#d4b39f", "pink_FOR_SUBAGENTS_ONLY", "#cdb0c2", "cyan_FOR_SUBAGENTS_ONLY", "#abc5cc", "rainbow_red", "#ffffff",
		"rainbow_red_shimmer", "#ffffff", "rainbow_orange", "#e6e9ed", "rainbow_orange_shimmer", "#ffffff", "rainbow_yellow", "#c9cfd6", "rainbow_yellow_shimmer", "#eef1f4",
		"rainbow_green", "#aab2bb", "rainbow_green_shimmer", "#d3d9df", "rainbow_blue", "#c9cfd6", "rainbow_blue_shimmer", "#eef1f4", "rainbow_indigo", "#e6e9ed",
		"rainbow_indigo_shimmer", "#ffffff", "rainbow_violet", "#ffffff", "rainbow_violet_shimmer", "#ffffff",
	),
}

var gentlemanOpenCodeTheme = openCodeTheme{
	Schema: openCodeThemeSchema,
	Theme: palette(
		"background", "none", "backgroundPanel", "#06080f", "backgroundElement", "#06080f", "text", "#F3F6F9", "textMuted", "#5C6170",
		"primary", "#7FB4CA", "secondary", "#A3B5D6", "accent", "#E0C15A", "error", "#CB7C94", "warning", "#DEBA87", "success", "#B7CC85", "info", "#7FB4CA",
		"border", "#313342", "borderActive", "#7FB4CA", "borderSubtle", "#232A40", "diffAdded", "#B7CC85", "diffRemoved", "#CB7C94", "diffContext", "#5C6170",
		"diffHunkHeader", "#8394A3", "diffHighlightAdded", "#D1E8A9", "diffHighlightRemoved", "#DE8FA8", "diffAddedBg", "#1a2e1a", "diffRemovedBg", "#2e1a1a", "diffContextBg", "#0d0f14",
		"diffLineNumber", "#8394A3", "diffAddedLineNumberBg", "#1a2e1a", "diffRemovedLineNumberBg", "#2e1a1a", "markdownText", "#F3F6F9", "markdownHeading", "#B5B2D0",
		"markdownLink", "#7FB4CA", "markdownLinkText", "#79B8EA", "markdownCode", "#B7CC85", "markdownBlockQuote", "#DEBA87", "markdownEmph", "#7CB9DD", "markdownStrong", "#DEBA87",
		"markdownHorizontalRule", "#5C6170", "markdownListItem", "#7FB4CA", "markdownListEnumeration", "#A3B5D6", "markdownImage", "#7FB4CA", "markdownImageText", "#79B8EA", "markdownCodeBlock", "#F3F6F9",
		"syntaxComment", "#8394A3", "syntaxKeyword", "#C99AD6", "syntaxFunction", "#B99BF2", "syntaxVariable", "#F3F6F9", "syntaxString", "#DFBD76", "syntaxNumber", "#A4DAA7", "syntaxType", "#8FB8DD", "syntaxOperator", "#DEBA87", "syntaxPunctuation", "#96A2B0",
	),
}

var gentlemanCuteOpenCodeTheme = openCodeTheme{
	Schema: openCodeThemeSchema,
	Theme: palette(
		"background", "none", "backgroundPanel", "#1A1218", "backgroundElement", "#241822", "text", "#F6EFF3", "textMuted", "#A78E9B",
		"primary", "#F095C8", "secondary", "#D7A0B8", "accent", "#F095C8", "error", "#FF718F", "warning", "#F2B86D", "success", "#B4E7C7", "info", "#D7A0B8",
		"border", "#342230", "borderActive", "#FFB1DD", "borderSubtle", "#241822", "diffAdded", "#B4E7C7", "diffRemoved", "#FF718F", "diffContext", "#A78E9B",
		"diffHunkHeader", "#D7A0B8", "diffHighlightAdded", "#B4E7C7", "diffHighlightRemoved", "#FF718F", "diffAddedBg", "#1A2420", "diffRemovedBg", "#261019", "diffContextBg", "#1A1218",
		"diffLineNumber", "#76616B", "diffAddedLineNumberBg", "#1A2420", "diffRemovedLineNumberBg", "#261019", "markdownText", "#F6EFF3", "markdownHeading", "#E0C27A",
		"markdownLink", "#F095C8", "markdownLinkText", "#F095C8", "markdownCode", "#E0C27A", "markdownBlockQuote", "#A78E9B", "markdownEmph", "#D7A0B8", "markdownStrong", "#E0C27A",
		"markdownHorizontalRule", "#A78E9B", "markdownListItem", "#F095C8", "markdownListEnumeration", "#D7A0B8", "markdownImage", "#F095C8", "markdownImageText", "#F095C8", "markdownCodeBlock", "#F6EFF3",
		"syntaxComment", "#A78E9B", "syntaxKeyword", "#F095C8", "syntaxFunction", "#A9C7EE", "syntaxVariable", "#F6EFF3", "syntaxString", "#B4E7C7", "syntaxNumber", "#F2B86D", "syntaxType", "#E0C27A", "syntaxOperator", "#C4DAF6", "syntaxPunctuation", "#A78E9B",
	),
}

func Inject(homeDir string, adapter agents.Adapter) (InjectionResult, error) {
	// The overlay selects the "gentleman" theme by name, so it only belongs on
	// adapters whose visual theme assets register that name (today: Claude Code
	// and OpenCode). Elsewhere, e.g. in Pi's settings.json, that key names a
	// theme the agent cannot resolve and breaks its startup after every install
	// or sync (issue #4775). Those adapters still get their settings file created
	// when it is missing, because sync verification requires the file to exist,
	// but nothing is merged into it. Known limitations, left as-is on purpose:
	// the theme name stays hardcoded, and a "gentleman" key already persisted by
	// an earlier run is not cleaned up.
	settingsPath := agents.JSONSettingsPath(homeDir, adapter)
	if len(VisualThemePaths(homeDir, adapter)) == 0 {
		return ensureSettingsFile(settingsPath)
	}

	return injectSettings(settingsPath, themeOverlayJSON)
}

// ensureSettingsFile honors the sync contract that an adapter's settings file
// exists after a sync, without rewriting a file the user already owns. Merging
// an empty overlay instead would reformat and reorder the user's settings on
// every run, so an existing file is left byte-for-byte untouched.
func ensureSettingsFile(settingsPath string) (InjectionResult, error) {
	if settingsPath == "" {
		return InjectionResult{}, nil
	}
	if _, err := os.Stat(settingsPath); err == nil {
		return InjectionResult{}, nil
	} else if !os.IsNotExist(err) {
		return InjectionResult{}, fmt.Errorf("stat settings file %q: %w", settingsPath, err)
	}

	return injectSettings(settingsPath, noThemeOverlayJSON)
}

// InjectAtPath writes the theme to a caller-selected settings file. OpenCode
// callers pass the effective JSON/JSONC path and get a refusal for symlinked,
// non-regular or locked files; other adapters use Inject and keep the shared
// writer behavior.
func InjectAtPath(settingsPath string) (InjectionResult, error) {
	if settingsPath == "" {
		return InjectionResult{}, nil
	}
	if err := filemerge.RefuseLockedSettingsFile(settingsPath); err != nil {
		return InjectionResult{}, err
	}
	return injectSettings(settingsPath, themeOverlayJSON)
}

func injectSettings(settingsPath string, overlay []byte) (InjectionResult, error) {
	if settingsPath == "" {
		return InjectionResult{}, nil
	}

	writeResult, err := mergeJSONFile(settingsPath, overlay)
	if err != nil {
		return InjectionResult{}, err
	}

	return InjectionResult{Changed: writeResult.Changed, Files: []string{settingsPath}}, nil
}

// InjectVisualThemes writes the managed visual theme assets. In Claude Code it
// also selects the first one when no theme was chosen yet.
func InjectVisualThemes(homeDir string, adapter agents.Adapter) (InjectionResult, error) {
	paths := VisualThemePaths(homeDir, adapter)
	if len(paths) == 0 {
		return InjectionResult{}, nil
	}

	var values []any
	switch adapter.Agent() {
	case model.AgentClaudeCode:
		values = []any{aceroClaudeTheme, cromoClaudeTheme}
	case model.AgentOpenCode:
		values = []any{gentlemanOpenCodeTheme, gentlemanCuteOpenCodeTheme}
	}

	result := InjectionResult{Files: make([]string, 0, len(paths))}
	for i, path := range paths {
		content, err := json.MarshalIndent(values[i], "", "  ")
		if err != nil {
			return InjectionResult{}, fmt.Errorf("marshal visual theme %q: %w", filepath.Base(path), err)
		}
		content = append(content, '\n')
		writeResult, err := filemerge.WriteFileAtomic(path, content, 0o644)
		if err != nil {
			return InjectionResult{}, err
		}
		result.Changed = result.Changed || writeResult.Changed
		result.Files = append(result.Files, path)
	}
	if adapter.Agent() == model.AgentClaudeCode {
		settings := adapter.SettingsPath(homeDir)
		selected, err := selectDefaultTheme(settings)
		if err != nil {
			return InjectionResult{}, err
		}
		if selected.Changed {
			result.Changed = true
			result.Files = append(result.Files, settings)
		}
	}
	return result, nil
}

// claudeThemePrefix starts the value Claude Code stores for one of our themes.
const claudeThemePrefix = "custom:yiz-"

// RemoveClaudeSelection drops the chosen theme of a Claude Code settings
// document when it is one of ours, whose file is going away.
func RemoveClaudeSelection(raw []byte) ([]byte, bool, error) {
	settings, err := filemerge.UnmarshalJSONObject(raw)
	if err != nil {
		return nil, false, err
	}
	if name, _ := settings["theme"].(string); !strings.HasPrefix(name, claudeThemePrefix) {
		return raw, false, nil
	}
	delete(settings, "theme")
	updated, err := json.MarshalIndent(settings, "", "  ")
	return append(updated, '\n'), true, err
}

// VisualThemePaths returns the installer-owned visual theme assets for an adapter.
func VisualThemePaths(homeDir string, adapter agents.Adapter) []string {
	var root string
	switch adapter.Agent() {
	case model.AgentClaudeCode:
		root = filepath.Join(adapter.GlobalConfigDir(homeDir), "themes")
		return []string{filepath.Join(root, "yiz-acero.json"), filepath.Join(root, "yiz-cromo.json")}
	case model.AgentOpenCode:
		root = filepath.Join(filepath.Dir(adapter.SettingsPath(homeDir)), "themes")
	default:
		return nil
	}
	return []string{filepath.Join(root, "gentleman.json"), filepath.Join(root, "gentleman-cute.json")}
}

func mergeJSONFile(path string, overlay []byte) (filemerge.WriteResult, error) {
	mode := filemerge.ExistingFileMode(path, 0o644)

	baseJSON, err := osReadFile(path)
	if err != nil {
		return filemerge.WriteResult{}, err
	}

	merged, err := filemerge.MergeJSONObjectsForPath(path, baseJSON, overlay)
	if err != nil {
		return filemerge.WriteResult{}, err
	}

	return filemerge.WriteFileAtomic(path, merged, mode)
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

func selectDefaultTheme(settingsPath string) (filemerge.WriteResult, error) {
	raw, err := osReadFile(settingsPath)
	if err != nil {
		return filemerge.WriteResult{}, err
	}
	if len(raw) > 0 {
		current, err := filemerge.UnmarshalJSONObject(raw)
		if err != nil {
			return filemerge.WriteResult{}, err
		}
		if _, chosen := current["theme"]; chosen {
			return filemerge.WriteResult{}, nil
		}
	}
	return mergeJSONFile(settingsPath, []byte(`{"theme":"`+claudeThemePrefix+`acero"}`))
}
