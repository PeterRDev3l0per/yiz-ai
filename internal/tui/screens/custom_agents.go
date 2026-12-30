package screens

import (
	"fmt"
	"strings"

	"github.com/PeterRDev3l0per/yiz-ai/internal/agentbuilder"
	"github.com/PeterRDev3l0per/yiz-ai/internal/tui/styles"
)

// RenderCustomAgents renders the Custom Agents management screen.
func RenderCustomAgents(agents []agentbuilder.RegistryEntry, cursor int, err error, hasEngines bool) string {
	var b strings.Builder

	b.WriteString(styles.TitleStyle.Render("Agentes propios"))
	b.WriteString("\n\n")
	b.WriteString(styles.SubtextStyle.Render("Crea o quita agentes hechos por ti."))
	b.WriteString("\n\n")

	if err != nil {
		b.WriteString(styles.WarningStyle.Render("Error: " + err.Error()))
		b.WriteString("\n\n")
	}

	if len(agents) == 0 && err == nil {
		msg := "Todavía no creas ninguno."
		b.WriteString(styles.SubtextStyle.Render(msg))
		b.WriteString("\n\n")
	}

	options := make([]string, 0, len(agents)+2)
	for _, a := range agents {
		label := "• " + sanitizeLabel(a.Name)
		if a.Title != "" {
			label = fmt.Sprintf("• %s ─── %s", sanitizeLabel(a.Name), sanitizeLabel(a.Title))
		}
		options = append(options, label)
	}

	createLabel := "Crear agente"
	if !hasEngines {
		createLabel = "Crear agente (hace falta Claude Code)"
	}
	options = append(options, createLabel)
	options = append(options, "Volver")

	b.WriteString(renderOptions(options, cursor))
	b.WriteString("\n")
	b.WriteString(styles.HelpStyle.Render("↑↓ mover   enter elegir   d borrar   esc volver"))

	return b.String()
}

// CustomAgentsOptionCount returns the number of selectable options on the screen.
func CustomAgentsOptionCount(agents []agentbuilder.RegistryEntry) int {
	return len(agents) + 2
}

// RenderCustomAgentDelete renders the deletion screen with checkboxes for installed custom agents.
func RenderCustomAgentDelete(agents []agentbuilder.RegistryEntry, selected map[string]bool, cursor int) string {
	var b strings.Builder

	b.WriteString(styles.TitleStyle.Render("Borrar agentes propios"))
	b.WriteString("\n\n")
	b.WriteString(styles.SubtextStyle.Render("Marca con espacio los que quieras borrar y confirma con enter."))
	b.WriteString("\n\n")

	if len(agents) == 0 {
		b.WriteString(styles.SubtextStyle.Render("No tienes agentes propios.\n\n") + renderOptions([]string{"Volver"}, cursor) + "\n" + styles.HelpStyle.Render("enter volver"))
		return b.String()
	}

	for idx, a := range agents {
		label := sanitizeLabel(a.Name)
		if a.Title != "" {
			label = fmt.Sprintf("%s ─── %s", sanitizeLabel(a.Name), sanitizeLabel(a.Title))
		}
		checked := selected != nil && selected[a.Name]
		focused := idx == cursor
		b.WriteString(renderCheckbox(label, checked, focused))
	}

	b.WriteString("\n")
	actions := []string{"Borrar los marcados", "Cancelar"}
	b.WriteString(renderOptions(actions, cursor-len(agents)))
	b.WriteString("\n")
	b.WriteString(styles.HelpStyle.Render("espacio marcar   enter confirmar   esc volver"))

	return b.String()
}

// CustomAgentDeleteOptionCount returns the number of options on the deletion screen.
func CustomAgentDeleteOptionCount(agents []agentbuilder.RegistryEntry) int {
	if len(agents) == 0 {
		return 1
	}
	return len(agents) + 2
}
