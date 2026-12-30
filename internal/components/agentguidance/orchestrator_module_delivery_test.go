package agentguidance

import (
	"bytes"
	"errors"
	"log"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/catalog"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// #5256 U2a covers the default-off Claude global module option of the routing
// injector. No CLI, sync, upgrade or uninstall caller sets it yet.

var claudeModuleOptions = RoutingOptions{ClaudeGlobalModules: true}

// plannedClaudeModulePaths is the complete backup plan for a Claude config
// directory: the core, every known module name and the ledger.
func plannedClaudeModulePaths(configDir string) []string {
	dir := filepath.Join(configDir, "gentle-ai", "orchestrator")
	paths := []string{filepath.Join(configDir, "CLAUDE.md")}
	for _, name := range orchestratorModuleNames {
		paths = append(paths, filepath.Join(dir, orchestratorModuleFile(name)))
	}
	return append(paths, filepath.Join(dir, orchestratorModuleLedgerName))
}

func TestClaudeModuleDeliveryPlansEveryPathBeforeWriting(t *testing.T) {
	home := t.TempDir()
	paths, err := RoutingPathsWithOptions(home, model.AgentClaudeCode, claudeModuleOptions)
	want := plannedClaudeModulePaths(filepath.Join(home, ".claude"))
	if err != nil || len(want) != 9 || !reflect.DeepEqual(paths, want) {
		t.Fatalf("RoutingPathsWithOptions = %v, %v; want the nine planned paths %v", paths, err, want)
	}
	if entries, err := os.ReadDir(home); err != nil || len(entries) != 0 {
		t.Fatalf("planning touched the disk: %d entries, %v", len(entries), err)
	}
	if _, err := RoutingPathsWithOptions("relative-home", model.AgentClaudeCode, claudeModuleOptions); !errors.Is(err, ErrInvalidTarget) {
		t.Fatalf("relative target error = %v, want ErrInvalidTarget", err)
	}
}

func TestClaudeModuleDeliveryInjectsCoreModulesAndLedger(t *testing.T) {
	home := t.TempDir()
	configDir := filepath.Join(home, ".claude")
	corePath := filepath.Join(configDir, "CLAUDE.md")
	writeModuleTestFile(t, corePath, coreTransactionUserCore, 0o600)
	moduleDir := filepath.Join(configDir, "gentle-ai", "orchestrator")
	bundle, err := buildOrchestratorModules(model.AgentClaudeCode, moduleDir)
	if err != nil {
		t.Fatal(err)
	}

	result, err := InjectRoutingWithOptions(home, model.AgentClaudeCode, claudeModuleOptions)
	if err != nil || !result.Changed {
		t.Fatalf("inject = %+v, %v; want changed", result, err)
	}
	wantFiles := []string{corePath}
	for _, module := range bundle.modules {
		wantFiles = append(wantFiles, filepath.Join(moduleDir, module.file))
	}
	wantFiles = append(wantFiles, filepath.Join(moduleDir, orchestratorModuleLedgerName))
	if !reflect.DeepEqual(result.Files, wantFiles) {
		t.Fatalf("Files = %v, want %v", result.Files, wantFiles)
	}

	data, err := os.ReadFile(corePath)
	if err != nil {
		t.Fatal(err)
	}
	core := string(data)
	for _, want := range []string{
		strings.TrimSpace(bundle.core),
		"<!-- gentle-ai:" + RoutingSectionID + " -->",
		"<!-- gentle-ai:remote-authorization -->",
	} {
		if !strings.Contains(core, want) {
			t.Fatalf("core lacks %.80q", want)
		}
	}
	if !strings.HasPrefix(core, "# My rules\n\nprefix text\n\n") || !strings.Contains(core, "\nsuffix text\n") || strings.Contains(core, "old monolith") {
		t.Fatalf("core does not preserve the user text around the managed sections:\n%s", core)
	}
	for _, module := range bundle.modules {
		path := filepath.Join(moduleDir, module.file)
		if !strings.Contains(core, "`"+path+"`") {
			t.Fatalf("core has no pointer to %s", path)
		}
		assertModuleFile(t, path, module.content, 0o644)
	}
	assertPathAbsent(t, moduleDir)

	before := snapshotModuleTree(t, home)
	again, err := InjectRoutingWithOptions(home, model.AgentClaudeCode, claudeModuleOptions)
	if err != nil || again.Changed {
		t.Fatalf("second inject = %+v, %v; want no-op", again, err)
	}
	if after := snapshotModuleTree(t, home); !reflect.DeepEqual(after, before) {
		t.Fatalf("second inject changed the tree")
	}
}

// #5336 exercises the production binding with an isolated native Windows home.
func TestClaudeModuleDeliveryWindowsHomeBinding(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("requires native Windows path semantics")
	}
	home := t.TempDir()
	configDir := filepath.Join(home, ".claude")
	corePath := filepath.Join(configDir, "CLAUDE.md")
	writeModuleTestFile(t, corePath, coreTransactionUserCore, 0o600)
	before := snapshotModuleTree(t, home)

	result, err := InjectRoutingWithOptions(home, model.AgentClaudeCode, claudeModuleOptions)
	if err != nil || !result.Changed {
		t.Fatalf("inject into isolated Windows home = %+v, %v; want changed", result, err)
	}
	planned, err := RoutingPathsWithOptions(home, model.AgentClaudeCode, claudeModuleOptions)
	if err != nil {
		t.Fatal(err)
	}
	core, err := os.ReadFile(corePath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(core), "# My rules\n\nprefix text\n\n") || !strings.Contains(string(core), "\nsuffix text\n") {
		t.Fatal("installation changed user text outside the managed sections")
	}
	for _, path := range result.Files {
		if !slices.Contains(planned, path) {
			t.Fatalf("wrote unplanned path %q", path)
		}
		if path != corePath && filepath.Base(path) != orchestratorModuleLedgerName {
			if !strings.Contains(string(core), "`"+path+"`") {
				t.Fatalf("core lacks native Windows pointer to %q", path)
			}
			if data, err := os.ReadFile(path); err != nil || len(data) == 0 {
				t.Fatalf("referenced module %q = %q, %v; want nonempty content", path, data, err)
			}
		}
	}
	installed := snapshotModuleTree(t, home)
	if reflect.DeepEqual(installed, before) {
		t.Fatal("installation did not change the isolated home")
	}
	again, err := InjectRoutingWithOptions(home, model.AgentClaudeCode, claudeModuleOptions)
	if err != nil || again.Changed || !reflect.DeepEqual(again.Files, result.Files) {
		t.Fatalf("second inject = %+v, %v; want no-op", again, err)
	}
	if !reflect.DeepEqual(snapshotModuleTree(t, home), installed) {
		t.Fatal("second installation changed stored files")
	}
}

