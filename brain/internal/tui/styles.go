package tui

import "github.com/charmbracelet/lipgloss"

// Copy of internal/tui/styles/styles.go of the yiz-ai module, the source of
// truth for the Acero palette and its styles: this module cannot import it.
var (
	colorOverlay  = lipgloss.Color("#3d5068")
	colorText     = lipgloss.Color("#dbe8f5")
	colorSubtext  = lipgloss.Color("#8ea3ba")
	colorLavender = lipgloss.Color("#f7fbff")
	colorGreen    = lipgloss.Color("#b3c7dc")
	colorRed      = lipgloss.Color("#d98a94")
	colorBlue     = lipgloss.Color("#5f87b5")
	colorMauve    = lipgloss.Color("#86a9cf")
)

// cursorMark is the prefix of the focused item.
const cursorMark = "▸ "

var (
	titleStyle    = lipgloss.NewStyle().Foreground(colorLavender).Bold(true)
	headingStyle  = lipgloss.NewStyle().Foreground(colorMauve).Bold(true)
	textStyle     = lipgloss.NewStyle().Foreground(colorText)
	subtextStyle  = lipgloss.NewStyle().Foreground(colorSubtext)
	helpStyle     = lipgloss.NewStyle().Foreground(colorSubtext)
	selectedStyle = lipgloss.NewStyle().Foreground(colorLavender).Bold(true)
	successStyle  = lipgloss.NewStyle().Foreground(colorGreen)
	warningStyle  = lipgloss.NewStyle().Foreground(colorGreen)
	errorStyle    = lipgloss.NewStyle().Foreground(colorRed)

	frameStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colorOverlay).
			Padding(1, 2)

	panelStyle = lipgloss.NewStyle().
			Border(lipgloss.NormalBorder()).
			BorderForeground(colorOverlay).
			Padding(0, 1)
)

// Styles of the memory rows, which the installer does not have.
var (
	idStyle      = lipgloss.NewStyle().Foreground(colorBlue)
	typeStyle    = lipgloss.NewStyle().Foreground(colorMauve)
	projectStyle = lipgloss.NewStyle().Foreground(colorGreen)
	labelStyle   = lipgloss.NewStyle().Foreground(colorSubtext).Width(labelWidth)
)

// labelWidth is the width of the label column in the detail screens.
const labelWidth = 13
