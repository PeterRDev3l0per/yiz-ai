package brain

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/PeterRDev3l0per/yiz-ai/internal/agents"
	"github.com/PeterRDev3l0per/yiz-ai/internal/agents/claude"
	"github.com/PeterRDev3l0per/yiz-ai/internal/agents/codex"
	"github.com/PeterRDev3l0per/yiz-ai/internal/agents/gemini"
	"github.com/PeterRDev3l0per/yiz-ai/internal/agents/opencode"
	"github.com/PeterRDev3l0per/yiz-ai/internal/model"
)

// ─── #1635 Antigravity prevalidation and write accounting tests ─────────────

var errAntigravityWriteFault = errors.New("injected antigravity write fault")

// failAntigravityWrite routes every Antigravity write through the real writer
// on real disk, except writes whose path ends in suffix: when land is true the
// real bytes still land and only the returned result carries the fault; when
// land is false the real writer is never called, simulating a failure before
// any replacement.
// antigravityGlobalMCPSuffix locates the shared agy MCP config under the
// ~/.gemini/config root, where third-party servers and legacy managed yiz-brain
// duplicates live.
var antigravityGlobalMCPSuffix = filepath.Join(".gemini", "config", "mcp_config.json")

// ─── #1635 UNIT2 Antigravity plugin before-image and recovery tests ──────────

var errAntigravityRemoveFault = errors.New("injected antigravity remove fault")

// seedAntigravityGlobalManagedDuplicate writes the shared global Antigravity
// MCP config (context7 + managed yiz-brain duplicate); returns path and bytes.
func seedAntigravityGlobalManagedDuplicate(t *testing.T, home string) (string, string) {
	t.Helper()
	globalPath := filepath.Join(home, antigravityGlobalMCPSuffix)
	if err := os.MkdirAll(filepath.Dir(globalPath), 0o755); err != nil {
		t.Fatalf("MkdirAll(%q) error = %v", filepath.Dir(globalPath), err)
	}
	global := `{
  "mcpServers": {
    "context7": {"command": "npx", "args": ["-y", "@upstash/context7-mcp"]},
    "yiz-brain": {"command": "/usr/local/bin/yiz-brain", "args": ["mcp"]}
  }
}
`
	if err := os.WriteFile(globalPath, []byte(global), 0o644); err != nil {
		t.Fatalf("WriteFile(%q) error = %v", globalPath, err)
	}
	return globalPath, global
}

// assertAntigravityLandedFiles asserts mutations reported iff want is non-empty, exactly want, in order.
func assertAntigravityLandedFiles(t *testing.T, result InjectionResult, want []string) {
	t.Helper()
	if result.Changed != (len(want) > 0) {
		t.Fatalf("result.Changed = %v, want %v (mutations %v)", result.Changed, len(want) > 0, want)
	}
	if len(result.Files) != len(want) {
		t.Fatalf("result.Files = %v, want %v", result.Files, want)
	}
	for i, path := range want {
		if result.Files[i] != path {
			t.Fatalf("result.Files[%d] = %q, want %q (all: %v)", i, result.Files[i], path, result.Files)
		}
	}
}

// assertAntigravityFaults asserts the injection failed and preserved every error identity in wants.
func assertAntigravityFaults(t *testing.T, err error, wants ...error) {
	t.Helper()
	if err == nil {
		t.Fatal("Inject(antigravity) succeeded; want an injected fault")
	}
	for _, want := range wants {
		if !errors.Is(err, want) {
			t.Fatalf("error = %v, want errors.Is(err, %v)", err, want)
		}
	}
}

// readAntigravityFile reads a fixture or result file, failing on IO errors.
func readAntigravityFile(t *testing.T, path string) []byte {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile(%q) error = %v", path, err)
	}
	return raw
}

// seedAntigravitySoleEntry writes a sole managed-entry global config; returns dir, path, bytes.
func seedAntigravitySoleEntry(t *testing.T, home string) (string, string, string) {
	t.Helper()
	cliDir := filepath.Join(home, ".gemini", "antigravity-cli")
	mcpPath := filepath.Join(home, antigravityGlobalMCPSuffix)
	if err := os.MkdirAll(filepath.Dir(mcpPath), 0o755); err != nil {
		t.Fatalf("MkdirAll(%q) error = %v", filepath.Dir(mcpPath), err)
	}
	sole := `{"mcpServers":{"yiz-brain":{"command":"/usr/local/bin/yiz-brain","args":["mcp"]}}}` + "\n"
	if err := os.WriteFile(mcpPath, []byte(sole), 0o644); err != nil {
		t.Fatalf("WriteFile(%q) error = %v", mcpPath, err)
	}
	return cliDir, mcpPath, sole
}

// ─── #1635 A: concurrency drift guards on classify and rollback ─────────────

func TestBrainSelectedSettingsRefuseNestedCommentsAndLockedMode(t *testing.T) {

	for _, tc := range []struct {
		name, content string
		mode          os.FileMode
	}{
		{"nested comments", "{\"mcp\":{\"other\":{/* keep */\"type\":\"remote\"}}}\n", 0o600},
		{"locked mode", "{\"mcp\":{}}\n", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if runtime.GOOS == "windows" && tc.mode != 0o600 {
				t.Skip("file permission bits are not supported on Windows")
			}
			path := filepath.Join(t.TempDir(), "opencode.jsonc")
			if err := os.WriteFile(path, []byte(tc.content), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(path, tc.mode); err != nil {
				t.Fatal(err)
			}
			_, err := InjectWithOptions(t.TempDir(), opencodeAdapter(), InjectOptions{OpenCodeSettingsPath: path})
			if err == nil || !strings.Contains(err.Error(), "refuse") {
				t.Fatalf("want actionable refusal, got %v", err)
			}
			info, statErr := os.Stat(path)
			if statErr != nil {
				t.Fatal(statErr)
			}
			if runtime.GOOS != "windows" && info.Mode().Perm() != tc.mode {
				t.Fatalf("settings mode changed: %04o", info.Mode().Perm())
			}
			if err := os.Chmod(path, 0o600); err != nil {
				t.Fatal(err)
			}
			got, readErr := os.ReadFile(path)
			if readErr != nil {
				t.Fatal(readErr)
			}
			if string(got) != tc.content {
				t.Fatalf("settings bytes changed: %q", got)
			}
		})
	}
}

func TestBrainSelectedSettingsPreservePrivateMode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "opencode.jsonc")
	if err := os.WriteFile(path, []byte("{\"mcp\":{}}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := mergeJSONFile(path, []byte(`{"mcp":{"yiz-brain":{"type":"local"}}}`)); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		return // POSIX permission bits are not preserved on Windows.
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("settings mode = %v, error = %v; want 0600", info, err)
	}
}

// The selected-settings refusal is OpenCode-only; the shared merge helper keeps
// the base writer behavior for other agents' dotfiles-managed (symlinked) files.
func TestSharedMergeKeepsBaseWriterBehaviorForSymlinkedSettings(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "dotfiles.json")
	settings := filepath.Join(dir, "settings.json")
	original := []byte("{\"mcpServers\":{}}\n")
	if err := os.WriteFile(target, original, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, settings); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	_, err := mergeJSONFile(settings, []byte(`{"mcpServers":{"yiz-brain":{"command":"yiz-brain"}}}`))
	if err == nil || !strings.Contains(err.Error(), "refusing to read symlink") || strings.Contains(err.Error(), "select a regular settings file") {
		t.Fatalf("mergeJSONFile() error = %v; want base writer symlink error, not the OpenCode refusal", err)
	}
	if link, err := os.Readlink(settings); err != nil || link != target {
		t.Fatalf("settings symlink changed: %q, %v", link, err)
	}
	if got, err := os.ReadFile(target); err != nil || !bytes.Equal(got, original) {
		t.Fatalf("settings target changed: %q, %v", got, err)
	}
}

