package screens

import (
	"strings"

	"github.com/PeterRDev3l0per/yiz-ai/internal/model"
	"github.com/PeterRDev3l0per/yiz-ai/internal/tui/styles"
)

func PresetOptions() []model.PresetID {
	return []model.PresetID{
		model.PresetFullGentleman,
		model.PresetEcosystemOnly,
		model.PresetMinimal,
		model.PresetCustom,
	}
}

var presetDescriptions = map[model.PresetID]string{
	model.PresetMinimal:       "Recuerda decisiones y hallazgos entre sesiones",
	model.PresetEcosystemOnly: "Memoria, skills, documentación al día y revisión de cambios",
	model.PresetFullGentleman: "Todo lo de Desarrollo, más los permisos",
	model.PresetCustom:        "Elige pieza por pieza",
}

var presetLabels = map[model.PresetID]string{
	model.PresetMinimal:       "Solo memoria",
	model.PresetEcosystemOnly: "Desarrollo",
	model.PresetFullGentleman: "Completo",
	model.PresetCustom:        "A la medida",
}

func RenderPreset(selected model.PresetID, cursor int) string {
	var b strings.Builder

	b.WriteString(styles.TitleStyle.Render("Qué instalar"))
	b.WriteString("\n\n")

	for idx, preset := range PresetOptions() {
		isSelected := preset == selected
		focused := idx == cursor
		b.WriteString(renderRadio(presetLabels[preset], isSelected, focused))
		b.WriteString(styles.SubtextStyle.Render("    "+presetDescriptions[preset]) + "\n")
	}

	b.WriteString("\n")
	b.WriteString(renderOptions([]string{"Volver"}, cursor-len(PresetOptions())))
	b.WriteString("\n")
	b.WriteString(styles.HelpStyle.Render("↑↓ mover   enter elegir   esc volver"))

	return b.String()
}
