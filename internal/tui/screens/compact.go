package screens

import (
	"fmt"
	"strings"

	"github.com/PeterRDev3l0per/yiz-ai/internal/tui/styles"
)

// CompactPercents are the offered compaction points; zero is the automatic one.
var CompactPercents = []int{0, 30, 40, 50, 60, 70, 80, 100}

func compactLabel(percent int) string {
	switch percent {
	case 0:
		return "Automático"
	case 100:
		return "100% (hasta llenar la ventana)"
	}
	return fmt.Sprintf("%d%% (%d mil tokens)", percent, percent*10)
}

// RenderCompact shows the compaction points. current is what is saved, saved
// tells that it was just changed.
func RenderCompact(current, cursor int, saved bool, err error) string {
	var b strings.Builder

	b.WriteString(styles.TitleStyle.Render("Compactación"))
	b.WriteString("\n\n")
	b.WriteString(styles.SubtextStyle.Render("Al compactar, Claude resume la conversación y libera espacio.\nMás tarde conserva más detalle; más temprano gasta menos."))
	b.WriteString("\n\n")

	for idx, percent := range CompactPercents {
		b.WriteString(renderRadio(compactLabel(percent), percent == current, idx == cursor))
		if percent == 0 {
			b.WriteString(styles.SubtextStyle.Render("    Recomendado. Anthropic lo ajusta para cada modelo; hoy es cerca de 400 mil") + "\n")
		}
	}
	b.WriteString("\n")
	b.WriteString(styles.SubtextStyle.Render("Los porcentajes son sobre una ventana de 1 millón de tokens."))
	b.WriteString("\n\n")
	b.WriteString(renderOptions([]string{"Volver"}, cursor-len(CompactPercents)))
	switch {
	case err != nil:
		b.WriteString("\n" + styles.ErrorStyle.Render("✗ No se pudo guardar: "+err.Error()) + "\n")
	case saved:
		b.WriteString("\n" + styles.SuccessStyle.Render("✓ Guardado. Aplica en las sesiones nuevas.") + "\n")
	}
	b.WriteString("\n")
	b.WriteString(styles.HelpStyle.Render("↑↓ mover   enter elegir   esc volver"))

	return b.String()
}