func TestBrainSelectedSettingsRefuseSymlink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "user.jsonc")
	selected := filepath.Join(dir, "opencode.jsonc")
	if err := os.WriteFile(target, []byte("{\"mcp\":{}}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, selected); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	_, err := InjectWithOptions(t.TempDir(), opencodeAdapter(), InjectOptions{OpenCodeSettingsPath: selected})
	if err == nil || !strings.Contains(err.Error(), "select a regular settings file") {
		t.Fatalf("InjectWithOptions() error = %v; want OpenCode symlink refusal", err)
	}
}

func claudeAdapter() agents.Adapter   { return claude.NewAdapter() }
func opencodeAdapter() agents.Adapter { return opencode.NewAdapter() }
func codexAdapter() agents.Adapter    { return codex.NewAdapter() }

func validCodexRuntime(t *testing.T) {
	t.Helper()
	t.Cleanup(codex.SetRuntimeVersionCommandForTest("codex-cli 0.144.0", nil))
}
func geminiAdapter() agents.Adapter { return gemini.NewAdapter() }

// assertArgsHaveToolsAgent is a shared helper that validates a JSON file
// contains the MCP "yiz-brain" entry with --tools=agent in args.
func assertArgsHaveToolsAgent(t *testing.T, path string) {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile(%q) error = %v", path, err)
	}
	text := string(content)
	if !strings.Contains(text, `"--tools=agent"`) {
		t.Fatalf("file %q missing --tools=agent in args; got:\n%s", path, text)
	}
}

func TestInjectClaudeWritesUserRegistryPreservingUnrelatedData(t *testing.T) {
	home := t.TempDir()
	mockBrainLookPath(t, "/opt/homebrew/bin/yiz-brain", "")
	registryPath := claude.UserConfigPath(home)
	seed := []byte(`{"oauthAccount":{"emailAddress":"user@example.com"},"projects":{"/repo":{"allowedTools":[]}},"mcpServers":{"codegraph":{"command":"codegraph"}}}`)
	if err := os.WriteFile(registryPath, seed, 0o644); err != nil {
		t.Fatalf("WriteFile(user registry) error = %v", err)
	}

	result, err := Inject(home, claudeAdapter())
	if err != nil {
		t.Fatalf("Inject() error = %v", err)
	}
	if !result.Changed {
		t.Fatalf("Inject() changed = false")
	}

	registry := readJSONFile(t, registryPath)
	assertNestedString(t, registry, "user@example.com", "oauthAccount", "emailAddress")
	assertNestedString(t, registry, "codegraph", "mcpServers", "codegraph", "command")
	assertNestedString(t, registry, "yiz-brain", "mcpServers", "yiz-brain", "command")
	assertNestedStrings(t, registry, []string{"mcp", "--tools=agent"}, "mcpServers", "yiz-brain", "args")
	if info, statErr := os.Stat(registryPath); statErr != nil {
		t.Fatalf("Stat(user registry) error = %v", statErr)
	} else if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("user registry mode = %o; want 0600", info.Mode().Perm())
	}
	legacyPath := filepath.Join(home, ".claude", "mcp", "yiz-brain.json")
	if _, statErr := os.Stat(legacyPath); !os.IsNotExist(statErr) {
		t.Fatalf("fresh injection must not create legacy config %q; stat error = %v", legacyPath, statErr)
	}
}

func TestInjectClaudeRefusesCorruptUserRegistryWithoutMutation(t *testing.T) {
	home := t.TempDir()
	registryPath := claude.UserConfigPath(home)
	corrupt := []byte("{ not json")
	if err := os.WriteFile(registryPath, corrupt, 0o600); err != nil {
		t.Fatalf("WriteFile(corrupt registry) error = %v", err)
	}

	if _, err := Inject(home, claudeAdapter()); err == nil {
		t.Fatal("Inject() error = nil; want corrupt registry refusal")
	}
	after, err := os.ReadFile(registryPath)
	if err != nil {
		t.Fatalf("ReadFile(corrupt registry) error = %v", err)
	}
	if !bytes.Equal(after, corrupt) {
		t.Fatalf("corrupt registry mutated: got %q, want %q", after, corrupt)
	}
}

func TestInjectClaudeWritesProtocolSection(t *testing.T) {
	home := t.TempDir()

	_, err := Inject(home, claudeAdapter())
	if err != nil {
		t.Fatalf("Inject() error = %v", err)
	}

	claudeMDPath := filepath.Join(home, ".claude", "CLAUDE.md")
	content, err := os.ReadFile(claudeMDPath)
	if err != nil {
		t.Fatalf("ReadFile(CLAUDE.md) error = %v", err)
	}

	text := string(content)
	if !strings.Contains(text, "<!-- yiz-ai:brain-protocol -->") {
		t.Fatal("CLAUDE.md missing open marker for brain-protocol")
	}
	if !strings.Contains(text, "<!-- /yiz-ai:brain-protocol -->") {
		t.Fatal("CLAUDE.md missing close marker for brain-protocol")
	}
	// Real content check.
	if !strings.Contains(text, "mem_save") {
		t.Fatal("CLAUDE.md missing real yiz-brain protocol content (expected 'mem_save')")
	}
	if !strings.Contains(text, "needs_review") {
		t.Fatal("CLAUDE.md missing memory lifecycle stale-context rule (expected 'needs_review')")
	}
}

func TestInjectClaudeIsIdempotent(t *testing.T) {
	home := t.TempDir()

	first, err := Inject(home, claudeAdapter())
	if err != nil {
		t.Fatalf("Inject() first error = %v", err)
	}
	if !first.Changed {
		t.Fatalf("Inject() first changed = false")
	}
	registryPath := claude.UserConfigPath(home)
	afterFirst, err := os.ReadFile(registryPath)
	if err != nil {
		t.Fatalf("ReadFile(user registry after first injection) error = %v", err)
	}

	second, err := Inject(home, claudeAdapter())
	if err != nil {
		t.Fatalf("Inject() second error = %v", err)
	}
	if second.Changed {
		t.Fatalf("Inject() second changed = true")
	}
	afterSecond, err := os.ReadFile(registryPath)
	if err != nil {
		t.Fatalf("ReadFile(user registry after second injection) error = %v", err)
	}
	if !bytes.Equal(afterFirst, afterSecond) {
		t.Fatal("second injection must leave the user registry byte-identical")
	}
}

func TestInjectOpenCodeMergesBrainToSettings(t *testing.T) {
	home := t.TempDir()

	result, err := Inject(home, opencodeAdapter())
	if err != nil {
		t.Fatalf("Inject() error = %v", err)
	}
	if !result.Changed {
		t.Fatalf("Inject() changed = false")
	}

	// Should include opencode.json and AGENTS.md (fallback protocol injection).
	if len(result.Files) != 2 {
		t.Fatalf("Inject() files = %v, want exactly 2 (opencode.json + AGENTS.md)", result.Files)
	}

	configPath := filepath.Join(home, ".config", "opencode", "opencode.json")
	config, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("ReadFile(opencode.json) error = %v", err)
	}

	text := string(config)
	if !strings.Contains(text, `"yiz-brain"`) {
		t.Fatal("opencode.json missing yiz-brain server entry")
	}
	if !strings.Contains(text, `"mcp"`) {
		t.Fatal("opencode.json missing mcp key")
	}
	if strings.Contains(text, `"mcpServers"`) {
		t.Fatal("opencode.json should use 'mcp' key, not 'mcpServers'")
	}
	if !strings.Contains(text, `"type": "local"`) {
		t.Fatal("opencode.json yiz-brain missing type: local")
	}
	// OpenCode 1.3.3+: command must be an array, no separate "args" field.
	if !strings.Contains(text, `"--tools=agent"`) {
		t.Fatal("opencode.json missing --tools=agent in command array")
	}
	if strings.Contains(text, `"args"`) {
		t.Fatal("opencode.json must NOT have a separate args field — command must be an array")
	}

	// Verify NO plugin files or plugin arrays exist.
	pluginPath := filepath.Join(home, ".config", "opencode", "plugins", "yiz-brain.ts")
	if _, err := os.Stat(pluginPath); err == nil {
		t.Fatal("plugin file should NOT exist — old approach removed")
	}
	if strings.Contains(text, `"plugins"`) {
		t.Fatal("opencode.json should NOT contain plugins key")
	}

	agentsPath := filepath.Join(home, ".config", "opencode", "AGENTS.md")
	agentsContent, err := os.ReadFile(agentsPath)
	if err != nil {
		t.Fatalf("ReadFile(AGENTS.md) error = %v", err)
	}
	agentsText := string(agentsContent)
	if !strings.Contains(agentsText, "<!-- yiz-ai:brain-protocol -->") {
		t.Fatal("AGENTS.md missing yiz-brain protocol section marker")
	}
	if !strings.Contains(agentsText, "mem_save") {
		t.Fatal("AGENTS.md missing yiz-brain protocol content (expected 'mem_save')")
	}
}

