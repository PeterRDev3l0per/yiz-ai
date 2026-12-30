package persona

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/assets"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/filemerge"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
)

type InjectionResult struct {
	Changed bool
	Files   []string
}

// outputStyleOverlayJSON is the settings.json overlay to enable the selected
// managed Claude Code output style.
func outputStyleOverlayJSON(name string) []byte {
	return []byte(fmt.Sprintf("{\n  \"outputStyle\": %q\n}\n", name))
}

// openCodeAgentOverlayJSON defines the Tab-switchable persona agent for OpenCode.
// SDD is installed separately by the SDD component as "gentle-orchestrator";
// persona injection must not create legacy SDD conductor keys.
var openCodeAgentOverlayJSON = []byte("{\n  \"agent\": {\n    \"gentleman\": {\n      \"mode\": \"primary\",\n      \"description\": \"Senior Architect mentor - helpful first, challenging when it matters\",\n      \"prompt\": \"{file:./AGENTS.md}\"\n    }\n  }\n}\n")

// Inject performs a full persona injection: the marker-bound markdown block,
// the OpenCode `gentleman` agent definition in settings JSON, AND
// the Claude Code output-style overlay. Used by `gentle-ai install`.
func Inject(homeDir string, adapter agents.Adapter, persona model.PersonaID) (InjectionResult, error) {
	return injectInternal(homeDir, adapter, persona, false, "")
}

// InjectAtSettingsPath keeps persona assets scoped to homeDir while targeting
// the caller-selected OpenCode settings file for managed agent mutations.
func InjectAtSettingsPath(homeDir string, adapter agents.Adapter, persona model.PersonaID, settingsPath string) (InjectionResult, error) {
	return injectInternal(homeDir, adapter, persona, false, settingsPath)
}

// InjectForSync regenerates the persona assets that `gentle-ai sync` is
// allowed to touch. It writes:
//   - The marker-bound persona block in the agent's prompt file (markdown).
//   - The Gentleman output-style file + outputStyle settings overlay (Claude
//     Code only — no conflict with other components).
//
// It deliberately skips the OpenCode `gentleman` agent definition in
// opencode.json: that JSON merge shares the "agent" key with
// SDD's gentle-orchestrator overlay, so running both in the same sync clobbers
// each other's entries and breaks idempotency. That overlay remains an
// install-only concern.
func InjectForSync(homeDir string, adapter agents.Adapter, persona model.PersonaID) (InjectionResult, error) {
	return injectInternal(homeDir, adapter, persona, true, "")
}

// InjectForSyncAtSettingsPath scopes narrow managed-agent cleanup to the
// caller-selected OpenCode settings file.
func InjectForSyncAtSettingsPath(homeDir string, adapter agents.Adapter, persona model.PersonaID, settingsPath string) (InjectionResult, error) {
	return injectInternal(homeDir, adapter, persona, true, settingsPath)
}

