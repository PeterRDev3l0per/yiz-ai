package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/PeterRDev3l0per/yiz-ai/internal/components/preferences"
	"github.com/PeterRDev3l0per/yiz-ai/internal/doctor"
	"github.com/PeterRDev3l0per/yiz-ai/internal/model"
	"github.com/PeterRDev3l0per/yiz-ai/internal/pipeline"
	"github.com/PeterRDev3l0per/yiz-ai/internal/state"
)

const preferencesUsage = "uso: yiz-ai preferencias [iniciar]"

// preferencesStep connects the owner's ~/yiz folder. It runs after every
// other writer, so nothing rewrites what it leaves.
type preferencesStep struct {
	id, homeDir string
	targets     []preferences.Target
	rememberErr error
	state       *runtimeState
	// changed receives what was written; links go apart because the file
	// comparison of sync cannot read a link to a folder.
	changed, links *[]string
	connection     *preferences.Connection
}

func preferencesSteps(id, homeDir string, scope InstallScope, agentIDs []model.AgentID, state *runtimeState, changed, links *[]string) []pipeline.Step {
	if scope != ScopeGlobal {
		return nil
	}
	targets := preferences.Targets(homeDir, resolveAdapters(agentIDs))
	err := preferences.Remember(targets) // Before any other step writes.
	return []pipeline.Step{&preferencesStep{id: id, homeDir: homeDir, targets: targets, rememberErr: err, state: state, changed: changed, links: links}}
}

func (s *preferencesStep) ID() string { return s.id }

func (s *preferencesStep) Run() error {
	if s.rememberErr != nil {
		return fmt.Errorf("leer tus preferencias conectadas: %w", s.rememberErr)
	}
	connection, err := preferences.Connect(s.homeDir, s.targets)
	if err != nil {
		return fmt.Errorf("conectar tus preferencias: %w", err)
	}
	s.connection = connection
	if s.state != nil {
		for _, problem := range connection.Problems {
			s.state.nativeAgentActions = append(s.state.nativeAgentActions, problem.String())
		}
	}
	for _, path := range connection.Files {
		if slices.ContainsFunc(s.targets, func(target preferences.Target) bool { return target.Prompt == path }) {
			appendTo(s.changed, path)
		} else {
			appendTo(s.links, path)
		}
	}
	return nil
}

func (s *preferencesStep) Rollback() error {
	if s.connection == nil {
		return nil
	}
	return s.connection.Undo()
}

// ownersFolderStep stops an install or sync before its first write when a link
// would lead it into the owner's files.
type ownersFolderStep struct {
	id, homeDir string
	agents      []model.AgentID
	paths       []string
}

func ownersFolderSteps(homeDir string, agentIDs []model.AgentID, paths []string) []pipeline.Step {
	if _, err := os.Lstat(preferences.Dir(homeDir)); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return []pipeline.Step{ownersFolderStep{id: "prepare:owners-folder", homeDir: homeDir, agents: agentIDs, paths: paths}}
}

func (s ownersFolderStep) ID() string { return s.id }

func (s ownersFolderStep) Run() error {
	guard, err := preferences.NewGuard(s.homeDir)
	if err != nil {
		return fmt.Errorf("revisar tu carpeta ~/yiz: %w", err)
	}
	paths := slices.Clone(s.paths)
	for _, target := range preferences.Targets(s.homeDir, resolveAdapters(s.agents)) {
		paths = append(paths, target.Paths()...)
	}
	return guard.Verify(paths)
}

// reportKeptSkills tells the owner which of their skills stayed in place of the
// one that yiz-ai ships. When ~/yiz has it too, preferencesStep reports it.
func (s *runtimeState) reportKeptSkills(homeDir string, kept []string) {
	if s == nil {
		return
	}
	for _, path := range kept {
		dir := filepath.Dir(path)
		name := filepath.Base(dir)
		if _, err := os.Stat(filepath.Join(preferences.Dir(homeDir), "skills", name)); err == nil {
			continue
		}
		problem := preferences.Problem{What: "Conservé tu skill «" + name + "», que se llama igual que una de yiz-ai", Fix: "Si prefieres la de yiz-ai, cambia el nombre de " + dir + " y ejecuta: yiz-ai sync"}
		s.nativeAgentActions = append(s.nativeAgentActions, problem.String())
	}
}

