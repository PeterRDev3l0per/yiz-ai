package app

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/PeterRDev3l0per/yiz-ai/internal/system"
	"github.com/PeterRDev3l0per/yiz-ai/internal/update"
	"github.com/PeterRDev3l0per/yiz-ai/internal/update/upgrade"
)

func TestRunUpdate_ReturnsErrorWhenChecksFail(t *testing.T) {
	origCheckAll := updateCheckAll
	t.Cleanup(func() {
		updateCheckAll = origCheckAll
	})

	updateCheckAll = func(context.Context, system.PlatformProfile) []update.UpdateResult {
		return []update.UpdateResult{{
			Tool:   update.ToolInfo{Name: "yiz-brain"},
			Status: update.CheckFailed,
		}}
	}

	var buf bytes.Buffer
	err := runUpdate(context.Background(), system.PlatformProfile{OS: "darwin", PackageManager: "brew"}, &buf)
	if err == nil {
		t.Fatal("runUpdate() error = nil, want non-nil")
	}
	if !strings.Contains(err.Error(), "falló la búsqueda de actualizaciones de: yiz-brain") {
		t.Fatalf("runUpdate() error = %v, want update check failure", err)
	}

	out := buf.String()
	if strings.Contains(out, "Todas las herramientas están al día.") {
		t.Fatalf("runUpdate() output incorrectly claimed tools are up to date:\n%s", out)
	}
	if !strings.Contains(out, "Búsqueda incompleta") {
		t.Fatalf("runUpdate() output missing incomplete check warning:\n%s", out)
	}
}

func TestRunUpgrade_ReturnsErrorBeforeExecutingWhenAllChecksFail(t *testing.T) {
	origCheckFiltered := updateCheckFiltered
	origUpgradeExecute := upgradeExecute
	origUpgradeExecuteWithOptions := upgradeExecuteWithOptions
	t.Cleanup(func() {
		updateCheckFiltered = origCheckFiltered
		upgradeExecute = origUpgradeExecute
		upgradeExecuteWithOptions = origUpgradeExecuteWithOptions
	})

	called := false
	updateCheckFiltered = func(context.Context, system.PlatformProfile, []string) []update.UpdateResult {
		return []update.UpdateResult{
			{
				Tool:   update.ToolInfo{Name: "yiz-brain"},
				Status: update.CheckFailed,
			},
		}
	}
	upgradeExecute = func(context.Context, []update.UpdateResult, system.PlatformProfile, string, bool, ...io.Writer) upgrade.UpgradeReport {
		called = true
		return upgrade.UpgradeReport{}
	}
	upgradeExecuteWithOptions = func(context.Context, []update.UpdateResult, system.PlatformProfile, string, bool, upgrade.ExecuteOptions) upgrade.UpgradeReport {
		called = true
		return upgrade.UpgradeReport{}
	}

	// Issue #535: runUpgrade now consumes a structured upgradeArgs value
	// parsed once in RunArgs, not raw CLI args. The check must run with the
	// forwarded tool filter, and execution must be skipped on check failure.
	var buf bytes.Buffer
	err := runUpgrade(context.Background(), upgradeArgs{noBackup: true}, system.DetectionResult{System: system.SystemInfo{Profile: system.PlatformProfile{OS: "darwin", PackageManager: "brew", Supported: true}}}, &buf)
	if err == nil {
		t.Fatal("runUpgrade() error = nil, want non-nil")
	}
	if !strings.Contains(err.Error(), "falló la búsqueda de actualizaciones de: yiz-brain") {
		t.Fatalf("runUpgrade() error = %v, want update check failure", err)
	}
	if called {
		t.Fatal("runUpgrade() executed upgrades despite failed checks")
	}

	out := buf.String()
	if !strings.Contains(out, "Búsqueda de actualizaciones") {
		t.Fatalf("runUpgrade() output missing check report:\n%s", out)
	}
	if strings.Contains(out, "Todas las herramientas están al día.") {
		t.Fatalf("runUpgrade() output incorrectly claimed tools are up to date:\n%s", out)
	}
	if strings.Contains(out, "Upgrade\n") {
		t.Fatalf("runUpgrade() should stop before rendering upgrade report:\n%s", out)
	}
}