// syncManaged is the internal flag previously called `markdownOnly`.
// When true the OpenCode agent overlay is skipped (see InjectForSync).
func injectInternal(homeDir string, adapter agents.Adapter, persona model.PersonaID, syncManaged bool, selectedSettingsPath string) (InjectionResult, error) {
	persona = canonicalPersona(persona)
	if !adapter.SupportsSystemPrompt() {
		return InjectionResult{}, nil
	}

	// Custom persona does nothing — user keeps their own config.
	if persona == model.PersonaCustom {
		return InjectionResult{}, nil
	}
	if adapter.Agent() == model.AgentCodex {
		if err := system.ValidateCodexHome(homeDir); err != nil {
			return InjectionResult{}, err
		}
	}
	if adapter.Agent() == model.AgentOpenCode {
		settingsPath := adapter.SettingsPath(homeDir)
		if selectedSettingsPath != "" {
			settingsPath = selectedSettingsPath
		}
		if err := filemerge.RefuseLockedSettingsFile(settingsPath); err != nil {
			return InjectionResult{}, err
		}
		settings, err := osReadFile(settingsPath)
		if err != nil {
			return InjectionResult{}, err
		}
		// Malformed settings are handled by the existing persona fallback paths;
		// valid JSONC must not collapse duplicate keys during any later rewrite.
		if _, parseErr := filemerge.UnmarshalJSONObject(settings); parseErr == nil {
			if err := filemerge.RejectDuplicateJSONKeys(settings); err != nil {
				return InjectionResult{}, fmt.Errorf("refuse OpenCode persona mutation: resolve duplicate JSON keys in %q and retry: %w", settingsPath, err)
			}
		}
		if err := preflightJSONCAgentCleanup(settingsPath, persona, syncManaged); err != nil {
			return InjectionResult{}, err
		}
	}

	files := make([]string, 0, 3)
	changed := false

	content := personaContent(adapter.Agent(), persona, residualChannel(adapter))
	if content == "" {
		return InjectionResult{}, nil
	}

	// 1. Inject persona content based on system prompt strategy.
	switch adapter.SystemPromptStrategy() {
	case model.StrategyMarkdownSections:
		promptPath := adapter.SystemPromptFile(homeDir)
		existing, err := readFileOrEmpty(promptPath)
		if err != nil {
			return InjectionResult{}, err
		}

		// Auto-heal: strip any legacy free-text Gentleman persona block that was
		// written before the marker-based injection system existed. This is safe
		// for StrategyMarkdownSections because InjectMarkdownSection preserves
		// all existing marker sections — only the unmarked free-text preamble is
		// removed, and StripLegacyPersonaBlock requires ALL three fingerprints
		// to be present in the pre-marker zone before stripping.
		healed := filemerge.StripLegacyPersonaBlock(existing)

		// Also strip legacy Agent Teams Lite block (standalone ATL installer leftover).
		healed = filemerge.StripLegacyATLBlock(healed)

		updated := filemerge.InjectMarkdownSection(healed, "persona", content)

		writeResult, err := filemerge.WriteFileAtomic(promptPath, []byte(updated), 0o644)
		if err != nil {
			return InjectionResult{}, err
		}
		changed = changed || writeResult.Changed
		files = append(files, promptPath)

	case model.StrategyFileReplace:
		promptPath := adapter.SystemPromptFile(homeDir)

		if adapter.Agent() == model.AgentOpenCode {
			existing, err := readFileOrEmpty(promptPath)
			if err != nil {
				return InjectionResult{}, err
			}

			healed := existing

			// Only strip legacy persona when a managed persona section already
			// exists — that is the only strong proof the pre-marker content is
			// stale installer output, not user-authored content.
			if shouldStripManagedLegacyPersona(existing) {
				healed = filemerge.StripLegacyPersonaBlock(existing)
			} else if isExactLegacyPersonaAsset(existing) {
				// The file is byte-for-byte the old installer asset with no
				// markers. Safe to replace entirely — no user content to lose.
				healed = ""
			}

			healed = filemerge.StripLegacyATLBlock(healed)
			updated := filemerge.InjectMarkdownSection(healed, "persona", content)

			writeResult, err := filemerge.WriteFileAtomic(promptPath, []byte(updated), 0o644)
			if err != nil {
				return InjectionResult{}, err
			}
			changed = changed || writeResult.Changed
			files = append(files, promptPath)
			break
		}

		// Codex shares ~/.codex/AGENTS.md with user-authored content and with
		// other managed sections (engram, SDD) that are appended after persona.
		// The persona must therefore live inside a <!-- gentle-ai:persona -->
		// marker section instead of owning the whole file, so install, sync and
		// uninstall can replace or remove exactly the managed persona content
		// (issue #981). This mirrors the OpenCode handling above.
		if adapter.Agent() == model.AgentCodex {
			existing, err := readFileOrEmpty(promptPath)
			if err != nil {
				return InjectionResult{}, err
			}

			healed := stripExactLegacyPersonaAsset(existing)
			healed = filemerge.StripLegacyATLBlock(healed)
			updated := injectPersonaBeforeManagedSections(healed, content)

			writeResult, err := filemerge.WriteFileAtomic(promptPath, []byte(updated), 0o644)
			if err != nil {
				return InjectionResult{}, err
			}
			changed = changed || writeResult.Changed
			files = append(files, promptPath)
			break
		}

		// For non-Gentleman personas (e.g. neutral), the content is just a short
		// one-liner. Writing ONLY that content would destroy any SDD/engram
		// sections that are injected later in the pipeline. Instead, we write the
		// persona content as the base and let subsequent inject steps (SDD, engram)
		// append their sections. For Gentleman, the content is the full persona
		// asset which is safe to write as-is.
		//
		// If the file already exists and has managed sections (SDD, engram), we
		// must preserve them — replace only the persona portion at the top.
		existing, readErr := readFileOrEmpty(promptPath)
		if readErr != nil {
			return InjectionResult{}, readErr
		}

		if preserved, ok := preserveManagedSections(existing, content, persona); ok {
			writeResult, err := filemerge.WriteFileAtomic(promptPath, []byte(preserved), 0o644)
			if err != nil {
				return InjectionResult{}, err
			}
			changed = changed || writeResult.Changed
			files = append(files, promptPath)
			break
		}

		writeResult, err := filemerge.WriteFileAtomic(promptPath, []byte(content), 0o644)
		if err != nil {
			return InjectionResult{}, err
		}
		changed = changed || writeResult.Changed
		files = append(files, promptPath)

	}

	// 2. OpenCode agent definitions — Tab-switchable agents in settings.
	// Gentleman overlay creation remains install-only because this overlay shares
	// the "agent" key in opencode.json with SDD's gentle-orchestrator overlay.
	// Sync only performs narrow cleanup: OpenCode removes stale gentleman tools,
	// while non-gentleman personas remove agent.gentleman entirely.
	if adapter.Agent() == model.AgentOpenCode && persona != model.PersonaCustom {
		settingsPath := adapter.SettingsPath(homeDir)
		if selectedSettingsPath != "" {
			settingsPath = selectedSettingsPath
		}
		if settingsPath != "" {
			if isGentlemanConversationPersona(persona) {
				if !syncManaged {
					agentResult, err := mergeJSONFile(settingsPath, openCodeAgentOverlayJSON, true, "gentleman")
					if err != nil {
						return InjectionResult{}, err
					}
					changed = changed || agentResult.Changed
					files = append(files, settingsPath)
				}
				if syncManaged {
					cleanupResult, err := removeJSONAgentTools(settingsPath, "gentleman")
					if err != nil {
						return InjectionResult{}, fmt.Errorf("clean stale gentleman tools from settings: %w", err)
					}
					changed = changed || cleanupResult.Changed
					if cleanupResult.Changed {
						files = append(files, settingsPath)
					}
				}
			} else {
				// Non-gentleman: remove any residual agent.gentleman key left by a
				// previous gentleman install. Only the "gentleman" sub-key is removed
				// from within "agent" — other user-defined agents are preserved.
				removed, err := removeJSONNestedSubKey(settingsPath, "agent", "gentleman", true)
				if err != nil {
					return InjectionResult{}, fmt.Errorf("clean agent.gentleman from settings: %w", err)
				}
				if removed {
					changed = true
					files = append(files, settingsPath)
				}
			}
		}
	}

	// 3. Write the selected managed output style, then remove only the retired
	// resources declared by the persona plan. The backup/verify callers derive
	// their paths from this same plan.
	plan := ResourcePlanFor(persona)
	style, selectedStyle := plan.OutputStyle()
	if adapter.SupportsOutputStyles() {
		stylePaths := plan.OutputStylePaths(adapter.OutputStyleDir(homeDir))
		if selectedStyle && stylePaths.Write != "" {
			styleResult, err := filemerge.WriteFileAtomic(stylePaths.Write, []byte(assets.MustRead(style.AssetPath)), 0o644)
			if err != nil {
				return InjectionResult{}, err
			}
			changed = changed || styleResult.Changed
			files = append(files, stylePaths.Write)
		}

		settingsPath := adapter.SettingsPath(homeDir)
		if adapter.Agent() == model.AgentOpenCode && selectedSettingsPath != "" {
			settingsPath = selectedSettingsPath
		}
		if selectedStyle && settingsPath != "" {
			settingsResult, err := mergeJSONFile(settingsPath, outputStyleOverlayJSON(style.Name), adapter.Agent() == model.AgentOpenCode)
			if err != nil {
				return InjectionResult{}, err
			}
			changed = changed || settingsResult.Changed
			files = append(files, settingsPath)
		} else if settingsPath != "" {
			removed, err := removeJSONKeyIfValue(settingsPath, "outputStyle", "Gentleman")
			if err != nil {
				return InjectionResult{}, fmt.Errorf("clean outputStyle from settings: %w", err)
			}
			if removed {
				changed = true
				files = append(files, settingsPath)
			}
		}

		for _, retiredPath := range stylePaths.Remove {
			styleRemoved, err := removeFileAtomic(retiredPath)
			if err != nil {
				return InjectionResult{}, fmt.Errorf("remove retired output style: %w", err)
			}
			if styleRemoved {
				changed = true
				files = append(files, retiredPath)
			}
		}
	}

	return InjectionResult{Changed: changed, Files: files}, nil
}

