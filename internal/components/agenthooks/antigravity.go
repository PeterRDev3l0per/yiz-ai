package agenthooks

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/PeterRDev3l0per/yiz-ai/internal/agents/antigravity"
	"github.com/PeterRDev3l0per/yiz-ai/internal/components/filemerge"
)

// AntigravityHookName is the only entry of hooks.json that yiz-ai owns.
const AntigravityHookName = "yiz-ai"

// AntigravityTools are the tools that the review reads, with the names of its
// older and newer models.
const AntigravityTools = "run_command|read_file|view_file|view_file_outline|view_code_item|write_file|edit_file|write_to_file|replace_file_content|multi_replace_file_content"

// antigravityReviewCommand asks the user when the review cannot run, because
// Antigravity lets a command pass after a hook that fails. An app opened from
// the desktop may not know the folders where yiz-ai is installed.
func antigravityReviewCommand(platform string) string {
	return antigravityCommand(platform, ReviewCommand, `{"decision":"force_ask","reason":"yiz-ai no pudo revisar esto."}`)
}

// antigravityNotice tells the panel that a turn goes on or ended. It has
// nothing to answer.
func antigravityNotice(platform, state string) []any {
	return []any{map[string]any{"type": "command", "command": antigravityCommand(platform, "yiz-ai panel aviso "+state, "{}"), "timeout": 5}}
}

func antigravityCommand(platform, command, otherwise string) string {
	if platform == "windows" {
		// cmd keeps the error after an echo, and Antigravity ignores the answer of
		// a hook that ends with one.
		return command + ` || (echo ` + otherwise + `& exit 0)`
	}
	return `PATH="$PATH:$HOME/.local/bin:$HOME/go/bin:/usr/local/bin:/opt/homebrew/bin" ` + command + ` || echo '` + otherwise + `'`
}

// installAntigravityReview writes the entry of yiz-ai. An entry that the user
// turned off stays off.
func installAntigravityReview(path, platform string) (Result, error) {
	info, err := os.Lstat(path)
	if err != nil && !os.IsNotExist(err) {
		return Result{}, err
	}
	var data []byte
	if err == nil {
		if !info.Mode().IsRegular() {
			return Result{}, fmt.Errorf("hook settings %q is not a regular file", path)
		}
		if data, err = os.ReadFile(path); err != nil {
			return Result{}, err
		}
	}
	root, err := decodeHookSettings(data)
	if err != nil {
		return Result{}, fmt.Errorf("parse hook settings %q: %w", path, err)
	}
	entry := map[string]any{"PreToolUse": []any{map[string]any{
		"matcher": AntigravityTools,
		"hooks":   []any{map[string]any{"type": "command", "command": antigravityReviewCommand(platform), "timeout": 120}},
	}},
		"PreInvocation": antigravityNotice(platform, "trabaja"),
		"Stop":          antigravityNotice(platform, "pausa"),
	}
	if old, ok := root[AntigravityHookName].(map[string]any); ok {
		if enabled, ok := old["enabled"]; ok {
			entry["enabled"] = enabled
		}
	}
	overlay, err := json.Marshal(map[string]any{AntigravityHookName: map[string]any{"__replace__": entry}})
	if err != nil {
		return Result{}, err
	}
	merged, err := filemerge.MergeJSONObjectsForPath(path, data, overlay)
	if err != nil {
		return Result{}, fmt.Errorf("rewrite hook settings %q: %w", path, err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return Result{}, err
	}
	written, err := filemerge.WriteFileAtomic(path, merged, filemerge.ExistingFileMode(path, 0o644))
	if err != nil {
		return Result{}, err
	}
	return Result{Changed: written.Changed, Files: []string{path}}, nil
}

func installReviewForAntigravity(homeDir string) (Result, error) {
	return installAntigravityReview(antigravity.NewAdapter().HooksPath(homeDir), runtime.GOOS)
}
