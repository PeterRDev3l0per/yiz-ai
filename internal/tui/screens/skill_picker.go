package screens

import (
	"fmt"
	"strings"

	"github.com/PeterRDev3l0per/yiz-ai/internal/components/skills"
	"github.com/PeterRDev3l0per/yiz-ai/internal/model"
	"github.com/PeterRDev3l0per/yiz-ai/internal/tui/styles"
)

// skillLabels maps each SkillID to a human-readable display label.
var skillLabels = map[model.SkillID]string{
	model.SkillJudgmentDay:   "Judgment Day",
	model.SkillGoTesting:     "Pruebas en Go",
	model.SkillCreator:       "Crear skills",
	model.SkillBranchPR:      "Ramas y PR",
	model.SkillIssueCreation: "Crear issues",
}

var additionalSkillLabels = map[model.SkillID]string{
	model.SkillImprover:            "Mejorar skills",
	model.SkillSkillRegistry:       "Índice de skills",
	model.SkillChainedPR:           "PR encadenados",
	model.SkillArtifactCatchup:     "Documentos al día",
	model.SkillDiagrams:            "Diagramas del proyecto",
	model.SkillCognitiveDoc:        "Documentación clara",
	model.SkillCommentWriter:       "Redactar comentarios",
	model.SkillWorkUnitCommits:     "Commits por unidad de trabajo",
	model.SkillSystemicIssueTriage: "Triage de issues",
}

// SkillPickerOptions returns the action buttons shown after the skill checkboxes.
func SkillPickerOptions() []string {
	return []string{"Continuar", "Volver"}
}

// AllSkillsOrdered returns all skills in display order: Review group first, then Foundation.
func AllSkillsOrdered() []model.SkillID {
	return skills.AllSkillIDs()
}

// SkillPickerOptionCount returns the total number of navigable rows on the skill picker screen.
func SkillPickerOptionCount() int {
	return len(AllSkillsOrdered()) + len(SkillPickerOptions())
}

// RenderSkillPicker renders the skill selection screen for custom preset mode.
func RenderSkillPicker(selectedSkills []model.SkillID, cursor, height int) string {
	var b strings.Builder

	b.WriteString(styles.TitleStyle.Render("Elige las skills"))
	b.WriteString("\n\n")
	b.WriteString(styles.SubtextStyle.Render("Vienen todas marcadas. Marca o desmarca con espacio o enter."))
	b.WriteString("\n\n")

	selectedSet := make(map[model.SkillID]struct{}, len(selectedSkills))
	for _, s := range selectedSkills {
		selectedSet[s] = struct{}{}
	}

	allSkills, actions := AllSkillsOrdered(), SkillPickerOptions()
	total, reviewCount := len(allSkills)+len(actions), len(skills.SkillsForPreset(model.PresetMinimal))
	start, end := skillPickerWindow(cursor, height, total)
	for idx := start; idx < end; idx++ {
		if idx < len(allSkills) {
			if idx == start || idx == reviewCount {
				heading := "De revisión"
				if idx >= reviewCount {
					b.WriteString("\n")
					heading = "De trabajo diario"
				}
				b.WriteString(styles.HeadingStyle.Render(heading) + "\n")
			}
			_, checked := selectedSet[allSkills[idx]]
			b.WriteString(renderCheckbox(skillLabelFor(allSkills[idx]), checked, idx == cursor))
		} else {
			focus := -1
			if idx == len(allSkills) {
				b.WriteString("\n")
			}
			if idx == cursor {
				focus = 0
			}
			b.WriteString(renderOptions([]string{actions[idx-len(allSkills)]}, focus))
		}
	}
	if start > 0 || end < total {
		b.WriteString(styles.SubtextStyle.Render(fmt.Sprintf("Filas %d a %d de %d", start+1, end, total)) + "\n")
	}
	b.WriteString("\n")
	b.WriteString(styles.HelpStyle.Render("↑↓ mover   espacio marcar   esc volver"))

	return b.String()
}

func skillPickerWindow(cursor, height, total int) (int, int) {
	if height <= 0 || total <= height-8 {
		return 0, total
	}
	visible := max(1, height-8)
	start := max(0, min(cursor-visible/2, total-visible))
	return start, start + visible
}

// skillLabelFor returns the human-readable label for a skill ID.
func skillLabelFor(id model.SkillID) string {
	if label, ok := skillLabels[id]; ok {
		return label
	}
	if label, ok := additionalSkillLabels[id]; ok {
		return label
	}
	return string(id)
}
