package screens

import (
	"strings"

	"github.com/PeterRDev3l0per/yiz-ai/internal/catalog"
	"github.com/PeterRDev3l0per/yiz-ai/internal/model"
)

func componentLabel(id model.ComponentID) string {
	for _, component := range catalog.MVPComponents() {
		if component.ID == id {
			return component.Name
		}
	}
	return string(id)
}

func agentLabel(id model.AgentID) string {
	for _, agent := range catalog.AllAgents() {
		if agent.ID == id {
			return agent.Name
		}
	}
	return string(id)
}

func agentLabels(ids []model.AgentID) string {
	if len(ids) == 0 {
		return "ninguno"
	}
	names := make([]string, 0, len(ids))
	for _, id := range ids {
		names = append(names, agentLabel(id))
	}
	return strings.Join(names, ", ")
}

var stepLabels = map[string]string{
	"prepare:system-check":                            "Revisar el equipo",
	"prepare:check-dependencies":                      "Revisar dependencias",
	"prepare:backup-snapshot":                         "Guardar respaldo",
	"prepare:opencode-settings-validation":            "Revisar la configuración de OpenCode",
	"prepare:opencode-plugin-dependency":              "Revisar los complementos de OpenCode",
	"apply:rollback-restore":                          "Dejar listo el regreso al respaldo",
	"component:compatibility-skills-refresh":          "Actualizar skills compartidas",
	"opencode:background-activation":                  "Activar agentes en segundo plano de OpenCode",
	"agent-guidance:" + string(model.AgentClaudeCode): "Instrucciones de Claude Code",
	"agent:antigravity-rules":                         "Reglas de Antigravity",
	"preferences":                                     "Tus reglas y skills",
}

// StepLabel turns an installation step ID into the text shown on screen. An
// unknown ID is shown as it is.
func StepLabel(id string) string {
	if label, ok := stepLabels[id]; ok {
		return label
	}
	for _, kind := range []struct{ prefix, label string }{
		{"agent:native:", "Agentes de apoyo de "},
		{"agent:managed-opencode-plugins:", "Complementos de "},
		{"agent:", ""},
		{"agent-guidance:", "Instrucciones de "},
	} {
		if rest, ok := strings.CutPrefix(id, kind.prefix); ok {
			return kind.label + agentLabel(model.AgentID(rest))
		}
	}
	if rest, ok := strings.CutPrefix(id, "component:"); ok {
		return componentLabel(model.ComponentID(rest))
	}
	if rest, ok := strings.CutPrefix(id, "community-tool:"); ok {
		return rest
	}
	return id
}
