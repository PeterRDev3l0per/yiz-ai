package cli

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/components/agentguidance"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
	"github.com/gentleman-programming/gentle-ai/v5/internal/planner"
	"github.com/gentleman-programming/gentle-ai/v5/internal/system"
)

// Earlier releases installed user-global Claude modules (#5256). Install and
// sync now retire them, keeping anything the user edited.

// seedClaudeModulePilot leaves what an earlier release installed, around the
// current core, and returns the nine planned paths: core, modules, ledger.
// Codex still installs that module layout, so its files and ledger stand in for
// the older Claude ones.
func seedClaudeModulePilot(t *testing.T, home string) []string {
	t.Helper()

	if _, err := agentguidance.InjectRoutingWithOptions(home, model.AgentClaudeCode, agentguidance.RoutingOptions{}); err != nil {
		t.Fatalf("seed Claude core: %v", err)
	}
	_, err := agentguidance.InjectRoutingWithOptions(home, model.AgentCodex, agentguidance.RoutingOptions{CodexGlobalModules: true})
	if err := errors.Join(err,
		os.Rename(filepath.Join(home, ".codex", "gentle-ai"), filepath.Join(home, ".claude", "gentle-ai")),
		os.RemoveAll(filepath.Join(home, ".codex"))); err != nil {
		t.Fatalf("seed Claude module pilot: %v", err)
	}
	paths, err := agentguidance.ClaudeGlobalModulePaths(home)
	if err != nil || len(paths) != 9 {
		t.Fatalf("ClaudeGlobalModulePaths() = %v, %v; want the nine pilot paths", paths, err)
	}
	return paths
}

// seededPilotModules returns the module files present among paths.
func seededPilotModules(t *testing.T, paths []string) []string {
	t.Helper()

	var modules []string
	for _, path := range paths[1 : len(paths)-1] {
		if _, err := os.Stat(path); err == nil {
			modules = append(modules, path)
		}
	}
	if len(modules) == 0 {
		t.Fatal("seeded pilot wrote no module; the test proves nothing")
	}
	return modules
}

// changedPilotFile reports the first of paths whose snapshot entry differs,
// including a file that appeared or disappeared.
func changedPilotFile(t *testing.T, home string, paths []string, before, after map[string]string) string {
	t.Helper()

	for _, path := range paths {
		rel, err := filepath.Rel(home, path)
		if err != nil {
			t.Fatal(err)
		}
		if before[rel] != after[rel] {
			return path
		}
	}
	return ""
}

func claudeRoutingStep(home, workspace string, scope InstallScope, changed *[]string) agentRoutingGuidanceStep {
	return agentRoutingGuidanceStep{
		id:           "agent-guidance:" + string(model.AgentClaudeCode),
		agent:        model.AgentClaudeCode,
		homeDir:      home,
		workspaceDir: workspace,
		scope:        scope,
		changedFiles: changed,
	}
}

func TestClaudeInstalledModulePilotPlansNinePathsWithoutWriting(t *testing.T) {
	home := t.TempDir()
	want := seedClaudeModulePilot(t, home)
	before := snapshotTree(t, home)

	paths := routingGuidancePaths(home, "", ScopeGlobal, resolveAdapters([]model.AgentID{model.AgentClaudeCode}))

	if !slices.Equal(paths, want) {
		t.Fatalf("routingGuidancePaths(global Claude pilot) = %v, want the nine pilot paths %v", paths, want)
	}

	// Install and sync both snapshot through this planner before any write.
	selection := model.Selection{Agents: []model.AgentID{model.AgentClaudeCode}}
	install, err := backupTargets(home, "", ScopeGlobal, selection, planner.ResolvedPlan{Agents: selection.Agents})
	if err != nil {
		t.Fatalf("backupTargets() error = %v", err)
	}
	sync, err := syncBackupTargetsScoped(home, "", ScopeGlobal, selection, resolveAdapters(selection.Agents))
	if err != nil {
		t.Fatalf("syncBackupTargetsScoped() error = %v", err)
	}
	for _, path := range want {
		if !containsPath(install, path) || !containsPath(sync, path) {
			t.Fatalf("pilot path %q missing from backup targets\ninstall = %v\nsync = %v", path, install, sync)
		}
	}
	if after := snapshotTree(t, home); !maps.Equal(after, before) {
		t.Fatalf("planning the pilot paths changed the home tree")
	}
}