func TestClaudeModuleDeliveryLeavesDefaultAndOtherAgentsMonolithic(t *testing.T) {
	for _, agent := range catalog.AllAgents() {
		if agent.ID == model.AgentConductor || agent.ID == model.AgentClaudeCode {
			continue
		}
		home := t.TempDir()
		plain, err := RoutingPaths(home, agent.ID)
		opted, optedErr := RoutingPathsWithOptions(home, agent.ID, claudeModuleOptions)
		if err != nil || optedErr != nil || !reflect.DeepEqual(opted, plain) {
			t.Fatalf("%s paths with option = %v, %v; want %v, %v", agent.ID, opted, optedErr, plain, err)
		}
	}

	home := t.TempDir()
	corePath := filepath.Join(home, ".claude", "CLAUDE.md")
	result, err := InjectRoutingWithOptions(home, model.AgentClaudeCode, RoutingOptions{})
	if err != nil || !reflect.DeepEqual(result.Files, []string{corePath}) {
		t.Fatalf("default inject = %+v, %v; want only %s", result, err, corePath)
	}
	public, err := RenderOrchestrator(model.AgentClaudeCode, "")
	if err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(corePath); err != nil || !strings.Contains(string(data), strings.TrimSpace(public)) {
		t.Fatalf("default core lacks the public monolith: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(home, ".claude", "gentle-ai")); !os.IsNotExist(err) {
		t.Fatalf("default inject created module storage: %v", err)
	}
}

// Module delivery is the default for global Claude Code, so whatever a user
// keeps where the modules go must not stop an installation that never had them:
// it keeps the full orchestrator, says why, and leaves the user's files alone.
func TestClaudeModuleDeliveryKeepsFullTextWhenModulesCannotBeInstalled(t *testing.T) {
	const module = "orchestrator/orchestrator-verification.md"
	readOnly := func(sub string) func(t *testing.T, owned string) {
		return func(t *testing.T, owned string) {
			if runtime.GOOS == "windows" || os.Geteuid() == 0 {
				t.Skip("needs POSIX permissions enforced for the current user")
			}
			dir := filepath.Join(owned, sub)
			if err := errors.Join(os.MkdirAll(dir, 0o755), os.Chmod(dir, 0o555)); err != nil {
				t.Fatal(err)
			}
		}
	}
	for name, seed := range map[string]func(t *testing.T, owned string){
		// A home path holding a character no module pointer can quote.
		"`": nil, "\n": nil, "\r": nil,
		"file at the directory":      func(t *testing.T, owned string) { writeModuleTestFile(t, owned, "user file\n", 0o644) },
		"read-only module directory": readOnly("orchestrator"),
	} {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			blocked := filepath.Join(home, ".claude", "gentle-ai")
			if seed == nil {
				home, blocked = filepath.Join(home, "a"+name+"b"), "cannot be quoted on one pointer line"
				if err := os.Mkdir(home, 0o755); err != nil {
					t.Skipf("no such directory name here: %v", err)
				}
			}
			corePath := filepath.Join(home, ".claude", "CLAUDE.md")
			writeModuleTestFile(t, corePath, coreTransactionUserCore, 0o600)
			if seed != nil {
				seed(t, blocked)
			} else if planned, err := RoutingPathsWithOptions(home, model.AgentClaudeCode, claudeModuleOptions); err != nil || !slices.Equal(planned, []string{corePath}) {
				t.Fatalf("planned paths = %q, %v; want only the core", planned, err)
			}
			want := snapshotModuleTree(t, home)
			var notice bytes.Buffer
			log.SetOutput(&notice)
			t.Cleanup(func() { log.SetOutput(os.Stderr) })

			result, err := InjectRoutingWithOptions(home, model.AgentClaudeCode, claudeModuleOptions)
			if err != nil || !reflect.DeepEqual(result, Result{Changed: true, Files: []string{corePath}}) {
				t.Fatalf("inject = %+v, %v; want only %s written", result, err, corePath)
			}
			full, err := RenderOrchestrator(model.AgentClaudeCode, "")
			if err != nil {
				t.Fatal(err)
			}
			core, err := os.ReadFile(corePath)
			if err != nil || !strings.Contains(string(core), strings.TrimSpace(full)) || !strings.HasPrefix(string(core), "# My rules\n") {
				t.Fatalf("core lacks the full orchestrator or the user text: %v", err)
			}
			got := snapshotModuleTree(t, home)
			delete(got, corePath)
			delete(want, corePath)
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("user files changed: %v, want %v", got, want)
			}
			if !strings.Contains(notice.String(), "full orchestrator") || !strings.Contains(notice.String(), blocked) {
				t.Fatalf("notice = %q; want the kept layout and %q", notice.String(), blocked)
			}
		})
	}
}

