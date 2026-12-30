package cli

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/PeterRDev3l0per/yiz-ai/internal/components/preferences"
	"github.com/PeterRDev3l0per/yiz-ai/internal/model"
	"github.com/PeterRDev3l0per/yiz-ai/internal/pipeline"
	"github.com/PeterRDev3l0per/yiz-ai/internal/state"
	"github.com/PeterRDev3l0per/yiz-ai/internal/system"
)

func preferencesHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	oldHome, oldRun, oldLook := osUserHomeDir, runCommand, cmdLookPath
	t.Cleanup(func() { osUserHomeDir, runCommand, cmdLookPath = oldHome, oldRun, oldLook })
	osUserHomeDir = func() (string, error) { return home, nil }
	runCommand = func(string, ...string) error { return nil }
	cmdLookPath = missingBinaryLookPath
	for name, text := range map[string]string{
		"reglas/evidencia.md":           "Mide antes de afirmar.\n",
		"skills/vault/SKILL.md":         "mi cuaderno",
		"skills/skill-creator/SKILL.md": "la mía",
		"skills/_shared/entrega.md":     "entrega",
		"archivo/viejo/nota.md":         "nota",
	} {
		path := filepath.Join(home, "yiz", name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return home
}

func installedTargetFor(home string, agent model.AgentID) preferences.Target {
	return preferences.Targets(home, resolveAdapters([]model.AgentID{agent}))[0]
}

func folderContent(t *testing.T, root string) string {
	t.Helper()
	var all strings.Builder
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		all.WriteString(path + "\n")
		if entry.Type().IsRegular() {
			data, err := os.ReadFile(path)
			all.Write(data)
			return err
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return all.String()
}

func TestSyncConnectsPreferencesOnce(t *testing.T) {
	for _, agent := range []model.AgentID{model.AgentClaudeCode, model.AgentOpenCode, model.AgentGeminiCLI, model.AgentCodex} {
		t.Run(string(agent), func(t *testing.T) {
			home := preferencesHome(t)
			owner := folderContent(t, filepath.Join(home, "yiz"))
			target := installedTargetFor(home, agent)
			for i, persona := range []model.PersonaID{model.PersonaMexicana, model.PersonaMexicana, model.PersonaNeutral, model.PersonaNeutral} {
				selection := model.Selection{Agents: []model.AgentID{agent}, Components: []model.ComponentID{model.ComponentPersona, model.ComponentSkills}, Skills: []model.SkillID{model.SkillCreator, model.SkillGoTesting}, Persona: persona}
				result, err := RunSyncWithSelection(home, selection)
				if err != nil {
					t.Fatal(err)
				}
				link := filepath.Join(target.Skills, "vault")
				if listed := slices.Contains(result.ChangedFiles, link); listed != (i == 0) {
					t.Errorf("sync %d: link listed = %v", i, listed)
				}
				if i%2 == 1 && len(result.ChangedFiles) != 0 {
					t.Errorf("sync %d repeated the same choice and changed %v", i, result.ChangedFiles)
				}
				prompt := readString(t, target.Prompt)
				if strings.Count(prompt, "<!-- yiz-ai:preferences -->") != 1 {
					t.Errorf("sync %d: the section must appear once:\n%.300s", i, prompt)
				}
				if _, err := os.Stat(filepath.Join(link, "SKILL.md")); err != nil {
					t.Error(err)
				}
			}
			if got := folderContent(t, filepath.Join(home, "yiz")); got != owner {
				t.Error("the owner's folder changed")
			}

			if err := os.Rename(filepath.Join(home, "yiz"), filepath.Join(home, "lost")); err != nil {
				t.Fatal(err)
			}
			result, err := RunSyncWithSelection(home, model.Selection{Agents: []model.AgentID{agent}, Components: []model.ComponentID{model.ComponentPersona}, Persona: model.PersonaMexicana})
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(readString(t, target.Prompt), "<!-- yiz-ai:preferences -->") {
				t.Error("a missing folder must not disconnect the rules")
			}
			if !strings.Contains(strings.Join(result.ManualActions, "\n"), "~/yiz") {
				t.Errorf("sync must say the folder is missing: %v", result.ManualActions)
			}
		})
	}
}

func TestInstallWithoutPreferencesLeavesNoTrace(t *testing.T) {
	home := preferencesHome(t)
	if err := os.RemoveAll(filepath.Join(home, "yiz")); err != nil {
		t.Fatal(err)
	}
	if _, err := RunInstall([]string{"--agent", "claude-code", "--component", "persona"}, system.DetectionResult{}); err != nil {
		t.Fatal(err)
	}
	if prompt := readString(t, installedTargetFor(home, model.AgentClaudeCode).Prompt); strings.Contains(prompt, "preferences") {
		t.Error("the section must not exist without the folder")
	}
	var out bytes.Buffer
	if err := RunPreferences(nil, &out); err != nil || !strings.Contains(out.String(), "yiz-ai preferencias iniciar") {
		t.Errorf("%v %s", err, out.String())
	}
	if checkPreferences(home) != nil {
		t.Error("doctor must not mention an optional folder")
	}
}

func TestInstallFailureDisconnectsPreferences(t *testing.T) {
	home := preferencesHome(t)
	owner := folderContent(t, filepath.Join(home, "yiz"))
	previous := installStagePlan
	t.Cleanup(func() { installStagePlan = previous })
	connected := false
	installStagePlan = func(rt *installRuntime) pipeline.StagePlan {
		plan := previous(rt)
		plan.Apply = append(plan.Apply, geminiTestStep{id: "test:fail", run: func() error {
			_, err := os.Readlink(filepath.Join(home, ".claude", "skills", "vault"))
			connected = err == nil
			return errors.New("boom")
		}})
		return plan
	}
	if _, err := RunInstall([]string{"--agent", "claude-code", "--component", "persona", "--component", "skills"}, system.DetectionResult{}); err == nil {
		t.Fatal("the install must fail")
	}
	if !connected {
		t.Fatal("the step did not run before the failure")
	}
	if _, err := os.Lstat(filepath.Join(home, ".claude", "skills", "vault")); !os.IsNotExist(err) {
		t.Errorf("the link survived the rollback: %v", err)
	}
	if got := folderContent(t, filepath.Join(home, "yiz")); got != owner {
		t.Error("the owner's folder changed")
	}
}

func TestPreferencesCommandAndDoctor(t *testing.T) {
	home := preferencesHome(t)
	if err := state.Write(home, state.InstallState{InstalledAgents: []string{"claude-code"}, SelectionConfigured: true}); err != nil {
		t.Fatal(err)
	}
	show := func(args ...string) string {
		t.Helper()
		var out bytes.Buffer
		if err := RunPreferences(args, &out); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	before := show()
	for _, want := range []string{"evidencia.md", "0.1 KB", "skill-creator (en lugar de la de yiz-ai)", "vault", "yiz-ai sync", "yiz-ai preferencias iniciar"} {
		if !strings.Contains(before, want) {
			t.Errorf("missing %q in:\n%s", want, before)
		}
	}
	if result := checkPreferences(home); result == nil || result.Status != CheckStatusWarn || result.Remedy == nil {
		t.Errorf("doctor = %+v", result)
	}
	if !strings.Contains(show("iniciar"), "~/yiz") {
		t.Error("iniciar must say where the folder is")
	}
	if err := RunPreferences([]string{"otra"}, &bytes.Buffer{}); err == nil {
		t.Error("an unknown action must fail")
	}
}
