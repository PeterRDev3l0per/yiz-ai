package permissions

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"slices"

	"github.com/PeterRDev3l0per/yiz-ai/internal/agents"
	"github.com/PeterRDev3l0per/yiz-ai/internal/components/filemerge"
	"github.com/PeterRDev3l0per/yiz-ai/internal/model"
)

type InjectionResult struct {
	Changed bool
	Files   []string
}

// TargetPath returns the file path that permission injection creates or updates
// for the adapter, or an empty string when the agent has no supported
// permission injection target. Codex has no target: yiz-ai relies on Codex's
// built-in default permissions and does not write its permissions config at all.
func TargetPath(homeDir string, adapter agents.Adapter) string {
	if agentOverlay(adapter.Agent()) == nil {
		return ""
	}
	return adapter.SettingsPath(homeDir)
}

// claudeCodeOverlayJSON lets Claude Code work on its own and ask before the
// delicate actions. In auto mode a classifier reviews each action instead of
// prompting; ask rules prompt in every mode, and deny rules always win. The ask
// rules cover the usual form of a command, not every way to run the program:
// https://code.claude.com/docs/en/permissions
var claudeCodeOverlayJSON = []byte(`{
  "permissions": {
    "defaultMode": "auto",
    "ask": [
      "Bash(git push *)",
      "Bash(git clean *)",
      "Bash(git reset --hard *)",
      "Bash(git branch -D *)",
      "Bash(gh pr create *)",
      "Bash(gh pr merge *)",
      "Bash(gh release *)",
      "Bash(gh repo create *)",
      "Bash(gh repo delete *)",
      "Bash(gh repo edit *)",
      "Bash(npm publish *)",
      "Bash(docker push *)",
      "Bash(rm *)",
      "Bash(rmdir *)",
      "Bash(shred *)",
      "Bash(sudo *)",
      "Bash(npm install *)",
      "Bash(npm i *)",
      "Bash(npm add *)",
      "Bash(pnpm install *)",
      "Bash(pnpm add *)",
      "Bash(yarn add *)",
      "Bash(bun install *)",
      "Bash(bun add *)",
      "Bash(pip install *)",
      "Bash(pip3 install *)",
      "Bash(pipx install *)",
      "Bash(uv add *)",
      "Bash(uv pip install *)",
      "Bash(uv tool install *)",
      "Bash(cargo install *)",
      "Bash(go install *)",
      "Bash(brew install *)",
      "Bash(pacman *)",
      "Bash(yay *)",
      "Bash(paru *)",
      "Bash(apt *)",
      "Bash(apt-get *)",
      "Bash(dnf *)",
      "Bash(claude mcp add *)",
      "Bash(claude plugin install *)",
      "Bash(ssh *)",
      "Bash(scp *)",
      "Bash(sftp *)",
      "Bash(rsync *)",
      "Bash(kubectl apply *)",
      "Bash(kubectl delete *)",
      "Bash(terraform apply *)",
      "Bash(terraform destroy *)",
      "Bash(yiz-ai guardia off*)",
      "Bash(git config *core.hooksPath*)",
      "Bash(*revisar*aprobar*)"
    ],
    "deny": [
      "Bash(rm -rf /)",
      "Bash(sudo rm -rf /)",
      "Bash(rm -rf ~)",
      "Bash(sudo rm -rf ~)",
      "Read(.env)",
      "Read(.env.*)",
      "Edit(.env)",
      "Edit(.env.*)",
      "Read(~/.ssh/**)",
      "Edit(~/.ssh/**)",
      "Read(~/.credentials/**)",
      "Edit(~/.credentials/**)",
      "Read(~/Library/Keychains/**)",
      "Edit(~/Library/Keychains/**)",
      "Read(~/.aws/credentials)",
      "Edit(~/.aws/credentials)",
      "Read(~/.config/gh/hosts.yml)",
      "Edit(~/.config/gh/hosts.yml)",
      "Read(**/*.pem)",
      "Edit(**/*.pem)",
      "Read(**/*.key)",
      "Edit(**/*.key)",
      "Read(**/secrets/*)",
      "Edit(**/secrets/*)",
      "Bash(git * --no-verify*)",
      "Bash(git commit -n*)",
      "Bash(git commit * -n)",
      "Bash(git commit * -n *)",
      "Bash(git commit -an*)",
      "Bash(git -c core.hooksPath*)",
      "Edit(~/.yiz-ai/revisar/**)"
    ]
  }
}
`)

