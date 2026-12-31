package mcp

import (
	"context"
	"errors"
	"maps"
	"os"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	projectpkg "github.com/PeterRDev3l0per/yiz-ai/brain/internal/project"
	"github.com/PeterRDev3l0per/yiz-ai/brain/internal/store"
)

const workspaceDescription = "Absolute path of the open workspace, when the server starts elsewhere. Names the project of a first save; an explicit session_id keeps its own project."

func withWorkspaceArguments() mcp.ToolOption {
	directory := mcp.WithString("directory", mcp.Description(workspaceDescription))
	alias := mcp.WithString("cwd", mcp.Description("Alias for directory; directory takes precedence."))
	return func(tool *mcp.Tool) {
		directory(tool)
		alias(tool)
	}
}

// inWorkspace gives a write that names its folder the session of that folder,
// so the project no longer depends on where the server started.
func inWorkspace(s *store.Store, cfg MCPConfig, next server.ToolHandlerFunc) server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args := req.GetArguments()
		directory, err := promptWorkspaceDirectory(args)
		if err != nil {
			return mcp.NewToolResultError("Invalid workspace directory: " + err.Error()), nil
		}
		if directory == "" || filled(args, "session_id") {
			return next(ctx, req)
		}
		if _, ok := projectpkg.ProcessOverride(cfg.DefaultProject); ok {
			return next(ctx, req)
		}
		found, err := resolveWriteProjectAtDirectory(s, directory)
		if errors.Is(err, projectpkg.ErrAmbiguousProject) {
			return errorWithMeta("ambiguous_workspace", "The directory holds several projects. Ask the user which one, and retry with directory set to the folder of that project.", found.AvailableProjects), nil
		} else if err != nil {
			return mcp.NewToolResultError("Cannot determine the project of the directory: " + err.Error()), nil
		}
		project, _ := store.NormalizeProject(found.Project)
		if choice, _ := args["project"].(string); strings.TrimSpace(choice) != "" {
			// Another project is a different request, with its own rules.
			if named, _ := store.NormalizeProject(choice); named != project {
				return next(ctx, req)
			}
		}
		evidence := captureProjectEvidence(s, found, "", "", cfg.DefaultProject)
		evidence.Directory = directory
		session, err := resolveFallbackSessionIDAtDirectory(s, project, directory, evidence)
		if err != nil {
			return mcp.NewToolResultError("Cannot open the session of the directory: " + err.Error()), nil
		}
		args = maps.Clone(args)
		args["session_id"] = session
		delete(args, "project")
		req.Params.Arguments = args
		return next(ctx, req)
	}
}

// projectTools fall back to the folder of the server when a call names no
// project.
var projectTools = map[string]bool{
	"mem_save": true, "mem_save_prompt": true, "mem_session_summary": true, "mem_capture_passive": true, "mem_session_start": true,
	"mem_current_project": true, "mem_search": true, "mem_search_prompts": true, "mem_context": true, "mem_review": true, "mem_doctor": true,
}

// requireWorkspace refuses to guess. Some programs start one server for every
// project, in a folder of their own or in whichever one they were opened from.
func requireWorkspace(next server.ToolHandlerFunc) server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		args := req.GetArguments()
		enough, advice := []string{"directory", "cwd"}, "Retry with directory set to the absolute path of the open workspace."
		switch req.Params.Name {
		case "mem_save", "mem_session_summary":
			enough = append(enough, "session_id", "project")
		case "mem_save_prompt", "mem_capture_passive": // They ignore project.
			enough = append(enough, "session_id")
		case "mem_current_project", "mem_session_start":
		default: // They ignore the folder.
			enough = []string{"project"}
			advice = "Call mem_current_project with directory set to the absolute path of the open workspace, and retry with the project it returns."
		}
		if !projectTools[req.Params.Name] || filled(args, enough...) || boolArg(req, "all_projects", false) {
			return next(ctx, req)
		}
		return errorWithMeta("workspace_required", "This server does not know which project is open. "+advice, nil), nil
	}
}

// callDirectory is the folder that a call belongs to, or empty when unknown.
func callDirectory(cfg MCPConfig, req mcp.CallToolRequest) string {
	if directory, err := promptWorkspaceDirectory(req.GetArguments()); err == nil && directory != "" {
		return directory
	}
	if cfg.RequireWorkspace {
		return ""
	}
	directory, _ := os.Getwd()
	return directory
}

func filled(args map[string]any, names ...string) bool {
	for _, name := range names {
		if value, _ := args[name].(string); strings.TrimSpace(value) != "" {
			return true
		}
	}
	return false
}
