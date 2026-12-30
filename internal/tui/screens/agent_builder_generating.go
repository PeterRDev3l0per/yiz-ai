package screens

import (
	"strings"

	"github.com/PeterRDev3l0per/yiz-ai/internal/tui/styles"
)

// RenderABGenerating renders the generation-in-progress (or error) screen.
func RenderABGenerating(engineName string, spinnerFrame int, genErr error, cursor int) string {
	var b strings.Builder

	b.WriteString(styles.TitleStyle.Render("Escribiendo tu agente…"))
	b.WriteString("\n\n")

	if genErr != nil {
		b.WriteString(styles.ErrorStyle.Render("✗ No se pudo escribir"))
		b.WriteString("\n")
		b.WriteString(styles.SubtextStyle.Render("  Con: " + engineName))
		b.WriteString("\n")
		b.WriteString(styles.ErrorStyle.Render("  Error: " + genErr.Error()))
		b.WriteString("\n\n")
		b.WriteString(renderOptions([]string{"Reintentar", "Volver"}, cursor))
		b.WriteString("\n")
		b.WriteString(styles.HelpStyle.Render("enter elegir   esc volver"))
		return b.String()
	}

	b.WriteString(styles.WarningStyle.Render(SpinnerChar(spinnerFrame) + "  Trabajando con " + engineName + "..."))
	b.WriteString("\n\n")
	b.WriteString(styles.SubtextStyle.Render("Puede tardar un momento."))
	b.WriteString("\n\n")
	b.WriteString(styles.HelpStyle.Render("esc cancelar"))

	return b.String()
}
