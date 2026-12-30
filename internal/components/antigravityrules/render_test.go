package antigravityrules

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/PeterRDev3l0per/yiz-ai/internal/agents/antigravity"
	"github.com/PeterRDev3l0per/yiz-ai/internal/components/agentguidance"
	"github.com/PeterRDev3l0per/yiz-ai/internal/components/brain"
	"github.com/PeterRDev3l0per/yiz-ai/internal/components/communitytool"
	"github.com/PeterRDev3l0per/yiz-ai/internal/components/filemerge"
	"github.com/PeterRDev3l0per/yiz-ai/internal/components/persona"
	"github.com/PeterRDev3l0per/yiz-ai/internal/model"
)

// staged runs the real writers, with rules of the owner of the given size.
func staged(t *testing.T, home string, owner int) string {
	t.Helper()
	adapter := antigravity.NewAdapter()
	if _, err := persona.Inject(home, adapter, model.PersonaMexicana); err != nil {
		t.Fatal(err)
	}
	if _, err := brain.Inject(home, adapter); err != nil {
		t.Fatal(err)
	}
	if _, err := agentguidance.InjectRoutingWithOptions(home, model.AgentAntigravity, agentguidance.RoutingOptions{}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(StagingPath(home))
	if err != nil {
		t.Fatal(err)
	}
	text := filemerge.InjectMarkdownSection(string(data), "codegraph-guidance", communitytool.CodeGraphGuidanceMarkdown())
	rule := "## Rule of the owner\n\n" + strings.Repeat("Always do what the owner wrote here. ", 40) + "\n\n"
	return filemerge.InjectMarkdownSection(text, "preferences", strings.Repeat(rule, owner/len(rule)+1))
}

func split(rules []Rule) (always, later string, inline int) {
	for _, rule := range rules {
		if body, ok := strings.CutPrefix(rule.Content, alwaysHeader); ok {
			always += body
			inline += len(rule.Content)
			continue
		}
		later += rule.Content
	}
	return always, later, inline
}

func TestRenderKeepsWhatMattersAlwaysLoaded(t *testing.T) {
	rules := Render(staged(t, t.TempDir(), 25000))
	always, later, inline := split(rules)
	t.Logf("%d bytes always loaded, in %d files", inline, len(rules))
	if inline > alwaysBudget {
		t.Errorf("%d bytes always loaded, want at most %d", inline, alwaysBudget)
	}
	if strings.Contains(later, "## Rule of the owner") {
		t.Error("some rules of the owner are not always loaded")
	}
	for _, want := range []string{
		"## Secrets and security (NON-NEGOTIABLE)", "## Remote operation authorization", "## Documents up to date (NON-NEGOTIABLE)",
		"## Reply language", "### ODD protocol", "### Task Size", "### SESSION START", "### PROACTIVE SAVE TRIGGERS",
	} {
		if !strings.Contains(always, want) {
			t.Errorf("%q is not always loaded", want)
		}
	}
	if !strings.Contains(later, "### Delegation Rules") {
		t.Error("the delegation rules are missing")
	}
}

// Nothing of the guidance is lost or cut, whatever its size.
func TestRenderLosesNothing(t *testing.T) {
	header := regexp.MustCompile(`\A---\ntrigger: (?:always_on|model_decision\ndescription: "[^"\n]+")\n---\n\n`)
	for _, owner := range []int{0, 25000, 90000} {
		staging := staged(t, t.TempDir(), owner)
		var got []string
		for _, rule := range Render(staging) {
			if len(rule.Content) > maxFile {
				t.Errorf("%s has %d bytes and Antigravity cuts it at %d", rule.Name, len(rule.Content), maxFile)
			}
			if !ownedRule.MatchString(rule.Name) || !managedHeader.MatchString(rule.Content) || !header.MatchString(rule.Content) {
				t.Errorf("%s would not be recognised as a rule of yiz-ai", rule.Name)
			}
			got = append(got, strings.Fields(header.ReplaceAllString(rule.Content, ""))...)
		}
		want := strings.Fields(marker.ReplaceAllString(staging, ""))
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("owner %d: %d words published, want %d", owner, len(got), len(want))
		}
	}
}

func TestRenderSplitsOneHugeBlock(t *testing.T) {
	body := strings.Repeat("ñandú ", 10000)
	text := filemerge.InjectMarkdownSection("", "preferences", body)
	joined := ""
	for _, rule := range Render(text) {
		if len(rule.Content) > maxFile {
			t.Errorf("%s has %d bytes", rule.Name, len(rule.Content))
		}
		if !strings.Contains(rule.Content, "ñ") || strings.ContainsRune(rule.Content, '�') {
			t.Errorf("%s was cut inside a letter", rule.Name)
		}
		_, part, _ := strings.Cut(rule.Content, "\n---\n\n")
		joined += strings.TrimSuffix(part, "\n")
	}
	if strings.ReplaceAll(joined, " ", "") != strings.ReplaceAll(body, " ", "") {
		t.Error("the text changed")
	}
}

func TestPublishKeepsRulesOfTheUser(t *testing.T) {
	home := t.TempDir()
	dir := RulesDir(home)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	mine := map[string]string{"mine.md": "---\ntrigger: always_on\n---\nmine\n", "yiz-ai-01-mine.md": "without the header\n"}
	for name, text := range mine {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Dir(StagingPath(home)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(StagingPath(home), []byte(staged(t, home, 1000)), 0o644); err != nil {
		t.Fatal(err)
	}
	first, err := Publish(home)
	if err != nil || len(first) == 0 {
		t.Fatalf("Publish() = %v, %v", first, err)
	}
	if again, err := Publish(home); err != nil || len(again) != 0 {
		t.Fatalf("second Publish() = %v, %v, want no change", again, err)
	}
	if err := os.Remove(StagingPath(home)); err != nil {
		t.Fatal(err)
	}
	if removed, err := Publish(home); err != nil || len(removed) != len(first) {
		t.Fatalf("Publish() without guidance = %v, %v", removed, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != len(mine) {
		t.Fatalf("left %v, %v", entries, err)
	}
	for name, text := range mine {
		if data, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(data) != text {
			t.Errorf("%s = %q, %v", name, data, err)
		}
	}
}