func TestInjectOpenCodeIsIdempotent(t *testing.T) {
	home := t.TempDir()

	first, err := Inject(home, opencodeAdapter())
	if err != nil {
		t.Fatalf("Inject() first error = %v", err)
	}
	if !first.Changed {
		t.Fatalf("Inject() first changed = false")
	}

	second, err := Inject(home, opencodeAdapter())
	if err != nil {
		t.Fatalf("Inject() second error = %v", err)
	}
	if second.Changed {
		t.Fatalf("Inject() second changed = true")
	}
}

// TestInjectOpenCodeMigratesFromOldFormat verifies that when a user's
// opencode.json contains the old v1.11.3 format (separate "args" key),
// Inject() replaces mcp.yiz-brain atomically so that "args" is absent and
// "command" is an array — the format required by OpenCode 1.3.3+.
func TestInjectOpenCodeMigratesFromOldFormat(t *testing.T) {
	home := t.TempDir()

	mockBrainLookPath(t, "/opt/homebrew/bin/yiz-brain", "")

	adapter := opencodeAdapter()
	configPath := adapter.SettingsPath(home)
	if err := os.MkdirAll(filepath.Dir(configPath), 0o755); err != nil {
		t.Fatalf("MkdirAll error = %v", err)
	}

	// Pre-seed with the old v1.11.3 format.
	oldFormat := `{"mcp": {"yiz-brain": {"command": "/opt/homebrew/bin/yiz-brain", "args": ["mcp","--tools=agent"], "type": "local"}}}`
	if err := os.WriteFile(configPath, []byte(oldFormat), 0o644); err != nil {
		t.Fatalf("WriteFile(opencode.json) error = %v", err)
	}

	result, err := Inject(home, adapter)
	if err != nil {
		t.Fatalf("Inject() error = %v", err)
	}
	if !result.Changed {
		t.Fatalf("Inject() changed = false; expected migration to produce a change")
	}

	content, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("ReadFile(opencode.json) error = %v", err)
	}

	// (1) "args" key must be absent from mcp.yiz-brain.
	if strings.Contains(string(content), `"args"`) {
		t.Fatalf("mcp.yiz-brain still contains 'args' key after migration; got:\n%s", content)
	}

	// (2) command must be a []any containing the yiz-brain binary.
	var parsed map[string]any
	if err := json.Unmarshal(content, &parsed); err != nil {
		t.Fatalf("Unmarshal(opencode.json) error = %v", err)
	}
	mcpMap, _ := parsed["mcp"].(map[string]any)
	brainMap, _ := mcpMap["yiz-brain"].(map[string]any)
	cmdRaw, ok := brainMap["command"]
	if !ok {
		t.Fatalf("mcp.yiz-brain missing command key; got:\n%s", content)
	}
	cmdArr, ok := cmdRaw.([]any)
	if !ok {
		t.Fatalf("mcp.yiz-brain.command must be []any after migration, got %T; got:\n%s", cmdRaw, content)
	}
	if len(cmdArr) == 0 {
		t.Fatalf("mcp.yiz-brain.command array is empty; got:\n%s", content)
	}
	firstElem, _ := cmdArr[0].(string)
	if firstElem == "" {
		t.Fatalf("mcp.yiz-brain.command[0] is empty or not a string; got:\n%s", content)
	}
	// Must end with "yiz-brain".
	if filepath.Base(firstElem) != "yiz-brain" {
		t.Fatalf("mcp.yiz-brain.command[0] = %q does not end with 'yiz-brain'; got:\n%s", firstElem, content)
	}

	// (3) Second Inject() call must be idempotent (changed=false).
	second, err := Inject(home, adapter)
	if err != nil {
		t.Fatalf("Inject() second error = %v", err)
	}
	if second.Changed {
		t.Fatalf("Inject() second changed = true; expected idempotent (no change)")
	}
}

// A file yiz-brain cannot parse belongs to the user: it is refused by name and
// kept byte for byte, not replaced by the managed entry (#5975).
func TestInjectRefusesMalformedUserFile(t *testing.T) {
	home := t.TempDir()
	for _, tc := range []struct {
		adapter agents.Adapter
		path    string
	}{
		{geminiAdapter(), geminiAdapter().SettingsPath(home)},
		{opencodeAdapter(), opencodeAdapter().SettingsPath(home)},
	} {
		t.Run(string(tc.adapter.Agent()), func(t *testing.T) {
			if err := os.MkdirAll(filepath.Dir(tc.path), 0o755); err != nil {
				t.Fatalf("MkdirAll error = %v", err)
			}
			if err := os.WriteFile(tc.path, []byte("allow: all"), 0o644); err != nil {
				t.Fatalf("WriteFile(malformed file) error = %v", err)
			}

			if _, err := Inject(home, tc.adapter); err == nil || !strings.Contains(err.Error(), fmt.Sprintf("%q", tc.path)) {
				t.Fatalf("Inject() error = %v, want a refusal naming %q", err, tc.path)
			}
			if content, err := os.ReadFile(tc.path); err != nil || string(content) != "allow: all" {
				t.Fatalf("malformed file changed: %q, %v", content, err)
			}
		})
	}
}

// ─── Gemini tests ─────────────────────────────────────────────────────────────

func TestInjectGeminiToolsFlagPresent(t *testing.T) {
	home := t.TempDir()

	result, err := Inject(home, geminiAdapter())
	if err != nil {
		t.Fatalf("Inject(gemini) error = %v", err)
	}
	if !result.Changed {
		t.Fatalf("Inject(gemini) changed = false")
	}

	settingsPath := filepath.Join(home, ".gemini", "settings.json")
	content, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatalf("ReadFile(settings.json) error = %v", err)
	}
	text := string(content)
	if !strings.Contains(text, `"mcpServers"`) {
		t.Fatal("settings.json missing mcpServers key")
	}
	if !strings.Contains(text, `"yiz-brain"`) {
		t.Fatal("settings.json missing yiz-brain entry")
	}
	// RED: Gemini overlay must use --tools=agent
	if !strings.Contains(text, `"--tools=agent"`) {
		t.Fatal("settings.json missing --tools=agent in args")
	}
}

// ─── Codex tests ──────────────────────────────────────────────────────────────

func TestInjectCodexWritesTOMLMCP(t *testing.T) {
	validCodexRuntime(t)
	home := t.TempDir()

	result, err := Inject(home, codexAdapter())
	if err != nil {
		t.Fatalf("Inject(codex) error = %v", err)
	}
	if !result.Changed {
		t.Fatalf("Inject(codex) changed = false")
	}

	configPath := filepath.Join(home, ".codex", "config.toml")
	content, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("ReadFile(config.toml) error = %v", err)
	}
	text := string(content)
	if !strings.Contains(text, "[mcp_servers.yiz-brain]") {
		t.Fatalf("config.toml missing [mcp_servers.yiz-brain] block; got:\n%s", text)
	}
	// command must reference the yiz-brain binary — either relative ("yiz-brain") or an
	// absolute path (when yiz-brain is on PATH). Both are valid.
	if !strings.Contains(text, "command = ") {
		t.Fatalf("config.toml missing command field; got:\n%s", text)
	}
	cmdLine := ""
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "command = ") {
			cmdLine = strings.TrimSpace(line)
			break
		}
	}
	if cmdLine == "" {
		t.Fatalf("config.toml missing command line; got:\n%s", text)
	}
	// The command value must end with "yiz-brain" or "yiz-brain.exe".
	cmdVal := strings.TrimPrefix(cmdLine, "command = ")
	cmdVal = strings.Trim(cmdVal, `"`)
	base := filepath.Base(cmdVal)
	if base != "yiz-brain" && base != "yiz-brain.exe" {
		t.Fatalf("config.toml command %q does not reference yiz-brain binary; got:\n%s", cmdVal, text)
	}
	if !strings.Contains(text, `"--tools=agent"`) {
		t.Fatalf("config.toml missing --tools=agent; got:\n%s", text)
	}
}