func TestClaudeInstalledModulePilotLeavesOtherRoutingUnchanged(t *testing.T) {
	prompt := func(t *testing.T, root string, agent model.AgentID) []string {
		return []string{systemPromptFileFor(t, root, agent)}
	}
	for _, tc := range []struct {
		name   string
		pilot  bool
		agents []model.AgentID
		scope  InstallScope
		seed   func(t *testing.T, home string)
		want   func(t *testing.T, home, workspace string) []string
	}{
		{
			name:   "global Claude with a user file where the module directory would be",
			agents: []model.AgentID{model.AgentClaudeCode},
			scope:  ScopeGlobal,
			seed: func(t *testing.T, home string) {
				mustWriteFile(t, filepath.Join(home, ".claude", "gentle-ai"), []byte("user file\n"))
			},
			want: func(t *testing.T, home, _ string) []string { return prompt(t, home, model.AgentClaudeCode) },
		},
		{
			name:   "workspace Claude beside an installed pilot",
			pilot:  true,
			agents: []model.AgentID{model.AgentClaudeCode},
			scope:  ScopeWorkspace,
			want:   func(t *testing.T, _, workspace string) []string { return prompt(t, workspace, model.AgentClaudeCode) },
		},
		{
			name:   "global Codex modules and other agents beside an installed Claude pilot",
			pilot:  true,
			agents: []model.AgentID{model.AgentCodex, model.AgentGeminiCLI},
			scope:  ScopeGlobal,
			want: func(t *testing.T, home, _ string) []string {
				codex, err := agentguidance.RoutingPathsWithOptions(home, model.AgentCodex, agentguidance.RoutingOptions{CodexGlobalModules: true})
				if err != nil {
					t.Fatal(err)
				}
				return append(codex, prompt(t, home, model.AgentGeminiCLI)...)
			},
		},
		{
			name:   "workspace Codex stays monolithic beside an installed Claude pilot",
			pilot:  true,
			agents: []model.AgentID{model.AgentCodex},
			scope:  ScopeWorkspace,
			want:   func(t *testing.T, _, workspace string) []string { return prompt(t, workspace, model.AgentCodex) },
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			workspace := t.TempDir()
			if tc.pilot {
				seedClaudeModulePilot(t, home)
			}
			if tc.seed != nil {
				tc.seed(t, home)
			}
			homeBefore := snapshotTree(t, home)

			paths := routingGuidancePaths(home, workspace, tc.scope, resolveAdapters(tc.agents))
			if want := tc.want(t, home, workspace); !slices.Equal(paths, want) {
				t.Fatalf("routingGuidancePaths() = %v, want unchanged default delivery %v", paths, want)
			}
			if !slices.Contains(tc.agents, model.AgentClaudeCode) {
				return
			}

			if err := claudeRoutingStep(home, workspace, tc.scope, nil).Run(); err != nil {
				t.Fatalf("Run() error = %v", err)
			}
			homeAfter := snapshotTree(t, home)
			for rel, entry := range homeBefore {
				if homeAfter[rel] != entry {
					t.Fatalf("routing step changed pre-existing %q: %q -> %q", rel, entry, homeAfter[rel])
				}
			}
			// No module is created beside a user file or for a workspace.
			moduleDir := filepath.Join(".claude", "gentle-ai", "orchestrator")
			if _, created := homeAfter[moduleDir]; created && !tc.pilot {
				t.Fatalf("routing step created module directory %q under home", moduleDir)
			}
			if _, err := os.Stat(filepath.Join(workspace, moduleDir)); !errors.Is(err, fs.ErrNotExist) {
				t.Fatalf("routing step created module directory %q under the workspace (stat err = %v)", moduleDir, err)
			}
		})
	}
}

