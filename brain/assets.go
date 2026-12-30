// Package brain embeds the Claude Code and Codex plugin marketplace, so setup
// installs the plugins this binary was built with instead of downloading them.
package brain

import "embed"

// Marketplace holds the marketplace manifests and the plugins they point at.
//
//go:embed all:.claude-plugin all:.agents all:plugin/claude-code all:plugin/codex
var Marketplace embed.FS