// Partial checks must preserve useful results without upgrading failed tools.
func TestPartialUpdateChecks(t *testing.T) {
	for _, healthyStatus := range []update.UpdateStatus{update.UpdateAvailable, update.UpToDate} {
		for _, command := range []string{"update", "upgrade", "dry-run", "upgrade-failure"} {
			t.Run(string(healthyStatus)+"/"+command, func(t *testing.T) {
				home := t.TempDir()
				t.Setenv("HOME", home)
				t.Setenv("USERPROFILE", home)
				results := []update.UpdateResult{
					{Tool: update.ToolInfo{Name: "yiz-brain"}, Status: update.CheckFailed},
					{Tool: update.ToolInfo{Name: "gga"}, InstalledVersion: "1.0.0", LatestVersion: "2.0.0", Status: healthyStatus},
				}
				origAll, origFiltered, origExecute := updateCheckAll, updateCheckFiltered, upgradeExecuteWithOptions
				t.Cleanup(func() {
					updateCheckAll, updateCheckFiltered, upgradeExecuteWithOptions = origAll, origFiltered, origExecute
				})
				updateCheckAll = func(context.Context, system.PlatformProfile) []update.UpdateResult { return results }
				updateCheckFiltered = func(context.Context, system.PlatformProfile, []string) []update.UpdateResult { return results }
				calls := 0
				upgradeExecuteWithOptions = func(_ context.Context, got []update.UpdateResult, _ system.PlatformProfile, gotHome string, dryRun bool, opts upgrade.ExecuteOptions) upgrade.UpgradeReport {
					calls++
					if !reflect.DeepEqual(got, results) || gotHome != home || dryRun != (command == "dry-run") || !opts.SkipBackup {
						t.Fatalf("executor arguments = %v, %q, %v, %+v", got, gotHome, dryRun, opts)
					}
					if command == "upgrade-failure" {
						return upgrade.UpgradeReport{Results: []upgrade.ToolUpgradeResult{{ToolName: "gga", Status: upgrade.UpgradeFailed, Err: fmt.Errorf("upgrade failure")}}}
					}
					return upgrade.UpgradeReport{}
				}
				var out bytes.Buffer
				profile := system.PlatformProfile{OS: "darwin", PackageManager: "brew", Supported: true}
				var err error
				if command == "update" {
					err = runUpdate(context.Background(), profile, &out)
				} else {
					err = runUpgrade(context.Background(), upgradeArgs{dryRun: command == "dry-run", noBackup: true}, system.DetectionResult{System: system.SystemInfo{Profile: profile}}, &out)
				}
				if command == "upgrade-failure" {
					if err == nil || !strings.Contains(err.Error(), "falló la actualización de \"gga\"") {
						t.Fatalf("error = %v, want actual upgrade failure", err)
					}
				} else if err != nil {
					t.Fatalf("partial checks returned error: %v", err)
				}
				wantCalls := 1
				if command == "update" {
					wantCalls = 0
				}
				if calls != wantCalls {
					t.Fatalf("executor calls = %d, want %d", calls, wantCalls)
				}
				text := out.String()
				for _, want := range []string{"[!!] yiz-brain", "falló la consulta", "gga"} {
					if !strings.Contains(text, want) {
						t.Fatalf("missing %q in output:\n%s", want, text)
					}
				}
				if healthyStatus == update.UpdateAvailable && !strings.Contains(text, "1 actualización(es) disponibles. 1 consulta(s) fallaron.") {
					t.Fatalf("missing mixed summary:\n%s", text)
				}
				if healthyStatus == update.UpToDate && !strings.Contains(text, "Búsqueda incompleta") {
					t.Fatalf("missing partial warning:\n%s", text)
				}
				if strings.Contains(text, "Todas las herramientas están al día.") {
					t.Fatalf("misleading output:\n%s", text)
				}
			})
		}
	}
}

func envContains(values []string, needle string) bool {
	for _, value := range values {
		if value == needle {
			return true
		}
	}
	return false
}