func TestInjectCodexWritesInstructionFiles(t *testing.T) {
	validCodexRuntime(t)
	home := t.TempDir()

	_, err := Inject(home, codexAdapter())
	if err != nil {
		t.Fatalf("Inject(codex) error = %v", err)
	}

	instructionsPath := filepath.Join(home, ".codex", "yiz-brain-instructions.md")
	content, err := os.ReadFile(instructionsPath)
	if err != nil {
		t.Fatalf("ReadFile(yiz-brain-instructions.md) error = %v", err)
	}
	if !strings.Contains(string(content), "mem_save") {
		t.Fatal("yiz-brain-instructions.md missing expected content (mem_save)")
	}
	if !strings.Contains(string(content), "needs_review") {
		t.Fatal("yiz-brain-instructions.md missing memory lifecycle stale-context rule (needs_review)")
	}

	compactPath := filepath.Join(home, ".codex", "yiz-brain-compact-prompt.md")
	compactContent, err := os.ReadFile(compactPath)
	if err != nil {
		t.Fatalf("ReadFile(yiz-brain-compact-prompt.md) error = %v", err)
	}
	if !strings.Contains(string(compactContent), "FIRST ACTION REQUIRED") {
		t.Fatal("yiz-brain-compact-prompt.md missing expected content (FIRST ACTION REQUIRED)")
	}
}

func TestInjectCodexInjectsTOMLKeys(t *testing.T) {
	validCodexRuntime(t)
	home := t.TempDir()

	_, err := Inject(home, codexAdapter())
	if err != nil {
		t.Fatalf("Inject(codex) error = %v", err)
	}

	configPath := filepath.Join(home, ".codex", "config.toml")
	content, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("ReadFile(config.toml) error = %v", err)
	}
	text := string(content)

	instructionsPath := filepath.Join(home, ".codex", "yiz-brain-instructions.md")
	if !strings.Contains(text, `model_instructions_file`) {
		t.Fatalf("config.toml missing model_instructions_file key; got:\n%s", text)
	}
	normText := strings.ReplaceAll(strings.ReplaceAll(text, "\\\\", "/"), "\\", "/")
	normInstrPath := filepath.ToSlash(instructionsPath)
	if !strings.Contains(normText, normInstrPath) {
		t.Fatalf("config.toml model_instructions_file does not reference %q; got:\n%s", instructionsPath, text)
	}

	compactPath := filepath.Join(home, ".codex", "yiz-brain-compact-prompt.md")
	if !strings.Contains(text, `experimental_compact_prompt_file`) {
		t.Fatalf("config.toml missing experimental_compact_prompt_file key; got:\n%s", text)
	}
	normCompactPath := filepath.ToSlash(compactPath)
	if !strings.Contains(normText, normCompactPath) {
		t.Fatalf("config.toml experimental_compact_prompt_file does not reference %q; got:\n%s", compactPath, text)
	}
}

// ─── yiz-brain setup absolute path preservation tests ────────────────────────────

// TestInjectClaudePreservesAbsoluteCommandInOurEntry verifies that when
// `yiz-brain setup claude-code` has already written an absolute-path command to
// the managed legacy file, Inject() migrates it into Claude's user registry.
func TestInjectClaudePreservesAbsoluteCommandInOurEntry(t *testing.T) {
	home := t.TempDir()

	// The user pointed our own entry at an absolute path.
	absPath := "/opt/homebrew/bin/yiz-brain"
	mcpPath := claude.UserConfigPath(home)
	if err := os.MkdirAll(filepath.Dir(mcpPath), 0o755); err != nil {
		t.Fatalf("MkdirAll error = %v", err)
	}
	setupContent := []byte(`{
  "mcpServers": {"yiz-brain": {"command": "/opt/homebrew/bin/yiz-brain", "args": ["mcp", "--tools=agent"]}}
}
`)
	if err := os.WriteFile(mcpPath, setupContent, 0o644); err != nil {
		t.Fatalf("WriteFile(yiz-brain.json) error = %v", err)
	}

	// Now run Inject — should NOT overwrite the absolute command.
	_, err := Inject(home, claudeAdapter())
	if err != nil {
		t.Fatalf("Inject() error = %v", err)
	}

	registryPath := claude.UserConfigPath(home)
	content, err := os.ReadFile(registryPath)
	if err != nil {
		t.Fatalf("ReadFile(user registry) error = %v", err)
	}

	text := string(content)
	if !strings.Contains(text, absPath) {
		t.Fatalf("Inject() overwrote absolute command path; want %q preserved, got:\n%s", absPath, text)
	}
	assertArgsHaveToolsAgent(t, registryPath)
}

func TestInjectClaudeWritesDirectMCPWhateverTheSettingsSay(t *testing.T) {
	for _, tt := range []struct {
		name     string
		settings string
	}{
		{name: "plugin disabled", settings: `{"enabledPlugins":{"yiz-brain@yiz-brain":false}}`},
		{name: "malformed settings", settings: `{not-json`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			home := t.TempDir()
			mockBrainLookPath(t, "/opt/homebrew/bin/yiz-brain", "")
			settingsPath := filepath.Join(home, ".claude", "settings.json")
			if err := os.MkdirAll(filepath.Dir(settingsPath), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(settingsPath, []byte(tt.settings), 0o644); err != nil {
				t.Fatal(err)
			}

			if _, err := Inject(home, claudeAdapter()); err != nil {
				t.Fatalf("Inject() error = %v", err)
			}
			registry := readJSONFile(t, claude.UserConfigPath(home))
			assertNestedString(t, registry, "yiz-brain", "mcpServers", "yiz-brain", "command")
		})
	}
}

// TestInjectClaudePreservesAbsoluteCommandIsIdempotent verifies that calling
// Inject() twice when an absolute-path yiz-brain.json already exists does not
// cause repeated writes (idempotency).
func TestInjectClaudePreservesAbsoluteCommandIsIdempotent(t *testing.T) {
	home := t.TempDir()

	absPath := "/usr/local/bin/yiz-brain"
	mcpPath := claude.UserConfigPath(home)
	if err := os.MkdirAll(filepath.Dir(mcpPath), 0o755); err != nil {
		t.Fatalf("MkdirAll error = %v", err)
	}
	setupContent := []byte(`{
  "mcpServers": {"yiz-brain": {"command": "/usr/local/bin/yiz-brain", "args": ["mcp", "--tools=agent"]}}
}
`)
	if err := os.WriteFile(mcpPath, setupContent, 0o644); err != nil {
		t.Fatalf("WriteFile(yiz-brain.json) error = %v", err)
	}

	first, err := Inject(home, claudeAdapter())
	if err != nil {
		t.Fatalf("Inject() first error = %v", err)
	}

	second, err := Inject(home, claudeAdapter())
	if err != nil {
		t.Fatalf("Inject() second error = %v", err)
	}
	if second.Changed {
		t.Fatalf("Inject() second changed = true after absolute-path setup; want idempotent (no change)")
	}

	// Absolute path must still be present in the supported registry.
	content, err := os.ReadFile(claude.UserConfigPath(home))
	if err != nil {
		t.Fatalf("ReadFile(user registry) error = %v", err)
	}
	if !strings.Contains(string(content), absPath) {
		t.Fatalf("absolute command path %q was lost after second Inject(); got:\n%s", absPath, string(content))
	}
	_ = first // first result not the focus of this test
}

