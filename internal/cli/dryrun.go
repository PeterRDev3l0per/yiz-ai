package cli

import (
	"fmt"
	"strings"

	"github.com/PeterRDev3l0per/yiz-ai/internal/model"
	"github.com/PeterRDev3l0per/yiz-ai/internal/planner"
	"github.com/PeterRDev3l0per/yiz-ai/internal/system"
)

func RenderDryRun(result InstallResult) string {
	b := &strings.Builder{}

	_, _ = fmt.Fprintln(b, "yiz-ai: simulación (dry-run)")
	_, _ = fmt.Fprintln(b, "============================")
	_, _ = fmt.Fprintf(b, "Agentes: %s\n", joinAgentIDs(result.Resolved.Agents))
	_, _ = fmt.Fprintf(b, "Agentes no soportados: %s\n", joinAgentIDs(result.Resolved.UnsupportedAgents))
	_, _ = fmt.Fprintf(b, "Persona: %s\n", result.Selection.Persona)
	_, _ = fmt.Fprintf(b, "Paquete: %s\n", result.Selection.Preset)
	_, _ = fmt.Fprintf(b, "Orden de componentes: %s\n", joinComponentIDs(result.Resolved.OrderedComponents))
	_, _ = fmt.Fprintf(b, "Dependencias agregadas: %s\n", joinComponentIDs(result.Resolved.AddedDependencies))
	_, _ = fmt.Fprintf(b, "Decisión de plataforma: %s\n", formatPlatformDecision(result.Review.PlatformDecision))
	_, _ = fmt.Fprintf(b, "Pasos de preparación: %d\n", len(result.Plan.Prepare))
	_, _ = fmt.Fprintf(b, "Pasos de aplicación: %d\n", len(result.Plan.Apply))
	if containsAgent(result.Resolved.Agents, model.AgentOpenCode) {
		_, _ = fmt.Fprintf(b, "Intención de segundo plano de OpenCode: %s (política efectiva: %s)\n", result.Background.Intent, result.Background.Effective)
	}
	if containsAgent(result.Resolved.Agents, model.AgentOpenCode) && result.Background.Activation.Action != "" {
		if result.Background.Effective == model.OpenCodeBackgroundOn {
			_, _ = fmt.Fprintln(b, renderOpenCodeBackgroundRuntime(result.Background, result.BackgroundPolicyEnabled))
		}
		_, _ = fmt.Fprintln(b, renderOpenCodeBackgroundActivation(result.Background))
	}

	if len(result.Dependencies.Dependencies) > 0 {
		_, _ = fmt.Fprintln(b, "")
		_, _ = fmt.Fprintln(b, system.RenderDependencyReport(result.Dependencies))
	}

	return strings.TrimRight(b.String(), "\n")
}

func joinAgentIDs(values []model.AgentID) string {
	if len(values) == 0 {
		return "ninguno"
	}

	parts := make([]string, 0, len(values))
	for _, value := range values {
		parts = append(parts, string(value))
	}
	return strings.Join(parts, ",")
}

func joinComponentIDs(values []model.ComponentID) string {
	if len(values) == 0 {
		return "ninguno"
	}

	parts := make([]string, 0, len(values))
	for _, value := range values {
		parts = append(parts, string(value))
	}
	return strings.Join(parts, ",")
}

func formatPlatformDecision(decision planner.PlatformDecision) string {
	osName := decision.OS
	if strings.TrimSpace(osName) == "" {
		osName = "unknown"
	}

	distro := decision.LinuxDistro
	if strings.TrimSpace(distro) == "" {
		distro = "n/a"
	}

	manager := decision.PackageManager
	if strings.TrimSpace(manager) == "" {
		manager = "n/a"
	}

	status := "no soportado"
	if decision.Supported {
		status = "soportado"
	}

	return fmt.Sprintf("so=%s distro=%s gestor-de-paquetes=%s estado=%s", osName, distro, manager, status)
}
