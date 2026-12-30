package permissions

import (
	"encoding/json"
	"path"
	"regexp"
	"slices"
	"strings"
	"sync"
	"unicode"
)

// Effect is what the default rules say about an action.
type Effect int

const (
	// NoRule leaves the decision to the assistant and its user.
	NoRule Effect = iota
	// Ask prompts, unless the user already allowed that command for good.
	Ask
	// AlwaysAsk prompts every time: it protects yiz-ai itself.
	AlwaysAsk
	// Deny blocks.
	Deny
)

type rule struct {
	tool   string
	effect Effect
	match  *regexp.Regexp
}

// rules reads the rules of Claude Code, so an assistant without such a list
// enforces the same one through its hook.
var rules = sync.OnceValue(func() []rule {
	var settings struct {
		Permissions struct{ Ask, Deny []string }
	}
	if err := json.Unmarshal(claudeCodeOverlayJSON, &settings); err != nil {
		panic(err)
	}
	var all []rule
	add := func(effect Effect, texts []string) {
		for _, text := range texts {
			tool, pattern, _ := strings.Cut(strings.TrimSuffix(text, ")"), "(")
			one := rule{tool: tool, effect: effect}
			if effect == Ask && slices.Contains(addedClaudeCodeRules["ask"], text) {
				one.effect = AlwaysAsk
			}
			if tool == "Bash" {
				one.match = commandPattern(pattern)
			} else {
				one.match = pathPattern(pattern)
			}
			all = append(all, one)
		}
	}
	add(Deny, settings.Permissions.Deny)
	add(Ask, settings.Permissions.Ask)
	return all
})

func commandPattern(pattern string) *regexp.Regexp {
	base, open := strings.CutSuffix(pattern, " *")
	text := strings.ReplaceAll(regexp.QuoteMeta(base), `\*`, ".*")
	if open {
		text += "( .*)?"
	}
	return regexp.MustCompile("(?s)^" + text + "$")
}

// pathPattern reads a rule for files. One without a folder covers every folder,
// and case is ignored because some systems do.
func pathPattern(pattern string) *regexp.Regexp {
	pattern = strings.TrimPrefix(pattern, "**/")
	start := "(?is)^(?:.*/)?"
	if strings.HasPrefix(pattern, "~/") {
		start = "(?is)^"
	}
	text := regexp.QuoteMeta(pattern)
	text = strings.ReplaceAll(text, `\*\*`, "\x00")
	text = strings.ReplaceAll(text, `\*`, "[^/]*")
	return regexp.MustCompile(start + strings.ReplaceAll(text, "\x00", ".*") + "$")
}

func decide(tool, value string) Effect {
	effect := NoRule
	for _, one := range rules() {
		if one.tool == tool && one.effect > effect && one.match.MatchString(value) {
			effect = one.effect
		}
	}
	return effect
}

// ForCommand says what the rules decide about one command, given as its words.
// The spaces inside a word are not separators, so a quoted text never looks
// like an option.
func ForCommand(words []string) Effect {
	flat := make([]string, len(words))
	for i, word := range words {
		flat[i] = strings.Map(func(r rune) rune {
			if unicode.IsSpace(r) {
				return '\x00'
			}
			return r
		}, word)
	}
	return decide("Bash", strings.Join(flat, " "))
}

// ForFile says what the rules decide about reading or writing a file. The path
// is absolute and uses slashes.
func ForFile(home, file string, write bool) Effect {
	tool := "Read"
	if write {
		tool = "Edit"
	}
	file = path.Clean(file)
	effect := decide(tool, file)
	// Case is ignored, as Windows and macOS do.
	if start := strings.TrimSuffix(home, "/") + "/"; len(file) > len(start) && strings.EqualFold(file[:len(start)], start) {
		effect = max(effect, decide(tool, "~/"+file[len(start):]))
	}
	return effect
}
