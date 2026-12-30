package upgrade

import (
	"fmt"
	"strings"
)

// RenderUpgradeReport produces a plain-text report of upgrade results.
// Designed for the CLI path — no lipgloss, no color.
func RenderUpgradeReport(report UpgradeReport) string {
	var b strings.Builder

	if report.DryRun {
		b.WriteString("Actualización (dry-run)\n")
	} else {
		b.WriteString("Upgrade\n")
	}
	b.WriteString("=======\n\n")

	// Preamble: explain what upgrade does (binary-only, no install/sync).
	b.WriteString("  Solo actualiza los programas administrados.\n")
	b.WriteString("  La configuración de los agentes se conserva — no se instala ni se sincroniza.\n\n")

	if len(report.Results) == 0 {
		b.WriteString("  No hay actualizaciones. Todas las herramientas administradas están al día.\n")
		return b.String()
	}

	succeeded := 0
	failed := 0
	skipped := 0

	for _, r := range report.Results {
		icon := upgradeIcon(r.Status)
		fmt.Fprintf(&b, "  %s %-12s", icon, r.ToolName)

		switch r.Status {
		case UpgradeSucceeded:
			fmt.Fprintf(&b, "  %s → %s\n", r.OldVersion, r.NewVersion)
			succeeded++
		case UpgradeFailed:
			errMsg := ""
			if r.Err != nil {
				errMsg = r.Err.Error()
			}
			fmt.Fprintf(&b, "  FALLÓ: %s\n", errMsg)
			failed++
		case UpgradeSkipped:
			if r.ManualHint != "" {
				fmt.Fprintf(&b, "  requiere actualización manual: %s\n", r.ManualHint)
			} else if report.DryRun {
				fmt.Fprintf(&b, "  %s → %s  (dry-run)\n", r.OldVersion, r.NewVersion)
			} else {
				fmt.Fprintf(&b, "  omitida\n")
			}
			skipped++
		}
	}

	b.WriteString("\n")

	if report.BackupID != "" {
		fmt.Fprintf(&b, "  Respaldo de la configuración: %s\n", report.BackupID)
	}
	if report.BackupWarning != "" {
		fmt.Fprintf(&b, "  AVISO: %s\n", report.BackupWarning)
	}

	if report.DryRun {
		// Count only actionable upgrades (no ManualHint) as pending.
		// Manual-hint items (DevBuild, VersionUnknown) will not run even
		// without --dry-run, so counting them as "pending" is misleading.
		actionable := 0
		for _, r := range report.Results {
			if r.Status == UpgradeSkipped && r.ManualHint == "" {
				actionable++
			}
		}
		if actionable > 0 {
			fmt.Fprintf(&b, "  %d actualización(es) pendientes. Ejecuta sin --dry-run para aplicarlas.\n", actionable)
		}
		if skipped-actionable > 0 {
			fmt.Fprintf(&b, "  %d herramienta(s) requieren atención manual (ver indicaciones arriba).\n", skipped-actionable)
		}
		if actionable == 0 && skipped == 0 {
			b.WriteString("  No hay actualizaciones que aplicar.\n")
		}
	} else {
		fmt.Fprintf(&b, "  %d correctas, %d fallidas, %d omitidas.\n", succeeded, failed, skipped)
	}

	return b.String()
}

// upgradeIcon returns a status indicator for upgrade CLI output.
func upgradeIcon(status ToolUpgradeStatus) string {
	switch status {
	case UpgradeSucceeded:
		return "[ok]"
	case UpgradeFailed:
		return "[!!]"
	case UpgradeSkipped:
		return "[--]"
	default:
		return "[  ]"
	}
}
