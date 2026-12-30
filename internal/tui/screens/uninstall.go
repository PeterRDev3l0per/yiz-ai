package screens

import (
	"fmt"
	"strings"

	"github.com/PeterRDev3l0per/yiz-ai/internal/catalog"
	componentuninstall "github.com/PeterRDev3l0per/yiz-ai/internal/components/uninstall"
	"github.com/PeterRDev3l0per/yiz-ai/internal/model"
	"github.com/PeterRDev3l0per/yiz-ai/internal/tui/styles"
)

type UninstallModeOption struct {
	Mode        model.UninstallMode
	Label       string
	Description string
}

type UninstallEngramScopeOption struct {
	Scope       model.EngramUninstallScope
	Label       string
	Description string
}

func UninstallModeOptions() []UninstallModeOption {
	return []UninstallModeOption{
		{
			Mode:        model.UninstallModePartial,
			Label:       "Quitar solo una parte",
			Description: "Eliges qué piezas quitar",
		},
		{
			Mode:        model.UninstallModeFull,
			Label:       "Quitar todo",
			Description: "Quita lo que instaló yiz-ai y deja lo tuyo",
		},
		{
			Mode:        model.UninstallModeFullRemove,
			Label:       "Quitar todo y borrar el programa",
			Description: "Además elimina el comando yiz-ai",
		},
		{
			Mode:        model.UninstallModeCleanInstall,
			Label:       "Quitar todo y reinstalar",
			Description: "Para empezar limpio si algo quedó mal",
		},
	}
}

func RenderUninstallMode(cursor int) string {
	var b strings.Builder

	b.WriteString(styles.TitleStyle.Render("Desinstalar"))
	b.WriteString("\n\n")
	b.WriteString(styles.SubtextStyle.Render("Elige qué quieres quitar:"))
	b.WriteString("\n\n")

	options := UninstallModeOptions()
	for idx, opt := range options {
		focused := idx == cursor
		if focused {
			b.WriteString(styles.SelectedStyle.Render("▸ " + opt.Label))
		} else {
			b.WriteString(styles.UnselectedStyle.Render("  " + opt.Label))
		}
		b.WriteString("\n")
		b.WriteString(styles.SubtextStyle.Render("  " + opt.Description))
		b.WriteString("\n")
		if opt.Mode == model.UninstallModeFullRemove {
			b.WriteString(styles.ErrorStyle.Render("  ⚠ Para recuperarlo hay que volver a instalar"))
			b.WriteString("\n")
		}
		b.WriteString("\n")
	}

	b.WriteString(renderOptions([]string{"Volver"}, cursor-len(options)))
	b.WriteString("\n")
	b.WriteString(styles.HelpStyle.Render("↑↓ mover   enter elegir   esc volver"))

	return b.String()
}

func UninstallAgentOptions() []catalog.Agent {
	return catalog.OfferedAgents()
}

func UninstallComponentOptions() []catalog.Component {
	return AllComponents()
}

func RenderUninstall(selected []model.AgentID, cursor int) string {
	var b strings.Builder

	b.WriteString(styles.TitleStyle.Render("Quitar configuración"))
	b.WriteString("\n\n")
	b.WriteString(styles.HelpStyle.Render("Muévete con ↑↓, marca con espacio y continúa con enter."))
	b.WriteString("\n\n")
	b.WriteString(styles.SubtextStyle.Render("Elige de qué agentes se quita la configuración de yiz-ai."))
	b.WriteString("\n\n")

	selectedSet := make(map[model.AgentID]struct{}, len(selected))
	for _, agent := range selected {
		selectedSet[agent] = struct{}{}
	}

	for idx, agent := range UninstallAgentOptions() {
		_, checked := selectedSet[agent.ID]
		focused := idx == cursor
		b.WriteString(renderCheckbox(agent.Name, checked, focused))
	}

	b.WriteString("\n")
	agentCount := len(UninstallAgentOptions())
	relCursor := cursor - agentCount
	if len(selected) == 0 {
		// Render Continue as dimmed with an inline hint when nothing is selected.
		if relCursor == 0 {
			b.WriteString(styles.SelectedStyle.Render(styles.Cursor+styles.SubtextStyle.Render("Continuar")+" "+styles.HelpStyle.Render("(elige al menos un agente)")) + "\n")
		} else {
			b.WriteString(styles.SubtextStyle.Render("  Continuar") + "\n")
		}
		b.WriteString(renderOptions([]string{"Volver"}, relCursor-1))
	} else {
		b.WriteString(renderOptions([]string{"Continuar", "Volver"}, relCursor))
	}
	b.WriteString("\n")
	b.WriteString(styles.HelpStyle.Render("espacio marcar   enter confirmar   esc volver"))

	return b.String()
}

