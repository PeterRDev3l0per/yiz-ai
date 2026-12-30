package screens

import (
	"fmt"
	"strings"

	"github.com/PeterRDev3l0per/yiz-ai/internal/components/communitytool"
	"github.com/PeterRDev3l0per/yiz-ai/internal/model"
	"github.com/PeterRDev3l0per/yiz-ai/internal/tui/styles"
)

func RenderCommunityTools(selected []model.CommunityToolID, cursor int, statuses []communitytool.Status, loading bool, statusErr error) string {
	var b strings.Builder
	b.WriteString(styles.TitleStyle.Render("Herramientas extra"))
	b.WriteString("\n\n")
	b.WriteString(styles.SubtextStyle.Render("Opcionales. yiz-ai las instala y las conecta con tu asistente."))
	b.WriteString("\n\n")

	if loading {
		b.WriteString(styles.SelectedStyle.Render("⠋ Revisando qué ya tienes instalado…"))
		b.WriteString("\n\n")
	} else if statusErr != nil {
		b.WriteString(styles.WarningStyle.Render("No se pudo revisar el estado actual: " + statusErr.Error()))
		b.WriteString("\n\n")
	} else if len(statuses) > 0 {
		for _, status := range statuses {
			renderCommunityToolStatus(&b, status)
		}
		b.WriteString("\n")
	}

	selectedSet := map[model.CommunityToolID]bool{}
	for _, id := range selected {
		selectedSet[id] = true
	}

	row := 0
	for _, def := range communitytool.Definitions() {
		checkbox := "[ ]"
		if selectedSet[def.ID] {
			checkbox = "[x]"
		}
		line := fmt.Sprintf("%s %s: %s", checkbox, def.Name, def.Description)
		if cursor == row {
			b.WriteString(styles.SelectedStyle.Render(styles.Cursor+line) + "\n")
		} else {
			b.WriteString(styles.UnselectedStyle.Render("  "+line) + "\n")
		}
		row++
		repoLine := fmt.Sprintf("Ver repositorio: %s", def.RepoURL)
		if cursor == row {
			b.WriteString(styles.SelectedStyle.Render(styles.Cursor+repoLine) + "\n")
		} else {
			b.WriteString(styles.SubtextStyle.Render("  "+repoLine) + "\n")
		}
		row++
	}

	for _, action := range []string{"Continuar", "Volver"} {
		if cursor == row {
			b.WriteString(styles.SelectedStyle.Render(styles.Cursor+action) + "\n")
		} else {
			b.WriteString(styles.UnselectedStyle.Render("  "+action) + "\n")
		}
		row++
	}

	b.WriteString("\n")
	b.WriteString(styles.HelpStyle.Render("espacio marcar   enter elegir   esc volver"))
	return b.String()
}

func CommunityToolsOptionCount() int {
	return len(communitytool.Definitions())*2 + 2
}

func RenderCommunityToolInstalling(selected []model.CommunityToolID, spinner string, statuses []communitytool.Status) string {
	var b strings.Builder
	b.WriteString(styles.TitleStyle.Render("Herramientas extra"))
	b.WriteString("\n\n")
	b.WriteString(styles.SelectedStyle.Render(fmt.Sprintf("%s Instalando herramientas extra…", spinner)))
	b.WriteString("\n")
	b.WriteString(styles.SubtextStyle.Render(fmt.Sprintf("%d elegidas.", len(selected))))
	b.WriteString("\n")

	if len(selected) > 0 {
		selectedNames := selectedCommunityToolNames(selected)
		b.WriteString(styles.SubtextStyle.Render("Instalando: " + strings.Join(selectedNames, ", ")))
		b.WriteString("\n")
	}
	if len(statuses) > 0 {
		for _, status := range statuses {
			detected, configured, missing := status.DetectedConfiguredMissingCounts()
			line := fmt.Sprintf("Estado de %s: %d conectadas, %d por conectar", statusName(status.Tool), configured, missing)
			if pending := detected - configured - missing; pending > 0 {
				line += fmt.Sprintf(", %d pendientes", pending)
			}
			b.WriteString(styles.SubtextStyle.Render(line))
			b.WriteString("\n")
		}
	}

	b.WriteString("\n")
	b.WriteString(styles.HelpStyle.Render("Un momento, todavía está instalando."))
	return b.String()
}

func cliLabel(availability communitytool.Availability) string {
	if availability == communitytool.AvailabilityAvailable {
		return "disponible"
	}
	return "no está"
}

func renderCommunityToolStatus(b *strings.Builder, status communitytool.Status) {
	cli := cliLabel(status.CLI)
	if status.CLI == communitytool.AvailabilityAvailable && status.CLIPath != "" {
		cli += " en " + status.CLIPath
	}
	b.WriteString(styles.SubtextStyle.Render(fmt.Sprintf("Programa %s: %s", statusName(status.Tool), cli)))
	b.WriteString("\n")
	detected, configured, missing := status.DetectedConfiguredMissingCounts()
	summary := fmt.Sprintf("Agentes: %d encontrados, %d conectados, %d por conectar", detected, configured, missing)
	if pending := detected - configured - missing; pending > 0 {
		summary += fmt.Sprintf(", %d pendientes", pending)
	}
	b.WriteString(styles.SubtextStyle.Render(summary))
	b.WriteString("\n")
	for _, agent := range status.Agents {
		if !agent.Detected {
			continue
		}
		marker := "por conectar"
		if agent.Configured {
			marker = "conectado"
		} else if agent.Status == communitytool.AgentStatusPending {
			marker = "pendiente"
		}
		line := fmt.Sprintf("  - %s: %s", agent.Name, marker)
		if agent.Path != "" {
			line += " (" + agent.Path + ")"
		}
		b.WriteString(styles.SubtextStyle.Render(line))
		b.WriteString("\n")
	}
}

func statusName(id model.CommunityToolID) string {
	if def, ok := communitytool.DefinitionFor(id); ok {
		return def.Name
	}
	return string(id)
}

func selectedCommunityToolNames(selected []model.CommunityToolID) []string {
	namesByID := make(map[model.CommunityToolID]string, len(communitytool.Definitions()))
	for _, def := range communitytool.Definitions() {
		namesByID[def.ID] = def.Name
	}

	names := make([]string, 0, len(selected))
	for _, id := range selected {
		if name, ok := namesByID[id]; ok {
			names = append(names, name)
			continue
		}
		names = append(names, string(id))
	}
	return names
}