// shouldStripManagedLegacyPersona returns true ONLY when the existing file
// already contains a <!-- gentle-ai:persona --> section. That is the strongest
// evidence that the pre-marker persona content is stale legacy text written by
// an older installer, not user-authored content that happens to share headings.
//
// We intentionally do NOT trigger on ATL markers, engram markers, sdd markers,
// or any other managed marker — their presence does not prove that the
// pre-marker content is installer-owned.
// isExactLegacyPersonaAsset returns true when the file content is an exact
// match of one of the known persona assets (gentleman or neutral). This handles
// the case where an old installer wrote the asset as the entire file with no
// markers — we can safely replace it because there is zero user content.
func isExactLegacyPersonaAsset(existing string) bool {
	trimmed := strings.TrimSpace(existing)
	if trimmed == "" {
		return false
	}
	for _, assetPath := range []string{
		"opencode/persona-gentleman.md",
		"generic/persona-gentleman.md",
		"generic/persona-neutral.md",
	} {
		asset := strings.TrimSpace(assets.MustRead(assetPath))
		if trimmed == asset {
			return true
		}
	}
	return false
}

// stripExactLegacyPersonaAsset removes installer-owned legacy persona content
// from existing when it is byte-for-byte one of the known legacy persona
// assets. Two safe cases are handled:
//
//  1. The whole file is the legacy asset (no markers at all) — the old
//     installer owned the entire file, so it can be replaced wholesale.
//  2. The pre-marker zone (content before the first <!-- gentle-ai: -->
//     marker) is exactly the legacy asset, followed by managed sections that
//     later install steps appended (engram, SDD). Only the installer-owned
//     zone is removed; every marker section is preserved. This migrates the
//     markerless persona prose written by installers up to v1.43.2
//     (issue #981).
//
// Anything else — including user content that merely resembles the persona —
// is returned unchanged.
func stripExactLegacyPersonaAsset(existing string) string {
	if strings.TrimSpace(existing) == "" {
		return existing
	}
	firstMarkerIdx := strings.Index(existing, "<!-- gentle-ai:")
	if firstMarkerIdx < 0 {
		if isExactLegacyPersonaAsset(existing) {
			return ""
		}
		return existing
	}
	if isExactLegacyPersonaAsset(existing[:firstMarkerIdx]) {
		return existing[firstMarkerIdx:]
	}
	return existing
}

