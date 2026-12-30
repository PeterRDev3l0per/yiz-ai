package update

import (
	"fmt"
	"strings"
)

// RenderCLI produces a plain-text table summarizing update check results.
// Designed for the CLI path (no lipgloss — plain text only).
func RenderCLI(results []UpdateResult) string {
	var b strings.Builder

	b.WriteString("Búsqueda de actualizaciones\n")
	b.WriteString("===========================\n\n")

	updatesAvailable := 0
	checksFailed := 0
	unknownVersions := 0

	for _, r := range results {
		status := statusIcon(r.Status)
		installed := r.InstalledVersion
		if installed == "" {
			installed = "-"
		}
		latest := r.LatestVersion
		if latest == "" {
			latest = "-"
		}

		fmt.Fprintf(&b, "  %s %-12s  instalada: %-10s  última: %-10s", status, r.Tool.Name, installed, latest)

		if r.Status == UpdateAvailable && r.UpdateHint != "" {
			fmt.Fprintf(&b, "  %s", r.UpdateHint)
			updatesAvailable++
		} else if r.Status == UpdateAvailable {
			updatesAvailable++
		} else if r.Status == CheckFailed {
			b.WriteString("  falló la consulta")
			if r.Err != nil {
				fmt.Fprintf(&b, ": %v", r.Err)
			}
			checksFailed++
		} else if r.Status == VersionUnknown {
			unknownVersions++
		}

		b.WriteString("\n")
	}

	b.WriteString("\n")

	if updatesAvailable > 0 && checksFailed > 0 {
		fmt.Fprintf(&b, "%d actualización(es) disponibles. %d consulta(s) fallaron.\n", updatesAvailable, checksFailed)
	} else if updatesAvailable > 0 {
		fmt.Fprintf(&b, "%d actualización(es) disponibles.\n", updatesAvailable)
	} else if checksFailed > 0 {
		fmt.Fprintf(&b, "Búsqueda incompleta: falló la consulta de %d herramienta(s).\n", checksFailed)
	} else if unknownVersions == 0 {
		b.WriteString("Todas las herramientas están al día.\n")
	}
	if unknownVersions > 0 {
		fmt.Fprintf(&b, "No se pudo determinar el estado de %d herramienta(s).\n", unknownVersions)
	}

	return b.String()
}

// statusIcon returns a single-character status indicator for CLI output.
func statusIcon(status UpdateStatus) string {
	switch status {
	case UpToDate:
		return "[ok]"
	case UpdateAvailable:
		return "[UP]"
	case NotInstalled:
		return "[--]"
	case VersionUnknown:
		return "[??]"
	case CheckFailed:
		return "[!!]"
	case DevBuild:
		return "[dev]"
	default:
		return "[  ]"
	}
}

// UpdateSummaryLine returns a short one-liner for TUI banners, e.g.
// "yiz-brain 1.7.0 -> 1.8.1, gga 1.0.0 -> 2.0.0".
// Returns empty string if no updates are available.
func UpdateSummaryLine(results []UpdateResult) string {
	var parts []string
	for _, r := range results {
		if r.Status == UpdateAvailable {
			parts = append(parts, fmt.Sprintf("%s %s -> %s", r.Tool.Name, r.InstalledVersion, r.LatestVersion))
		}
	}
	return strings.Join(parts, ", ")
}

// HasUpdates returns true if any result has UpdateAvailable status.
func HasUpdates(results []UpdateResult) bool {
	for _, r := range results {
		if r.Status == UpdateAvailable {
			return true
		}
	}
	return false
}

// CheckFailures returns the names of tools whose remote update check failed.
func CheckFailures(results []UpdateResult) []string {
	failed := make([]string, 0)
	for _, r := range results {
		if r.Status == CheckFailed {
			failed = append(failed, r.Tool.Name)
		}
	}
	return failed
}

// HasCheckFailures returns true when any tool update check failed.
func HasCheckFailures(results []UpdateResult) bool {
	return len(CheckFailures(results)) > 0
}
