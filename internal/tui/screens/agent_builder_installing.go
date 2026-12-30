package screens

import (
	"strings"

	"github.com/PeterRDev3l0per/yiz-ai/internal/tui/styles"
)

// RenderABInstalling renders the installation-in-progress (or error) screen.
func RenderABInstalling(engineName string, spinnerFrame int, installErr error) string {
	var b strings.Builder

	b.WriteString(styles.TitleStyle.Render("Instalando tu agente…"))
	b.WriteString("\n\n")

	if installErr != nil {
		b.WriteString(styles.ErrorStyle.Render("✗ No se pudo instalar"))
		b.WriteString("\n")
		b.WriteString(styles.SubtextStyle.Render("  Con: " + engineName))
		b.WriteString("\n")
		b.WriteString(styles.ErrorStyle.Render("  Error: " + installErr.Error()))
		b.WriteString("\n\n")
		b.WriteString(renderOptions([]string{"Reintentar", "Volver"}, 0))
		b.WriteString("\n")
		b.WriteString(styles.HelpStyle.Render("enter elegir   esc volver"))
		return b.String()
	}

	b.WriteString(styles.WarningStyle.Render(SpinnerChar(spinnerFrame) + "  Escribiendo archivos…"))
	b.WriteString("\n\n")
	b.WriteString(styles.SubtextStyle.Render("Tarda unos segundos."))
	b.WriteString("\n\n")
	b.WriteString(styles.HelpStyle.Render("un momento…"))

	return b.String()
}