func RenderUninstallComponents(selected []model.ComponentID, cursor int) string {
	var b strings.Builder

	b.WriteString(styles.TitleStyle.Render("Quitar piezas"))
	b.WriteString("\n\n")
	b.WriteString(styles.HelpStyle.Render("Muévete con ↑↓, marca con espacio y continúa con enter."))
	b.WriteString("\n\n")
	b.WriteString(styles.SubtextStyle.Render("Elige qué piezas quitar."))
	b.WriteString("\n\n")

	selectedSet := make(map[model.ComponentID]struct{}, len(selected))
	for _, component := range selected {
		selectedSet[component] = struct{}{}
	}

	for idx, component := range UninstallComponentOptions() {
		_, checked := selectedSet[component.ID]
		focused := idx == cursor
		b.WriteString(renderCheckbox(component.Name, checked, focused))
		b.WriteString(styles.SubtextStyle.Render("    "+component.Description) + "\n")
	}

	b.WriteString("\n")
	compCount := len(UninstallComponentOptions())
	relCursor := cursor - compCount
	if len(selected) == 0 {
		// Render Continue as dimmed with an inline hint when nothing is selected.
		if relCursor == 0 {
			b.WriteString(styles.SelectedStyle.Render(styles.Cursor+styles.SubtextStyle.Render("Continuar")+" "+styles.HelpStyle.Render("(elige al menos una pieza)")) + "\n")
		} else {
			b.WriteString(styles.SubtextStyle.Render("  Continuar") + "\n")
		}
		b.WriteString(renderOptions([]string{"Volver"}, relCursor-1))
	} else {
		b.WriteString(renderOptions([]string{"Continuar", "Volver"}, relCursor))
	}
	b.WriteString("\n")
	b.WriteString(styles.HelpStyle.Render("espacio marcar   enter continuar   esc volver"))

	return b.String()
}

func uninstallEngramScopeOptions(projectScopeAvailable bool) []UninstallEngramScopeOption {
	options := make([]UninstallEngramScopeOption, 0, 2)
	if projectScopeAvailable {
		options = append(options, UninstallEngramScopeOption{
			Scope:       model.EngramUninstallScopeProject,
			Label:       "Solo este proyecto",
			Description: "Borra la carpeta .engram/ del proyecto actual",
		})
	}
	options = append(options, UninstallEngramScopeOption{
		Scope:       model.EngramUninstallScopeGlobal,
		Label:       "En todo el equipo",
		Description: "Desconecta Engram de Claude Code",
	})
	return options
}

