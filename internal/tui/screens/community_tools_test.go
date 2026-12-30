package screens

import (
	"strings"
	"testing"

	"github.com/PeterRDev3l0per/yiz-ai/internal/components/communitytool"
	"github.com/PeterRDev3l0per/yiz-ai/internal/model"
)

func TestRenderCommunityToolsShowsCodeGraph(t *testing.T) {
	out := RenderCommunityTools([]model.CommunityToolID{model.CommunityToolCodeGraph}, 0, nil, false, nil)
	for _, want := range []string{"Herramientas extra", "[x] CodeGraph", "Ver repositorio: https://github.com/colbymchenry/codegraph", "Continuar", "Volver"} {
		if !strings.Contains(out, want) {
			t.Fatalf("RenderCommunityTools missing %q; output:\n%s", want, out)
		}
	}
}

func TestRenderCommunityToolsShowsStatusLoadingAndAgentState(t *testing.T) {
	loading := RenderCommunityTools(nil, 0, nil, true, nil)
	if !strings.Contains(loading, "Revisando qué ya tienes instalado") {
		t.Fatalf("loading output missing detection text:\n%s", loading)
	}

	status := communitytool.Status{
		Tool: model.CommunityToolCodeGraph,
		CLI:  communitytool.AvailabilityAvailable,
		Agents: []communitytool.AgentStatus{
			{Agent: model.AgentClaudeCode, Name: "Claude Code", Detected: true, Configured: true, Status: communitytool.AgentStatusConfigured, Path: "/tmp/.claude/mcp/codegraph.json"},
			{Agent: model.AgentOpenCode, Name: "OpenCode", Detected: true, Configured: false, Status: communitytool.AgentStatusMissing, Path: "/tmp/.config/opencode"},
		},
	}
	out := RenderCommunityTools(nil, 0, []communitytool.Status{status}, false, nil)
	for _, want := range []string{"Programa CodeGraph: disponible", "Agentes: 2 encontrados, 1 conectados, 1 por conectar", "Claude Code: conectado", "OpenCode: por conectar"} {
		if !strings.Contains(out, want) {
			t.Fatalf("status output missing %q; output:\n%s", want, out)
		}
	}
}

func TestRenderCommunityToolResultShowsPartialContextOnError(t *testing.T) {
	result := communitytool.Result{
		Tool: model.CommunityToolCodeGraph,
		StatusAfter: &communitytool.Status{
			Tool: model.CommunityToolCodeGraph,
			CLI:  communitytool.AvailabilityMissing,
			Agents: []communitytool.AgentStatus{
				{Agent: model.AgentOpenCode, Name: "OpenCode", Detected: true, Configured: false, Status: communitytool.AgentStatusMissing},
			},
		},
	}
	out := RenderCommunityToolResult([]communitytool.Result{result}, assertErr("validation failed"))
	for _, want := range []string{"No se pudieron instalar las herramientas", "validation failed", "CodeGraph: programa no está", "OpenCode: por conectar"} {
		if !strings.Contains(out, want) {
			t.Fatalf("result output missing %q; output:\n%s", want, out)
		}
	}
}

func TestCommunityToolScreensShowPendingSeparately(t *testing.T) {
	status := communitytool.Status{
		Tool: model.CommunityToolCodeGraph,
		CLI:  communitytool.AvailabilityAvailable,
		Agents: []communitytool.AgentStatus{

			{Agent: model.AgentCodex, Name: "Codex", Detected: true, Status: "pending"},
			{Agent: model.AgentClaudeCode, Name: "Claude Code", Detected: true, Configured: true, Status: communitytool.AgentStatusConfigured},
			{Agent: model.AgentOpenCode, Name: "OpenCode", Detected: true, Status: communitytool.AgentStatusMissing},
		},
	}
	for name, out := range map[string]string{
		"selection": RenderCommunityTools(nil, 0, []communitytool.Status{status}, false, nil),
		"result":    RenderCommunityToolResult([]communitytool.Result{{Tool: status.Tool, StatusAfter: &status}}, nil),
	} {
		t.Run(name, func(t *testing.T) {
			for _, want := range []string{"1 conectados, 1 por conectar, 1 pendientes", "Codex: pendiente", "Claude Code: conectado", "OpenCode: por conectar"} {
				if !strings.Contains(out, want) {
					t.Fatalf("missing %q; output:\n%s", want, out)
				}
			}
			if strings.Contains(out, "Pi: missing") || strings.Contains(out, "Pi: configured") {
				t.Fatalf("pending Pi mislabeled:\n%s", out)
			}
		})
	}
	out := RenderCommunityToolInstalling([]model.CommunityToolID{status.Tool}, "*", []communitytool.Status{status})
	if !strings.Contains(out, "1 conectadas, 1 por conectar, 1 pendientes") {
		t.Fatalf("installing counts omit pending:\n%s", out)
	}
}

type assertErr string

func (e assertErr) Error() string { return string(e) }