func TestUnquotableHomeIsRefusedForCodexAndWithALedger(t *testing.T) {
	home := filepath.Join(t.TempDir(), "a`b")
	writeModuleTestFile(t, filepath.Join(home, ".claude", "gentle-ai", "orchestrator", orchestratorModuleLedgerName), moduleLedgerJSON(nil), 0o644)
	want := snapshotModuleTree(t, home)
	for agent, options := range map[model.AgentID]RoutingOptions{model.AgentClaudeCode: claudeModuleOptions, model.AgentCodex: codexModuleOptions} {
		if _, err := InjectRoutingWithOptions(home, agent, options); !errors.Is(err, errInvalidOrchestratorModuleDir) {
			t.Errorf("%s error = %v, want the refusal", agent, err)
		}
	}
	if got := snapshotModuleTree(t, home); !reflect.DeepEqual(got, want) {
		t.Errorf("refusal changed files: %v, want %v", got, want)
	}
}

func TestOrchestratorCoreTransactionReportsRetiredModule(t *testing.T) {
	f := newCoreTransactionFixture(t)
	result, err := commitOrchestratorCoreAt(f.configDir, f.corePath, f.merge, f.bundle.modules)
	if err != nil || !slices.Contains(result.Files, f.unusedPath) {
		t.Fatalf("commit = %+v, %v; want the retired %s reported", result, err, f.unusedPath)
	}
	if _, err := os.Lstat(f.unusedPath); !os.IsNotExist(err) {
		t.Fatalf("retired module still present: %v", err)
	}
	planned := plannedClaudeModulePaths(f.configDir)
	for _, file := range result.Files {
		if !slices.Contains(planned, file) {
			t.Fatalf("reported %s outside the planned paths %v", file, planned)
		}
	}
}

// Earlier releases installed a verification module for Claude and Codex. An
// untouched one is retired on the next run; an edited one is the user's.
func TestEarlierVerificationModuleIsRetired(t *testing.T) {
	for agent, options := range map[model.AgentID]RoutingOptions{model.AgentClaudeCode: claudeModuleOptions, model.AgentCodex: codexModuleOptions} {
		for _, edited := range []bool{false, true} {
			t.Run(string(agent)+map[bool]string{false: "/untouched", true: "/edited"}[edited], func(t *testing.T) {
				home := t.TempDir()
				paths, err := RoutingPathsWithOptions(home, agent, options)
				if err != nil {
					t.Fatal(err)
				}
				corePath, ledger := paths[0], paths[len(paths)-1]
				module := filepath.Join(filepath.Dir(ledger), "orchestrator-verification.md")
				keep := func(existing string) string { return existing }
				if _, err := commitOrchestratorCoreAt(filepath.Dir(corePath), corePath, keep, earlierClaudeModules); err != nil {
					t.Fatal(err)
				}
				if edited {
					writeModuleTestFile(t, module, "user edit\n", 0o644)
				}
				_, err = InjectRoutingWithOptions(home, agent, options)
				if edited && agent == model.AgentCodex {
					// Codex still installs modules, so it refuses to touch a
					// directory holding an edited one only when it needs the path.
					t.Logf("codex with an edited retired module: %v", err)
				} else if err != nil {
					t.Fatal(err)
				}
				if edited {
					assertModuleFile(t, module, "user edit\n", 0o644)
					return
				}
				assertPathAbsent(t, module)
			})
		}
	}
}