func TestInjectCodexIsIdempotent(t *testing.T) {
	validCodexRuntime(t)
	home := t.TempDir()

	first, err := Inject(home, codexAdapter())
	if err != nil {
		t.Fatalf("Inject(codex) first error = %v", err)
	}
	if !first.Changed {
		t.Fatalf("Inject(codex) first changed = false")
	}

	second, err := Inject(home, codexAdapter())
	if err != nil {
		t.Fatalf("Inject(codex) second error = %v", err)
	}
	if second.Changed {
		t.Fatalf("Inject(codex) second changed = true (should be idempotent)")
	}

	// Verify only one [mcp_servers.yiz-brain] block.
	configPath := filepath.Join(home, ".codex", "config.toml")
	content, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("ReadFile(config.toml) error = %v", err)
	}
	count := strings.Count(string(content), "[mcp_servers.yiz-brain]")
	if count != 1 {
		t.Fatalf("config.toml has %d [mcp_servers.yiz-brain] blocks, want exactly 1; got:\n%s", count, string(content))
	}
}

func TestInjectCodexPreservesBrainHeaderInsideMultilineString(t *testing.T) {
	validCodexRuntime(t)
	home := t.TempDir()
	configPath := filepath.Join(home, ".codex", "config.toml")
	if err := os.MkdirAll(filepath.Dir(configPath), 0o755); err != nil {
		t.Fatalf("MkdirAll error = %v", err)
	}
	instructions := `developer_instructions = """
Example config:
[mcp_servers.yiz-brain]
command = "fake"
Keep this text.
"""`
	if err := os.WriteFile(configPath, []byte(instructions+"\n"), 0o644); err != nil {
		t.Fatalf("WriteFile(config.toml) error = %v", err)
	}

	if _, err := Inject(home, codexAdapter()); err != nil {
		t.Fatalf("Inject(codex) first error = %v", err)
	}
	second, err := Inject(home, codexAdapter())
	if err != nil {
		t.Fatalf("Inject(codex) second error = %v", err)
	}
	if second.Changed {
		t.Fatalf("Inject(codex) second changed = true (should be idempotent)")
	}

	content, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("ReadFile(config.toml) error = %v", err)
	}
	text := string(content)
	if !strings.Contains(text, instructions) {
		t.Fatalf("developer_instructions was not preserved byte-for-byte; got:\n%s", text)
	}
	// One header lives in the preserved string, the other is the managed block.
	if count := strings.Count(text, "[mcp_servers.yiz-brain]"); count != 2 {
		t.Fatalf("config.toml has %d [mcp_servers.yiz-brain] lines, want 2; got:\n%s", count, text)
	}
	if !strings.Contains(text, `"--tools=agent"`) {
		t.Fatalf("config.toml missing managed yiz-brain block; got:\n%s", text)
	}
}

// ─── Codex profile injection tests ───────────────────────────────────────────

func TestInjectCodexPreservesLegacyProfilesWithInstalledCLI(t *testing.T) {
	validCodexRuntime(t)
	home := t.TempDir()
	profileDir := filepath.Join(home, ".codex")
	if err := os.MkdirAll(profileDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"sdd-strong.config.toml", "sdd-mid.config.toml", "sdd-cheap.config.toml"} {
		path := filepath.Join(profileDir, name)
		if err := os.WriteFile(path, []byte("user-owned profile\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	result, err := InjectWithOptions(home, codexAdapter(), InjectOptions{CodexCarrilModelAssignments: map[string]string{"sdd-strong": "gpt-6.1-astra"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"sdd-strong.config.toml", "sdd-mid.config.toml", "sdd-cheap.config.toml"} {
		path := filepath.Join(profileDir, name)
		got, err := os.ReadFile(path)
		if err != nil || string(got) != "user-owned profile\n" {
			t.Errorf("%s altered: %q, %v", name, got, err)
		}
		for _, reported := range result.Files {
			if reported == path {
				t.Errorf("retired profile reported as written: %s", path)
			}
		}
	}
}

func TestInjectCodexDoesNotCreateLegacyProfilesWithInstalledCLI(t *testing.T) {
	validCodexRuntime(t)
	home := t.TempDir()
	result, err := Inject(home, codexAdapter())
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"sdd-strong.config.toml", "sdd-mid.config.toml", "sdd-cheap.config.toml"} {
		path := filepath.Join(home, ".codex", name)
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("retired profile created: %s (%v)", path, err)
		}
		for _, reported := range result.Files {
			if reported == path {
				t.Errorf("retired profile reported: %s", path)
			}
		}
	}
}

func TestInjectCodexWithoutCLIUpdatesSharedConfigAndPreservesProfiles(t *testing.T) {
	restore := codex.SetRuntimeVersionCommandForTest("", exec.ErrNotFound)
	t.Cleanup(restore)

	home := t.TempDir()
	configPath := filepath.Join(home, ".codex", "config.toml")
	if err := os.MkdirAll(filepath.Dir(configPath), 0o755); err != nil {
		t.Fatal(err)
	}
	const configBefore = "custom = \"preserve\"\n[unrelated]\nkeep = true\n"
	if err := os.WriteFile(configPath, []byte(configBefore), 0o644); err != nil {
		t.Fatal(err)
	}
	profiles := map[string][]byte{
		"sdd-strong.config.toml": []byte("user strong profile\n"),
		"sdd-mid.config.toml":    []byte("user mid profile\n"),
		"sdd-cheap.config.toml":  []byte("user cheap profile\n"),
	}
	for name, before := range profiles {
		if err := os.WriteFile(filepath.Join(home, ".codex", name), before, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	first, err := Inject(home, codexAdapter())
	if err != nil {
		t.Fatalf("Inject(codex) with absent CLI error = %v", err)
	}
	if !first.Changed {
		t.Fatal("Inject(codex) with absent CLI changed = false")
	}
	configAfterFirst, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(configAfterFirst), "custom = \"preserve\"") || !strings.Contains(string(configAfterFirst), "[mcp_servers.yiz-brain]") {
		t.Fatalf("shared config was not preserved and updated:\n%s", configAfterFirst)
	}
	for name, before := range profiles {
		got, readErr := os.ReadFile(filepath.Join(home, ".codex", name))
		if readErr != nil || !bytes.Equal(got, before) {
			t.Fatalf("profile %q changed with absent CLI: got=%q error=%v", name, got, readErr)
		}
	}

	second, err := Inject(home, codexAdapter())
	if err != nil {
		t.Fatalf("second Inject(codex) with absent CLI error = %v", err)
	}
	if second.Changed {
		t.Fatal("second Inject(codex) with absent CLI changed = true")
	}
	configAfterSecond, err := os.ReadFile(configPath)
	if err != nil || !bytes.Equal(configAfterSecond, configAfterFirst) {
		t.Fatalf("shared config was not idempotent: got=%q error=%v", configAfterSecond, err)
	}
}

func TestInjectCodexReportsInstructionOnlyRepairsWithoutCLI(t *testing.T) {
	restore := codex.SetRuntimeVersionCommandForTest("", exec.ErrNotFound)
	t.Cleanup(restore)

	for _, name := range []string{"yiz-brain-instructions.md", "yiz-brain-compact-prompt.md"} {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			if _, err := Inject(home, codexAdapter()); err != nil {
				t.Fatalf("initial Inject(codex) error = %v", err)
			}

			path := filepath.Join(home, ".codex", name)
			if err := os.WriteFile(path, []byte("stale instruction\n"), 0o644); err != nil {
				t.Fatal(err)
			}

			result, err := Inject(home, codexAdapter())
			if err != nil {
				t.Fatalf("instruction-only repair error = %v", err)
			}
			if !result.Changed {
				t.Fatal("instruction-only repair changed = false")
			}
			found := false
			for _, file := range result.Files {
				if file == path {
					found = true
					break
				}
			}
			if !found {
				t.Fatalf("instruction-only repair files = %v, want %q", result.Files, path)
			}

			second, err := Inject(home, codexAdapter())
			if err != nil {
				t.Fatalf("idempotent Inject(codex) error = %v", err)
			}
			if second.Changed {
				t.Fatal("idempotent instruction-only repair changed = true")
			}
		})
	}
}