func injectPersonaBeforeManagedSections(existing, content string) string {
	if strings.Contains(existing, "<!-- gentle-ai:persona -->") {
		return filemerge.InjectMarkdownSection(existing, "persona", content)
	}

	firstMarkerIdx := strings.Index(existing, "<!-- gentle-ai:")
	if firstMarkerIdx < 0 {
		return filemerge.InjectMarkdownSection(existing, "persona", content)
	}

	section := filemerge.InjectMarkdownSection("", "persona", content)
	before := strings.TrimRight(existing[:firstMarkerIdx], "\r\n")
	after := strings.TrimLeft(existing[firstMarkerIdx:], "\r\n")
	if before == "" {
		return section + "\n" + after
	}
	return before + "\n\n" + section + "\n" + after
}

func shouldStripManagedLegacyPersona(existing string) bool {
	return strings.Contains(existing, "<!-- gentle-ai:persona -->")
}

// isGentlemanConversationPersona reports whether the persona keeps the voseo
// conversation tone. The gentleman-neutral-artifacts legacy alias is remapped
// to neutral (cli.normalizePersona in internal/cli/validate.go, mirrored at
// the injectInternal entry) and is intentionally NOT gentleman here.
func isGentlemanConversationPersona(persona model.PersonaID) bool {
	return persona == model.PersonaGentleman
}

