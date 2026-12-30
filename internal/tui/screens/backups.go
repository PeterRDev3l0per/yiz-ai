package screens

import (
	"fmt"
	"strings"

	"github.com/PeterRDev3l0per/yiz-ai/internal/backup"
	"github.com/PeterRDev3l0per/yiz-ai/internal/tui/styles"
)

// BackupMaxVisible is the maximum number of backup items shown at once.
// Exported so model.go can compute scroll adjustments.
const BackupMaxVisible = 10

// RenderBackups renders the backup selection screen with scroll support.
// It uses manifest.DisplayLabel() to show source + timestamp for each backup.
// pinErr, when non-nil, is shown as an inline error message below the list.
func RenderBackups(backups []backup.Manifest, cursor int, scrollOffset int, pinErr error) string {
	var b strings.Builder

	b.WriteString(styles.TitleStyle.Render("Respaldos"))
	b.WriteString("\n\n")

	if len(backups) == 0 {
		b.WriteString(styles.WarningStyle.Render("Todavía no hay respaldos."))
		b.WriteString("\n\n")
		b.WriteString(renderOptions([]string{"Volver"}, 0))
		return b.String()
	}

	end := scrollOffset + BackupMaxVisible
	if end > len(backups) {
		end = len(backups)
	}

	if scrollOffset > 0 {
		b.WriteString(styles.SubtextStyle.Render("  ↑ más"))
		b.WriteString("\n")
	}

	for i := scrollOffset; i < end; i++ {
		snapshot := backups[i]
		// Use DisplayLabel for richer labels: "install — 2026-03-22 15:04 (5 files)"
		// Falls back to "unknown source — 2026-03-22 15:04" for old manifests.
		displayLabel := snapshot.DisplayLabel()
		if snapshot.CreatedByVersion != "" {
			displayLabel = fmt.Sprintf("%s  [v%s]", displayLabel, snapshot.CreatedByVersion)
		}
		if snapshot.Description != "" {
			displayLabel = fmt.Sprintf("%s  — %s", displayLabel, snapshot.Description)
		}
		label := fmt.Sprintf("%s  (%s)", snapshot.ID, displayLabel)
		focused := i == cursor
		if focused {
			b.WriteString(styles.SelectedStyle.Render(styles.Cursor + label))
		} else {
			b.WriteString(styles.UnselectedStyle.Render("  " + label))
		}
		b.WriteString("\n")
	}

	if end < len(backups) {
		b.WriteString(styles.SubtextStyle.Render("  ↓ más"))
		b.WriteString("\n")
	}

	b.WriteString("\n")
	b.WriteString(renderOptions([]string{"Volver"}, cursor-len(backups)))
	b.WriteString("\n")
	b.WriteString(styles.HelpStyle.Render("↑↓ mover   enter restaurar   r renombrar   d borrar   p fijar   esc volver"))

	if pinErr != nil {
		b.WriteString("\n")
		b.WriteString(styles.ErrorStyle.Render("no se pudo fijar: " + pinErr.Error()))
	}

	return b.String()
}

// RenderRestoreConfirm renders the restore confirmation screen.
// It shows the backup identity and asks the user to confirm or cancel.
// Cursor 0 = "Restore", Cursor 1 = "Cancel".
func RenderRestoreConfirm(manifest backup.Manifest, cursor int) string {
	var b strings.Builder

	b.WriteString(styles.TitleStyle.Render("Restaurar respaldo"))
	b.WriteString("\n\n")

	b.WriteString(styles.HeadingStyle.Render("Respaldo: "))
	b.WriteString(styles.SelectedStyle.Render(manifest.ID))
	b.WriteString("\n")
	b.WriteString(styles.SubtextStyle.Render(manifest.DisplayLabel()))
	b.WriteString("\n\n")

	b.WriteString(styles.WarningStyle.Render("Tu configuración actual se va a reemplazar con la de este respaldo."))
	b.WriteString("\n\n")

	b.WriteString(renderOptions([]string{"Restaurar", "Cancelar"}, cursor))
	b.WriteString("\n")
	b.WriteString(styles.HelpStyle.Render("↑↓ mover   enter elegir   esc volver"))

	return b.String()
}

// RenderRestoreResult renders the restore result screen.
// Shows a success message when err is nil, or an error message with details.
func RenderRestoreResult(manifest backup.Manifest, err error) string {
	var b strings.Builder

	b.WriteString(styles.TitleStyle.Render("Resultado"))
	b.WriteString("\n\n")

	if err == nil {
		b.WriteString(styles.SuccessStyle.Render("✓ Respaldo restaurado"))
		b.WriteString("\n\n")
		b.WriteString(styles.SubtextStyle.Render("Restaurado: "))
		b.WriteString(styles.SelectedStyle.Render(manifest.ID))
		b.WriteString("\n")
		b.WriteString(styles.SubtextStyle.Render(manifest.DisplayLabel()))
		b.WriteString("\n\n")
		b.WriteString(styles.UnselectedStyle.Render("Tu configuración quedó como en este respaldo."))
	} else {
		b.WriteString(styles.ErrorStyle.Render("✗ No se pudo restaurar"))
		b.WriteString("\n\n")
		b.WriteString(styles.SubtextStyle.Render("Respaldo: "))
		b.WriteString(styles.SelectedStyle.Render(manifest.ID))
		b.WriteString("\n\n")
		b.WriteString(styles.HeadingStyle.Render("Error:"))
		b.WriteString("\n")
		b.WriteString(styles.ErrorStyle.Render("  " + err.Error()))
		b.WriteString("\n\n")
		b.WriteString(styles.SubtextStyle.Render("Tus archivos no cambiaron."))
	}

	b.WriteString("\n\n")
	b.WriteString(styles.HelpStyle.Render("enter respaldos   esc volver"))

	return b.String()
}

