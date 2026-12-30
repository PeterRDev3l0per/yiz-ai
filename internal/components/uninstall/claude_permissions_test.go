package uninstall

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/PeterRDev3l0per/yiz-ai/internal/agents/claude"
	"github.com/PeterRDev3l0per/yiz-ai/internal/components/permissions"
	"github.com/PeterRDev3l0per/yiz-ai/internal/model"
)

// Uninstalling takes back what the permissions component wrote and nothing
// else: the user's own rules and mode stay.
func TestUninstallKeepsTheUsersClaudePermissions(t *testing.T) {
	for name, tc := range map[string]struct {
		before string
		add    string
		want   string
	}{
		"nothing of the user": {before: `{"mine":1}`, want: `{"mine":1}`},
		"own deny, mode and allow": {
			before: `{"permissions":{"defaultMode":"plan","ask":[],"deny":["Bash(foo)"],"allow":["Read(a)"]}}`,
			want:   `{"permissions":{"defaultMode":"plan","ask":[],"deny":["Bash(foo)"],"allow":["Read(a)"]}}`,
		},
		"own rules equal to a default": {
			before: `{"permissions":{"defaultMode":"default","ask":["Bash(git push *)"],"deny":["Read(.env)"]}}`,
			want:   `{"permissions":{"defaultMode":"default","ask":["Bash(git push *)"],"deny":["Read(.env)"]}}`,
		},
		"explicit empty deny":          {before: `{"permissions":{"defaultMode":"default","ask":["Bash(mine)"],"deny":[]}}`, want: `{"permissions":{"defaultMode":"default","ask":["Bash(mine)"],"deny":[]}}`},
		"rule added after the install": {before: `{"mine":1}`, add: "Bash(later)", want: `{"mine":1,"permissions":{"ask":["Bash(later)"],"deny":["Bash(later)"]}}`},
	} {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			path := filepath.Join(home, ".claude", "settings.json")
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(tc.before), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := permissions.Inject(home, claude.NewAdapter()); err != nil {
				t.Fatal(err)
			}
			if tc.add != "" {
				settings := readJSONMap(t, path)
				perms := settings["permissions"].(map[string]any)
				perms["deny"] = append(perms["deny"].([]any), tc.add)
				perms["ask"] = append(perms["ask"].([]any), tc.add)
				raw, err := json.Marshal(settings)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, raw, 0o600); err != nil {
					t.Fatal(err)
				}
			}

			svc, err := NewService(home, t.TempDir(), "dev")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := svc.PartialUninstall([]model.AgentID{model.AgentClaudeCode}, []model.ComponentID{model.ComponentPermission}); err != nil {
				t.Fatal(err)
			}

			var want map[string]any
			if err := json.Unmarshal([]byte(tc.want), &want); err != nil {
				t.Fatal(err)
			}
			if got := readJSONMap(t, path); !reflect.DeepEqual(got, want) {
				t.Errorf("settings after uninstall = %v, want %v", got, want)
			}
		})
	}
}

func readJSONMap(t *testing.T, path string) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var value map[string]any
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatal(err)
	}
	return value
}
