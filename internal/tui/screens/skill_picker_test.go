package screens

import (
	"strings"
	"testing"

	"github.com/PeterRDev3l0per/yiz-ai/internal/tui/styles"
)

func TestSkillPickerCanonicalRowsAndActions(t *testing.T) {
	skills := AllSkillsOrdered()
	labels := []string{"Judgment Day", "Documentos al día", "Diagramas del proyecto", "Pruebas en Go", "Crear skills", "Mejorar skills", "Ramas y PR", "Crear issues", "Índice de skills", "PR encadenados", "Documentación clara", "Redactar comentarios", "Commits por unidad de trabajo", "Triage de issues"}
	if len(skills) != len(labels) {
		t.Fatalf("canonical skills = %d, want %d", len(skills), len(labels))
	}
	for i, skill := range skills {
		if strings.HasPrefix(string(skill), "sdd-") {
			t.Errorf("retired skill %q remains in canonical picker", skill)
		}
		if got := skillLabelFor(skill); got != labels[i] || !strings.Contains(RenderSkillPicker(skills, i, 0), styles.Cursor+"[x] "+labels[i]) {
			t.Errorf("canonical row %d for %q has label %q or focus mismatch", i, skill, got)
		}
	}
	view := RenderSkillPicker(skills, 0, 0)
	if !strings.Contains(view, "De revisión\n"+styles.Cursor+"[x] Judgment Day") || !strings.Contains(view, "De trabajo diario\n  [x] Diagramas del proyecto") || strings.Contains(view, "SDD Skills") {
		t.Fatalf("picker groups do not identify review and foundation skills: %q", view)
	}
	boundary := RenderSkillPicker(skills, 2, 9)
	if !strings.Contains(boundary, "De trabajo diario\n"+styles.Cursor+"[x] Diagramas del proyecto") {
		t.Fatalf("scrolled foundation boundary lost heading or cursor: %q", boundary)
	}
	for i, action := range SkillPickerOptions() {
		if !strings.Contains(RenderSkillPicker(skills, len(skills)+i, 0), styles.Cursor+action) {
			t.Errorf("cursor %d does not focus action %q", len(skills)+i, action)
		}
	}
	if view := RenderSkillPicker(skills, len(skills)+1, 7); !strings.Contains(view, styles.Cursor+"Volver") || strings.Contains(view, "SDD Init") || !strings.Contains(view, "Filas 16 a 16 de 16") {
		t.Fatal("small viewport did not follow Back with a scroll hint")
	}
}

func TestStepOfPreferencesHasAName(t *testing.T) {
	if got := StepLabel("preferences"); got != "Tus reglas y skills" {
		t.Errorf("StepLabel = %q", got)
	}
}
