package opencode

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadConfigSnapshotMarksVisibleODDSubagentWithoutModelAsManaged(t *testing.T) {
	path := filepath.Join(t.TempDir(), "opencode.json")
	content := `{"agent":{"gentle-ai-explore":{"mode":"subagent","hidden":false,"prompt":"explore","permission":{"task":"deny"}},"gentle-orchestrator":{"mode":"primary","hidden":false,"prompt":"custom","permission":{"task":"allow"}}}}`
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	snapshot, err := ReadConfigSnapshot(path)
	if err != nil {
		t.Fatalf("ReadConfigSnapshot() error = %v", err)
	}
	got := snapshot.Assignments["gentle-ai-explore"]
	if !got.Present || !got.Cleared || !got.Managed {
		t.Fatalf("gentle-ai-explore assignment = %+v, want Present=true Cleared=true Managed=true", got)
	}
	orch := snapshot.Assignments["gentle-orchestrator"]
	if !orch.Present || !orch.Cleared || orch.Managed {
		t.Fatalf("gentle-orchestrator assignment = %+v, want Present=true Cleared=true Managed=false", orch)
	}
}