func TestInjectCodexWithoutCLIWritesSharedConfigWithoutCreatingProfiles(t *testing.T) {
	restore := codex.SetRuntimeVersionCommandForTest("", exec.ErrNotFound)
	t.Cleanup(restore)

	home := t.TempDir()
	configPath := filepath.Join(home, ".codex", "config.toml")
	profiles := []string{
		filepath.Join(home, ".codex", "sdd-strong.config.toml"),
		filepath.Join(home, ".codex", "sdd-mid.config.toml"),
		filepath.Join(home, ".codex", "sdd-cheap.config.toml"),
	}
	assertProfilesAbsent := func(stage string) {
		t.Helper()
		for _, path := range profiles {
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Fatalf("profile %q %s: stat error = %v; want absent", path, stage, err)
			}
		}
	}
	assertProfilesAbsent("before injection")

	first, err := Inject(home, codexAdapter())
	if err != nil {
		t.Fatalf("Inject(codex) with absent CLI error = %v", err)
	}
	if !first.Changed {
		t.Fatal("Inject(codex) with absent CLI changed = false")
	}
	config, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("ReadFile(config.toml) error = %v", err)
	}
	if !strings.Contains(string(config), "[mcp_servers.yiz-brain]") ||
		!strings.Contains(string(config), "model_instructions_file") ||
		!strings.Contains(string(config), "experimental_compact_prompt_file") {
		t.Fatalf("shared MCP/instruction config was not written:\n%s", config)
	}
	for _, path := range []string{
		filepath.Join(home, ".codex", "yiz-brain-instructions.md"),
		filepath.Join(home, ".codex", "yiz-brain-compact-prompt.md"),
	} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("shared instruction file %q was not written: %v", path, err)
		}
	}
	assertProfilesAbsent("after first injection")

	second, err := Inject(home, codexAdapter())
	if err != nil {
		t.Fatalf("second Inject(codex) with absent CLI error = %v", err)
	}
	if second.Changed {
		t.Fatal("second Inject(codex) with absent CLI changed = true")
	}
	assertProfilesAbsent("after repeated injection")
}

func TestInjectCodexInvalidRuntimeDoesNotMutateFiles(t *testing.T) {
	tests := []struct {
		name   string
		output string
		err    error
	}{
		{name: "broken executable", err: &exec.Error{Name: "codex", Err: os.ErrPermission}},
		{name: "malformed version", output: "codex-cli development"},
		{name: "old version", output: "codex-cli 0.143.9"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			restore := codex.SetRuntimeVersionCommandForTest(tt.output, tt.err)
			t.Cleanup(restore)

			home := t.TempDir()
			configPath := filepath.Join(home, ".codex", "config.toml")
			profilePath := filepath.Join(home, ".codex", "sdd-strong.config.toml")
			const configBefore = "user_setting = \"keep\"\n"
			const profileBefore = "user profile bytes\n"
			if err := os.MkdirAll(filepath.Dir(configPath), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(configPath, []byte(configBefore), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(profilePath, []byte(profileBefore), 0o644); err != nil {
				t.Fatal(err)
			}

			if _, err := Inject(home, codexAdapter()); err == nil {
				t.Fatal("Inject(codex) error = nil")
			}
			if got, err := os.ReadFile(configPath); err != nil || string(got) != configBefore {
				t.Fatalf("config changed after validation failure: got=%q error=%v", got, err)
			}
			if got, err := os.ReadFile(profilePath); err != nil || string(got) != profileBefore {
				t.Fatalf("profile changed after validation failure: got=%q error=%v", got, err)
			}
		})
	}
}

// ─── Codex multi-agent config injection tests ────────────────────────────────

// TestInjectCodexMultiAgentDefaultOn asserts that a plain Inject call uses the
// current [agents].enabled switch and does not recreate the deprecated
// [features].multi_agent key.
func TestInjectCodexMultiAgentDefaultOn(t *testing.T) {
	validCodexRuntime(t)
	home := t.TempDir()

	if _, err := Inject(home, codexAdapter()); err != nil {
		t.Fatalf("Inject(codex) error = %v", err)
	}

	configPath := filepath.Join(home, ".codex", "config.toml")
	content, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("ReadFile(config.toml) error = %v", err)
	}
	text := string(content)
	if strings.Contains(text, "multi_agent =") {
		t.Fatalf("config.toml contains deprecated multi_agent key; got:\n%s", text)
	}
	if !strings.Contains(text, "enabled = true") {
		t.Fatalf("config.toml missing agents.enabled = true (enabled by default); got:\n%s", text)
	}
}

// TestInjectCodexMultiAgentOptIn asserts that the retained compatibility flag
// cannot recreate the deprecated [features].multi_agent key.
func TestInjectCodexMultiAgentOptIn(t *testing.T) {
	validCodexRuntime(t)
	home := t.TempDir()

	opts := InjectOptions{CodexMultiAgent: true}
	if _, err := InjectWithOptions(home, codexAdapter(), opts); err != nil {
		t.Fatalf("InjectWithOptions(codex, multiAgent=true) error = %v", err)
	}

	configPath := filepath.Join(home, ".codex", "config.toml")
	content, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("ReadFile(config.toml) error = %v", err)
	}
	text := string(content)
	if strings.Contains(text, "multi_agent =") {
		t.Fatalf("compatibility option recreated deprecated multi_agent key; got:\n%s", text)
	}
	if !strings.Contains(text, "enabled = true") {
		t.Fatalf("config.toml missing agents.enabled = true after compatibility option; got:\n%s", text)
	}
}

// TestInjectCodexMultiAgentDefaults asserts that the [agents] section is always
// written with max_threads = 4 and max_depth = 2 regardless of the opt-in flag.
func TestInjectCodexMultiAgentDefaults(t *testing.T) {
	validCodexRuntime(t)
	home := t.TempDir()

	if _, err := Inject(home, codexAdapter()); err != nil {
		t.Fatalf("Inject(codex) error = %v", err)
	}

	configPath := filepath.Join(home, ".codex", "config.toml")
	content, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("ReadFile(config.toml) error = %v", err)
	}
	text := string(content)
	if !strings.Contains(text, "[agents]") {
		t.Fatalf("config.toml missing [agents] section; got:\n%s", text)
	}
	if !strings.Contains(text, "max_threads = 4") {
		t.Fatalf("config.toml missing max_threads = 4; got:\n%s", text)
	}
	if !strings.Contains(text, "max_depth = 2") {
		t.Fatalf("config.toml missing max_depth = 2; got:\n%s", text)
	}
}

// TestInjectCodexMultiAgentIdempotent asserts that running Inject twice
// produces exactly one [features] section and one [agents] section with no
// duplicate keys, and that the yiz-brain and context7 blocks are not disturbed.
func TestInjectCodexMultiAgentIdempotent(t *testing.T) {
	validCodexRuntime(t)
	home := t.TempDir()

	if _, err := Inject(home, codexAdapter()); err != nil {
		t.Fatalf("first Inject(codex) error = %v", err)
	}
	second, err := Inject(home, codexAdapter())
	if err != nil {
		t.Fatalf("second Inject(codex) error = %v", err)
	}
	if second.Changed {
		// Read content for diagnostics.
		content, _ := os.ReadFile(filepath.Join(home, ".codex", "config.toml"))
		t.Fatalf("second Inject(codex) changed = true, want false (multi-agent keys are idempotent); config.toml:\n%s", string(content))
	}

	configPath := filepath.Join(home, ".codex", "config.toml")
	content, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("ReadFile(config.toml) error = %v", err)
	}
	text := string(content)

	if count := strings.Count(text, "[features]"); count != 0 {
		t.Fatalf("expected no generated [features] section, got %d; config.toml:\n%s", count, text)
	}
	if count := strings.Count(text, "[agents]"); count != 1 {
		t.Fatalf("expected 1 [agents] section, got %d; config.toml:\n%s", count, text)
	}
	if count := strings.Count(text, "multi_agent ="); count != 0 {
		t.Fatalf("expected no deprecated multi_agent key, got %d; config.toml:\n%s", count, text)
	}
	if count := strings.Count(text, "enabled = true"); count != 1 {
		t.Fatalf("expected 1 agents.enabled key, got %d; config.toml:\n%s", count, text)
	}
	if count := strings.Count(text, "max_threads"); count != 1 {
		t.Fatalf("expected 1 max_threads key, got %d; config.toml:\n%s", count, text)
	}
	if count := strings.Count(text, "max_depth"); count != 1 {
		t.Fatalf("expected 1 max_depth key, got %d; config.toml:\n%s", count, text)
	}
	// yiz-brain MCP block must still be present.
	if !strings.Contains(text, "[mcp_servers.yiz-brain]") {
		t.Fatalf("config.toml missing [mcp_servers.yiz-brain] after idempotency run; got:\n%s", text)
	}
}

