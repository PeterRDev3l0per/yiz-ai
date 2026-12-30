package persona_test

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/PeterRDev3l0per/yiz-ai/internal/components/persona"
	"github.com/PeterRDev3l0per/yiz-ai/internal/model"
)

func TestResourcePlanOutputStylePaths(t *testing.T) {
	dir := t.TempDir()
	yiz := filepath.Join(dir, "yiz.md")
	neutral := filepath.Join(dir, "neutral.md")
	former := filepath.Join(dir, "gentleman.md")
	all := []string{yiz, neutral, former}

	mexicanaPaths := persona.OutputStylePaths{Write: yiz, Backup: all, Remove: []string{former}}
	neutralPaths := persona.OutputStylePaths{Write: neutral, Backup: all, Remove: []string{yiz, former}}

	tests := []struct {
		name    string
		persona model.PersonaID
		want    persona.OutputStylePaths
	}{
		{"mexicana keeps neutral and removes the former file", model.PersonaMexicana, mexicanaPaths},
		{"the former name resolves to mexicana", model.PersonaGentleman, mexicanaPaths},
		{"neutral removes the Mexican style and the former file", model.PersonaNeutral, neutralPaths},
		{"the legacy neutral alias resolves to neutral", model.PersonaGentlemanNeutralArtifacts, neutralPaths},
		{"custom manages no output styles", model.PersonaCustom, persona.OutputStylePaths{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := persona.ResourcePlanFor(tt.persona).OutputStylePaths(dir)
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("ResourcePlanFor(%q).OutputStylePaths() = %#v, want %#v", tt.persona, got, tt.want)
			}
		})
	}
}
