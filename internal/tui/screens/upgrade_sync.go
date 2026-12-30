package screens

import (
	"fmt"
	"strings"

	"github.com/PeterRDev3l0per/yiz-ai/internal/tui/styles"
	"github.com/PeterRDev3l0per/yiz-ai/internal/update"
	"github.com/PeterRDev3l0per/yiz-ai/internal/update/upgrade"
)

// RenderUpgradeSync handles all states of the combined upgrade+sync screen.
//
// State logic:
//  1. operationRunning && upgradeReport == nil && upgradeErr == nil → "Upgrading tools..." with spinner
//  2. operationRunning && (upgradeReport != nil || upgradeErr != nil) → "Syncing configurations..." with spinner
//  3. !operationRunning && (upgradeReport != nil || upgradeErr != nil) → show combined results
//  4. Otherwise → show confirmation screen
func RenderUpgradeSync(results []update.UpdateResult, upgradeReport *upgrade.UpgradeReport, syncFiles []string, upgradeErr error, syncErr error, operationRunning bool, updateCheckDone bool, cursor int, spinnerFrame int) string {
	return RenderUpgradeSyncWithWidth(results, upgradeReport, syncFiles, upgradeErr, syncErr, operationRunning, updateCheckDone, cursor, spinnerFrame, 0)
}

// RenderUpgradeSyncWithWidth handles all states of the combined upgrade+sync
// screen, constraining long manual hints to the terminal width when width is known.
func RenderUpgradeSyncWithWidth(results []update.UpdateResult, upgradeReport *upgrade.UpgradeReport, syncFiles []string, upgradeErr error, syncErr error, operationRunning bool, updateCheckDone bool, cursor int, spinnerFrame int, width int) string {
	var b strings.Builder

	b.WriteString(styles.TitleStyle.Render("Actualizar y sincronizar"))
	b.WriteString("\n\n")

	// State 1: upgrade is running (report not yet available)
	if operationRunning && upgradeReport == nil && upgradeErr == nil {
		if !updateCheckDone {
			b.WriteString(styles.WarningStyle.Render(SpinnerChar(spinnerFrame) + "  Buscando actualizaciones…"))
		} else {
			b.WriteString(styles.WarningStyle.Render(SpinnerChar(spinnerFrame) + "  Actualizando…"))
		}
		b.WriteString("\n\n")
		b.WriteString(styles.HelpStyle.Render("Un momento…"))
		return b.String()
	}

	// State 2: upgrade done, sync now running
	if operationRunning && (upgradeReport != nil || upgradeErr != nil) {
		if upgradeErr != nil {
			b.WriteString(styles.ErrorStyle.Render("✗ No se pudo actualizar"))
		} else {
			b.WriteString(styles.SuccessStyle.Render("✓ Actualizado"))
		}
		b.WriteString("\n\n")
		b.WriteString(styles.WarningStyle.Render(SpinnerChar(spinnerFrame) + "  Sincronizando…"))
		b.WriteString("\n\n")
		b.WriteString(styles.HelpStyle.Render("Un momento…"))
		return b.String()
	}

	// State 3: both operations done — show combined results
	// Triggered when not running and either upgrade report or upgrade error is present.
	if !operationRunning && (upgradeReport != nil || upgradeErr != nil) {
		b.WriteString(renderUpgradeSyncResult(upgradeReport, syncFiles, upgradeErr, syncErr, width))
		return b.String()
	}

	// State 4: confirmation screen
	b.WriteString(renderUpgradeSyncConfirm(results, updateCheckDone, spinnerFrame))
	return b.String()
}

func renderUpgradeSyncConfirm(results []update.UpdateResult, updateCheckDone bool, spinnerFrame int) string {
	var b strings.Builder

	if !updateCheckDone {
		b.WriteString(styles.WarningStyle.Render(SpinnerChar(spinnerFrame) + "  Buscando actualizaciones…"))
		b.WriteString("\n\n")
		b.WriteString(styles.HelpStyle.Render("Esperando a que termine la consulta de versiones…"))
		return b.String()
	}

	b.WriteString(styles.UnselectedStyle.Render("Se hacen dos cosas, una tras otra:"))
	b.WriteString("\n\n")

	b.WriteString("  " + styles.WarningStyle.Render("1.") + " " + styles.HeadingStyle.Render("Actualizar herramientas"))
	b.WriteString("\n")
	b.WriteString("     " + styles.SubtextStyle.Render("Updates yiz-ai, engram, and gga to latest versions"))
	b.WriteString("\n\n")

	b.WriteString("  " + styles.WarningStyle.Render("2.") + " " + styles.HeadingStyle.Render("Sincronizar"))
	b.WriteString("\n")
	b.WriteString("     " + styles.SubtextStyle.Render("Vuelve a aplicar la configuración en Claude Code"))
	b.WriteString("\n\n")

	// Show tool update summary if available
	if len(results) > 0 {
		hasUpdates := false
		for _, r := range results {
			if r.Status == update.UpdateAvailable {
				hasUpdates = true
				break
			}
		}
		if hasUpdates {
			b.WriteString(styles.WarningStyle.Render("Hay actualizaciones; se van a instalar"))
		} else {
			b.WriteString(styles.SubtextStyle.Render("Las herramientas están al día; de todos modos se sincroniza"))
		}
		b.WriteString("\n\n")
	}

	b.WriteString(styles.HeadingStyle.Render("Presiona enter para empezar"))
	b.WriteString("\n\n")
	b.WriteString(styles.HelpStyle.Render("enter confirmar   esc volver   q salir"))

	return b.String()
}

