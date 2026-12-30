package tui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// Copy of internal/tui/styles/logo.go of the yiz-ai module, the source of truth:
// this module cannot import it.

// The brush logo spells yiz-ai with the strokes of 人工 ("made by people")
// for its last two letters. It is drawn with quadrant blocks so that it needs
// no special font.
var logoLines = []string{
	"           ▄▄▄",
	"▝▜█▄▖     ▗██▛",
	"  ▀██▙    ███",
	"   ▝██▙ ▗██▛▘ ▄▄▄▄▄▄▙   ▗▄▄▄▄▄▄█▖            ▗█▌      ▗▄▄▄▄▄▟▖",
	"    ▝▀█▄██▛   ▘ ▐█           ▄█▛             ▟█          █▌",
	"     ▗▟█▛▘      ▐█         ▄█▀    ▗▄▄▄▄█    ▟█▜▄         █▌",
	"   ▗▄█▀▘        ▐█  ▗▄  ▗▟▛▘   ▗▄          ▟▛  ▜█▄▄      █▌ ▗▄▖",
	"  ▄▛▀        ▀▀▀▀▀▀▀▀▀  ▀▀▀▀▀▀▀▀▀         ▝     ▝▜▛▘ ▝▀▀▀▀▀▀▀▀▘",
}

// compactLogoLines is the same drawing for narrow terminals.
var compactLogoLines = []string{
	"▗▖      ▗▄▖",
	" ▀█▄   ▗██▘",
	"  ▝██▖▗██▘▗▄▄▄▄▖  ▗▄▄▄▄▄▖         ▟▖    ▗▄▄▄▄▄",
	"   ▝▀▙█▛    ▐▌       ▄▟▀         ▗█       ▐▌",
	"   ▗▟▀▘     ▐▌    ▗▄▛▘  ▖ ▀▀▀▘  ▗▛▘▜▄▖    ▐▌  ▖",
	"  ▝▀      ▀▀▀▀▀▀▘ ▀▀▀▀▀▀▘           ▝▀▘ ▀▀▀▀▀▀▘",
}

// chrome is the logo reflection from top to bottom: bright edge, steel
// horizon, bright base.
var chrome = []lipgloss.Color{
	"#f7fbff", "#dbe8f5", "#b3c7dc", "#86a9cf", "#5f87b5", "#7fa6d0", "#b3c7dc", "#e6f0fa",
}

// logoFullWidth is the content width that fits the large logo.
const logoFullWidth = 64

// renderLogo returns the logo for a content width; zero means unknown and
// gets the large one.
func renderLogo(width int) string {
	lines := logoLines
	if width > 0 && width < logoFullWidth {
		lines = compactLogoLines
	}
	rendered := make([]string, len(lines))
	for i, line := range lines {
		color := chrome[i*(len(chrome)-1)/(len(lines)-1)]
		rendered[i] = lipgloss.NewStyle().Foreground(color).Render(line)
	}
	return strings.Join(rendered, "\n")
}