// addedClaudeCodeRules are the rules that arrived after the first release. They
// reach an existing installation only while its list still has every other
// default, that is, while the user did not narrow it. One of these rules removed
// from such a list comes back: there is no record of that choice.
var addedClaudeCodeRules = map[string][]string{
	"ask": {"Bash(yiz-ai guardia off*)", "Bash(git config *core.hooksPath*)", "Bash(*revisar*aprobar*)"},
	"deny": {
		"Bash(git * --no-verify*)", "Bash(git commit -n*)", "Bash(git commit * -n)", "Bash(git commit * -n *)",
		"Bash(git commit -an*)", "Bash(git -c core.hooksPath*)",
		"Edit(~/.yiz-ai/revisar/**)",
	},
}

// untouched reports whether rules has every default of the first release.
func untouched(rules []any, key string, defaults []string) bool {
	return !slices.ContainsFunc(defaults, func(rule string) bool {
		return !slices.Contains(rules, any(rule)) && !slices.Contains(addedClaudeCodeRules[key], rule)
	})
}

// geminiCLIOverlayJSON sets Gemini CLI to "auto_edit" mode (auto-approve edit tools).
var geminiCLIOverlayJSON = []byte(`{
  "general": {
    "defaultApprovalMode": "auto_edit"
  }
}
`)

// agentOverlay returns the correct permission overlay for the given agent,
// or nil if the agent does not support permission injection via settings.json.
func agentOverlay(id model.AgentID) []byte {
	switch id {
	case model.AgentClaudeCode:
		return claudeCodeOverlayJSON
	case model.AgentOpenCode:
		return openCodeOverlayJSON
	case model.AgentGeminiCLI:
		return geminiCLIOverlayJSON
	case model.AgentCodex:
		// Codex relies on its built-in default permissions. yiz-ai writes
		// nothing to Codex's permissions config — not a profile, and not the
		// legacy cleanup that used to strip one. Codex refuses to load a config
		// that defines a [permissions.*] profile without default_permissions,
		// so a cleanup removing the pointer while a user profile survived left
		// Codex unable to start (#1794). An old gentle-dev profile stays until
		// its owner removes it.
		return nil
	default:
		return nil
	}
}

func Inject(homeDir string, adapter agents.Adapter) (InjectionResult, error) {
	return InjectAtPath(TargetPath(homeDir, adapter), adapter)
}

// InjectAtPath writes the permission overlay to the caller-selected settings
// path while preserving each adapter's permission capability check. Only the
// OpenCode selected settings refuse symlinked, non-regular or locked files;
// other agents keep the shared writer behavior.
func InjectAtPath(settingsPath string, adapter agents.Adapter) (InjectionResult, error) {
	if settingsPath == "" {
		return InjectionResult{}, nil
	}

	overlay := agentOverlay(adapter.Agent())
	if overlay == nil {
		return InjectionResult{}, nil
	}
	if adapter.Agent() == model.AgentOpenCode {
		if err := filemerge.RefuseLockedSettingsFile(settingsPath); err != nil {
			return InjectionResult{}, err
		}
	}

	merge := filemerge.MergeJSONObjectsForPath
	switch adapter.Agent() {
	case model.AgentClaudeCode:
		merge = mergeClaudeCodePermissionsForPath
	case model.AgentOpenCode:
		merge = filemerge.MergeOpenCodeJSONDefaultsForPath
	}
	if adapter.Agent() == model.AgentOpenCode {
		defaultsMerge := merge
		merge = func(path string, base, overlay []byte) ([]byte, error) {
			base = upgradeUntouchedRemoteAsk(base)
			return defaultsMerge(path, base, withoutRulesLooserThanUserDefault(base, overlay))
		}
	}
	writeResult, err := mergeJSONFile(settingsPath, overlay, merge)
	if err != nil {
		return InjectionResult{}, err
	}

	return InjectionResult{Changed: writeResult.Changed, Files: []string{settingsPath}}, nil
}

// staleClaudeCodeDenyRules maps the cwd-relative home rules earlier releases
// wrote to their home-anchored replacements (#5280).
var staleClaudeCodeDenyRules = map[string]string{
	"Read(.ssh/*)":               "Read(~/.ssh/**)",
	"Edit(.ssh/*)":               "Edit(~/.ssh/**)",
	"Read(.credentials/*)":       "Read(~/.credentials/**)",
	"Edit(.credentials/*)":       "Edit(~/.credentials/**)",
	"Read(Library/Keychains/*)":  "Read(~/Library/Keychains/**)",
	"Edit(Library/Keychains/*)":  "Edit(~/Library/Keychains/**)",
	"Read(.aws/credentials)":     "Read(~/.aws/credentials)",
	"Edit(.aws/credentials)":     "Edit(~/.aws/credentials)",
	"Read(.config/gh/hosts.yml)": "Read(~/.config/gh/hosts.yml)",
	"Edit(.config/gh/hosts.yml)": "Edit(~/.config/gh/hosts.yml)",
}

