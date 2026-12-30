package assets

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"
)

// Claude reads the persona section and the output style together; the other
// agents read one self-contained persona file.
var mexicanaChannels = map[string][]string{
	"claude":   {"claude/persona-mexicana.md", "claude/output-style-yiz.md"},
	"generic":  {"generic/persona-mexicana.md"},
	"opencode": {"opencode/persona-mexicana.md"},
}

func TestMexicanaPersonaCarriesItsRules(t *testing.T) {
	for name, paths := range mexicanaChannels {
		t.Run(name, func(t *testing.T) {
			var content string
			for _, path := range paths {
				content += MustRead(path) + "\n"
			}
			for _, required := range []string{
				"ONLY your reply text in chat",
				"artifacts default to English",
				"neutral professional Spanish",
				"Reply in the language of the user's latest own message",
				"plain natural English",
				"Mexican Spanish",
				"`tú`",
				"analogy",
				"technical name second",
				"one question at a time",
				"Verify before agreeing",
				"Never invent a result",
				`Never add "Co-Authored-By"`,
			} {
				if !strings.Contains(content, required) {
					t.Errorf("missing rule %q", required)
				}
			}
		})
	}
}

var (
	voseo       = regexp.MustCompile(`(?i)\b(vos|decime|podés|tenés|querés|haceme|dale|che|boludo|laburo|quilombo|rioplatense|voseo)\b`)
	oldPersona  = regexp.MustCompile(`GDE|MVP|drill sergeant|(?i:\*\*gentleman\*\*|gentleman output)`)
	forbidsThem = regexp.MustCompile(`(?i)\bnever\b|\bdo not use\b`)
)

// Voseo may appear in a managed persona only on a line that forbids it.
func TestManagedPersonasContainNoVoseo(t *testing.T) {
	checked := 0
	err := fs.WalkDir(FS, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.Contains(path, "/persona-") && !strings.Contains(path, "/output-style-") {
			return err
		}
		checked++
		for i, line := range strings.Split(MustRead(path), "\n") {
			if word := voseo.FindString(line); word != "" && !forbidsThem.MatchString(line) {
				t.Errorf("%s:%d uses %q: %s", path, i+1, word, line)
			}
			if word := oldPersona.FindString(line); word != "" && !strings.Contains(path, "neutral.md") {
				t.Errorf("%s:%d keeps the old character (%q): %s", path, i+1, word, line)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if checked < 7 {
		t.Fatalf("checked %d persona assets, want at least 7", checked)
	}
}