// residualChannel reports whether the adapter already delivers tone/language/
// philosophy content through an active output-style channel that loads every
// session, making the system-prompt persona section redundant for that
// content. Claude Code is gated on SupportsOutputStyles().
func residualChannel(adapter agents.Adapter) bool {
	return adapter.SupportsOutputStyles()
}

// personaContent returns the persona asset for the given agent and persona.
func personaContent(agent model.AgentID, persona model.PersonaID, residualContentAvailable bool) string {
	persona = canonicalPersona(persona)
	switch persona {
	case model.PersonaNeutral:
		return neutralPersonaContent(agent, residualContentAvailable)
	case model.PersonaCustom:
		return ""
	default:
		return gentlemanPersonaContent(agent)
	}
}

func neutralPersonaContent(agent model.AgentID, residualContentAvailable bool) string {
	if residualContentAvailable && agent == model.AgentClaudeCode {
		return assets.MustRead("claude/persona-neutral-residual.md")
	}
	return assets.MustRead("generic/persona-neutral.md")
}

func gentlemanPersonaContent(agent model.AgentID) string {
	// The Claude Gentleman asset is already residual/slim in place; unlike
	// Neutral, there is no separate residual variant to choose here.
	switch agent {
	case model.AgentClaudeCode:
		return assets.MustRead("claude/persona-gentleman.md")
	case model.AgentOpenCode:
		return assets.MustRead("opencode/persona-gentleman.md")
	default:
		return assets.MustRead("generic/persona-gentleman.md")
	}
}

