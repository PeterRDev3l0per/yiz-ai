package brain

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/PeterRDev3l0per/yiz-ai/internal/components/filemerge"
	"github.com/PeterRDev3l0per/yiz-ai/internal/model"
)

func TestExistingNativeBrainCommand(t *testing.T) {
	raw := []byte(`{"mcp":{"yiz-brain":{"command":["stale"]},"servers":{"yiz-brain":{"type":"local","command":["/custom/yiz-brain","mcp"],"disabled":true}}}}`)
	got, ok := existingMergedBrainCommand(raw, model.AgentOpenCode)
	if !ok || got != "/custom/yiz-brain" {
		t.Fatalf("command=(%q,%v)", got, ok)
	}
}

func TestNativeBrainOverlayPreservesUserSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "opencode.json")
	raw := []byte(`{"mcp":{"yiz-brain":{"type":"local","command":["stale"]},"servers":{"yiz-brain":{"type":"local","command":["/custom/yiz-brain","mcp"],"disabled":true,"environment":{"CUSTOM":"kept"}},"other":{"type":"remote","url":"https://example.invalid"}}}}`)
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	overlay, err := nativeOpenCodeBrainOverlay(path, brainOverlayJSON(model.AgentOpenCode, "/custom/yiz-brain"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := mergeJSONFile(path, overlay); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	root, err := filemerge.UnmarshalJSONObject(data)
	if err != nil {
		t.Fatal(err)
	}
	mcp := root["mcp"].(map[string]any)
	servers := mcp["servers"].(map[string]any)
	entry := servers["yiz-brain"].(map[string]any)
	if entry["disabled"] != true || entry["environment"].(map[string]any)["CUSTOM"] != "kept" || servers["other"] == nil {
		t.Fatalf("user native fields lost: %#v", mcp)
	}
	if got := mcp["yiz-brain"].(map[string]any)["command"].([]any)[0]; got != "stale" {
		t.Fatalf("unrelated legacy server modified: %v", got)
	}
}
