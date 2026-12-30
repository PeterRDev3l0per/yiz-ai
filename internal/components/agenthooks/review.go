package agenthooks

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/PeterRDev3l0per/yiz-ai/internal/agents"
	"github.com/PeterRDev3l0per/yiz-ai/internal/components/filemerge"
	"github.com/PeterRDev3l0per/yiz-ai/internal/model"
)

// ReviewCommand reviews what is about to be installed, and what changed.
const ReviewCommand = "yiz-ai revisar --gancho"

// reviewEvents are when it runs, and for what.
var reviewEvents = map[string]string{
	"PreToolUse":   "Bash|PowerShell",
	"SessionStart": "startup|resume",
	"ConfigChange": "skills",
}

// InstallReview adds the review to the hooks of Claude Code and Antigravity, the
// assistants where yiz-ai can stop a command and ask the owner.
func InstallReview(homeDir string, adapter agents.Adapter) (Result, error) {
	if adapter.Agent() == model.AgentAntigravity {
		return installReviewForAntigravity(homeDir)
	}
	path := adapter.SettingsPath(homeDir)
	if adapter.Agent() != model.AgentClaudeCode || path == "" {
		return Result{}, nil
	}
	var data []byte
	if info, err := os.Lstat(path); err == nil {
		if !info.Mode().IsRegular() {
			return Result{}, fmt.Errorf("hook settings %q is not a regular file", path)
		}
		if data, err = os.ReadFile(path); err != nil {
			return Result{}, err
		}
	} else if !os.IsNotExist(err) {
		return Result{}, err
	}
	root, err := decodeHookSettings(data)
	if err != nil {
		return Result{}, fmt.Errorf("parse hook settings %q: %w", path, err)
	}
	hooks, ok := root["hooks"].(map[string]any)
	if _, exists := root["hooks"]; exists && !ok {
		return Result{}, fmt.Errorf("hook settings %q has unsupported hooks shape: want object", path)
	}
	if !ok {
		hooks = map[string]any{}
	}
	changed := false
	for _, event := range slices.Sorted(maps.Keys(reviewEvents)) {
		entries, ok := hooks[event].([]any)
		if _, exists := hooks[event]; exists && !ok {
			return Result{}, fmt.Errorf("hook settings %q has unsupported hooks.%s shape: want array", path, event)
		}
		if event == "PreToolUse" && widen(entries) {
			changed = true
		}
		if claudeHookListContains(entries, ReviewCommand) {
			continue
		}
		hook := map[string]any{"type": "command", "command": ReviewCommand, "timeout": 120}
		hooks[event] = append(entries, map[string]any{"matcher": reviewEvents[event], "hooks": []any{hook}})
		changed = true
	}
	if !changed {
		return Result{Files: []string{path}}, nil
	}
	out, err := encodeHookSettings(data, root, hooks)
	if err != nil {
		return Result{}, fmt.Errorf("rewrite hook settings %q: %w", path, err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return Result{}, err
	}
	written, err := filemerge.WriteFileAtomic(path, out, 0o644)
	if err != nil {
		return Result{}, err
	}
	return Result{Changed: written.Changed, Files: []string{path}}, nil
}

// widen adds PowerShell to the entry that earlier versions wrote only for Bash.
// One that also holds hooks of the user stays as it is.
func widen(entries []any) bool {
	for _, entry := range entries {
		item, ok := entry.(map[string]any)
		if !ok || item["matcher"] != "Bash" || !claudeHookListContains([]any{entry}, ReviewCommand) {
			continue
		}
		if hooks, _ := item["hooks"].([]any); len(hooks) == 1 {
			item["matcher"] = reviewEvents["PreToolUse"]
			return true
		}
	}
	return false
}
