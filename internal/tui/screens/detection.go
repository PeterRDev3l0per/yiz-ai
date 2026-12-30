package screens

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/PeterRDev3l0per/yiz-ai/internal/catalog"
	"github.com/PeterRDev3l0per/yiz-ai/internal/model"
	"github.com/PeterRDev3l0per/yiz-ai/internal/system"
	"github.com/PeterRDev3l0per/yiz-ai/internal/tui/styles"
)

func DetectionOptions() []string {
	return []string{"Continuar", "Volver"}
}

func RenderDetection(result system.DetectionResult, cursor int) string {
	var b strings.Builder

	b.WriteString(styles.TitleStyle.Render("Tu equipo"))
	b.WriteString("\n\n")

	compatible := styles.ErrorStyle.Render("no")
	if result.System.Supported {
		compatible = styles.SuccessStyle.Render("sí")
	}
	row := func(name, value string) {
		b.WriteString(fmt.Sprintf("  %s  %s\n", styles.HeadingStyle.Render(fmt.Sprintf("%-11s", name)), value))
	}
	row("Sistema", styles.UnselectedStyle.Render(fmt.Sprintf("%s (%s)", result.System.OS, result.System.Arch)))
	row("Terminal", styles.UnselectedStyle.Render(filepath.Base(result.System.Shell)))
	row("Compatible", compatible)
	b.WriteString("\n")

	if len(result.Dependencies.Dependencies) > 0 {
		b.WriteString(styles.HeadingStyle.Render("Dependencias"))
		b.WriteString("\n")
		for _, dep := range result.Dependencies.Dependencies {
			mark, detail := styles.SuccessStyle.Render("✓"), styles.SubtextStyle.Render(dep.Version)
			switch {
			case !dep.Installed && dep.Required:
				mark, detail = styles.ErrorStyle.Render("✗"), styles.ErrorStyle.Render("falta y es necesaria")
			case !dep.Installed:
				mark, detail = styles.SubtextStyle.Render("·"), styles.SubtextStyle.Render("no está, es opcional")
			}
			b.WriteString(fmt.Sprintf("  %s %s %s\n", mark, styles.UnselectedStyle.Render(fmt.Sprintf("%-9s", dep.Name)), detail))
		}
		if len(result.Dependencies.MissingRequired) > 0 {
			b.WriteString("\n")
			b.WriteString(styles.WarningStyle.Render("Falta instalar: " + strings.Join(result.Dependencies.MissingRequired, ", ")))
			b.WriteString("\n")
		}
		b.WriteString("\n")
	}

	for _, config := range result.Configs {
		id := model.AgentID(config.Agent)
		if !catalog.IsOfferedAgent(id) {
			continue
		}
		mark, detail := styles.SubtextStyle.Render("·"), "sin configuración; se crea al instalar"
		if config.Exists {
			mark, detail = styles.SuccessStyle.Render("✓"), "ya tiene configuración; se respalda antes de cambiarla"
		}
		b.WriteString(fmt.Sprintf("  %s %s  %s\n", mark, styles.HeadingStyle.Render(agentLabel(id)), styles.SubtextStyle.Render(detail)))
	}
	b.WriteString("\n")

	b.WriteString(renderOptions(DetectionOptions(), cursor))
	b.WriteString("\n")
	b.WriteString(styles.HelpStyle.Render("↑↓ mover   enter elegir   esc volver"))

	return b.String()
}
