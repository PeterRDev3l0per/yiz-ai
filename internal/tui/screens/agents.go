package screens

import (
	"strings"

	"github.com/PeterRDev3l0per/yiz-ai/internal/catalog"
	"github.com/PeterRDev3l0per/yiz-ai/internal/model"
	"github.com/PeterRDev3l0per/yiz-ai/internal/opencode"
	"github.com/PeterRDev3l0per/yiz-ai/internal/tui/styles"
)

func AgentOptions() []model.AgentID {
	agents := catalog.OfferedAgents()
	ids := make([]model.AgentID, 0, len(agents))
	for _, agent := range agents {
		ids = append(ids, agent.ID)
	}
	return ids
}

func RenderAgents(selected []model.AgentID, cursor int, runtimeMajor ...opencode.RuntimeMajor) string {
	var b strings.Builder

	b.WriteString(styles.TitleStyle.Render("Elige tus agentes"))
	b.WriteString("\n\n")
	b.WriteString(styles.HelpStyle.Render("Muévete con ↑↓, marca con espacio y continúa con enter."))
	b.WriteString("\n\n")

	selectedSet := make(map[model.AgentID]struct{}, len(selected))
	for _, agent := range selected {
		selectedSet[agent] = struct{}{}
	}

	agents := AgentOptions()
	for idx, agent := range agents {
		_, checked := selectedSet[agent]
		focused := idx == cursor
		label := agentLabel(agent)
		if agent == model.AgentOpenCode && len(runtimeMajor) > 0 && runtimeMajor[0] == opencode.RuntimeV2 {
			label = "OpenCode V2 (beta)"
		}
		b.WriteString(renderCheckbox(label, checked, focused))
	}

	b.WriteString("\n")
	if catalog.IsOfferedAgent(model.AgentOpenCode) {
		b.WriteString(styles.HelpStyle.Render("OpenCode V2 (beta): esta integración está a prueba."))
		b.WriteString("\n")
	}
	actions := []string{"Continuar", "Volver"}
	b.WriteString(renderOptions(actions, cursor-len(agents)))
	b.WriteString("\n")
	b.WriteString(styles.HelpStyle.Render("espacio marcar   enter confirmar   esc volver"))

	return b.String()
}
