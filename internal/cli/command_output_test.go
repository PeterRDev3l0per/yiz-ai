package cli

import (
	"runtime"
	"strings"
	"testing"

	componentuninstall "github.com/PeterRDev3l0per/yiz-ai/internal/components/uninstall"
)

func TestExecuteCommandQuietModeIncludesCapturedOutputOnFailure(t *testing.T) {
	restore := SetCommandOutputStreaming(false)
	defer restore()

	shell := "bash"
	args := []string{"-c", "echo boom && exit 1"}
	if runtime.GOOS == "windows" {
		shell = "cmd"
		args = []string{"/c", "echo boom && exit 1"}
	}

	err := executeCommand(shell, args...)
	if err == nil {
		t.Fatal("executeCommand() error = nil, want non-nil")
	}

	if !strings.Contains(err.Error(), "boom") {
		t.Fatalf("executeCommand() error = %q, want captured output", err.Error())
	}
}

func TestSetCommandOutputStreamingRestore(t *testing.T) {
	streamCommandOutput = true
	restore := SetCommandOutputStreaming(false)

	if streamCommandOutput {
		t.Fatal("streamCommandOutput should be false after SetCommandOutputStreaming(false)")
	}

	restore()
	if !streamCommandOutput {
		t.Fatal("restore should reset streamCommandOutput to previous value")
	}
}

func TestRenderUninstallReportIncludesManualCleanup(t *testing.T) {
	report := RenderUninstallReport(componentuninstall.Result{
		RemovedDirectories: []string{"/tmp/agent-skills"},
		ManualActions: []string{
			"Si ya no la usas, bórrala a mano: /tmp/skills (la carpeta tiene archivos tuyos)",
		},
	})

	if !strings.Contains(report, "Falta limpieza manual") {
		t.Fatalf("RenderUninstallReport() should include manual cleanup heading; got:\n%s", report)
	}
	if !strings.Contains(report, "/tmp/skills") {
		t.Fatalf("RenderUninstallReport() should include manual cleanup item; got:\n%s", report)
	}
}
