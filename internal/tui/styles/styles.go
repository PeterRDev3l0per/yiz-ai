package styles

import "github.com/charmbracelet/lipgloss"

// Rose Pine color palette.
var (
	ColorBase     = lipgloss.Color("#05080e")
	ColorSurface  = lipgloss.Color("#0b111b")
	ColorOverlay  = lipgloss.Color("#3d5068")
	ColorText     = lipgloss.Color("#dbe8f5")
	ColorSubtext  = lipgloss.Color("#8ea3ba")
	ColorLavender = lipgloss.Color("#f7fbff")
	ColorGreen    = lipgloss.Color("#b3c7dc")
	ColorPeach    = lipgloss.Color("#f7fbff")
	ColorRed      = lipgloss.Color("#d98a94")
	ColorBlue     = lipgloss.Color("#5f87b5")
	ColorMauve    = lipgloss.Color("#86a9cf")
	ColorYellow   = lipgloss.Color("#b3c7dc")
	ColorTeal     = lipgloss.Color("#86a9cf")
)

// Cursor is the prefix used for the currently focused item.
const Cursor = "▸ "

// Tagline returns the welcome screen tagline with the given version.
func Tagline(version string) string {
	return "yiz-ai " + version + " — tu arnés de desarrollo con IA"
}

// Pre-built reusable styles.
var (
	TitleStyle = lipgloss.NewStyle().
			Foreground(ColorLavender).
			Bold(true)

	HeadingStyle = lipgloss.NewStyle().
			Foreground(ColorMauve).
			Bold(true)

	HelpStyle = lipgloss.NewStyle().
			Foreground(ColorSubtext)

	SubtextStyle = lipgloss.NewStyle().
			Foreground(ColorSubtext)

	SelectedStyle = lipgloss.NewStyle().
			Foreground(ColorLavender).
			Bold(true)

	UnselectedStyle = lipgloss.NewStyle().
			Foreground(ColorText)

	SuccessStyle = lipgloss.NewStyle().
			Foreground(ColorGreen)

	ErrorStyle = lipgloss.NewStyle().
			Foreground(ColorRed)

	WarningStyle = lipgloss.NewStyle().
			Foreground(ColorYellow)

	FrameStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(ColorOverlay).
			Padding(1, 2)

	PanelStyle = lipgloss.NewStyle().
			Border(lipgloss.NormalBorder()).
			BorderForeground(ColorOverlay).
			Padding(0, 1)

	ProgressFilled = lipgloss.NewStyle().
			Foreground(ColorGreen)

	ProgressEmpty = lipgloss.NewStyle().
			Foreground(ColorOverlay)

	PercentStyle = lipgloss.NewStyle().
			Foreground(ColorPeach).
			Bold(true)
)