// TestTUIUpgrade_DoesNotRestartBeforeModelCanRenderReport verifies that the
// TUI upgrade path returns the UpgradeReport without triggering any side-effects
// (e.g. exit or restart) before the UI has a chance to render the result.
// reExec was removed in task 4.6; tuiUpgrade must still return the report intact.
func TestTUIUpgrade_DoesNotRestartBeforeModelCanRenderReport(t *testing.T) {
	origUpgradeExecute := upgradeExecute
	t.Cleanup(func() {
		upgradeExecute = origUpgradeExecute
	})

	upgradeExecute = func(context.Context, []update.UpdateResult, system.PlatformProfile, string, bool, ...io.Writer) upgrade.UpgradeReport {
		return upgrade.UpgradeReport{Results: []upgrade.ToolUpgradeResult{{ToolName: "yiz-ai", NewVersion: "1.36.2", Status: upgrade.UpgradeSucceeded}}}
	}

	report := tuiUpgrade(system.PlatformProfile{OS: "darwin", PackageManager: "brew"}, os.TempDir())(context.Background(), nil)
	if len(report.Results) != 1 || report.Results[0].ToolName != "yiz-ai" {
		t.Fatalf("tuiUpgrade() report = %#v", report)
	}
}

// TestRunUpgrade_ForwardsParsedArgsOnceWithoutReparsing verifies the issue #535
// contract: runUpgrade consumes the structured upgradeArgs (parsed once in
// RunArgs) and forwards the flags/filters to updateCheckFiltered and
// upgradeExecuteWithOptions exactly once. It must NOT reparse raw CLI args
// (there are none to reparse), and unsupported flags can never reach it.
func TestRunUpgrade_ForwardsParsedArgsOnceWithoutReparsing(t *testing.T) {
	origCheckFiltered := updateCheckFiltered
	origUpgradeExecuteWithOptions := upgradeExecuteWithOptions
	t.Cleanup(func() {
		updateCheckFiltered = origCheckFiltered
		upgradeExecuteWithOptions = origUpgradeExecuteWithOptions
	})

	var checkFilters []string
	checkCalls := 0
	updateCheckFiltered = func(_ context.Context, _ system.PlatformProfile, filters []string) []update.UpdateResult {
		checkCalls++
		checkFilters = filters
		return []update.UpdateResult{{Tool: update.ToolInfo{Name: "yiz-ai"}, Status: update.UpToDate}}
	}

	var execDryRun, execSkipBackup bool
	execCalls := 0
	upgradeExecuteWithOptions = func(_ context.Context, _ []update.UpdateResult, _ system.PlatformProfile, _ string, dryRun bool, opts upgrade.ExecuteOptions) upgrade.UpgradeReport {
		execCalls++
		execDryRun = dryRun
		execSkipBackup = opts.SkipBackup
		return upgrade.UpgradeReport{}
	}

	home := t.TempDir()
	setupMockHome(t, home)

	var buf bytes.Buffer
	err := runUpgrade(context.Background(), upgradeArgs{dryRun: true, noBackup: true, toolFilter: []string{"yiz-brain", "gga"}}, system.DetectionResult{System: system.SystemInfo{Profile: system.PlatformProfile{OS: "darwin", PackageManager: "brew", Supported: true}}}, &buf)
	if err != nil {
		t.Fatalf("runUpgrade() error = %v, want nil", err)
	}
	if checkCalls != 1 {
		t.Fatalf("updateCheckFiltered called %d times, want exactly 1", checkCalls)
	}
	if !reflect.DeepEqual(checkFilters, []string{"yiz-brain", "gga"}) {
		t.Fatalf("updateCheckFiltered filters = %#v, want [yiz-brain gga] forwarded once", checkFilters)
	}
	if execCalls != 1 {
		t.Fatalf("upgradeExecuteWithOptions called %d times, want exactly 1", execCalls)
	}
	if !execDryRun {
		t.Errorf("upgradeExecuteWithOptions dryRun = false, want true (forwarded once)")
	}
	if !execSkipBackup {
		t.Errorf("upgradeExecuteWithOptions SkipBackup = false, want true (forwarded once)")
	}
}