// mergeJSONFile merges overlay into the settings at path. OpenCode settings
// keep comments outside touched values and refuse lossy rewrites; every other
// agent keeps the shared merge, which normalizes the document to strict JSON.
func mergeJSONFile(path string, overlay []byte, openCode bool, managedAgentNames ...string) (filemerge.WriteResult, error) {
	baseJSON, err := osReadFile(path)
	if err != nil {
		return filemerge.WriteResult{}, err
	}
	if !openCode {
		if len(managedAgentNames) > 0 {
			baseJSON, err = filemerge.RemoveJSONAgentTools(baseJSON, managedAgentNames...)
			if err != nil {
				return filemerge.WriteResult{}, err
			}
		}
		merged, err := filemerge.MergeJSONObjectsForPath(path, baseJSON, overlay)
		if err != nil {
			return filemerge.WriteResult{}, err
		}
		return filemerge.WriteFileAtomic(path, merged, filemerge.ExistingFileMode(path, 0o644))
	}
	if len(managedAgentNames) > 0 {
		cleaned, cleanErr := filemerge.RemoveJSONAgentTools(baseJSON, managedAgentNames...)
		if cleanErr != nil {
			return filemerge.WriteResult{}, cleanErr
		}
		if preservesJSONComments(path, baseJSON) && !bytes.Equal(cleaned, baseJSON) {
			baseJSON, err = replaceJSONCAgent(baseJSON, cleaned)
			if err != nil {
				return filemerge.WriteResult{}, err
			}
		} else {
			baseJSON = cleaned
		}
	}

	var merged []byte
	if preservesJSONComments(path, baseJSON) {
		merged, err = filemerge.MergeOpenCodeJSONCObjects(baseJSON, overlay)
	} else {
		merged, err = filemerge.MergeJSONObjectsForPath(path, baseJSON, overlay)
	}
	if err != nil {
		return filemerge.WriteResult{}, err
	}

	return filemerge.WriteFileAtomic(path, merged, filemerge.ExistingFileMode(path, 0o644))
}

func removeJSONAgentTools(path string, names ...string) (filemerge.WriteResult, error) {
	baseJSON, err := osReadFile(path)
	if err != nil {
		return filemerge.WriteResult{}, err
	}
	if baseJSON == nil {
		return filemerge.WriteResult{}, nil
	}
	cleaned, err := filemerge.RemoveJSONAgentTools(baseJSON, names...)
	if err != nil {
		return filemerge.WriteResult{}, err
	}
	if bytes.Equal(cleaned, baseJSON) {
		return filemerge.WriteResult{}, nil
	}
	if preservesJSONComments(path, baseJSON) {
		cleaned, err = replaceJSONCAgent(baseJSON, cleaned)
		if err != nil {
			return filemerge.WriteResult{}, err
		}
	}
	return filemerge.WriteFileAtomic(path, cleaned, filemerge.ExistingFileMode(path, 0o644))
}

// preflightJSONCAgentCleanup refuses a lossy or failing agent rewrite before
// the persona prompt or any other asset is changed. JSONC comments within
// custom agents cannot be retained by the existing whole-agent merge, an
// escaped "agent" spelling cannot be located by the JSONC text rewrite, and
// the Gentleman install cannot merge its agent into malformed JSONC at all.
// Documents the later cleanup cannot parse are never rewritten by it, so sync
// and non-Gentleman flows keep tolerating them.
func preflightJSONCAgentCleanup(path string, persona model.PersonaID, syncManaged bool) error {
	raw, err := osReadFile(path)
	if err != nil {
		return err
	}
	if strings.HasSuffix(path, ".jsonc") && isGentlemanConversationPersona(persona) && !syncManaged {
		if _, parseErr := filemerge.UnmarshalJSONObject(raw); parseErr != nil {
			return fmt.Errorf("refuse OpenCode persona install: %q is malformed JSONC; fix its syntax and retry: %w", path, parseErr)
		}
	}
	if !preservesJSONComments(path, raw) {
		return nil
	}
	root, err := filemerge.UnmarshalJSONObject(raw)
	if err != nil {
		// Sync cleanups skip settings they cannot parse, so only install can
		// reach a lossy rewrite of a malformed, comment-bearing agent value.
		if !syncManaged && filemerge.JSONCAgentHasComments(raw) {
			return fmt.Errorf("refuse malformed JSONC agent before persona mutation: %w", err)
		}
		return nil
	}
	// Mirror the presence checks of the cleanups below: an explicit null value
	// still triggers their rewrite.
	agents, _ := root["agent"].(map[string]any)
	gentleman, _ := agents["gentleman"].(map[string]any)
	_, hasGentleman := agents["gentleman"]
	_, hasTools := gentleman["tools"]
	rewrites := !isGentlemanConversationPersona(persona) && hasGentleman ||
		isGentlemanConversationPersona(persona) && (!syncManaged || hasTools)
	if !rewrites {
		return nil
	}
	if filemerge.JSONCTopLevelKeyIsEscaped(raw, "agent") {
		return fmt.Errorf("refuse OpenCode persona mutation: %q writes its \"agent\" key with an escaped spelling; use its unescaped spelling and retry", path)
	}
	if filemerge.JSONCAgentHasComments(raw) {
		return fmt.Errorf("refuse to rewrite JSONC agent with nested comments; remove the owned legacy fields manually or move the comments before retrying")
	}
	return nil
}

