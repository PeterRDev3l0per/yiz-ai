package screens

// Note: this file is intentionally named sync_screen.go instead of sync.go
// because sync.go would conflict with the Go standard library "sync" package name.

import (
	"fmt"
	"strings"

	"github.com/PeterRDev3l0per/yiz-ai/internal/tui/styles"
)

// RenderSync handles all states of the sync screen.
//
// State logic:
//  1. operationRunning → "Syncing configurations..." with spinner
//  2. hasSyncRun && (filesChanged > 0 || syncErr != nil) → show result
//  3. Otherwise → show confirmation screen
func RenderSync(files []string, syncErr error, operationRunning bool, hasSyncRun bool, spinnerFrame int, manualActions ...[]string) string {
	var b strings.Builder

	b.WriteString(styles.TitleStyle.Render("Sincronizar"))
	b.WriteString("\n\n")

	// State 1: sync is running
	if operationRunning {
		b.WriteString(styles.WarningStyle.Render(SpinnerChar(spinnerFrame) + "  Sincronizando…"))
		b.WriteString("\n\n")
		b.WriteString(styles.HelpStyle.Render("Un momento…"))
		return b.String()
	}

	// State 2: sync has run — show result
	if hasSyncRun {
		b.WriteString(renderSyncResult(files, syncErr))
		if syncErr == nil && len(manualActions) > 0 && len(manualActions[0]) > 0 {
			b.WriteString("\n\n")
			b.WriteString(styles.WarningStyle.Render("Te toca hacer esto a mano:"))
			for _, action := range manualActions[0] {
				b.WriteString("\n- " + action)
			}
		}
		return b.String()
	}

	// State 3: confirmation screen
	b.WriteString(renderSyncConfirm())
	return b.String()
}

const maxFilesToShow = 15

func renderChangedFiles(files []string) string {
	var b strings.Builder
	for i, f := range files {
		if i >= maxFilesToShow {
			remaining := len(files) - maxFilesToShow
			b.WriteString(styles.SubtextStyle.Render(fmt.Sprintf("  …y %d más", remaining)))
			b.WriteString("\n")
			break
		}
		b.WriteString(styles.SubtextStyle.Render(fmt.Sprintf("  - %s", f)))
		b.WriteString("\n")
	}
	return b.String()
}

func renderSyncConfirm() string {
	var b strings.Builder

	b.WriteString(styles.UnselectedStyle.Render("Vuelve a aplicar la configuración de yiz-ai"))
	b.WriteString("\n")
	b.WriteString(styles.UnselectedStyle.Render("en tus asistentes."))
	b.WriteString("\n\n")

	b.WriteString(styles.SubtextStyle.Render("Qué hace:"))
	b.WriteString("\n")
	b.WriteString(styles.SubtextStyle.Render("  • Lee lo que elegiste al instalar"))
	b.WriteString("\n")
	b.WriteString(styles.SubtextStyle.Render("  • Actualiza las partes que administra yiz-ai"))
	b.WriteString("\n")
	b.WriteString(styles.SubtextStyle.Render("  • No toca lo que tú agregaste"))
	b.WriteString("\n\n")

	b.WriteString(styles.HeadingStyle.Render("Presiona enter para sincronizar"))
	b.WriteString("\n\n")
	b.WriteString(styles.HelpStyle.Render("enter confirmar   esc volver   q salir"))

	return b.String()
}

func renderSyncResult(files []string, syncErr error) string {
	var b strings.Builder

	if syncErr != nil {
		b.WriteString(styles.ErrorStyle.Render("✗ No se pudo sincronizar"))
		b.WriteString("\n\n")
		b.WriteString(styles.SubtextStyle.Render(syncErr.Error()))
		b.WriteString("\n\n")
		b.WriteString(styles.HelpStyle.Render("Revisa el error y vuelve a intentar."))
	} else if len(files) == 0 {
		b.WriteString(styles.SuccessStyle.Render("✓ Sincronizado"))
		b.WriteString("\n\n")
		b.WriteString(styles.SubtextStyle.Render("Ya estaba todo al día."))
	} else {
		b.WriteString(styles.SuccessStyle.Render("✓ Sincronizado"))
		b.WriteString("\n\n")
		b.WriteString(fmt.Sprintf("%s %s", styles.HeadingStyle.Render(fmt.Sprintf("%d archivos", len(files))), styles.UnselectedStyle.Render("actualizados")))
		b.WriteString("\n")
		b.WriteString(renderChangedFiles(files))
	}

	b.WriteString("\n\n")
	b.WriteString(styles.HelpStyle.Render("enter regresar   q salir"))

	return b.String()
}
