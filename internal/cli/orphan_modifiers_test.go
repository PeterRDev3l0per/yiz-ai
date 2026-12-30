package cli

import (
	"os"
	"slices"
	"testing"

	"github.com/PeterRDev3l0per/yiz-ai/internal/model"
	"github.com/PeterRDev3l0per/yiz-ai/internal/system"
)

func TestRunInstallRejectsOrphanModifiers(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"persona", []string{"--persona", "neutral"}, "--persona requiere el componente persona en el plan de instalación; vuelve a ejecutar yiz-ai install agregando --component persona a tu lista de componentes, o quita --persona"},
		{"skill", []string{"--skill", "go-testing"}, "--skill/--skills requiere el componente skills en el plan de instalación; vuelve a ejecutar yiz-ai install agregando --component skills a tu lista de componentes, o quita --skill/--skills"},
		{"skills", []string{"--skills", "go-testing"}, "--skill/--skills requiere el componente skills en el plan de instalación; vuelve a ejecutar yiz-ai install agregando --component skills a tu lista de componentes, o quita --skill/--skills"},
	} {
		for _, dryRun := range []bool{true, false} {
			name := tc.name + "/real"
			if dryRun {
				name = tc.name + "/dry-run"
			}
			t.Run(name, func(t *testing.T) {
				home := t.TempDir()
				previous := osUserHomeDir
				osUserHomeDir = func() (string, error) { return home, nil }
				t.Cleanup(func() { osUserHomeDir = previous })
				args := append([]string{"--agent", "claude-code", "--component", "theme"}, tc.args...)
				if dryRun {
					args = append(args, "--dry-run")
				}
				_, err := RunInstall(args, system.DetectionResult{})
				if err == nil || err.Error() != tc.want {
					t.Fatalf("RunInstall() error = %v, want %q", err, tc.want)
				}
				entries, err := os.ReadDir(home)
				if err != nil {
					t.Fatal(err)
				}
				if len(entries) != 0 {
					t.Fatalf("rejected install wrote home entries: %v", entries)
				}
			})
		}
	}
}

func TestRunInstallModifierConsumersAndDefaults(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want []model.ComponentID
	}{
		{"implicit persona with theme", []string{"--component", "theme"}, []model.ComponentID{model.ComponentTheme}},
		{"custom persona opt-out", []string{"--component", "theme", "--persona", "custom"}, []model.ComponentID{model.ComponentTheme}},
		{"explicit persona consumer", []string{"--component", "persona", "--persona", "neutral"}, []model.ComponentID{model.ComponentPersona}},
		{"explicit skill consumer", []string{"--component", "skills", "--skill", "go-testing"}, []model.ComponentID{model.ComponentSkills}},
		{"explicit skills alias consumer", []string{"--components", "skills", "--skills", "go-testing"}, []model.ComponentID{model.ComponentSkills}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			previous := osUserHomeDir
			osUserHomeDir = func() (string, error) { return home, nil }
			t.Cleanup(func() { osUserHomeDir = previous })
			args := append([]string{"--agent", "claude-code", "--dry-run"}, tc.args...)
			result, err := RunInstall(args, system.DetectionResult{})
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(result.Resolved.OrderedComponents, tc.want) {
				t.Fatalf("components = %v, want %v", result.Resolved.OrderedComponents, tc.want)
			}
			if len(result.Execution.Apply.Steps) != 0 {
				t.Fatal("dry-run executed install")
			}
		})
	}
}
