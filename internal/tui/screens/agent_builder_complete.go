package screens

import (
	"strings"

	"github.com/PeterRDev3l0per/yiz-ai/internal/agentbuilder"
	"github.com/PeterRDev3l0per/yiz-ai/internal/tui/styles"
)

// RenderABComplete renders the agent-builder completion screen.
func RenderABComplete(agent *agentbuilder.GeneratedAgent, results []agentbuilder.InstallResult) string {
	var b strings.Builder

	b.WriteString(styles.SuccessStyle.Render("✓ Agente creado"))
	b.WriteString("\n\n")

	if agent != nil {
		b.WriteString(styles.HeadingStyle.Render("Agente: ") + styles.UnselectedStyle.Render(agent.Title))
		b.WriteString("\n\n")
	}

	// Per-agent install status lines.
	if len(results) > 0 {
		b.WriteString(styles.HeadingStyle.Render("Instalado en:"))
		b.WriteString("\n")
		for _, r := range results {
			if r.Success {
				b.WriteString("  " + styles.SuccessStyle.Render("✓") + "  " + styles.UnselectedStyle.Render(string(r.AgentID)))
				b.WriteString("\n")
				b.WriteString("     " + styles.SubtextStyle.Render(r.Path))
				b.WriteString("\n")
			} else {
				b.WriteString("  " + styles.ErrorStyle.Render("✗") + "  " + styles.ErrorStyle.Render(string(r.AgentID)))
				b.WriteString("\n")
				if r.Err != nil {
					b.WriteString("     " + styles.SubtextStyle.Render(r.Err.Error()))
					b.WriteString("\n")
				}
			}
		}
		b.WriteString("\n")
	}

	// Usage hint.
	if agent != nil && agent.Trigger != "" {
		b.WriteString(styles.HeadingStyle.Render("Cómo usarlo:"))
		b.WriteString("\n")
		b.WriteString(styles.SubtextStyle.Render("  Ya está activo. Se usa así:"))
		b.WriteString("\n")
		b.WriteString(styles.SelectedStyle.Render("  " + agent.Trigger))
		b.WriteString("\n\n")
	}

	b.WriteString(renderOptions([]string{"Listo"}, 0))
	b.WriteString("\n")
	b.WriteString(styles.HelpStyle.Render("enter menú   q salir"))

	return b.String()
}
