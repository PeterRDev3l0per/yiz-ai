package command

import (
	"slices"
	"strings"
	"testing"
)

func TestWordsFindsEveryCommand(t *testing.T) {
	for line, want := range map[string][]string{
		`git commit -m "a && b" && ls`: {"git|commit|-m|a && b", "ls"},
		`FOO=1 env BAR=2 git push`:     {"FOO=1|env|BAR=2|git|push", "git|push"},
		`echo $(git push)`:             {"echo|$", "git|push"},
		`bash -lc 'cd x; git push'`:    {"bash|-lc|cd x; git push", "cd|x", "git|push"},
		"bash <<EOF\ngit push\nEOF\n":  {"bash", "git|push"},
		`sh -c "sh -c 'git push'"`:     {"sh|-c|sh -c 'git push'", "sh|-c|git push", "git|push"},
	} {
		all, whole := Words(line)
		var got []string
		for _, words := range all {
			got = append(got, strings.Join(words, "|"))
		}
		if !whole || !slices.Equal(got, want) {
			t.Errorf("Words(%q) = %q, %v, want %q", line, got, whole, want)
		}
	}
	if _, whole := Words(`git commit -m "never closed`); whole {
		t.Error("a line that never ends counts as read")
	}
}
