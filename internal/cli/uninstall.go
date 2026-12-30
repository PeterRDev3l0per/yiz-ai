package cli

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/PeterRDev3l0per/yiz-ai/internal/catalog"
	componentuninstall "github.com/PeterRDev3l0per/yiz-ai/internal/components/uninstall"
	"github.com/PeterRDev3l0per/yiz-ai/internal/model"
)

type UninstallFlags struct {
	Agents     []string
	Components []string
	All        bool
	Yes        bool
}

func ParseUninstallFlags(args []string) (UninstallFlags, error) {
	var opts UninstallFlags

	fs := flag.NewFlagSet("uninstall", flag.ContinueOnError)
	registerListFlag(fs, "agent", &opts.Agents)
	registerListFlag(fs, "agents", &opts.Agents)
	registerListFlag(fs, "component", &opts.Components)
	registerListFlag(fs, "components", &opts.Components)
	fs.BoolVar(&opts.All, "all", false, "quita la configuración administrada de todos los agentes soportados")
	fs.BoolVar(&opts.Yes, "yes", false, "no pide confirmación")
	fs.BoolVar(&opts.Yes, "y", false, "no pide confirmación")

	if err := parseCommandFlags(fs, args); err != nil {
		return UninstallFlags{}, err
	}
	if fs.NArg() > 0 {
		return UninstallFlags{}, fmt.Errorf("argumento de uninstall no esperado %q", fs.Arg(0))
	}
	if opts.All && (len(opts.Agents) > 0 || len(opts.Components) > 0) {
		return UninstallFlags{}, fmt.Errorf("--all no se puede combinar con --agent/--agents ni con --component/--components")
	}
	if !opts.All && len(opts.Agents) == 0 {
		return UninstallFlags{}, fmt.Errorf("la desinstalación parcial requiere al menos un --agent/--agents, o usa --all")
	}

	return opts, nil
}

func RunUninstall(args []string, stdout io.Writer) (componentuninstall.Result, error) {
	return runUninstallWithInput(args, stdout, os.Stdin)
}

func RunUninstallWithSelection(homeDir, workspaceDir string, agentIDs []model.AgentID, componentIDs []model.ComponentID) (componentuninstall.Result, error) {
	agents := make([]string, 0, len(agentIDs))
	for _, agentID := range agentIDs {
		agents = append(agents, string(agentID))
	}
	components := make([]string, 0, len(componentIDs))
	for _, componentID := range componentIDs {
		components = append(components, string(componentID))
	}
	return componentuninstall.PartialUninstall(homeDir, workspaceDir, AppVersion, agents, components)
}

func RunUninstallWithSelectionAndBrainScope(homeDir, workspaceDir string, agentIDs []model.AgentID, componentIDs []model.ComponentID, brainScope model.BrainUninstallScope) (componentuninstall.Result, error) {
	agents := make([]string, 0, len(agentIDs))
	for _, agentID := range agentIDs {
		agents = append(agents, string(agentID))
	}
	components := make([]string, 0, len(componentIDs))
	for _, componentID := range componentIDs {
		components = append(components, string(componentID))
	}
	return componentuninstall.PartialUninstallWithBrainScopeSelection(homeDir, workspaceDir, AppVersion, agents, components, brainScope)
}

func RenderUninstallReport(result componentuninstall.Result) string {
	var b strings.Builder

	// The header states what actually happened. A batch that failed for one
	// agent still commits the agents that succeeded (see Result.FailedAgents),
	// so "complete" would be a lie the user reads before the failure detail
	// printed further down under manual cleanup.
	if len(result.FailedAgents) > 0 {
		_, _ = fmt.Fprintf(&b, "Desinstalación completada en parte: falló %s\n", strings.Join(agentLabels(result.FailedAgents), ", "))
	} else {
		_, _ = fmt.Fprintln(&b, "Desinstalación completada")
	}
	if result.Manifest.ID != "" {
		_, _ = fmt.Fprintf(&b, "Respaldo: %s (%s)\n", result.Manifest.ID, result.Manifest.DisplayLabel())
		_, _ = fmt.Fprintf(&b, "Ruta del respaldo: %s\n", result.BackupPath)
	}
	_, _ = fmt.Fprintf(&b, "Archivos modificados: %d\n", len(result.ChangedFiles))
	_, _ = fmt.Fprintf(&b, "Archivos eliminados: %d\n", len(result.RemovedFiles))
	_, _ = fmt.Fprintf(&b, "Carpetas eliminadas: %d\n", len(result.RemovedDirectories))
	if len(result.AgentsRemovedFromState) > 0 {
		_, _ = fmt.Fprintf(&b, "state.json actualizado: se quitó %s\n", strings.Join(agentLabels(result.AgentsRemovedFromState), ", "))
	}
	appendPathSection(&b, "Archivos reescritos", result.ChangedFiles)
	appendPathSection(&b, "Archivos borrados", result.RemovedFiles)
	appendPathSection(&b, "Carpetas borradas", result.RemovedDirectories)
	appendPathSection(&b, "Falta limpieza manual", result.ManualActions)

	return strings.TrimRight(b.String(), "\n")
}

