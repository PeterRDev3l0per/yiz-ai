package update

import (
	"fmt"
	"strings"
	"testing"
)

func TestRenderCLI_IncompleteCheckDoesNotClaimUpToDate(t *testing.T) {
	results := []UpdateResult{
		{Tool: ToolInfo{Name: "codegraph"}, InstalledVersion: "1.0.0", LatestVersion: "1.0.0", Status: UpToDate},
		{Tool: ToolInfo{Name: "yiz-brain"}, Status: CheckFailed, Err: fmt.Errorf("timeout")},
	}

	out := RenderCLI(results)

	if strings.Contains(out, "Todas las herramientas están al día.") {
		t.Fatalf("RenderCLI must not claim all tools are up to date when checks fail:\n%s", out)
	}
	if !strings.Contains(out, "Búsqueda incompleta") {
		t.Fatalf("RenderCLI must mention incomplete checks:\n%s", out)
	}
	if !strings.Contains(out, "falló la consulta") {
		t.Fatalf("RenderCLI must surface failed rows:\n%s", out)
	}
}

func TestRenderCLI_UnknownStateIsReported(t *testing.T) {
	unknown := UpdateResult{Tool: ToolInfo{Name: "codegraph"}, InstalledVersion: "4.6.0", Status: VersionUnknown}
	available := UpdateResult{Tool: ToolInfo{Name: "yiz-brain"}, InstalledVersion: "1.0.0", LatestVersion: "1.1.0", Status: UpdateAvailable}
	failed := UpdateResult{Tool: ToolInfo{Name: "gga"}, Status: CheckFailed, Err: fmt.Errorf("timeout")}
	for _, tc := range []struct {
		name    string
		results []UpdateResult
		want    string
	}{
		{
			name:    "unknown alone",
			results: []UpdateResult{unknown},
			want:    "  [??] codegraph     instalada: 4.6.0       última: -         \n\nNo se pudo determinar el estado de 1 herramienta(s).\n",
		},
		{
			name:    "unknown with other results",
			results: []UpdateResult{unknown, available, failed},
			want: "  [??] codegraph     instalada: 4.6.0       última: -         \n" +
				"  [UP] yiz-brain     instalada: 1.0.0       última: 1.1.0     \n" +
				"  [!!] gga           instalada: -           última: -           falló la consulta: timeout\n\n" +
				"1 actualización(es) disponibles. 1 consulta(s) fallaron.\nNo se pudo determinar el estado de 1 herramienta(s).\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got, want := RenderCLI(tc.results), "Búsqueda de actualizaciones\n===========================\n\n"+tc.want; got != want {
				t.Errorf("output = %q, want %q", got, want)
			}
		})
	}
}

func TestRenderCLI_AllUpToDateSummaryIsPreserved(t *testing.T) {
	results := []UpdateResult{{Tool: ToolInfo{Name: "codegraph"}, InstalledVersion: "4.6.0", LatestVersion: "4.6.0", Status: UpToDate}}
	want := "Búsqueda de actualizaciones\n===========================\n\n  [ok] codegraph     instalada: 4.6.0       última: 4.6.0     \n\nTodas las herramientas están al día.\n"
	if got := RenderCLI(results); got != want {
		t.Errorf("output = %q, want %q", got, want)
	}
}

func TestCheckFailures(t *testing.T) {
	results := []UpdateResult{
		{Tool: ToolInfo{Name: "codegraph"}, Status: UpToDate},
		{Tool: ToolInfo{Name: "yiz-brain"}, Status: CheckFailed},
		{Tool: ToolInfo{Name: "gga"}, Status: CheckFailed},
	}

	failed := CheckFailures(results)
	if len(failed) != 2 {
		t.Fatalf("len(CheckFailures) = %d, want 2", len(failed))
	}
	if failed[0] != "yiz-brain" || failed[1] != "gga" {
		t.Fatalf("CheckFailures() = %v, want [yiz-brain gga]", failed)
	}
	if !HasCheckFailures(results) {
		t.Fatalf("HasCheckFailures() = false, want true")
	}
}
