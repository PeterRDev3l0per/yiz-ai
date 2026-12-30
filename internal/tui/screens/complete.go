package screens

import (
	"fmt"
	"strings"

	"github.com/PeterRDev3l0per/yiz-ai/internal/tui/styles"
)

const maxErrorLines = 15

type FailedStep struct {
	ID    string
	Error string
}

type MissingDep struct {
	Name        string
	InstallHint string
}

// UpdateInfo holds version update information for a single tool.
type UpdateInfo struct {
	Name             string
	InstalledVersion string
	LatestVersion    string
	UpdateHint       string
}

type CompletePayload struct {
	ConfiguredAgents    int
	InstalledComponents int
	GGAInstalled        bool
	FailedSteps         []FailedStep
	RollbackPerformed   bool
	RollbackComplete    bool
	MissingDeps         []MissingDep
	AvailableUpdates    []UpdateInfo
	ManualActions       []string
}

func RenderComplete(data CompletePayload) string {
	if len(data.FailedSteps) > 0 {
		return renderCompleteFailed(data)
	}
	return renderCompleteSuccess(data)
}

func renderCompleteSuccess(data CompletePayload) string {
	var b strings.Builder

	b.WriteString(styles.SuccessStyle.Render("Listo, ya puedes trabajar con yiz-ai."))
	b.WriteString("\n\n")

	if data.ConfiguredAgents > 1 {
		b.WriteString("  " + styles.HeadingStyle.Render("Agentes configurados") + "  " + styles.SuccessStyle.Render(fmt.Sprintf("%d", data.ConfiguredAgents)) + "\n")
	}
	b.WriteString("  " + styles.HeadingStyle.Render("Piezas instaladas") + "  " + styles.SuccessStyle.Render(fmt.Sprintf("%d", data.InstalledComponents)) + "\n")
	b.WriteString("\n")

	renderMissingDeps(&b, data.MissingDeps)
	renderAvailableUpdates(&b, data.AvailableUpdates)
	renderManualActions(&b, data.ManualActions)

	b.WriteString(styles.HeadingStyle.Render("Qué sigue"))
	b.WriteString("\n")
	b.WriteString(styles.UnselectedStyle.Render("  1. Abre Claude Code en tu proyecto"))
	b.WriteString("\n")
	b.WriteString(styles.UnselectedStyle.Render("  2. Describe el cambio que quieres"))
	b.WriteString("\n")
	b.WriteString(styles.UnselectedStyle.Render("  3. Si es pequeño lo hace directo; si es grande, lleva bitácora"))
	b.WriteString("\n")
	b.WriteString(styles.UnselectedStyle.Render("  4. Míralo en vivo en tu panel: yiz-ai panel"))
	b.WriteString("\n\n")

	if data.GGAInstalled {
		b.WriteString(styles.HeadingStyle.Render("GGA, por proyecto"))
		b.WriteString("\n")
		b.WriteString(styles.UnselectedStyle.Render("  GGA quedó instalado en tu equipo."))
		b.WriteString("\n")
		b.WriteString(styles.UnselectedStyle.Render("  En cada repositorio corre: gga init"))
		b.WriteString("\n")
		b.WriteString(styles.UnselectedStyle.Render("  Después: gga install"))
		b.WriteString("\n\n")
	}

	b.WriteString(styles.HelpStyle.Render("Presiona enter para salir."))

	return b.String()
}

func renderManualActions(b *strings.Builder, actions []string) {
	if len(actions) == 0 {
		return
	}
	b.WriteString(styles.WarningStyle.Render("Te toca hacer esto a mano"))
	b.WriteString("\n")
	for _, action := range actions {
		b.WriteString("  " + styles.WarningStyle.Render(action) + "\n")
	}
	b.WriteString("\n")
}

func renderMissingDeps(b *strings.Builder, deps []MissingDep) {
	if len(deps) == 0 {
		return
	}

	b.WriteString(styles.WarningStyle.Render(fmt.Sprintf("Faltan %d dependencias:", len(deps))))
	b.WriteString("\n")
	for _, dep := range deps {
		b.WriteString("  " + styles.WarningStyle.Render(dep.Name) + "  " + styles.SubtextStyle.Render(dep.InstallHint))
		b.WriteString("\n")
	}
	b.WriteString("\n")
}

func renderAvailableUpdates(b *strings.Builder, updates []UpdateInfo) {
	if len(updates) == 0 {
		return
	}

	b.WriteString(styles.HeadingStyle.Render("Actualizaciones disponibles"))
	b.WriteString("\n")
	for _, u := range updates {
		line := fmt.Sprintf("  %s %s -> %s", u.Name, u.InstalledVersion, u.LatestVersion)
		b.WriteString(styles.WarningStyle.Render(line))
		if u.UpdateHint != "" {
			b.WriteString("  " + styles.SubtextStyle.Render(u.UpdateHint))
		}
		b.WriteString("\n")
	}
	b.WriteString("\n")
}

func renderCompleteFailed(data CompletePayload) string {
	var b strings.Builder

	b.WriteString(styles.ErrorStyle.Render("La instalación terminó con errores."))
	b.WriteString("\n\n")

	b.WriteString(styles.HeadingStyle.Render("Pasos con falla"))
	b.WriteString("\n")
	for _, step := range data.FailedSteps {
		b.WriteString("  " + styles.ErrorStyle.Render("✗ "+StepLabel(step.ID)))
		b.WriteString("\n")
		lines := strings.Split(step.Error, "\n")
		if len(lines) > maxErrorLines {
			lines = lines[:maxErrorLines]
			lines = append(lines, "… (recortado)")
		}
		for _, line := range lines {
			b.WriteString("    " + styles.SubtextStyle.Render(line))
			b.WriteString("\n")
		}
	}
	b.WriteString("\n")

	if data.RollbackPerformed {
		message := "Se deshizo todo y tu configuración quedó como estaba."
		if !data.RollbackComplete {
			message = "Solo se pudo deshacer una parte. Restaura un respaldo desde el menú."
		}
		b.WriteString(styles.WarningStyle.Render(message))
		b.WriteString("\n\n")
	}

	renderManualActions(&b, data.ManualActions)
	renderMissingDeps(&b, data.MissingDeps)
	renderAvailableUpdates(&b, data.AvailableUpdates)

	b.WriteString(styles.HeadingStyle.Render("Qué hacer"))
	b.WriteString("\n")
	b.WriteString(styles.UnselectedStyle.Render("  1. Lee los errores de arriba"))
	b.WriteString("\n")
	b.WriteString(styles.UnselectedStyle.Render("  2. Corrige la causa: dependencias, permisos u otra"))
	b.WriteString("\n")
	b.WriteString(styles.UnselectedStyle.Render("  3. Vuelve a correr yiz-ai"))
	b.WriteString("\n\n")

	b.WriteString(styles.HelpStyle.Render("Presiona enter para salir."))

	return b.String()
}