func runUninstallWithInput(args []string, stdout io.Writer, stdin io.Reader) (componentuninstall.Result, error) {
	flags, err := ParseUninstallFlags(args)
	if err != nil {
		// An explicit help request is answered here, where a writer exists;
		// ParseUninstallFlags owns none of its own.
		return componentuninstall.Result{}, writeHelpRequest(err, stdout)
	}

	homeDir, err := osUserHomeDir()
	if err != nil {
		return componentuninstall.Result{}, fmt.Errorf("resolve home directory: %w", err)
	}
	workspaceDir, err := os.Getwd()
	if err != nil {
		return componentuninstall.Result{}, fmt.Errorf("resolve workspace directory: %w", err)
	}

	if !flags.Yes {
		confirmed, err := promptUninstallConfirm(flags, stdout, stdin)
		if err != nil {
			return componentuninstall.Result{}, err
		}
		if !confirmed {
			_, _ = fmt.Fprintln(stdout, "desinstalación cancelada")
			return componentuninstall.Result{}, nil
		}
	}

	if flags.All {
		return componentuninstall.CompleteUninstall(homeDir, workspaceDir, AppVersion)
	}
	return componentuninstall.PartialUninstall(homeDir, workspaceDir, AppVersion, flags.Agents, flags.Components)
}

func promptUninstallConfirm(flags UninstallFlags, stdout io.Writer, stdin io.Reader) (bool, error) {
	if flags.All {
		_, _ = fmt.Fprintln(stdout, "Se quitará la configuración administrada por yiz-ai de todos los agentes soportados.")
	} else {
		_, _ = fmt.Fprintf(stdout, "Se quitará la configuración administrada por yiz-ai de: %s\n", strings.Join(agentLabelsFromStrings(flags.Agents), ", "))
	}
	if len(flags.Components) > 0 {
		_, _ = fmt.Fprintf(stdout, "Componentes: %s\n", strings.Join(flags.Components, ", "))
	} else {
		_, _ = fmt.Fprintln(stdout, "Componentes: todos los administrados que se pueden desinstalar")
	}
	_, _ = fmt.Fprintln(stdout, "Antes de modificar cualquier archivo se crea un respaldo.")
	_, _ = fmt.Fprint(stdout, "Escribe 'yes' para confirmar: ")

	scanner := bufio.NewScanner(stdin)
	if !scanner.Scan() {
		if err := scanner.Err(); err != nil {
			return false, fmt.Errorf("no se pudo leer la confirmación: %w", err)
		}
		return false, fmt.Errorf("no se recibió confirmación (usa --yes para omitirla)")
	}
	return strings.EqualFold(strings.TrimSpace(scanner.Text()), "yes"), nil
}

func appendPathSection(b *strings.Builder, title string, paths []string) {
	if len(paths) == 0 {
		return
	}

	sorted := append([]string(nil), paths...)
	sort.Strings(sorted)
	cwd, cwdErr := os.Getwd()
	_, _ = fmt.Fprintf(b, "\n%s:\n", title)
	for _, path := range sorted {
		rel := path
		if cwdErr == nil {
			if r, relErr := filepath.Rel(cwd, path); relErr == nil && !strings.HasPrefix(r, "..") {
				rel = r
			}
		}
		_, _ = fmt.Fprintf(b, "  - %s\n", rel)
	}
}

func agentLabels(agentIDs []model.AgentID) []string {
	labels := make([]string, 0, len(agentIDs))
	for _, agentID := range agentIDs {
		labels = append(labels, agentLabel(agentID))
	}
	return labels
}

func agentLabelsFromStrings(agentIDs []string) []string {
	labels := make([]string, 0, len(agentIDs))
	for _, agentID := range agentIDs {
		labels = append(labels, agentLabel(model.AgentID(agentID)))
	}
	return labels
}

func agentLabel(agentID model.AgentID) string {
	for _, agent := range catalog.AllAgents() {
		if agent.ID == agentID {
			return agent.Name
		}
	}
	return string(agentID)
}