// RenderDeleteConfirm renders the delete confirmation screen.
// Shows backup info and asks the user to confirm or cancel the deletion.
// Cursor 0 = "Delete", Cursor 1 = "Cancel".
func RenderDeleteConfirm(manifest backup.Manifest, cursor int) string {
	var b strings.Builder

	b.WriteString(styles.TitleStyle.Render("Borrar respaldo"))
	b.WriteString("\n\n")

	b.WriteString(styles.HeadingStyle.Render("Respaldo: "))
	b.WriteString(styles.SelectedStyle.Render(manifest.ID))
	b.WriteString("\n")
	b.WriteString(styles.SubtextStyle.Render(manifest.DisplayLabel()))
	b.WriteString("\n\n")

	b.WriteString(styles.WarningStyle.Render("Se borra para siempre. ¿Continuar?"))
	b.WriteString("\n")
	b.WriteString(styles.WarningStyle.Render("No se puede deshacer."))
	b.WriteString("\n\n")

	b.WriteString(renderOptions([]string{"Borrar", "Cancelar"}, cursor))
	b.WriteString("\n")
	b.WriteString(styles.HelpStyle.Render("↑↓ mover   enter elegir   esc volver"))

	return b.String()
}

// RenderDeleteResult renders the delete result screen.
// Shows a success message when err is nil, or an error message with details.
func RenderDeleteResult(manifest backup.Manifest, err error) string {
	var b strings.Builder

	b.WriteString(styles.TitleStyle.Render("Resultado"))
	b.WriteString("\n\n")

	if err == nil {
		b.WriteString(styles.SuccessStyle.Render("✓ Respaldo borrado"))
		b.WriteString("\n\n")
		b.WriteString(styles.SubtextStyle.Render("Borrado: "))
		b.WriteString(styles.SelectedStyle.Render(manifest.ID))
		b.WriteString("\n")
		b.WriteString(styles.SubtextStyle.Render(manifest.DisplayLabel()))
		b.WriteString("\n\n")
		b.WriteString(styles.UnselectedStyle.Render("El respaldo ya no existe."))
	} else {
		b.WriteString(styles.ErrorStyle.Render("✗ No se pudo borrar"))
		b.WriteString("\n\n")
		b.WriteString(styles.SubtextStyle.Render("Respaldo: "))
		b.WriteString(styles.SelectedStyle.Render(manifest.ID))
		b.WriteString("\n\n")
		b.WriteString(styles.HeadingStyle.Render("Error:"))
		b.WriteString("\n")
		b.WriteString(styles.ErrorStyle.Render("  " + err.Error()))
		b.WriteString("\n\n")
		b.WriteString(styles.SubtextStyle.Render("Es posible que la carpeta del respaldo siga ahí."))
	}

	b.WriteString("\n\n")
	b.WriteString(styles.HelpStyle.Render("enter respaldos   esc volver"))

	return b.String()
}

// RenderRenameBackup renders the rename backup screen with a text input field.
// Shows current description and a text field for the new description.
func RenderRenameBackup(manifest backup.Manifest, inputText string, cursorPos int) string {
	var b strings.Builder

	b.WriteString(styles.TitleStyle.Render("Renombrar respaldo"))
	b.WriteString("\n\n")

	b.WriteString(styles.HeadingStyle.Render("Respaldo: "))
	b.WriteString(styles.SelectedStyle.Render(manifest.ID))
	b.WriteString("\n")
	b.WriteString(styles.SubtextStyle.Render(manifest.DisplayLabel()))
	b.WriteString("\n\n")

	if manifest.Description != "" {
		b.WriteString(styles.SubtextStyle.Render("Descripción actual: "))
		b.WriteString(styles.UnselectedStyle.Render(manifest.Description))
		b.WriteString("\n\n")
	}

	b.WriteString(styles.HeadingStyle.Render("Descripción nueva:"))
	b.WriteString("\n")

	// Render text input with cursor indicator.
	runes := []rune(inputText)
	var inputDisplay strings.Builder
	for i, r := range runes {
		if i == cursorPos {
			inputDisplay.WriteString(styles.SelectedStyle.Render("|"))
		}
		inputDisplay.WriteRune(r)
	}
	if cursorPos == len(runes) {
		inputDisplay.WriteString(styles.SelectedStyle.Render("|"))
	}

	b.WriteString(styles.UnselectedStyle.Render("  > "))
	b.WriteString(inputDisplay.String())
	b.WriteString("\n\n")

	b.WriteString(styles.HelpStyle.Render("enter guardar   esc cancelar"))

	return b.String()
}
