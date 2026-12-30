package screens

import (
	"strings"

	"github.com/PeterRDev3l0per/yiz-ai/internal/model"
	"github.com/PeterRDev3l0per/yiz-ai/internal/tui/styles"
)

func PersonaOptions() []model.PersonaID {
	return []model.PersonaID{model.PersonaMexicana, model.PersonaNeutral, model.PersonaCustom}
}

var personaDescriptions = map[model.PersonaID]string{
	model.PersonaMexicana: "Te habla de tú, como un colega de aquí; lo técnico en inglés",
	// The legacy alias is remapped at normalization time and no longer offered
	// in the picker; the entry stays so the review screen can label persisted
	// state that has not been migrated yet.
	model.PersonaGentlemanNeutralArtifacts: "Sin tono regional; lo técnico en inglés (nombre anterior)",
	model.PersonaNeutral:                   "Sin tono regional; lo técnico en inglés",
	model.PersonaCustom:                    "No instala persona y respeta la tuya",
}

var personaLabels = map[model.PersonaID]string{
	model.PersonaMexicana:                  "Mexicana",
	model.PersonaGentlemanNeutralArtifacts: "Neutral",
	model.PersonaNeutral:                   "Neutral",
	model.PersonaCustom:                    "La que ya tengo",
}

func PersonaLabel(persona model.PersonaID) string {
	if label, ok := personaLabels[persona]; ok {
		return label
	}
	return string(persona)
}

func RenderPersona(selected model.PersonaID, cursor int) string {
	var b strings.Builder

	b.WriteString(styles.TitleStyle.Render("Cómo te habla"))
	b.WriteString("\n\n")
	b.WriteString(styles.SubtextStyle.Render("La persona define el tono de la conversación, no las reglas de trabajo."))
	b.WriteString("\n\n")

	for idx, persona := range PersonaOptions() {
		isSelected := persona == selected
		focused := idx == cursor
		b.WriteString(renderRadio(PersonaLabel(persona), isSelected, focused))
		b.WriteString(styles.SubtextStyle.Render("    " + personaDescriptions[persona]))
		b.WriteString("\n")
	}

	b.WriteString("\n")
	b.WriteString(renderOptions([]string{"Volver"}, cursor-len(PersonaOptions())))
	b.WriteString("\n")
	b.WriteString(styles.HelpStyle.Render("↑↓ mover   enter elegir   esc volver"))

	return b.String()
}