// ─── Absolute path resolution tests ──────────────────────────────────────────

// mockBrainLookPath sets BrainLookPath to a mock and restores it after the test.
func mockBrainLookPath(t *testing.T, result string, errMsg string) {
	t.Helper()
	orig := BrainLookPath
	BrainLookPath = func(string) (string, error) {
		if errMsg != "" {
			return "", fmt.Errorf("%s", errMsg)
		}
		return result, nil
	}
	t.Cleanup(func() { BrainLookPath = orig })
}

func writeFile(t *testing.T, path string, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("MkdirAll(%q) error = %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("WriteFile(%q) error = %v", path, err)
	}
}

func readJSONFile(t *testing.T, path string) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile(%q) error = %v", path, err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("Unmarshal(%q) error = %v; content:\n%s", path, err, raw)
	}
	return parsed
}

func nestedValue(t *testing.T, root map[string]any, path ...string) (any, bool) {
	t.Helper()
	var current any = root
	for _, key := range path {
		object, ok := current.(map[string]any)
		if !ok {
			return nil, false
		}
		current, ok = object[key]
		if !ok {
			return nil, false
		}
	}
	return current, true
}

func assertNestedString(t *testing.T, root map[string]any, want string, path ...string) {
	t.Helper()
	got, ok := nestedValue(t, root, path...)
	if !ok {
		t.Fatalf("missing JSON path %v in %#v", path, root)
	}
	if got != want {
		t.Fatalf("JSON path %v = %#v, want %q", path, got, want)
	}
}

func assertNestedStrings(t *testing.T, root map[string]any, want []string, path ...string) {
	t.Helper()
	got, ok := nestedValue(t, root, path...)
	if !ok {
		t.Fatalf("missing JSON path %v in %#v", path, root)
	}
	items, ok := got.([]any)
	if !ok {
		t.Fatalf("JSON path %v = %#v, want string array", path, got)
	}
	if len(items) != len(want) {
		t.Fatalf("JSON path %v length = %d, want %d (%#v)", path, len(items), len(want), got)
	}
	for i, wantItem := range want {
		if items[i] != wantItem {
			t.Fatalf("JSON path %v[%d] = %#v, want %q", path, i, items[i], wantItem)
		}
	}
}

func assertNestedMissing(t *testing.T, root map[string]any, path ...string) {
	t.Helper()
	if got, ok := nestedValue(t, root, path...); ok {
		t.Fatalf("JSON path %v present = %#v, want missing", path, got)
	}
}

// PATH resolves yiz-brain, so OpenCode gets the bare name in array form.
func TestBrainInjectWritesBareCommandForOpenCode(t *testing.T) {
	home := t.TempDir()

	absPath := "/usr/local/bin/yiz-brain"
	mockBrainLookPath(t, absPath, "")

	adapter := opencodeAdapter()
	settingsDir := filepath.Dir(adapter.SettingsPath(home))
	os.MkdirAll(settingsDir, 0o755)
	os.WriteFile(adapter.SettingsPath(home), []byte("{}"), 0o644)

	_, err := Inject(home, adapter)
	if err != nil {
		t.Fatalf("Inject() error = %v", err)
	}

	content, err := os.ReadFile(adapter.SettingsPath(home))
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}

	text := string(content)
	if !strings.Contains(text, `"yiz-brain"`) {
		t.Fatalf("OpenCode settings missing the bare yiz-brain command, got: %s", text)
	}
	// OpenCode 1.3.3+: command must be an array, no separate "args" field.
	if strings.Contains(text, `"args"`) {
		t.Fatalf("OpenCode settings must NOT have a separate args field; got: %s", text)
	}

	// Structurally verify command is a []any containing the bare name.
	var parsed map[string]any
	if err := json.Unmarshal(content, &parsed); err != nil {
		t.Fatalf("Unmarshal(opencode.json) error = %v", err)
	}
	mcpRaw, ok := parsed["mcp"]
	if !ok {
		t.Fatalf("opencode.json missing mcp key; got:\n%s", text)
	}
	mcpMap, ok := mcpRaw.(map[string]any)
	if !ok {
		t.Fatalf("mcp key has unexpected type %T; got:\n%s", mcpRaw, text)
	}
	brainRaw, ok := mcpMap["yiz-brain"]
	if !ok {
		t.Fatalf("mcp missing yiz-brain key; got:\n%s", text)
	}
	brainMap, ok := brainRaw.(map[string]any)
	if !ok {
		t.Fatalf("mcp.yiz-brain has unexpected type %T; got:\n%s", brainRaw, text)
	}
	cmdRaw, ok := brainMap["command"]
	if !ok {
		t.Fatalf("mcp.yiz-brain missing command key; got:\n%s", text)
	}
	cmdArr, ok := cmdRaw.([]any)
	if !ok {
		t.Fatalf("mcp.yiz-brain.command must be an array, got %T; value:\n%s", cmdRaw, text)
	}
	if len(cmdArr) == 0 {
		t.Fatalf("mcp.yiz-brain.command array is empty; got:\n%s", text)
	}
	firstElem, ok := cmdArr[0].(string)
	if !ok || firstElem != "yiz-brain" {
		t.Fatalf("mcp.yiz-brain.command[0] = %v, want the bare name; got:\n%s", cmdArr[0], text)
	}
}

func unmarshalObjectForTest(t *testing.T, content []byte) map[string]any {
	t.Helper()
	var root map[string]any
	if err := json.Unmarshal(content, &root); err != nil {
		t.Fatalf("Unmarshal JSON error = %v; content:\n%s", err, content)
	}
	return root
}

func objectAtForTest(t *testing.T, root map[string]any, key string) map[string]any {
	t.Helper()
	value, ok := root[key]
	if !ok {
		t.Fatalf("missing object key %q in %#v", key, root)
	}
	object, ok := value.(map[string]any)
	if !ok {
		t.Fatalf("key %q has type %T, want object", key, value)
	}
	return object
}