func RenderUninstallEngramScope(engramProjectScopeAvailable bool, selectedEngramScope model.EngramUninstallScope, cursor int) string {
	var b strings.Builder

	b.WriteString(styles.TitleStyle.Render("Alcance"))
	b.WriteString("\n\n")
	b.WriteString(styles.HelpStyle.Render("Muévete con ↑↓, elige con espacio y continúa con enter."))
	b.WriteString("\n\n")

	engramScopeOptions := uninstallEngramScopeOptions(engramProjectScopeAvailable)
	engramScopeDisplayed := 0
	if len(engramScopeOptions) > 1 {
		engramScopeDisplayed = len(engramScopeOptions)
		b.WriteString(styles.SubtextStyle.Render("Hasta dónde quitar la memoria:"))
		b.WriteString("\n")
		for idx, option := range engramScopeOptions {
			focused := idx == cursor
			checked := selectedEngramScope == option.Scope
			b.WriteString(renderCheckbox(option.Label, checked, focused))
			b.WriteString(styles.SubtextStyle.Render("    " + option.Description))
			b.WriteString("\n")
		}
	}

	b.WriteString("\n")
	relCursor := cursor - engramScopeDisplayed
	b.WriteString(renderOptions([]string{"Continuar", "Volver"}, relCursor))
	b.WriteString("\n")
	b.WriteString(styles.HelpStyle.Render("espacio elegir   enter continuar   esc volver"))

	return b.String()
}

func RenderUninstallConfirm(mode model.UninstallMode, selected []model.AgentID, components []model.ComponentID, engramScope model.EngramUninstallScope, engramProjectScopeAvailable bool, cursor int, operationRunning bool, spinnerFrame int) string {
	var b strings.Builder

	b.WriteString(styles.TitleStyle.Render("Confirma"))
	b.WriteString("\n\n")

	if operationRunning {
		b.WriteString(styles.WarningStyle.Render(SpinnerChar(spinnerFrame) + "  Quitando la configuración…"))
		b.WriteString("\n\n")
		b.WriteString(styles.HelpStyle.Render("Un momento…"))
		return b.String()
	}

	// Render mode-specific information
	switch mode {
	case model.UninstallModePartial:
		if len(selected) == 0 {
			b.WriteString(styles.WarningStyle.Render("No elegiste ningún agente."))
			b.WriteString("\n\n")
			b.WriteString(styles.HelpStyle.Render("enter volver"))
			return b.String()
		}
		b.WriteString(styles.SubtextStyle.Render("Quitar solo una parte"))
		b.WriteString("\n\n")
		b.WriteString(styles.SubtextStyle.Render("Agentes:"))
		b.WriteString("\n")
		for _, label := range uninstallAgentLabels(selected) {
			b.WriteString(styles.UnselectedStyle.Render("  • " + label))
			b.WriteString("\n")
		}
		b.WriteString("\n")
		b.WriteString(styles.SubtextStyle.Render("Piezas:"))
		b.WriteString("\n")
		for _, label := range uninstallComponentLabels(components) {
			b.WriteString(styles.UnselectedStyle.Render("  • " + label))
			b.WriteString("\n")
		}
	case model.UninstallModeFull:
		b.WriteString(styles.SubtextStyle.Render("Quitar todo"))
		b.WriteString("\n\n")
		b.WriteString(styles.UnselectedStyle.Render("Se quita todo lo que instaló yiz-ai. Lo que tú agregaste se queda."))
		b.WriteString("\n")
	case model.UninstallModeFullRemove:
		b.WriteString(styles.ErrorStyle.Render("Quitar todo y borrar el programa"))
		b.WriteString("\n\n")
		b.WriteString(styles.UnselectedStyle.Render("Se quita todo lo que instaló yiz-ai"))
		b.WriteString("\n")
		b.WriteString(styles.ErrorStyle.Render("y se borra el comando yiz-ai."))
		b.WriteString("\n\n")
		b.WriteString(styles.ErrorStyle.Render("⚠ Para recuperarlo hay que volver a instalar."))
		b.WriteString("\n")
	case model.UninstallModeCleanInstall:
		b.WriteString(styles.SuccessStyle.Render("Quitar todo y reinstalar"))
		b.WriteString("\n\n")
		b.WriteString(styles.UnselectedStyle.Render("Se quita todo lo que instaló yiz-ai"))
		b.WriteString("\n")
		b.WriteString(styles.SuccessStyle.Render("y se vuelve a instalar desde cero."))
		b.WriteString("\n\n")
		b.WriteString(styles.SubtextStyle.Render("Sirve cuando la configuración quedó mal."))
		b.WriteString("\n")
	}

	if hasSelectedComponent(components, model.ComponentEngram) {
		b.WriteString("\n")
		b.WriteString(styles.SubtextStyle.Render("Memoria:"))
		b.WriteString("\n")
		scopeLabel := "En todo el equipo"
		detail := "  • Desconecta Engram de Claude Code"
		if engramScope == model.EngramUninstallScopeProject && engramProjectScopeAvailable {
			scopeLabel = "Solo este proyecto"
			detail = "  • Borra la carpeta .engram/ del proyecto actual"
		}
		b.WriteString(styles.UnselectedStyle.Render("  • " + scopeLabel))
		b.WriteString("\n")
		b.WriteString(styles.SubtextStyle.Render(detail))
		b.WriteString("\n")
	}

	b.WriteString("\n")

	// Workspace-scoped assets warning
	hasWorkspaceAssets := false
	for _, comp := range components {
		if comp == model.ComponentSkills {
			hasWorkspaceAssets = true
			break
		}
	}
	if (mode == model.UninstallModeFull || mode == model.UninstallModeFullRemove) || hasWorkspaceAssets {
		b.WriteString(styles.WarningStyle.Render("⚠ Archivos del proyecto:"))
		b.WriteString("\n")
		b.WriteString(styles.SubtextStyle.Render("  Al quitar las skills también se borran:"))
		b.WriteString("\n")
		b.WriteString(styles.SubtextStyle.Render("  • .engram/ (memoria del proyecto)"))
		b.WriteString("\n")
		b.WriteString(styles.SubtextStyle.Render("  • Carpetas de skills"))
		b.WriteString("\n\n")
		b.WriteString(styles.ErrorStyle.Render("  Si subes ese cambio, el resto del equipo también las pierde."))
		b.WriteString("\n\n")
	}

	b.WriteString(styles.WarningStyle.Render("Antes de cambiar algo se guarda un respaldo."))
	b.WriteString("\n\n")
	b.WriteString(renderOptions([]string{"Desinstalar", "Cancelar"}, cursor))
	b.WriteString("\n")
	b.WriteString(styles.HelpStyle.Render("↑↓ mover   enter elegir   esc volver"))

	return b.String()
}

