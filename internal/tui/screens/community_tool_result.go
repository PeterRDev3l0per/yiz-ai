package screens

import (
	"fmt"
	"strings"

	"github.com/PeterRDev3l0per/yiz-ai/internal/components/communitytool"
	"github.com/PeterRDev3l0per/yiz-ai/internal/model"
	"github.com/PeterRDev3l0per/yiz-ai/internal/tui/styles"
)

func RenderCommunityToolResult(results []communitytool.Result, err error) string {
	var b strings.Builder
	b.WriteString(styles.TitleStyle.Render("Herramientas extra"))
	b.WriteString("\n\n")

	if err != nil {
		b.WriteString(styles.ErrorStyle.Render("No se pudieron instalar las herramientas"))
		b.WriteString("\n")
		b.WriteString(styles.SubtextStyle.Render(err.Error()))
		b.WriteString("\n\n")
		renderCommunityToolResultDetails(&b, results)
	} else if len(results) == 0 {
		b.WriteString(styles.WarningStyle.Render("No elegiste ninguna herramienta."))
		b.WriteString("\n\n")
	} else {
		b.WriteString(styles.SuccessStyle.Render("✓ Herramientas conectadas"))
		b.WriteString("\n")
		b.WriteString(styles.SubtextStyle.Render(fmt.Sprintf("%d elegidas.", len(results))))
		b.WriteString("\n")
		renderCommunityToolResultDetails(&b, results)
		b.WriteString("\n")
	}

	b.WriteString(styles.SelectedStyle.Render("▸ Regresar al menú"))
	b.WriteString("\n\n")
	b.WriteString(styles.HelpStyle.Render("enter menú   q salir"))
	return b.String()
}

func renderCommunityToolResultDetails(b *strings.Builder, results []communitytool.Result) {
	for _, result := range results {
		status := result.StatusAfter
		if status == nil {
			status = result.StatusBefore
		}
		if status == nil {
			continue
		}
		detected, configured, missing := status.DetectedConfiguredMissingCounts()
		summary := fmt.Sprintf("%s: programa %s, %d agentes encontrados, %d conectados, %d por conectar", toolName(result.Tool), cliLabel(status.CLI), detected, configured, missing)
		if pending := detected - configured - missing; pending > 0 {
			summary += fmt.Sprintf(", %d pendientes", pending)
		}
		b.WriteString(styles.SubtextStyle.Render(summary))
		b.WriteString("\n")
		for _, agent := range status.Agents {
			if !agent.Detected {
				continue
			}
			state := "por conectar"
			if agent.Configured {
				state = "conectado"
			} else if agent.Status == communitytool.AgentStatusPending {
				state = "pendiente"
			}
			b.WriteString(styles.SubtextStyle.Render(fmt.Sprintf("  - %s: %s", agent.Name, state)))
			b.WriteString("\n")
		}
	}
	for _, result := range results {
		for _, action := range result.ManualActions {
			b.WriteString(styles.SubtextStyle.Render("Sigue: " + action))
			b.WriteString("\n")
		}
	}
}

func toolName(id model.CommunityToolID) string {
	if def, ok := communitytool.DefinitionFor(id); ok {
		return def.Name
	}
	return string(id)
}
