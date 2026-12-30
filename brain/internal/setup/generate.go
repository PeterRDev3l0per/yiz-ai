package setup

// Sync embedded plugin copies from the source of truth (plugin/ directory).
// Only OpenCode needs a copy — the Claude Code and Codex marketplace is embedded
// from the module root.
// Run: go generate ./internal/setup/
//go:generate sh -c "rm -rf plugins/opencode && mkdir -p plugins/opencode && cp ../../plugin/opencode/yiz-brain.ts plugins/opencode/"
