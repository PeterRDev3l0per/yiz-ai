package screens

import (
	"strings"

	"github.com/PeterRDev3l0per/yiz-ai/internal/model"
	"github.com/PeterRDev3l0per/yiz-ai/internal/tui/styles"
)

// ABEngineOptions returns display names for the available generation engines.
func ABEngineOptions(engines []model.AgentID) []string {
	opts := make([]string, 0, len(engines)+1)
	for _, e := range engines {
		opts = append(opts, string(e))
	}
	opts = append(opts, "Volver")
	return opts
}

// RenderABEngine renders the engine selection screen for the agent builder flow.
func RenderABEngine(availableEngines []model.AgentID, cursor int) string {
	var b strings.Builder

	b.WriteString(styles.TitleStyle.Render("Quién lo escribe"))
	b.WriteString("\n\n")
	b.WriteString(styles.SubtextStyle.Render("Elige el agente que va a redactar el tuyo."))
	b.WriteString("\n\n")

	if len(availableEngines) == 0 {
		b.WriteString(styles.WarningStyle.Render("No se encontró Claude Code en tu PATH."))
		b.WriteString("\n")
		b.WriteString(styles.SubtextStyle.Render("Instálalo y vuelve a intentar."))
		b.WriteString("\n\n")
		b.WriteString(renderOptions([]string{"Volver"}, cursor))
	} else {
		b.WriteString(renderOptions(ABEngineOptions(availableEngines), cursor))
	}

	b.WriteString("\n")
	b.WriteString(styles.HelpStyle.Render("↑↓ mover   enter elegir   esc volver"))

	return b.String()
}