// mergeClaudeCodePermissionsForPath seeds the mode and the ask and
// deny lists only when absent. Existing lists,
// including an explicit empty list, belong to the user; reinjection must neither
// replace them nor append defaults that undo a deliberately narrowed policy. It
// only anchors stale package rules in place, dropping any duplicate.
func mergeClaudeCodePermissionsForPath(path string, base, overlay []byte) ([]byte, error) {
	existing, err := filemerge.UnmarshalJSONObject(base)
	if err != nil {
		return filemerge.MergeJSONObjectsForPath(path, base, overlay)
	}
	permissions, _ := existing["permissions"].(map[string]any)
	if len(permissions) == 0 {
		return filemerge.MergeJSONObjectsForPath(path, base, overlay)
	}
	defaults, err := filemerge.UnmarshalJSONObject(overlay)
	if err != nil {
		return nil, err
	}
	if defaultPermissions, ok := defaults["permissions"].(map[string]any); ok {
		if deny, ok := permissions["deny"].([]any); ok {
			permissions["deny"] = anchorStaleClaudeCodeDenyRules(deny)
		}
		for key := range permissions {
			ours := ruleNames(defaultPermissions[key])
			delete(defaultPermissions, key)
			rules, isList := permissions[key].([]any)
			if !isList || len(ours) == 0 {
				continue
			}
			if untouched(rules, key, ours) {
				for _, rule := range addedClaudeCodeRules[key] {
					if !slices.Contains(rules, any(rule)) {
						rules = append(rules, rule)
					}
				}
			}
			defaultPermissions[key] = rules
		}
	}
	overlay, err = json.Marshal(defaults)
	if err != nil {
		return nil, err
	}
	return filemerge.MergeJSONObjectsForPath(path, base, overlay)
}

func ruleNames(value any) []string {
	rules, _ := value.([]any)
	var names []string
	for _, rule := range rules {
		if name, ok := rule.(string); ok {
			names = append(names, name)
		}
	}
	return names
}

func anchorStaleClaudeCodeDenyRules(deny []any) []any {
	present := map[string]bool{}
	for _, rule := range deny {
		if name, ok := rule.(string); ok {
			present[name] = true
		}
	}
	anchored := make([]any, 0, len(deny))
	for _, rule := range deny {
		name, _ := rule.(string)
		if replacement, stale := staleClaudeCodeDenyRules[name]; stale {
			if present[replacement] {
				continue
			}
			present[replacement] = true
			rule = replacement
		}
		anchored = append(anchored, rule)
	}
	return anchored
}

// upgradeUntouchedRemoteAsk rewrites the v5.1.0 remote-command overlay from
// "ask" to "deny" (#4324, #5285). The defaults merge never overwrites existing
// values and the last match wins, so an upgraded install would otherwise keep
// asking for ssh/scp/sftp/rsync while fresh installs deny them. Only the
// untouched fingerprint is migrated: all eight keys present with the value
// "ask". If any key is missing or has another value the user customized it, so
// base is returned unchanged. Key order is preserved because it decides which
// rule wins. Any parse problem also returns base unchanged.
func upgradeUntouchedRemoteAsk(base []byte) []byte {
	root, ok := parseOrderedObject(base)
	if !ok {
		return base
	}
	permission, ok := root.get("permission")
	if !ok {
		return base
	}
	permissionObject, ok := parseOrderedObject(permission)
	if !ok {
		return base
	}
	bash, ok := permissionObject.get("bash")
	if !ok {
		return base
	}
	bashObject, ok := parseOrderedObject(bash)
	if !ok {
		return base
	}
	fingerprint := map[string]bool{}
	for _, command := range openCodeRemoteCommands {
		fingerprint[command] = true
		fingerprint[command+" *"] = true
	}
	seen := 0
	for _, entry := range bashObject {
		if !fingerprint[entry.key] {
			continue
		}
		if string(entry.value) != `"ask"` {
			return base
		}
		seen++
	}
	if seen != len(fingerprint) {
		return base
	}
	for i, entry := range bashObject {
		if fingerprint[entry.key] {
			bashObject[i].value = json.RawMessage(`"deny"`)
		}
	}
	permissionObject.set("bash", bashObject.encode())
	root.set("permission", permissionObject.encode())
	return root.encode()
}

type orderedEntry struct {
	key   string
	value json.RawMessage
}

type orderedObject []orderedEntry

func (o orderedObject) get(key string) (json.RawMessage, bool) {
	for _, entry := range o {
		if entry.key == key {
			return entry.value, true
		}
	}
	return nil, false
}

func (o orderedObject) set(key string, value []byte) {
	for i := range o {
		if o[i].key == key {
			o[i].value = value
		}
	}
}

