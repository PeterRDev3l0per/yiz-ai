package brain

import (
	"time"

	"github.com/PeterRDev3l0per/yiz-ai/internal/assets"
	"github.com/PeterRDev3l0per/yiz-ai/internal/components/filemerge"
)

// brainProtocolAssetPath is the single canonical source for every rendered
// yiz-brain protocol surface (Claude Code CLAUDE.md section, Codex
// model_instructions_file, Codex experimental_compact_prompt_file). See
// design.md Decision 3.
const brainProtocolAssetPath = "brain/protocol.md"

// protocolAssetContent returns the raw canonical protocol asset content.
func protocolAssetContent() string {
	return assets.MustRead(brainProtocolAssetPath)
}

func extractProtocolSection(content, name string) string {
	return filemerge.ExtractHTMLCommentSection(content, name)
}

// protocolFull returns the full yiz-brain protocol section every agent gets.
func protocolFull() string {
	return extractProtocolSection(protocolAssetContent(), "full")
}

// protocolPassiveCapture returns the Codex-only PASSIVE CAPTURE section.
func protocolPassiveCapture() string {
	return extractProtocolSection(protocolAssetContent(), "passive-capture")
}

// codexInstructions renders the Codex model_instructions_file content: the
// full protocol text concatenated with the passive-capture section, in that
// order (design.md Decision 3 — concatenation, not replacement, so PASSIVE
// CAPTURE content is preserved by construction).
func codexInstructions() string {
	return protocolFull() + "\n" + protocolPassiveCapture()
}

// codexCompact renders the Codex experimental_compact_prompt_file content.
func codexCompact() string {
	return extractProtocolSection(protocolAssetContent(), "compact")
}

// versionProbeTimeout bounds `yiz-brain version`.
const versionProbeTimeout = 5 * time.Second
