package screens

import (
	"strings"

	"github.com/PeterRDev3l0per/yiz-ai/internal/tui/styles"
)

// ModelConfigOptions returns the ordered list of options shown on the model config screen.
func ModelConfigOptions() []string {
	return []string{
		"Modelos de Claude",
		"Configure OpenCode models",
		"Configure Codex models",
		"Volver",
	}
}

// RenderModelConfig renders the model configuration entry screen.
// It lists the Claude, OpenCode, and Codex pickers, then Back.
// cursor indicates which option is currently highlighted.
func RenderModelConfig(cursor int) string {
	var b strings.Builder

	b.WriteString(styles.TitleStyle.Render("Modelos"))
	b.WriteString("\n\n")

	b.WriteString(styles.SubtextStyle.Render("Elige qué configurar:"))
	b.WriteString("\n\n")

	b.WriteString(renderOptions(ModelConfigOptions(), cursor))

	b.WriteString("\n")
	b.WriteString(styles.HelpStyle.Render("↑↓ mover   enter elegir   esc volver   q salir"))

	return b.String()
}