func RenderUninstallResult(result componentuninstall.Result, err error, mode model.UninstallMode, engramScope model.EngramUninstallScope, engramProjectScopeAvailable bool, syncFiles []string, syncErr error) string {
	var b strings.Builder

	b.WriteString(styles.TitleStyle.Render("Resultado"))
	b.WriteString("\n\n")

	if err != nil {
		b.WriteString(styles.ErrorStyle.Render("✗ No se pudo desinstalar"))
		b.WriteString("\n\n")
		b.WriteString(styles.HeadingStyle.Render("Error:"))
		b.WriteString("\n")
		b.WriteString(styles.ErrorStyle.Render("  " + err.Error()))
		b.WriteString("\n\n")
		if result.Manifest.ID != "" {
			b.WriteString(styles.SubtextStyle.Render("Respaldo guardado antes de la falla: "))
			b.WriteString(styles.SelectedStyle.Render(result.Manifest.ID))
			b.WriteString("\n")
			b.WriteString(styles.SubtextStyle.Render(result.Manifest.DisplayLabel()))
		}
		// A failed uninstall can still leave files to inspect before a retry.
		writeManualActions(&b, result.ManualActions)
	} else {
		b.WriteString(styles.SuccessStyle.Render("✓ Desinstalado"))
		b.WriteString("\n\n")
		if result.Manifest.ID != "" {
			b.WriteString(styles.SubtextStyle.Render("Respaldo: "))
			b.WriteString(styles.SelectedStyle.Render(result.Manifest.ID))
			b.WriteString("\n")
			b.WriteString(styles.SubtextStyle.Render(result.Manifest.DisplayLabel()))
			b.WriteString("\n\n")
		}
		b.WriteString(styles.UnselectedStyle.Render(fmt.Sprintf("Archivos modificados: %d", len(result.ChangedFiles))))
		b.WriteString("\n")
		b.WriteString(styles.UnselectedStyle.Render(fmt.Sprintf("Archivos borrados: %d", len(result.RemovedFiles))))
		b.WriteString("\n")
		b.WriteString(styles.UnselectedStyle.Render(fmt.Sprintf("Carpetas borradas: %d", len(result.RemovedDirectories))))
		if len(result.AgentsRemovedFromState) > 0 {
			b.WriteString("\n")
			b.WriteString(styles.UnselectedStyle.Render("Estado actualizado: " + strings.Join(uninstallAgentLabels(result.AgentsRemovedFromState), ", ")))
		}
		writeManualActions(&b, result.ManualActions)

		if hasEngramArtifacts(result) {
			b.WriteString("\n\n")
			if engramScope == model.EngramUninstallScopeProject && engramProjectScopeAvailable {
				b.WriteString(styles.UnselectedStyle.Render("Memoria: se borró .engram/ de este proyecto"))
			} else {
				b.WriteString(styles.UnselectedStyle.Render("Memoria: Engram quedó desconectado"))
			}
		}

		// Clean install: show sync results after uninstall stats.
		if mode == model.UninstallModeCleanInstall {
			b.WriteString("\n\n")
			if syncErr != nil {
				b.WriteString(styles.ErrorStyle.Render("✗ No se pudo reinstalar"))
				b.WriteString("\n")
				b.WriteString(styles.ErrorStyle.Render("  " + syncErr.Error()))
				b.WriteString("\n\n")
				b.WriteString(styles.WarningStyle.Render("Puedes intentarlo otra vez con yiz-ai sync."))
			} else {
				b.WriteString(styles.SuccessStyle.Render("✓ Reinstalado"))
				b.WriteString("\n")
				b.WriteString(styles.UnselectedStyle.Render(fmt.Sprintf("Archivos aplicados: %d", len(syncFiles))))
			}
		}
	}

	b.WriteString("\n\n")
	b.WriteString(styles.HelpStyle.Render("enter regresar   q salir"))
	return b.String()
}

