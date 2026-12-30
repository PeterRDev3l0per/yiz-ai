package cli

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PeterRDev3l0per/yiz-ai/internal/agents/claude"
	"github.com/PeterRDev3l0per/yiz-ai/internal/components/persona"
	"github.com/PeterRDev3l0per/yiz-ai/internal/model"
	"github.com/PeterRDev3l0per/yiz-ai/internal/system"
)

var errInjectedRetiredStyleRemoval = errors.New("injected retired output style removal failure")

// outputStyleTransitionFixture is a Claude home with the Yiz persona
// applied, plus a user-owned output style and an unrelated settings key.
type outputStyleTransitionFixture struct {
	home      string
	yiz       string
	neutral   string
	settings  string
	userStyle string
	before    map[string][]byte
}

func newOutputStyleTransitionFixture(t *testing.T, home string) outputStyleTransitionFixture {
	t.Helper()
	claudeDir := filepath.Join(home, ".claude")
	f := outputStyleTransitionFixture{
		home:      home,
		yiz:       filepath.Join(claudeDir, "output-styles", "yiz.md"),
		neutral:   filepath.Join(claudeDir, "output-styles", "neutral.md"),
		settings:  filepath.Join(claudeDir, "settings.json"),
		userStyle: filepath.Join(claudeDir, "output-styles", "user-owned.md"),
	}
	mustWriteFile(t, f.settings, []byte(`{"permissions":{"allow":["Read"]}}`))
	mustWriteFile(t, f.userStyle, []byte("user-owned style\n"))

	if _, err := persona.Inject(home, claude.NewAdapter(), model.PersonaMexicana); err != nil {
		t.Fatalf("Inject(yiz) error = %v", err)
	}

	f.before = map[string][]byte{}
	for _, path := range []string{f.yiz, f.settings, f.userStyle, filepath.Join(claudeDir, "CLAUDE.md")} {
		content, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("precondition: read %s: %v", path, err)
		}
		f.before[path] = content
	}
	if !strings.Contains(string(f.before[f.settings]), `"outputStyle": "Yiz"`) {
		t.Fatalf("precondition: settings do not select Yiz: %s", f.before[f.settings])
	}
	if _, err := os.Stat(f.neutral); !os.IsNotExist(err) {
		t.Fatalf("precondition: neutral output style should be absent, stat err=%v", err)
	}
	return f
}

// failRetiredStyleRemoval makes the real persona injection fail when it
// removes the retired yiz.md, after the Neutral style and settings have
// been published. reached records that the removal was attempted in that state.
// Every other removal goes through os.Remove.
func (f outputStyleTransitionFixture) failRetiredStyleRemoval(t *testing.T, reached *bool) {
	t.Helper()
	persona.SetRemoveForTest(t, func(path string) error {
		if path != f.yiz {
			return os.Remove(path)
		}
		settings, err := os.ReadFile(f.settings)
		if err != nil {
			return err
		}
		if _, err := os.Stat(f.neutral); err == nil && strings.Contains(string(settings), `"outputStyle": "Neutral"`) {
			*reached = true
		}
		return errInjectedRetiredStyleRemoval
	})
}

func (f outputStyleTransitionFixture) assertRestored(t *testing.T) {
	t.Helper()
	for path, want := range f.before {
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("after rollback: read %s: %v", path, err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("after rollback %s = %q, want exact before-image %q", path, got, want)
		}
	}
	if _, err := os.Stat(f.neutral); !os.IsNotExist(err) {
		t.Fatalf("after rollback a partially published neutral output style remains, stat err=%v", err)
	}
}

func TestInstallRollsBackOutputStyleSwitchWhenRetiredStyleRemovalFails(t *testing.T) {
	home := installTestHome(t)
	f := newOutputStyleTransitionFixture(t, home)

	reached := false
	f.failRetiredStyleRemoval(t, &reached)

	_, err := RunInstall([]string{"--agent", "claude-code", "--component", "persona", "--persona", "neutral"}, system.DetectionResult{})
	if !errors.Is(err, errInjectedRetiredStyleRemoval) {
		t.Fatalf("RunInstall() error = %v, want injected retired style removal failure", err)
	}
	if !reached {
		t.Fatal("injection never published the Neutral style and settings before failing")
	}
	f.assertRestored(t)
}

func TestSyncRollsBackOutputStyleSwitchWhenRetiredStyleRemovalFails(t *testing.T) {
	f := newOutputStyleTransitionFixture(t, t.TempDir())
	selection := model.Selection{
		Agents:     []model.AgentID{model.AgentClaudeCode},
		Components: []model.ComponentID{model.ComponentPersona},
		Persona:    model.PersonaNeutral,
	}

	reached := false
	f.failRetiredStyleRemoval(t, &reached)

	if _, err := RunSyncWithSelection(f.home, selection); !errors.Is(err, errInjectedRetiredStyleRemoval) {
		t.Fatalf("RunSyncWithSelection() error = %v, want injected retired style removal failure", err)
	}
	if !reached {
		t.Fatal("injection never published the Neutral style and settings before failing")
	}
	f.assertRestored(t)

	// Once removal succeeds, the switch completes and a rerun is a no-op.
	persona.SetRemoveForTest(t, os.Remove)
	if _, err := RunSyncWithSelection(f.home, selection); err != nil {
		t.Fatalf("recovery RunSyncWithSelection() error = %v", err)
	}
	if _, err := os.Stat(f.yiz); !os.IsNotExist(err) {
		t.Fatalf("recovery sync left retired yiz output style, stat err=%v", err)
	}
	if _, err := os.Stat(f.neutral); err != nil {
		t.Fatalf("recovery sync did not publish neutral output style: %v", err)
	}
	if got, err := os.ReadFile(f.userStyle); err != nil || !bytes.Equal(got, f.before[f.userStyle]) {
		t.Fatalf("recovery sync changed user-owned output style = %q, err=%v", got, err)
	}
	if got, err := os.ReadFile(f.settings); err != nil || !strings.Contains(string(got), `"Read"`) {
		t.Fatalf("recovery sync dropped unrelated permissions from settings = %s, err=%v", got, err)
	}
	settled := map[string][]byte{}
	for path := range f.before {
		if path == f.yiz {
			continue
		}
		settled[path] = nil
	}
	settled[f.neutral] = nil
	for path := range settled {
		content, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("after recovery: read %s: %v", path, err)
		}
		settled[path] = content
	}
	second, err := RunSyncWithSelection(f.home, selection)
	if err != nil {
		t.Fatalf("second RunSyncWithSelection() error = %v", err)
	}
	if second.FilesChanged != 0 || !second.NoOp {
		t.Fatalf("second sync files changed = %d, no-op = %t; want idempotent no-op", second.FilesChanged, second.NoOp)
	}
	if _, err := os.Stat(f.yiz); !os.IsNotExist(err) {
		t.Fatalf("second sync restored retired yiz output style, stat err=%v", err)
	}
	for path, want := range settled {
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("after second sync: read %s: %v", path, err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("second sync changed %s = %q, want %q", path, got, want)
		}
	}
}