func renderUpgradeSyncResult(report *upgrade.UpgradeReport, syncFiles []string, upgradeErr error, syncErr error, width int) string {
	var b strings.Builder

	// --- Upgrade section ---
	b.WriteString(styles.HeadingStyle.Render("Actualización"))
	b.WriteString("\n\n")

	if upgradeErr != nil {
		b.WriteString(styles.ErrorStyle.Render("✗ No se pudo actualizar: " + upgradeErr.Error()))
		b.WriteString("\n")
	} else if report != nil {
		if len(report.Results) == 0 {
			b.WriteString("  " + styles.SuccessStyle.Render("✓ Todo está al día"))
			b.WriteString("\n")
		}

		upgradeSucceeded, upgradeFailed, upgradeSkipped := 0, 0, 0

		for _, r := range report.Results {
			switch r.Status {
			case upgrade.UpgradeSucceeded:
				upgradeSucceeded++
				line := fmt.Sprintf("%s  %s → %s",
					r.ToolName,
					styles.SubtextStyle.Render(r.OldVersion),
					styles.SuccessStyle.Render(r.NewVersion),
				)
				b.WriteString("  " + styles.SuccessStyle.Render("✓") + "  " + line)
			case upgrade.UpgradeFailed:
				upgradeFailed++
				b.WriteString("  " + styles.ErrorStyle.Render("✗") + "  " + styles.ErrorStyle.Render(r.ToolName))
				if r.Err != nil {
					b.WriteString("\n     " + styles.SubtextStyle.Render(r.Err.Error()))
				}
			case upgrade.UpgradeSkipped:
				upgradeSkipped++
				b.WriteString("  " + styles.SubtextStyle.Render("-") + "  " + styles.SubtextStyle.Render(r.ToolName+" (omitido)"))
				if r.ManualHint != "" {
					writeManualHint(&b, r.ManualHint, width)
				}
			}
			b.WriteString("\n")
		}

		// Upgrade summary
		parts := []string{}
		if upgradeSucceeded > 0 {
			parts = append(parts, styles.SuccessStyle.Render(fmt.Sprintf("%d actualizadas", upgradeSucceeded)))
		}
		if upgradeFailed > 0 {
			parts = append(parts, styles.ErrorStyle.Render(fmt.Sprintf("%d con falla", upgradeFailed)))
		}
		if upgradeSkipped > 0 {
			parts = append(parts, styles.SubtextStyle.Render(fmt.Sprintf("%d omitidas", upgradeSkipped)))
		}
		if len(parts) > 0 {
			b.WriteString("  " + strings.Join(parts, "  "))
			b.WriteString("\n")
		}

		if report.BackupWarning != "" {
			b.WriteString("  " + styles.WarningStyle.Render("⚠ "+report.BackupWarning))
			b.WriteString("\n")
		}
	}

	b.WriteString("\n")

	// --- Sync section ---
	b.WriteString(styles.HeadingStyle.Render("Sincronización"))
	b.WriteString("\n\n")

	if syncErr != nil {
		b.WriteString("  " + styles.ErrorStyle.Render("✗ No se pudo sincronizar: "+syncErr.Error()))
	} else if len(syncFiles) == 0 {
		b.WriteString("  " + styles.SubtextStyle.Render("Ya estaba todo al día"))
	} else {
		b.WriteString("  " + styles.SuccessStyle.Render("✓") + "  " + fmt.Sprintf("%s synchronized", styles.HeadingStyle.Render(fmt.Sprintf("%d archivos", len(syncFiles)))))
		b.WriteString("\n")
		b.WriteString(renderChangedFiles(syncFiles))
	}

	b.WriteString("\n\n")
	b.WriteString(styles.HelpStyle.Render("enter regresar   q salir"))

	return b.String()
}
