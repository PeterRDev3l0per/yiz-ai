package screens

import (
	"strings"

	"github.com/PeterRDev3l0per/yiz-ai/internal/model"
	"github.com/PeterRDev3l0per/yiz-ai/internal/planner"
	"github.com/PeterRDev3l0per/yiz-ai/internal/tui/styles"
)

func ReviewOptions() []string {
	return []string{"Instalar", "Volver"}
}

// RenderReview renders the final installation confirmation.
func RenderReview(payload planner.ReviewPayload, cursor int) string {
	var b strings.Builder

	b.WriteString(styles.TitleStyle.Render("Revisa y confirma"))
	b.WriteString("\n\n")

	b.WriteString("  " + styles.HeadingStyle.Render("Agente") + "   " + styles.UnselectedStyle.Render(agentLabels(payload.Agents)) + "\n")
	b.WriteString("  " + styles.HeadingStyle.Render("Persona") + "  " + styles.UnselectedStyle.Render(reviewPersonaLabel(payload.Persona)) + "\n")
	b.WriteString("  " + styles.HeadingStyle.Render("Paquete") + "  " + styles.UnselectedStyle.Render(reviewPresetLabel(payload.Preset)) + "\n")
	b.WriteString("\n")

	if len(payload.Components) > 0 {
		autoSet := make(map[model.ComponentID]struct{}, len(payload.AddedDependencies))
		for _, dep := range payload.AddedDependencies {
			autoSet[dep] = struct{}{}
		}

		b.WriteString(styles.HeadingStyle.Render("Piezas"))
		b.WriteString("\n")
		for _, comp := range payload.Components {
			badge := ""
			if _, isAuto := autoSet[comp.ID]; isAuto {
				badge = styles.SubtextStyle.Render(" (la necesita otra pieza)")
			}
			b.WriteString("  " + styles.UnselectedStyle.Render(componentLabel(comp.ID)) + badge + "\n")
		}

		// Issue #145: show individual skill names when the Skills component is selected.
		if len(payload.Skills) > 0 {
			b.WriteString(styles.HeadingStyle.Render("Skills elegidas"))
			b.WriteString("\n")
			for _, skill := range payload.Skills {
				b.WriteString("  " + styles.SubtextStyle.Render(skillLabelFor(skill)) + "\n")
			}
		}

		b.WriteString("\n")
	}

	if len(payload.UnsupportedAgents) > 0 {
		b.WriteString(styles.WarningStyle.Render("Agentes no disponibles: " + agentLabels(payload.UnsupportedAgents)))
		b.WriteString("\n\n")
	}

	b.WriteString(renderOptions(ReviewOptions(), cursor))
	b.WriteString("\n")
	b.WriteString(styles.HelpStyle.Render("enter instalar   esc volver"))

	return b.String()
}

func reviewPersonaLabel(persona model.PersonaID) string {
	if persona == model.PersonaCustom {
		return "se respeta la que ya tienes"
	}
	if description, ok := personaDescriptions[persona]; ok {
		return PersonaLabel(persona) + " (" + description + ")"
	}
	return PersonaLabel(persona)
}

func reviewPresetLabel(preset model.PresetID) string {
	if preset == model.PresetCustom {
		return "A la medida"
	}
	if label, ok := presetLabels[preset]; ok {
		return label
	}
	return string(preset)
}
