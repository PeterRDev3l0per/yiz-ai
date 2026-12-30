package opencode

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadConfigSnapshotMarksVisibleODDSubagentWithoutModelAsManaged(t *testing.T) {
	path := filepath.Join(t.TempDir(), "opencode.json")
	content := `{"agent":{"yiz-ai-explore":{"mode":"subagent","hidden":false,"prompt":"explore","permission":{"task":"deny"}},"yiz-orchestrator":{"mode":"primary","hidden":false,"prompt":"custom","permission":{"task":"allow"}}}}`
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	snapshot, err := ReadConfigSnapshot(path)
	if err != nil {
		t.Fatalf("ReadConfigSnapshot() error = %v", err)
	}
	got := snapshot.Assignments["yiz-ai-explore"]
	if !got.Present || !got.Cleared || !got.Managed {
		t.Fatalf("yiz-ai-explore assignment = %+v, want Present=true Cleared=true Managed=true", got)
	}
	orch := snapshot.Assignments["yiz-orchestrator"]
	if !orch.Present || !orch.Cleared || orch.Managed {
		t.Fatalf("yiz-orchestrator assignment = %+v, want Present=true Cleared=true Managed=false", orch)
	}
}
