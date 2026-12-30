package nativeagents

import (
	"crypto/sha256"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// TestNativeAgentRenderStaysStableForExistingRuntimes pins the rendered
// native agents and their target directory for runtimes that already shipped
// them, so adding another runtime cannot change their output. Update a digest
// only when that runtime's agent assets or rendering intentionally change.
func TestNativeAgentRenderStaysStableForExistingRuntimes(t *testing.T) {
	t.Parallel()

	home := filepath.FromSlash("/home/user")
	cases := []struct {
		agent      model.AgentID
		dir        string
		wantDigest string
	}{
		{model.AgentClaudeCode, filepath.Join(home, ".claude", "agents"), "sha256:4f00f8a67e673f68b93bce2affa6a421016a7458f7a9e26c81bc210fed979e3a"},
		{model.AgentCursor, filepath.Join(home, ".cursor", "agents"), "sha256:bee7d44a5fd34a42f95f45a033a547c4d66776483691430bf6dd5b4c668c4683"},
		{model.AgentKiroIDE, filepath.Join(home, ".kiro", "agents"), "sha256:722464da0df468a6b6c5c6e693231126767c6e58d366ff913302b48f6302ea21"},
	}
	for _, tc := range cases {
		t.Run(string(tc.agent), func(t *testing.T) {
			t.Parallel()

			adapter, err := agents.NewAdapter(tc.agent)
			if err != nil {
				t.Fatal(err)
			}
			if got := adapter.SubAgentsDir(home); got != tc.dir {
				t.Fatalf("SubAgentsDir() = %q, want %q", got, tc.dir)
			}
			sum := sha256.New()
			for _, name := range NativeAgentManifest[tc.agent] {
				content, err := renderNativeAgent(adapter, name, InstallOptions{})
				if err != nil {
					t.Fatal(err)
				}
				fmt.Fprintf(sum, "%s\x00%s\x00", name, content)
			}
			if got := fmt.Sprintf("sha256:%x", sum.Sum(nil)); got != tc.wantDigest {
				t.Fatalf("rendered native agents digest = %q, want %q", got, tc.wantDigest)
			}
		})
	}
}