// Install and sync read every path they plan, so they must not plan module
// paths that something of the user's makes unreadable as files.
func TestClaudeInstallAndSyncSucceedOverUserPathsInTheModulePlace(t *testing.T) {
	for _, userFile := range []string{
		"gentle-ai/orchestrator",
		"gentle-ai/orchestrator/orchestrator-writer.md/notes.md",
		"gentle-ai/orchestrator/orchestrator-writer.md",
	} {
		t.Run(userFile, func(t *testing.T) {
			home := installTestHome(t)
			path := filepath.Join(home, ".claude", filepath.FromSlash(userFile))
			mustWriteFile(t, path, []byte("user file\n"))
			if err := os.Chmod(path, 0); err != nil {
				t.Fatal(err)
			}
			if _, err := RunInstall(claudeInstallArgs(), system.DetectionResult{}); err != nil {
				t.Fatalf("RunInstall() error = %v", err)
			}
			if _, err := RunSync([]string{"--agents", "claude-code"}); err != nil {
				t.Fatalf("RunSync() error = %v", err)
			}
			if info, err := os.Lstat(path); err != nil || info.Size() != int64(len("user file\n")) {
				t.Fatalf("user file changed: %v, %v", info, err)
			}
		})
	}
}

func TestClaudeInstalledModulePilotIsRetiredByGlobalRoutingStep(t *testing.T) {
	home := t.TempDir()
	modules := seededPilotModules(t, seedClaudeModulePilot(t, home))
	mustWriteFile(t, modules[0], []byte("user edit\n"))

	for _, run := range []string{"reinjection", "identical second run"} {
		var changed []string
		if err := claudeRoutingStep(home, "", ScopeGlobal, &changed).Run(); err != nil {
			t.Fatalf("%s: Run() error = %v", run, err)
		}
		if got := readTextFile(t, modules[0]); got != "user edit\n" {
			t.Fatalf("%s changed the user-edited module: %q", run, got)
		}
		for _, module := range modules[1:] {
			if _, err := os.Lstat(module); !errors.Is(err, fs.ErrNotExist) {
				t.Fatalf("%s kept the retired module %s (err = %v)", run, module, err)
			}
		}
		if run == "identical second run" && len(changed) != 0 {
			t.Fatalf("identical second run reported changes: %v", changed)
		}
	}
}

func TestClaudeInstalledModulePilotFailsClosedBeforeAnyWrite(t *testing.T) {
	t.Run("uninspectable ledger", func(t *testing.T) {
		if runtime.GOOS == "windows" || os.Geteuid() == 0 {
			t.Skip("needs POSIX permissions enforced for the current user")
		}
		home := t.TempDir()
		paths := seedClaudeModulePilot(t, home)
		before := snapshotTree(t, home)
		dir := filepath.Dir(paths[len(paths)-1])
		info, err := os.Stat(dir)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(dir, 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(dir, info.Mode().Perm()) })

		err = claudeRoutingStep(home, "", ScopeGlobal, nil).Run()
		planned := routingGuidancePaths(home, "", ScopeGlobal, resolveAdapters([]model.AgentID{model.AgentClaudeCode}))
		if chmodErr := os.Chmod(dir, info.Mode().Perm()); chmodErr != nil {
			t.Fatal(chmodErr)
		}
		if !errors.Is(err, fs.ErrPermission) {
			t.Fatalf("Run() with an uninspectable ledger error = %v, want permission failure", err)
		}
		if len(planned) != 0 {
			t.Fatalf("routingGuidancePaths() planned %v for a delivery the step refuses", planned)
		}
		if after := snapshotTree(t, home); !maps.Equal(after, before) {
			t.Fatal("failed routing step changed the home tree")
		}
	})

	t.Run("relative home", func(t *testing.T) {
		cwd := t.TempDir()
		t.Chdir(cwd)

		err := claudeRoutingStep("relative-home", "", ScopeGlobal, nil).Run()
		if !errors.Is(err, agentguidance.ErrInvalidTarget) {
			t.Fatalf("Run() with a relative home error = %v, want ErrInvalidTarget", err)
		}
		if entries, _ := os.ReadDir(cwd); len(entries) != 0 {
			t.Fatalf("failed routing step wrote relative to the working directory: %v", entries)
		}
	})
}