func writeManualActions(b *strings.Builder, actions []string) {
	if len(actions) == 0 {
		return
	}
	b.WriteString("\n\n")
	b.WriteString(styles.WarningStyle.Render("Te toca quitar a mano:"))
	for _, item := range actions {
		b.WriteString("\n")
		b.WriteString(styles.UnselectedStyle.Render("  • " + item))
	}
}

func hasEngramArtifacts(result componentuninstall.Result) bool {
	for _, path := range result.ChangedFiles {
		if strings.Contains(path, "engram") {
			return true
		}
	}
	for _, path := range result.RemovedFiles {
		if strings.Contains(path, "engram") {
			return true
		}
	}
	for _, path := range result.RemovedDirectories {
		if strings.Contains(path, ".engram") {
			return true
		}
	}
	return false
}

func uninstallAgentLabels(agentIDs []model.AgentID) []string {
	labels := make([]string, 0, len(agentIDs))
	for _, selected := range agentIDs {
		labels = append(labels, uninstallAgentLabel(selected))
	}
	return labels
}

func uninstallAgentLabel(agentID model.AgentID) string {
	for _, agent := range UninstallAgentOptions() {
		if agent.ID == agentID {
			return agent.Name
		}
	}
	return string(agentID)
}

func uninstallComponentLabels(componentIDs []model.ComponentID) []string {
	labels := make([]string, 0, len(componentIDs))
	for _, selected := range componentIDs {
		labels = append(labels, uninstallComponentLabel(selected))
	}
	return labels
}

func uninstallComponentLabel(componentID model.ComponentID) string {
	for _, component := range UninstallComponentOptions() {
		if component.ID == componentID {
			return component.Name
		}
	}
	return string(componentID)
}

func hasSelectedComponent(components []model.ComponentID, target model.ComponentID) bool {
	for _, component := range components {
		if component == target {
			return true
		}
	}
	return false
}
