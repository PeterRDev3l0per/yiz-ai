package screens

import (
	"strings"

	"github.com/PeterRDev3l0per/yiz-ai/internal/tui/styles"
	"github.com/charmbracelet/bubbles/textarea"
)

// RenderABPrompt renders the prompt input screen for the agent builder flow.
func RenderABPrompt(ta textarea.Model) string {
	var b strings.Builder

	b.WriteString(styles.TitleStyle.Render("Describe tu agente"))
	b.WriteString("\n\n")
	b.WriteString(styles.SubtextStyle.Render("¿Qué debe hacer? Algunas ideas:"))
	b.WriteString("\n")
	b.WriteString(styles.SubtextStyle.Render("  • Revisar la accesibilidad del CSS"))
	b.WriteString("\n")
	b.WriteString(styles.SubtextStyle.Render("  • Documentar una API a partir del código"))
	b.WriteString("\n")
	b.WriteString(styles.SubtextStyle.Render("  • Validar migraciones de base de datos"))
	b.WriteString("\n\n")

	b.WriteString(ta.View())
	b.WriteString("\n\n")

	if ta.Value() == "" {
		b.WriteString(styles.SubtextStyle.Render("(escribe una descripción para continuar)"))
	} else {
		b.WriteString(styles.SuccessStyle.Render("tab continuar (enter agrega una línea)"))
	}
	b.WriteString("\n\n")

	b.WriteString(renderOptions([]string{"Volver"}, -1))
	b.WriteString("\n")
	b.WriteString(styles.HelpStyle.Render("tab continuar   esc volver"))

	return b.String()
}