func appendTo(list *[]string, path string) {
	if list != nil {
		*list = append(*list, path)
	}
}

func installedPreferenceTargets(home string) []preferences.Target {
	installed, _ := state.Read(home)
	ids := make([]model.AgentID, 0, len(installed.InstalledAgents))
	for _, id := range installed.InstalledAgents {
		ids = append(ids, model.AgentID(id))
	}
	return preferences.Targets(home, resolveAdapters(ids))
}

// RunPreferences lists the owner's rules and skills, or creates their folder.
func RunPreferences(args []string, stdout io.Writer) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	switch {
	case len(args) == 0:
	case len(args) == 1 && args[0] == "iniciar":
		if err := preferences.Init(home); err != nil {
			return err
		}
		_, err := fmt.Fprint(stdout, "Tu carpeta está lista: ~/yiz\n  reglas/   un archivo .md por regla\n  skills/   una carpeta por skill\n  archivo/  lo que ya no usas; nunca se carga\n\nCuando agregues algo, conéctalo con: yiz-ai sync\n")
		return err
	default:
		return errors.New(preferencesUsage)
	}

	var out strings.Builder
	rules, rulesErr := preferences.Rules(home)
	own, _, skillsErr := preferences.Skills(home)
	problems := preferences.Check(home, installedPreferenceTargets(home))
	if os.IsNotExist(rulesErr) && os.IsNotExist(skillsErr) && len(problems) == 0 {
		_, err := fmt.Fprintln(stdout, "Todavía no tienes carpeta de preferencias. Para crearla: yiz-ai preferencias iniciar")
		return err
	}
	var total int64
	for _, rule := range rules {
		total += rule.Size
	}
	fmt.Fprintf(&out, "Tus preferencias viven en ~/yiz\n\nReglas: %d (%s en cada sesión)\n", len(rules), kilobytes(total))
	for _, rule := range rules {
		fmt.Fprintf(&out, "  %8s  %s\n", kilobytes(rule.Size), rule.Name)
	}
	fmt.Fprintf(&out, "\nSkills: %d\n", len(own))
	for _, skill := range own {
		note := ""
		if skill.Core {
			note = " (en lugar de la de yiz-ai)"
		}
		fmt.Fprintf(&out, "  %s%s\n", skill.Name, note)
	}
	if len(problems) == 0 {
		fmt.Fprint(&out, "\nTodo está conectado.\n")
	} else {
		fmt.Fprintf(&out, "\nPor corregir: %d\n", len(problems))
		for _, problem := range problems {
			fmt.Fprintf(&out, "  - %s.\n    %s\n", problem.What, problem.Fix)
		}
	}
	_, err = io.WriteString(stdout, out.String())
	return err
}

func kilobytes(size int64) string {
	if size < 100 {
		return "0.1 KB" // Never show a rule as if it weighed nothing.
	}
	return fmt.Sprintf("%.1f KB", float64(size)/1000)
}

// checkPreferences returns nil when the owner keeps no preferences folder.
func checkPreferences(home string) *CheckResult {
	problems := preferences.Check(home, installedPreferenceTargets(home))
	if len(problems) > 0 {
		result := CheckResult{Name: doctor.CheckPreferences, Status: CheckStatusWarn, Detail: problems[0].What}
		fix := problems[0].Fix
		if others := len(problems) - 1; others > 0 {
			result.Detail += fmt.Sprintf(" (y %d más)", others)
			fix += ". Para ver todo: yiz-ai preferencias"
		}
		result.Remedy = doctor.NewRemedy(doctor.RemedyReviewPreferences, fix)
		return &result
	}
	if _, err := os.Stat(preferences.Dir(home)); err != nil {
		return nil
	}
	rules, _ := preferences.Rules(home)
	own, _, _ := preferences.Skills(home)
	detail := fmt.Sprintf("tus preferencias están conectadas: %d reglas y %d skills", len(rules), len(own))
	own = slices.DeleteFunc(own, func(skill preferences.Skill) bool { return !skill.Core })
	for i, skill := range own {
		if i == 0 {
			detail += "; usas tu versión de: " + skill.Name
		} else {
			detail += ", " + skill.Name
		}
	}
	return &CheckResult{Name: doctor.CheckPreferences, Status: CheckStatusPass, Detail: detail}
}
