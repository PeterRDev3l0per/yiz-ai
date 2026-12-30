// Package antigravityrules publishes the guidance of yiz-ai as global rules of
// Google Antigravity.
//
// Antigravity cuts a rule file at 24,000 bytes, and every rule that is always
// loaded shares 20,000 tokens; past that it chooses by itself what to drop. So
// yiz-ai chooses first: what protects the user and the user's own rules stay
// loaded, and the rest is read when the work needs it.
// https://antigravity.google/docs/rules-workflows
package antigravityrules

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/PeterRDev3l0per/yiz-ai/internal/components/geminimodules"
)

const (
	maxFile = 24000
	// alwaysBudget is what gentle-ai measured to stay loaded with the CLI
	// 1.4.12, with some room for the rules of the user.
	alwaysBudget = 54000
	alwaysHeader = "---\ntrigger: always_on\n---\n\n"
)

// Rule is one file of global rules.
type Rule struct{ Name, Content string }

// priority orders the guidance by what must stay loaded. An empty heading
// stands for the whole section.
var priority = []struct{ section, heading string }{
	{"agent-routing", "Secrets and security"},
	{"agent-routing", "Remote operation authorization"},
	{"agent-routing", "Documents up to date"},
	{"preferences", ""},
	{"persona", ""},
	{"agent-routing", "Implementation Routing"},
	{"agent-routing", "ODD protocol"},
	{"agent-routing", "Task Size"},
	{"brain-protocol", ""},
	{"codegraph-guidance", ""},
	{"agent-routing", ""},
}

// readWhen tells the assistant when to open what is not loaded.
var readWhen = map[string]string{
	"orchestrator":       "before delegating work, launching a subagent, or relaying a blocking question",
	"agent-routing":      "before implementing a large change, delegating it, or delivering it",
	"brain-protocol":     "before saving or searching memories, and before ending a session",
	"codegraph-guidance": "before exploring the structure of a codebase",
	"preferences":        "before any work: these are the rules of the owner",
}

var marker = regexp.MustCompile(`(?m)^<!-- /?yiz-ai:[A-Za-z0-9_.-]+ -->\n?`)

type block struct {
	section int
	id      string
	text    string
	always  bool
}

// Render turns the staged guidance into rule files.
func Render(staging string) []Rule {
	sections := geminimodules.Sections(staging)
	var blocks []block
	for i, section := range sections {
		for _, text := range headingBlocks(marker.ReplaceAllString(section.Body, "")) {
			for _, part := range pack([]string{text}, maxFile-len(laterHeader(section.ID))) {
				blocks = append(blocks, block{section: i, id: section.ID, text: part})
			}
		}
	}
	chooseAlways(blocks)

	var rules []Rule
	for i, section := range sections {
		for _, always := range []bool{true, false} {
			header, name := alwaysHeader, fmt.Sprintf("yiz-ai-%02d-%s", i+1, section.ID)
			if !always {
				header, name = laterHeader(section.ID), name+"-more"
			}
			var texts []string
			for _, one := range blocks {
				if one.section == i && one.always == always {
					texts = append(texts, one.text)
				}
			}
			for n, body := range pack(texts, maxFile-len(header)) {
				if strings.TrimSpace(body) == "" {
					continue
				}
				file := name
				if n > 0 {
					file += fmt.Sprintf("-%d", n+1)
				}
				rules = append(rules, Rule{Name: file + ".md", Content: header + body})
			}
		}
	}
	return rules
}

// chooseAlways fills the budget in order of priority. When a block does not
// fit, the rest of its group waits too, so what is loaded has no gaps.
func chooseAlways(blocks []block) {
	// Each section may need two files, and each file its header.
	left := alwaysBudget - 2*len(alwaysHeader)*8
	take := func(match func(block) bool) {
		for i := range blocks {
			if blocks[i].always || !match(blocks[i]) {
				continue
			}
			if len(blocks[i].text) > left {
				return
			}
			blocks[i].always = true
			left -= len(blocks[i].text)
		}
	}
	for _, want := range priority {
		take(func(one block) bool {
			return one.id == want.section && (want.heading == "" || strings.HasPrefix(heading(one.text), want.heading))
		})
	}
	take(func(block) bool { return true })
}

func laterHeader(id string) string {
	when := readWhen[id]
	if when == "" {
		when = "when the work involves " + id
	}
	return "---\ntrigger: model_decision\ndescription: \"yiz-ai " + id + " guidance. Read this file " + when + ".\"\n---\n\n"
}

// pack joins texts into bodies of at most limit bytes. A text that is larger on
// its own is cut between lines and, when a line is too long, between letters.
func pack(texts []string, limit int) []string {
	var bodies []string
	current := ""
	add := func(piece string) {
		if current != "" && len(current)+len(piece) > limit {
			bodies = append(bodies, current)
			current = ""
		}
		current += piece
	}
	for _, text := range texts {
		if len(text) <= limit {
			add(text)
			continue
		}
		for line := range strings.SplitAfterSeq(text, "\n") {
			for len(line) > limit {
				cut := limit
				for !utf8.RuneStart(line[cut]) {
					cut--
				}
				add(line[:cut])
				line = line[cut:]
			}
			add(line)
		}
	}
	if current != "" {
		bodies = append(bodies, current)
	}
	return bodies
}

// headingBlocks cuts a text before each heading outside a code block.
func headingBlocks(body string) []string {
	var blocks []string
	start, at, fenced := 0, 0, false
	for line := range strings.SplitAfterSeq(body, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			fenced = !fenced
		}
		if !fenced && heading(line) != "" && at > start {
			blocks = append(blocks, body[start:at])
			start = at
		}
		at += len(line)
	}
	return slices.DeleteFunc(append(blocks, body[start:]), func(text string) bool { return strings.TrimSpace(text) == "" })
}

// heading returns the title of a text that starts with one of the first three
// levels.
func heading(text string) string {
	line, _, _ := strings.Cut(text, "\n")
	for _, level := range []string{"# ", "## ", "### "} {
		if title, ok := strings.CutPrefix(line, level); ok {
			return strings.TrimSpace(title)
		}
	}
	return ""
}
