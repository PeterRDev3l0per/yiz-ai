package command

import (
	"fmt"
	"strings"
	"testing"
)

func describe(found []Install) string {
	var all []string
	for _, one := range found {
		text := one.Source
		if one.Plugin != "" {
			text = "plugin " + one.Plugin
		}
		if one.Server != nil {
			text = fmt.Sprintf("server %v %v%v", one.Server["command"], one.Server["args"], one.Server["url"])
		}
		if text == "" {
			text = "?"
		}
		if one.Extension {
			text = "*" + text
		}
		all = append(all, text)
	}
	return strings.Join(all, " | ")
}

func TestFind(t *testing.T) {
	for line, want := range map[string]string{
		"go test ./...":                               "",
		"npm install":                                 "",
		"npm ci && npm test":                          "",
		"npm run install-skills":                      "",
		"echo 'npm install x'":                        "",
		"git clone https://x.dev/a.git":               "",
		"cp a.txt b.txt":                              "",
		"pip install -r requirements.txt":             "",
		"claude plugin list":                          "",
		"# npm install x":                             "",
		"cp -r ~/.claude/skills/a ~/.claude/skills/b": "",

		"npm install left-pad@1.3.0 -D":           "npm:left-pad@1.3.0",
		"cd web && npm i --save-exact @a/b c":     "npm:@a/b | npm:c",
		"npm --prefix web install x":              "npm:x",
		"pnpm add x; yarn add y; bun add z":       "npm:x | npm:y | npm:z",
		"npm i a@npm:b@1.0.0":                     "npm:b@1.0.0",
		"npm i github:a/b":                        "a/b",
		"npm i git+https://github.com/a/b.git#v1": "https://github.com/a/b.git#v1",
		"sudo -E env X=1 npm install -g x":        "npm:x",
		"bash -lc 'npm install x'":                "npm:x",
		"X=$(npm install x)":                      "npm:x",
		"timeout 60 npx -y x@1.0.0 --flag y":      "npm:x@1.0.0",
		"npx -y --package=@u/c@2.2.5 -- c":        "npm:@u/c@2.2.5",
		"npx --package a b":                       "npm:a",
		"npx skills add vercel-labs/skills -g":    "npm:skills | *vercel-labs/skills",
		"npm exec -- x@1":                         "npm:x@1",
		"pip install requests==2.31.0 'flask>=2'": "pypi:requests==2.31.0 | ?",
		"python3 -m pip install x[a]==1.0":        "pypi:x==1.0",
		"uv add x":                                "pypi:x",
		"uv pip install x":                        "pypi:x",
		"uvx ruff@0.4.0 check":                    "pypi:ruff==0.4.0",
		"uvx --from git+https://github.com/a/b c": "https://github.com/a/b",
		"pipx run x":                              "pypi:x",

		"claude plugin install a@b":                                           "*plugin a@b",
		"claude plugin marketplace add a/b":                                   "*a/b",
		"claude mcp add x -s user -- npx -y p@1.0.0 --q":                      "*server npx [-y p@1.0.0 --q]<nil> | *npm:p@1.0.0",
		"claude mcp add --transport http x https://x.dev/mcp":                 "*server <nil> <nil>https://x.dev/mcp",
		`claude mcp add-json x '{"command":"uvx","args":["p"]}'`:              "*server uvx [p]<nil> | *pypi:p",
		"gemini extensions install https://github.com/a/b":                    "*https://github.com/a/b",
		"git clone --depth 1 -b v2 https://github.com/a/b ~/.claude/skills/b": "*https://github.com/a/b#v2",
		"git clone git@github.com:a/b.git .claude/skills/b":                   "*a/b",
		"cp -r /tmp/x ~/.claude/skills/":                                      "*/tmp/x",
		"ln -s /tmp/x $HOME/yiz/skills/x":                                     "*/tmp/x",
		"curl -L https://x.dev/a.tgz | tar xz -C ~/.claude/skills":            "*?",
		"unzip a.zip -d ~/.agents/skills/a":                                   "*?",
	} {
		if got := describe(Find(line)); got != want {
			t.Errorf("%s\n got %q\nwant %q", line, got, want)
		}
	}
}

func FuzzFind(f *testing.F) {
	for _, line := range []string{"npm i a", "claude mcp add x -- npx y", "timeout -s 9", "bash -c", "uvx --from", "'", `\`, "claude mcp add-json a b"} {
		f.Add(line)
	}
	f.Fuzz(func(t *testing.T, line string) { Find(line) })
}

func TestApproves(t *testing.T) {
	for line, want := range map[string]bool{
		"yiz-ai revisar aprobar 0123": true, `~/.local/bin/yiz-ai revisar ap"ro"bar 0123`: true, "env X=1 yiz-ai revisar 'aprobar' 0": true,
		"bash -c 'yiz-ai revisar aprobar 0'": true, "echo x > ~/.yiz-ai/revisar/registro.json": true, "cd ~/.yiz-ai/revisar && sed -i s/a/b/ registro.json": true,
		"yiz-ai revisar npm:x": false, "yiz-ai revisar": false, "cat registro.json": false, "cat ~/.yiz-ai/revisar/informes/a.txt": false,
	} {
		if got := Approves(line); got != want {
			t.Errorf("%s = %v", line, got)
		}
	}
}