func (o orderedObject) encode() []byte {
	var encoded bytes.Buffer
	encoded.WriteByte('{')
	for i, entry := range o {
		if i > 0 {
			encoded.WriteByte(',')
		}
		name, _ := json.Marshal(entry.key)
		encoded.Write(name)
		encoded.WriteByte(':')
		encoded.Write(entry.value)
	}
	encoded.WriteByte('}')
	return encoded.Bytes()
}

// parseOrderedObject reads a JSON object keeping its key order. It reports
// false for anything that is not a well-formed object with unique keys.
func parseOrderedObject(raw []byte) (orderedObject, bool) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	if token, err := decoder.Token(); err != nil || token != json.Delim('{') {
		return nil, false
	}
	object := orderedObject{}
	seen := map[string]bool{}
	for decoder.More() {
		token, err := decoder.Token()
		key, isString := token.(string)
		if err != nil || !isString || seen[key] {
			return nil, false
		}
		seen[key] = true
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return nil, false
		}
		object = append(object, orderedEntry{key: key, value: value})
	}
	if token, err := decoder.Token(); err != nil || token != json.Delim('}') {
		return nil, false
	}
	return object, true
}

// withoutRulesLooserThanUserDefault drops overlay tool rules looser than the
// user's root permission "*" (deny is stricter than ask, ask than allow).
// Merged into a tool map the user scoped, such a rule follows the root "*" and,
// as the last match, would loosen the user's default.
func withoutRulesLooserThanUserDefault(base, overlay []byte) []byte {
	strictness := map[string]int{"allow": 0, "ask": 1, "deny": 2}
	root, err := filemerge.UnmarshalJSONObject(base)
	if err != nil {
		return overlay
	}
	permission, _ := root["permission"].(map[string]any)
	rootAction, _ := permission["*"].(string)
	if patterns, ok := permission["*"].(map[string]any); ok {
		rootAction, _ = patterns["*"].(string)
	}
	floor, ok := strictness[rootAction]
	if !ok || floor == 0 {
		return overlay
	}
	defaults, err := filemerge.UnmarshalJSONObject(overlay)
	if err != nil {
		return overlay
	}
	rules, _ := defaults["permission"].(map[string]any)
	for _, value := range rules {
		patterns, _ := value.(map[string]any)
		for pattern, action := range patterns {
			if name, _ := action.(string); strictness[name] < floor {
				delete(patterns, pattern)
			}
		}
	}
	encoded, err := json.Marshal(defaults)
	if err != nil {
		return overlay
	}
	return encoded
}

func mergeJSONFile(path string, overlay []byte, merge func(string, []byte, []byte) ([]byte, error)) (filemerge.WriteResult, error) {
	baseJSON, err := osReadFile(path)
	if err != nil {
		return filemerge.WriteResult{}, err
	}

	merged, err := merge(path, baseJSON, overlay)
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

// RemoveClaudeCodeDefaults takes back what this package wrote to a Claude Code
// settings document: the default mode and the default ask and deny
// rules. Every other
// rule or mode belongs to the user and stays. It reports whether it changed
// anything.
func RemoveClaudeCodeDefaults(raw []byte) ([]byte, bool, error) {
	settings, err := filemerge.UnmarshalJSONObject(raw)
	if err != nil {
		return nil, false, err
	}
	current, ok := settings["permissions"].(map[string]any)
	if !ok {
		return raw, false, nil
	}
	var defaults struct {
		Permissions struct {
			DefaultMode string   `json:"defaultMode"`
			Ask         []string `json:"ask"`
			Deny        []string `json:"deny"`
		} `json:"permissions"`
	}
	if err := json.Unmarshal(claudeCodeOverlayJSON, &defaults); err != nil {
		return nil, false, err
	}

	changed := false
	if current["defaultMode"] == defaults.Permissions.DefaultMode {
		delete(current, "defaultMode")
		changed = true
	}
	for key, ours := range map[string][]string{"ask": defaults.Permissions.Ask, "deny": defaults.Permissions.Deny} {
		rules, ok := current[key].([]any)
		if !ok {
			continue
		}
		// A list that misses one of our rules was written or edited by the
		// user, so all of it stays.
		if !untouched(rules, key, ours) {
			continue
		}
		kept := slices.DeleteFunc(slices.Clone(rules), func(rule any) bool {
			name, isString := rule.(string)
			return isString && slices.Contains(ours, name)
		})
		changed = true
		if len(kept) == 0 {
			delete(current, key)
		} else {
			current[key] = kept
		}
	}
	if !changed {
		return raw, false, nil
	}
	if len(current) == 0 {
		delete(settings, "permissions")
	}
	updated, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return nil, false, err
	}
	return append(updated, '\n'), true, nil
}
