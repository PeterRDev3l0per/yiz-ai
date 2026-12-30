package screens

import (
	"fmt"
	"strings"

	"github.com/PeterRDev3l0per/yiz-ai/internal/agentbuilder"
	"github.com/PeterRDev3l0per/yiz-ai/internal/tui/styles"
)

// ABPreviewActions returns the action options shown on the preview screen.
func ABPreviewActions() []string {
	return []string{"Instalar", "Escribirlo otra vez", "Volver"}
}

// RenderABPreview renders the generated-agent preview screen with a scrollable content pane.
func RenderABPreview(agent *agentbuilder.GeneratedAgent, targets []string, scroll int, height int, cursor int, installErr error, conflictWarning string) string {
	var b strings.Builder

	if agent == nil {
		b.WriteString(styles.ErrorStyle.Render("Todavía no hay un agente que mostrar."))
		return b.String()
	}

	if installErr != nil {
		b.WriteString(styles.ErrorStyle.Render("✗ No se pudo instalar: " + installErr.Error()))
		b.WriteString("\n\n")
	}

	if conflictWarning != "" {
		b.WriteString(styles.WarningStyle.Render("⚠ " + conflictWarning))
		b.WriteString("\n\n")
	}

	b.WriteString(styles.TitleStyle.Render("Vista previa: " + agent.Title))
	b.WriteString("\n\n")

	// Metadata block.
	b.WriteString(styles.HeadingStyle.Render("Nombre:      ") + styles.UnselectedStyle.Render(agent.Name))
	b.WriteString("\n")
	b.WriteString(styles.HeadingStyle.Render("Descripción: ") + styles.SubtextStyle.Render(agent.Description))
	b.WriteString("\n")
	b.WriteString(styles.HeadingStyle.Render("Se activa:   ") + styles.SubtextStyle.Render(agent.Trigger))
	b.WriteString("\n")

	b.WriteString("\n")

	// Scrollable content pane.
	b.WriteString(styles.HeadingStyle.Render("Contenido de SKILL.md:"))
	b.WriteString("\n")

	lines := strings.Split(agent.Content, "\n")
	visibleLines := height - 18 // reserve rows for header, metadata, footer
	if visibleLines < 5 {
		visibleLines = 5
	}

	maxScroll := len(lines) - visibleLines
	if maxScroll < 0 {
		maxScroll = 0
	}

	actualScroll := scroll
	if actualScroll > maxScroll {
		actualScroll = maxScroll
	}
	if actualScroll < 0 {
		actualScroll = 0
	}

	end := actualScroll + visibleLines
	if end > len(lines) {
		end = len(lines)
	}

	for _, line := range lines[actualScroll:end] {
		b.WriteString(styles.SubtextStyle.Render("  " + line))
		b.WriteString("\n")
	}

	if len(lines) > visibleLines {
		b.WriteString(styles.HelpStyle.Render(fmt.Sprintf(
			"  [líneas %d a %d de %d, ↑↓ para leer]",
			actualScroll+1, end, len(lines),
		)))
		b.WriteString("\n")
	}

	b.WriteString("\n")

	// Installation targets.
	if len(targets) > 0 {
		b.WriteString(styles.HeadingStyle.Render("Se instala en:"))
		b.WriteString("\n")
		for _, t := range targets {
			b.WriteString(styles.SubtextStyle.Render("  " + t))
			b.WriteString("\n")
		}
		b.WriteString("\n")
	}

	// Action bar.
	b.WriteString(renderOptions(ABPreviewActions(), cursor))
	b.WriteString("\n")
	b.WriteString(styles.HelpStyle.Render("↑↓ leer   j/k mover   enter elegir   esc volver"))

	return b.String()
}
