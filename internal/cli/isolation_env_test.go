package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/PeterRDev3l0per/yiz-ai/internal/model"
	"github.com/PeterRDev3l0per/yiz-ai/internal/planner"
	"github.com/PeterRDev3l0per/yiz-ai/internal/state"
	"github.com/PeterRDev3l0per/yiz-ai/internal/system"
)

func TestBackupRootsHonorYizAIHome(t *testing.T) {
	for _, tt := range []struct {
		name     string
		override bool
	}{
		{name: "default stays under ~/.yiz-ai"},
		{name: "YIZ_AI_HOME moves backups", override: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			home := t.TempDir()
			want := filepath.Join(home, ".yiz-ai", "backups")
			t.Setenv(state.HomeEnv, "")
			if tt.override {
				override := filepath.Join(t.TempDir(), "yiz-ai")
				t.Setenv(state.HomeEnv, override)
				want = filepath.Join(override, "backups")
			}

			rt, err := newInstallRuntime(home, ScopeGlobal, model.Selection{}, planner.ResolvedPlan{}, system.PlatformProfile{})
			if err != nil {
				t.Fatalf("newInstallRuntime() error = %v", err)
			}
			if rt.backupRoot != want {
				t.Fatalf("install backupRoot = %q, want %q", rt.backupRoot, want)
			}
			if info, err := os.Stat(want); err != nil || !info.IsDir() {
				t.Fatalf("install backup root %q not created: %v", want, err)
			}

			syncRT, err := newSyncRuntimeWithScope(home, model.Selection{}, ScopeGlobal)
			if err != nil {
				t.Fatalf("newSyncRuntimeWithScope() error = %v", err)
			}
			if syncRT.backupRoot != want {
				t.Fatalf("sync backupRoot = %q, want %q", syncRT.backupRoot, want)
			}
			if got := filepath.Clean(backupRootDir(home)); got != want {
				t.Fatalf("restore backupRootDir() = %q, want %q", got, want)
			}
			if tt.override {
				if _, err := os.Stat(filepath.Join(home, ".yiz-ai")); !os.IsNotExist(err) {
					t.Fatalf("~/.yiz-ai created despite %s (stat err = %v)", state.HomeEnv, err)
				}
			}
		})
	}
}

// writeFakeBrain writes a POSIX script that records its arguments and
// answers `version` like a real yiz-brain binary.
func writeFakeBrain(t *testing.T, dir string) (bin, log string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("POSIX script stands in for the yiz-brain binary")
	}
	bin = filepath.Join(dir, "yiz-brain")
	log = filepath.Join(dir, "yiz-brain.log")
	script := "#!/bin/sh\necho \"$*\" >> '" + log + "'\nif [ \"$1\" = version ]; then echo 'yiz-brain 1.15.3'; fi\nexit 0\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return bin, log
}

func TestBrainStepUsesCallerSuppliedBinary(t *testing.T) {
	home := t.TempDir()
	bin, log := writeFakeBrain(t, t.TempDir())
	t.Setenv(system.BrainBinEnv, bin)

	restoreHome, restoreCommand, restoreLookPath, restorePath := osUserHomeDir, runCommand, cmdLookPath, addUserPath
	t.Cleanup(func() {
		osUserHomeDir, runCommand, cmdLookPath, addUserPath = restoreHome, restoreCommand, restoreLookPath, restorePath
	})
	osUserHomeDir = func() (string, error) { return home, nil }
	lookedUp := []string{}
	cmdLookPath = func(name string) (string, error) {
		lookedUp = append(lookedUp, name)
		return missingBinaryLookPath(name)
	}
	recorder := &commandRecorder{}
	runCommand = recorder.record
	addUserPath = func(string) error {
		t.Fatal("PATH must not change with a caller-supplied binary")
		return nil
	}

	state := &runtimeState{}
	step := componentApplyStep{
		component: model.ComponentBrain, homeDir: home, workspaceDir: t.TempDir(), scope: ScopeGlobal,
		agents: []model.AgentID{model.AgentClaudeCode}, selection: model.Selection{Components: []model.ComponentID{model.ComponentBrain}},
		profile: system.PlatformProfile{OS: "darwin", PackageManager: "brew", Supported: true}, state: state,
	}
	if err := step.Run(); err != nil {
		t.Fatalf("yiz-brain step error = %v", err)
	}

	for _, command := range recorder.get() {
		if !strings.HasPrefix(command, bin+" ") {
			t.Fatalf("yiz-brain step ran %q; only the caller-supplied binary may run", command)
		}
	}
	for _, name := range lookedUp {
		if name == "yiz-brain" || name == "brew" || name == "go" {
			t.Fatalf("yiz-brain step looked up %q on PATH despite %s", name, system.BrainBinEnv)
		}
	}
	registry, err := os.ReadFile(filepath.Join(home, ".claude.json"))
	if err != nil || !strings.Contains(string(registry), bin) {
		t.Fatalf("MCP registry = %q, %v; want the caller-supplied binary", registry, err)
	}
	if err := requireBrainForPlan(step.selection.Components); err != nil {
		t.Fatalf("requireBrainForPlan() error = %v", err)
	}
	if raw, _ := os.ReadFile(log); !strings.Contains(string(raw), "version") {
		t.Fatalf("caller binary was not validated with `version`; log = %q", raw)
	}
}

func TestBrainHealthChecksUseCallerSuppliedBinary(t *testing.T) {
	bin, _ := writeFakeBrain(t, t.TempDir())
	t.Setenv(system.BrainBinEnv, bin)
	t.Setenv("PATH", t.TempDir())

	for _, check := range brainHealthChecks() {
		if err := check.Run(t.Context()); err != nil {
			t.Fatalf("%s error = %v", check.ID, err)
		}
	}
}

func TestPreparedInstallRejectsBrainBinaryThatDoesNotRun(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX script stands in for the yiz-brain binary")
	}
	home := t.TempDir()
	bin := filepath.Join(t.TempDir(), "yiz-brain")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\nexit 3\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv(system.BrainBinEnv, bin)
	restoreHome, restoreCommand, restoreLookPath := osUserHomeDir, runCommand, cmdLookPath
	t.Cleanup(func() { osUserHomeDir, runCommand, cmdLookPath = restoreHome, restoreCommand, restoreLookPath })
	osUserHomeDir = func() (string, error) { return home, nil }
	// Nothing real may run if the preflight is missing: record commands and
	// report every tool as absent.
	recorder := &commandRecorder{}
	runCommand = recorder.record
	cmdLookPath = missingBinaryLookPath

	prepared, err := PrepareInstall([]string{"--agent", "claude-code", "--component", "brain"}, macOSDetectionResult())
	if err != nil {
		t.Fatalf("PrepareInstall() error = %v", err)
	}
	_, err = RunPreparedInstall(prepared, macOSDetectionResult())
	if err == nil || !strings.Contains(err.Error(), system.BrainBinEnv) {
		t.Fatalf("RunPreparedInstall() error = %v, want an error naming %s", err, system.BrainBinEnv)
	}
	entries, _ := os.ReadDir(home)
	if len(entries) != 0 || len(recorder.get()) != 0 {
		t.Fatalf("nothing may be installed for a yiz-brain binary that does not run; home has %v, commands %v", entries, recorder.get())
	}
}

func TestInstallHelpListsIsolationVariables(t *testing.T) {
	var help strings.Builder
	PrintInstallHelp(&help)
	for _, name := range []string{state.HomeEnv, system.BrainBinEnv} {
		if !strings.Contains(help.String(), name) {
			t.Fatalf("install help does not list %s:\n%s", name, help.String())
		}
	}
}