// preservesJSONComments reports whether a rewrite must keep the original
// document text: JSONC files, and .json files that only parse tolerantly
// because they carry comments or trailing commas.
func preservesJSONComments(path string, raw []byte) bool {
	if strings.HasSuffix(path, ".jsonc") || json.Valid(raw) {
		return strings.HasSuffix(path, ".jsonc")
	}
	_, err := filemerge.UnmarshalJSONObject(raw)
	return err == nil
}

// replaceJSONCAgent preserves comments outside the managed agent subtree when
// the legacy tools cleanup re-encodes a JSONC document.
func replaceJSONCAgent(original, cleaned []byte) ([]byte, error) {
	return replaceJSONCTopLevelValue(original, cleaned, "agent")
}

// replaceJSONCTopLevelValue replaces only the named top-level value of the
// original JSONC document with its cleaned counterpart, preserving comments
// outside that subtree. It refuses when the subtree itself carries comments.
func replaceJSONCTopLevelValue(original, cleaned []byte, key string) ([]byte, error) {
	if filemerge.JSONCTopLevelValueHasComments(original, key) {
		return nil, fmt.Errorf("refuse to rewrite JSONC %s with nested comments; remove the owned legacy fields manually or move the comments before retrying", key)
	}
	root, err := filemerge.UnmarshalJSONObject(cleaned)
	if err != nil {
		return nil, err
	}
	overlay, err := json.Marshal(map[string]any{key: map[string]any{"__replace__": root[key]}})
	if err != nil {
		return nil, err
	}
	return filemerge.MergeOpenCodeJSONCObjects(original, overlay)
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

// preserveManagedSections checks whether the existing file content has
// gentle-ai managed sections (SDD orchestrator, engram protocol, etc.) and
// returns new content that preserves those sections while replacing only the
// persona text before them. Returns ("", false) when no preservation is needed
// (empty file, Gentleman persona, or no managed markers found).
func preserveManagedSections(existing, newPersona string, persona model.PersonaID) (string, bool) {
	if existing == "" || isGentlemanConversationPersona(persona) {
		return "", false
	}

	idx := strings.Index(existing, "<!-- gentle-ai:")
	if idx < 0 {
		return "", false
	}

	// The new persona is written as the leading body, so a marked persona
	// section in the preserved tail is a second copy. Older releases that
	// appended sections to the shared ~/.gemini/GEMINI.md left one (#5608).
	managedSuffix := existing[idx:]
	if strings.Contains(managedSuffix, "<!-- /gentle-ai:persona -->") {
		managedSuffix = strings.TrimLeft(filemerge.InjectMarkdownSection(managedSuffix, "persona", ""), "\n")
		if managedSuffix == "" {
			return newPersona, true
		}
	}
	updated := newPersona
	if !strings.HasSuffix(updated, "\n") {
		updated += "\n"
	}
	if idx > 0 {
		// There was persona content before the markers — add a blank line separator.
		updated += "\n"
	}
	updated += managedSuffix

	return updated, true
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

var osRemove = os.Remove

// SetRemoveForTest replaces the file removal used by persona injection for the
// duration of a test and restores the original after the test completes.
// Exported so that external test packages (e.g. internal/cli) can fail a real
// removal inside the install and sync pipelines.
func SetRemoveForTest(t interface {
	Helper()
	Cleanup(func())
}, remove func(string) error) {
	t.Helper()
	orig := osRemove
	osRemove = remove
	t.Cleanup(func() { osRemove = orig })
}

// removeFileAtomic removes path if it exists. Returns true when the file was
// present and successfully deleted, false when it did not exist. Any other
// OS-level error is returned as-is.
func removeFileAtomic(path string) (bool, error) {
	err := osRemove(path)
	if err == nil {
		return true, nil
	}
	if os.IsNotExist(err) {
		return false, nil
	}
	return false, err
}

// removeJSONKeyIfValue reads the JSON object at path, removes the top-level key
// only when its current string value equals wantValue, and writes the result
// back atomically. Returns true when the key was actually removed.
// If the file does not exist, the key is absent, or the value differs, it is
// a no-op and returns false.
func removeJSONKeyIfValue(path, key, wantValue string) (bool, error) {
	raw, err := osReadFile(path)
	if err != nil {
		return false, err
	}
	if len(raw) == 0 {
		return false, nil
	}

	root := map[string]any{}
	if err := json.Unmarshal(raw, &root); err != nil {
		// Malformed settings — leave untouched to avoid data loss.
		return false, nil
	}

	current, ok := root[key]
	if !ok {
		return false, nil
	}
	if current != wantValue {
		// User has a different value — do not touch it.
		return false, nil
	}

	delete(root, key)

	encoded, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return false, fmt.Errorf("marshal settings after cleanup: %w", err)
	}
	encoded = append(encoded, '\n')

	if _, err := filemerge.WriteFileAtomic(path, encoded, filemerge.ExistingFileMode(path, 0o644)); err != nil {
		return false, err
	}
	return true, nil
}

// removeJSONNestedSubKey reads the JSON object at path and removes subKey from
// within the top-level parentKey object. Only the named subKey is deleted —
// sibling keys inside parentKey are preserved. If the file does not exist, the
// parentKey is absent, or subKey is not present, it is a no-op and returns false.
//
// Only OpenCode settings parse comment-bearing JSON and keep comments outside
// the cleaned parentKey subtree; other agents skip documents that are not
// strict JSON.
func removeJSONNestedSubKey(path, parentKey, subKey string, openCode bool) (bool, error) {
	raw, err := osReadFile(path)
	if err != nil {
		return false, err
	}
	if len(raw) == 0 {
		return false, nil
	}

	root := map[string]any{}
	if openCode {
		root, err = filemerge.UnmarshalJSONObject(raw)
	} else {
		err = json.Unmarshal(raw, &root)
	}
	if err != nil {
		return false, nil
	}

	parent, ok := root[parentKey]
	if !ok {
		return false, nil
	}
	parentMap, ok := parent.(map[string]any)
	if !ok {
		return false, nil
	}
	if _, exists := parentMap[subKey]; !exists {
		return false, nil
	}

	delete(parentMap, subKey)
	if len(parentMap) == 0 {
		delete(root, parentKey)
	} else {
		root[parentKey] = parentMap
	}

	encoded, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return false, fmt.Errorf("marshal settings after cleanup: %w", err)
	}
	encoded = append(encoded, '\n')
	if openCode && preservesJSONComments(path, raw) {
		// Preserve unrelated comments while replacing the cleaned subtree.
		if _, exists := root[parentKey]; !exists {
			root[parentKey] = map[string]any{}
			encoded, err = json.Marshal(root)
			if err != nil {
				return false, err
			}
		}
		encoded, err = replaceJSONCTopLevelValue(raw, encoded, parentKey)
		if err != nil {
			return false, err
		}
	}

	if _, err := filemerge.WriteFileAtomic(path, encoded, filemerge.ExistingFileMode(path, 0o644)); err != nil {
		return false, err
	}
	return true, nil
}