func TestInjectCodexOrchestratorAssignmentWritesTopLevelModel(t *testing.T) {
	validCodexRuntime(t)
	home := t.TempDir()
	opts := InjectOptions{CodexOrchestratorAssignment: model.CodexPresetOrchestratorAssignment(string(model.CodexPresetRecommended))}
	if _, err := InjectWithOptions(home, codexAdapter(), opts); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(filepath.Join(home, ".codex", "config.toml"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(content)
	if !strings.Contains(text, `model = "gpt-6.1-sol"`) || !strings.Contains(text, `model_reasoning_effort = "medium"`) {
		t.Fatalf("top-level orchestrator assignment missing:\n%s", text)
	}
}

func TestInjectCodexOrchestratorAssignmentPreservesNestedModelAssignments(t *testing.T) {
	validCodexRuntime(t)
	home := t.TempDir()
	path := filepath.Join(home, ".codex", "config.toml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`model = "old-top-level-model"
model_reasoning_effort = "low"

[[profiles]] # user settings
model = "nested-model"
model_reasoning_effort = "nested-effort"
model_instructions_file = "nested-instructions.md"
experimental_compact_prompt_file = "nested-compact.md"
`), 0o644); err != nil {
		t.Fatal(err)
	}

	opts := InjectOptions{CodexOrchestratorAssignment: model.CodexPresetOrchestratorAssignment(string(model.CodexPresetRecommended))}
	if _, err := InjectWithOptions(home, codexAdapter(), opts); err != nil {
		t.Fatal(err)
	}

	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(content)
	if !strings.Contains(text, `model = "gpt-6.1-sol"`) || !strings.Contains(text, `model_reasoning_effort = "medium"`) {
		t.Fatalf("top-level orchestrator assignment missing:\n%s", text)
	}
	if !strings.Contains(text, `[[profiles]] # user settings
model = "nested-model"
model_reasoning_effort = "nested-effort"
model_instructions_file = "nested-instructions.md"
experimental_compact_prompt_file = "nested-compact.md"`) {
		t.Fatalf("nested model assignments were not preserved:\n%s", text)
	}
}

func TestInjectCodexNilOrchestratorAssignmentPreservesTopLevelModel(t *testing.T) {
	validCodexRuntime(t)
	home := t.TempDir()
	path := filepath.Join(home, ".codex", "config.toml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("model = \"user-model\"\nmodel_reasoning_effort = \"high\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := InjectWithOptions(home, codexAdapter(), InjectOptions{}); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(content), `model = "user-model"`) || !strings.Contains(string(content), `model_reasoning_effort = "high"`) {
		t.Fatalf("nil assignment clobbered top-level model:\n%s", content)
	}
}

func TestUpsertCodexTableKeyBeforeMCPServersKeepsMCPBlocksAtEOF(t *testing.T) {
	tests := []struct {
		name, content, want string
	}{
		{
			name:    "missing table goes before existing MCP block",
			content: "[mcp_servers.context7]\nurl = \"https://mcp.context7.com/mcp\"\n",
			want:    "[features]\nmulti_agent = true\n\n[mcp_servers.context7]\nurl = \"https://mcp.context7.com/mcp\"\n",
		},
		{
			name:    "missing table without MCP blocks is appended",
			content: "model = \"gpt\"\n",
			want:    "model = \"gpt\"\n\n[features]\nmulti_agent = true\n",
		},
		{
			name:    "existing table is updated in place",
			content: "[mcp_servers.context7]\nurl = \"u\"\n\n[features]\nmulti_agent = false\n",
			want:    "[mcp_servers.context7]\nurl = \"u\"\n\n[features]\nmulti_agent = true\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := upsertCodexTableKeyBeforeMCPServers(tt.content, "features", "multi_agent", "true"); got != tt.want {
				t.Fatalf("upsert =\n%q\nwant\n%q", got, tt.want)
			}
		})
	}
}

// TestUpsertCodexTableKeyBeforeMCPServersIgnoresMultilineStrings pins that an
// MCP table header written inside a TOML multiline string is text, not the
// first MCP block: the new table must land after the string and before the
// real MCP block instead of splitting the string.
func TestUpsertCodexTableKeyBeforeMCPServersIgnoresMultilineStrings(t *testing.T) {
	for _, delimiter := range []string{`"""`, "'''"} {
		content := "developer_instructions = " + delimiter + "\nExample:\n[mcp_servers.docs]\n" + delimiter + "\n\n[mcp_servers.context7]\ncommand = \"npx\"\n"
		got := upsertCodexTableKeyBeforeMCPServers(content, "features", "multi_agent", "true")
		stringEnd := strings.LastIndex(got, delimiter)
		table := strings.Index(got, "[features]\n")
		mcp := strings.Index(got, "[mcp_servers.context7]")
		if table < 0 || table < stringEnd || table > mcp {
			t.Fatalf("delimiter %s: [features] must be inserted after the multiline string and before the real MCP block:\n%s", delimiter, got)
		}
		if !strings.Contains(got, "Example:\n[mcp_servers.docs]\n"+delimiter) {
			t.Fatalf("delimiter %s: multiline string text was altered:\n%s", delimiter, got)
		}
	}
}

// TestUpsertCodexTableKeyBeforeMCPServersIgnoresTargetHeaderInMultilineStrings
// pins #5022: a [features] line inside developer_instructions is text, so the
// key must go to a real [features] table created outside the string, with or
// without an MCP block after it.
func TestUpsertCodexTableKeyBeforeMCPServersIgnoresTargetHeaderInMultilineStrings(t *testing.T) {
	for _, delimiter := range []string{`"""`, "'''"} {
		instructions := "developer_instructions = " + delimiter + "\n[features]\nmulti_agent = false\n" + delimiter + "\n"
		for _, tail := range []string{"", "\n[mcp_servers.context7]\ncommand = \"npx\"\n"} {
			got := upsertCodexTableKeyBeforeMCPServers(instructions+tail, "features", "multi_agent", "true")
			if !strings.HasPrefix(got, instructions) {
				t.Fatalf("delimiter %s tail %q: multiline string text was altered:\n%s", delimiter, tail, got)
			}
			table := strings.Index(got, delimiter+"\n\n[features]\nmulti_agent = true\n")
			if table < 0 {
				t.Fatalf("delimiter %s tail %q: [features] must be created after the multiline string:\n%s", delimiter, tail, got)
			}
			if mcp := strings.Index(got, "[mcp_servers.context7]"); tail != "" && (mcp < 0 || mcp < table) {
				t.Fatalf("delimiter %s: [features] must stay before the MCP block:\n%s", delimiter, got)
			}
		}
	}
}

// TestUpsertCodexTableKeyBeforeMCPServersIgnoresDelimitersInStringsAndComments
// pins that a triple-quote sequence inside an ordinary string or a comment
// does not open a multiline string, so the real MCP block is still found.
func TestUpsertCodexTableKeyBeforeMCPServersIgnoresDelimitersInStringsAndComments(t *testing.T) {
	for _, prefix := range []string{
		"note = '\"\"\"'\n",
		"# a comment with \"\"\" in it\n",
	} {
		content := prefix + "\n[mcp_servers.context7]\ncommand = \"npx\"\n"
		got := upsertCodexTableKeyBeforeMCPServers(content, "features", "multi_agent", "true")
		table := strings.Index(got, "[features]\n")
		mcp := strings.Index(got, "[mcp_servers.context7]")
		if table < 0 || table > mcp {
			t.Fatalf("prefix %q: [features] must be inserted before the MCP block:\n%s", prefix, got)
		}
	}
}

func TestReadPersistedStdioCommandsKeepsGeminiConfigUnchanged(t *testing.T) {
	home := t.TempDir()
	settings := filepath.Join(home, ".gemini", "settings.json")
	if err := os.MkdirAll(filepath.Dir(settings), 0o755); err != nil {
		t.Fatalf("MkdirAll(gemini) error = %v", err)
	}
	if err := os.WriteFile(settings, []byte(`{"mcpServers":{"yiz-brain":{"command":"/configured/gemini-yiz-brain","args":["mcp"]}}}`), 0o644); err != nil {
		t.Fatalf("WriteFile(gemini settings) error = %v", err)
	}

	commands, err := ReadPersistedStdioCommands(home, []string{string(model.AgentGeminiCLI)})
	if err != nil {
		t.Fatalf("ReadPersistedStdioCommands() error = %v", err)
	}
	if len(commands) != 1 || commands[0].Command != "/configured/gemini-yiz-brain" || commands[0].Source != settings {
		t.Fatalf("gemini-cli registration = %+v, want only %q", commands, settings)
	}
}

// The section yiz-ai wrote when the memory engine was Engram is replaced; the
// one another tool owns stays.
func TestInjectReplacesOurFormerProtocolSection(t *testing.T) {
	home := t.TempDir()
	mockBrainLookPath(t, "/usr/local/bin/yiz-brain", "")
	promptPath := filepath.Join(home, ".claude", "CLAUDE.md")
	const theirs = "<!-- gentle-ai:engram-protocol -->\ntheirs\n<!-- /gentle-ai:engram-protocol -->"
	writeFile(t, promptPath, theirs+"\n\n<!-- yiz-ai:engram-protocol -->\nold rules\n<!-- /yiz-ai:engram-protocol -->\n")

	if _, err := Inject(home, claudeAdapter()); err != nil {
		t.Fatalf("Inject() error = %v", err)
	}
	data, err := os.ReadFile(promptPath)
	if err != nil {
		t.Fatal(err)
	}
	got := string(data)
	if strings.Contains(got, "yiz-ai:engram-protocol") || strings.Contains(got, "old rules") {
		t.Fatalf("former section survived:\n%s", got)
	}
	if !strings.Contains(got, theirs) || !strings.Contains(got, "<!-- yiz-ai:brain-protocol -->") {
		t.Fatalf("expected their section and ours:\n%s", got)
	}
}
