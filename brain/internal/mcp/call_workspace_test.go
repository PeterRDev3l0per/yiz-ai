package mcp

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	mcppkg "github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

func callServer(t *testing.T, srv *server.MCPServer, tool string, args map[string]any) (string, bool) {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": tool, "arguments": args}})
	if err != nil {
		t.Fatal(err)
	}
	response, ok := srv.HandleMessage(context.Background(), raw).(mcppkg.JSONRPCResponse)
	if !ok {
		t.Fatalf("%s: no answer", tool)
	}
	var result mcppkg.CallToolResult
	switch value := response.Result.(type) {
	case *mcppkg.CallToolResult:
		result = *value
	case mcppkg.CallToolResult:
		result = value
	default:
		t.Fatalf("%s: result %T", tool, value)
	}
	return callResultText(t, &result), result.IsError
}

func newFolder(t *testing.T, name string) string {
	t.Helper()
	folder := filepath.Join(t.TempDir(), name)
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	return folder
}

// Antigravity starts one server for every project, in the folder of the app or
// in the one it was opened from. The owner's first save in a new project was
// refused on Windows, and on Linux it would have gone to another project.
func TestSaveBelongsToTheFolderOfTheCall(t *testing.T) {
	for name, save := range map[string]struct {
		tool string
		args map[string]any
	}{
		"folder":             {"mem_save", map[string]any{"title": "A trial", "content": "What: a trial"}},
		"folder and project": {"mem_save", map[string]any{"title": "A trial", "content": "What: a trial", "project": "trial"}},
		"summary":            {"mem_session_summary", map[string]any{"content": "## Goal\nA trial"}},
		"passive":            {"mem_capture_passive", map[string]any{"content": "## Key Learnings:\n\n1. The trial keeps its own memories apart from the rest"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Chdir(newFolder(t, "antigravity"))
			s := newMCPTestStore(t)
			srv := NewServerWithConfig(s, MCPConfig{RequireWorkspace: true}, nil)
			folder := newFolder(t, "trial")

			save.args["directory"] = folder
			if text, failed := callServer(t, srv, save.tool, save.args); failed {
				t.Fatalf("save refused: %s", text)
			}
			saved, err := s.RecentObservations("trial", "", 5)
			if err != nil || len(saved) != 1 {
				t.Fatalf("memories of trial = %d, %v; want 1", len(saved), err)
			}
			session, err := s.GetSession(saved[0].SessionID)
			if err != nil || session.Directory != folder {
				t.Fatalf("session = %+v, %v; want the folder %s", session, err, folder)
			}
			if other, _ := s.RecentObservations("antigravity", "", 5); len(other) != 0 {
				t.Fatalf("the project of the server got %d memories", len(other))
			}
		})
	}
}

func TestSaveInAFolderKeepsTheRulesOfProjects(t *testing.T) {
	t.Chdir(newFolder(t, "antigravity"))
	s := newMCPTestStore(t)
	srv := NewServerWithConfig(s, MCPConfig{}, nil)
	args := map[string]any{"title": "A trial", "content": "What: a trial", "directory": newFolder(t, "trial"), "project": "invented"}
	if text, failed := callServer(t, srv, "mem_save", args); !failed || !strings.Contains(text, "unknown_project") || !strings.Contains(text, "directory") {
		t.Fatalf("an invented project was accepted: %s", text)
	}
	args["directory"], args["project"] = "trial", "trial"
	if text, failed := callServer(t, srv, "mem_save", args); !failed || !strings.Contains(text, "absolute") {
		t.Fatalf("a relative folder was accepted: %s", text)
	}
	// A server that does know its folder still uses it.
	if text, failed := callServer(t, srv, "mem_save", map[string]any{"title": "Own", "content": "What: own"}); failed {
		t.Fatalf("a save without a folder was refused: %s", text)
	}
	if own, _ := s.RecentObservations("antigravity", "", 5); len(own) != 1 {
		t.Fatalf("memories of the server's project = %d, want 1", len(own))
	}
}

func TestServerWithoutWorkspaceNeverGuesses(t *testing.T) {
	t.Chdir(newFolder(t, "antigravity"))
	s := newMCPTestStore(t)
	if err := s.CreateSession("known", "trial", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	srv := NewServerWithConfig(s, MCPConfig{RequireWorkspace: true}, nil)
	calls := map[string]map[string]any{
		"mem_save":            {"title": "A trial", "content": "What: a trial"},
		"mem_save_prompt":     {"content": "hello", "project": "trial"},
		"mem_session_summary": {"content": "## Goal\nA trial"},
		"mem_capture_passive": {"content": "## Key Learnings:\n\n1. One long enough learning"},
		"mem_session_start":   {"id": "one"},
		"mem_current_project": {},
		"mem_context":         {},
		"mem_search":          {"query": "trial"},
		"mem_search_prompts":  {"query": "trial"},
		"mem_review":          {"action": "list"},
		"mem_doctor":          {},
	}
	// A reader ignores the folder, so it cannot stand for the project.
	calls["mem_context"]["directory"] = newFolder(t, "trial")
	for tool := range projectTools {
		text, failed := callServer(t, srv, tool, calls[tool])
		if !failed || !strings.Contains(text, "workspace_required") || !strings.Contains(text, "directory") {
			t.Errorf("%s without a folder answered: %s", tool, text)
		}
	}
	for tool, args := range map[string]map[string]any{
		"mem_current_project": {"directory": newFolder(t, "trial")},
		"mem_context":         {"project": "trial"},
		"mem_search":          {"query": "trial", "all_projects": true},
		"mem_save":            {"title": "A trial", "content": "What: a trial", "project": "trial"},
	} {
		if text, failed := callServer(t, srv, tool, args); failed {
			t.Errorf("%s with its project was refused: %s", tool, text)
		}
	}
}
