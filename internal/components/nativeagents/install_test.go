package nativeagents_test

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gentleman-programming/gentle-ai/v5/internal/agents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/components/nativeagents"
	"github.com/gentleman-programming/gentle-ai/v5/internal/model"
)

// Pinned hashes of the Judgment Day agents and the Kimi main agent. Update one
// only when that runtime's assets or rendering intentionally change.
var installedHashes = map[model.AgentID]map[string]string{
	model.AgentClaudeCode: {
		"jd-fix-agent.md": "dabc4eec0f53ce13f7ee6849ff324b570c6c9b23cbf07e185b02a5350c2b3054", "jd-judge-a.md": "644f0d90bcaa045c7d5afcfd9b4aeeba08b4236d1548a1e7f9d853370e4a4b17", "jd-judge-b.md": "cd85acf53b43c4260f489908572575b1d9464a325ea20d5ff83a7478318635f9",
	},
	model.AgentKimi: {
		"gentleman.yaml": "4fd319f06d3381954556e7828c96bfc0901c428c1f00bacc407d1f63342349b1",
	},
	model.AgentKiroIDE: {
		"jd-fix-agent.md": "f60d26fa25e810c7c6d4526005b886aaca65d82337a51430206b22b605a3a265", "jd-judge-a.md": "1d882dcfff48443c53d18151c7ad9847faba541ceec9791182ff0c36d47a3bb6", "jd-judge-b.md": "d1475b04dd2c024684f298f641643404f2a29598906c26bdfbebed3e89afcc5d",
	},
}

func containsFile(files []string, path string) bool {
	for _, file := range files {
		if file == path {
			return true
		}
	}
	return false
}

func TestAllUnknownNativeAgentsLeaveLedgerAbsent(t *testing.T) {
	adapter, err := agents.NewAdapter(model.AgentKiroIDE)
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	initial, err := nativeagents.InstallNativeAgents(home, adapter, nativeagents.InstallOptions{})
	if err != nil || !initial.Changed {
		t.Fatalf("initial install: %+v, %v", initial, err)
	}
	ledger := filepath.Join(adapter.SubAgentsDir(home), nativeagents.OwnershipLedgerFilename)
	if err := os.Remove(ledger); err != nil {
		t.Fatal(err)
	}
	for _, guidance := range []string{"", "new guidance"} {
		result, err := nativeagents.InstallNativeAgents(home, adapter, nativeagents.InstallOptions{CodeGraphGuidanceMarkdown: guidance})
		if err != nil {
			t.Fatal(err)
		}
		if result.Changed || len(result.Files) != 0 || len(result.Skipped) != len(nativeagents.NativeAgentManifest[model.AgentKiroIDE]) {
			t.Fatalf("all-skipped install result = %+v", result)
		}
		if _, err := os.Lstat(ledger); !os.IsNotExist(err) {
			t.Fatalf("all-skipped ledger exists: %v", err)
		}
	}
}

func TestInstalledNativeAgentParity(t *testing.T) {
	count := 0
	for agent, expected := range installedHashes {
		t.Run(string(agent), func(t *testing.T) {
			home := t.TempDir()
			adapter, err := agents.NewAdapter(agent)
			if err != nil {
				t.Fatal(err)
			}
			opts := nativeagents.InstallOptions{CodeGraphGuidanceMarkdown: "Use CodeGraph before broad filesystem search."}
			result, err := nativeagents.InstallNativeAgents(home, adapter, opts)
			if err != nil {
				t.Fatal(err)
			}
			if !result.Changed || len(result.Files) != len(expected)+1 || !containsFile(result.Files, filepath.Join(adapter.SubAgentsDir(home), nativeagents.OwnershipLedgerFilename)) {
				t.Fatalf("unexpected install result: %+v", result)
			}
			entries, err := os.ReadDir(adapter.SubAgentsDir(home))
			if err != nil {
				t.Fatal(err)
			}
			if len(entries) != len(expected)+1 {
				t.Fatalf("installed %d entries, want %d agents plus ledger", len(entries), len(expected)+1)
			}
			for name, want := range expected {
				if strings.HasPrefix(name, "sdd-") {
					t.Fatal("SDD asset in retained fixture")
				}
				path := filepath.Join(adapter.SubAgentsDir(home), name)
				data, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				if got := fmt.Sprintf("%x", sha256.Sum256(data)); got != want {
					t.Errorf("%s hash: got %s want %s", name, got, want)
				}
			}
			second, err := nativeagents.InstallNativeAgents(home, adapter, opts)
			if err != nil {
				t.Fatal(err)
			}
			if second.Changed || len(second.Files) != 0 {
				t.Fatalf("second install changed files: %+v", second)
			}
		})
		count += len(expected)
	}
	if count != 7 {
		t.Fatalf("fixture has %d paths, want 7", count)
	}
}

// A v3.x Kimi gentleman.yaml predates the ownership ledger and declares every
// SDD subagent by path. Its released bytes are Gentle AI's, so the installer
// rewrites it; any other bytes stay preserved as before (#5253).
func TestKimiInstallRewritesReleasedPreLedgerParent(t *testing.T) {
	released, err := os.ReadFile(filepath.Join("..", "legacyassets", "testdata", "v3.7.0", "kimi-gentleman.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	adapter, err := agents.NewAdapter(model.AgentKimi)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name      string
		content   []byte
		rewritten bool
	}{
		{"released v3 bytes", released, true},
		{"edited v3 bytes", append(append([]byte(nil), released...), "    mine:\n      path: ./mine.yaml\n"...), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			path := filepath.Join(adapter.SubAgentsDir(home), "gentleman.yaml")
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, tc.content, 0o644); err != nil {
				t.Fatal(err)
			}
			result, err := nativeagents.InstallNativeAgents(home, adapter, nativeagents.InstallOptions{})
			if err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !tc.rewritten {
				if string(got) != string(tc.content) || !containsPath(result.Skipped, path) {
					t.Fatalf("edited parent was not preserved: %+v", result)
				}
				return
			}
			if string(got) == string(tc.content) || containsPath(result.Skipped, path) {
				t.Fatalf("released v3 parent was not rewritten: %+v", result)
			}
			ledger := readOwnershipLedger(t, filepath.Join(adapter.SubAgentsDir(home), nativeagents.OwnershipLedgerFilename))
			if ledger.Files["gentleman.yaml"] == "" {
				t.Fatal("rewritten parent not recorded in the ownership ledger")
			}
		})
	}
}
