// Package command recognises the shell commands that install something, so
// that it can be reviewed before it runs.
package command

import (
	"encoding/json"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Install is one thing that a command would bring to this computer.
type Install struct {
	// Source is what "yiz-ai revisar" understands. Empty when it is unknown.
	Source string
	// Plugin is "name@marketplace", whose source is in the marketplace list.
	Plugin string
	// Server is an MCP server that would be added.
	Server map[string]any
	// Extension is true for what the assistant itself loads, and false for a
	// package of a project.
	Extension bool
}

var (
	assignment = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)
	shortRepo  = regexp.MustCompile(`^[\w.-]+/[\w.-]+$`)
	pyVersion  = regexp.MustCompile(`^([A-Za-z0-9][A-Za-z0-9._-]*)(?:\[[^\]]*\])?(?:==([\w.+!-]+))?$`)
	skillsDir  = regexp.MustCompile(`(?:^|/)(?:\.claude/(?:skills|plugins|agents|commands)|\.agents/skills|\.codex/skills|\.gemini/(?:config/|antigravity-cli/)?skills|\.config/opencode/(?:skills?|plugins?)|yiz/skills)(?:/|$)`)
	wrappers   = []string{"sudo", "env", "command", "exec", "nohup", "time", "nice", "builtin", "xargs", "then", "do", "else", "!", "{", "("}
)

// Find returns what a command line installs, in order and without repeats.
func Find(line string) []Install { return find(line, 0) }

func find(line string, depth int) []Install {
	var found []Install
	for _, words := range split(line) {
		words = unwrap(words)
		if len(words) == 0 {
			continue
		}
		program, args := filepath.Base(words[0]), words[1:]
		if depth < 3 && slices.Contains([]string{"sh", "bash", "zsh", "dash", "eval"}, program) {
			for i, arg := range args {
				if program == "eval" || strings.HasPrefix(arg, "-") && strings.HasSuffix(arg, "c") && i+1 < len(args) {
					next := strings.Join(args, " ")
					if program != "eval" {
						next = args[i+1]
					}
					found = append(found, find(next, depth+1)...)
					break
				}
			}
			continue
		}
		found = append(found, one(program, args)...)
	}
	var all []Install
	for _, item := range found {
		if !slices.ContainsFunc(all, func(old Install) bool {
			return item.Server == nil && old.Server == nil && old.Source == item.Source && old.Plugin == item.Plugin
		}) {
			all = append(all, item)
		}
	}
	return all
}

// Approves reports whether a line gives the owner's yes to an extension, or
// touches the list where it is kept.
func Approves(line string) bool {
	for _, words := range split(line) {
		at := slices.Index(words, "revisar")
		if at > 0 && strings.HasPrefix(filepath.Base(words[at-1]), "yiz-ai") && slices.Contains(words[at:], "aprobar") {
			return true
		}
		for _, word := range words {
			if strings.HasSuffix(word, "registro.json") && strings.Contains(line, ".yiz-ai") || strings.Contains(word, "yiz-ai revisar aprobar") || strings.Contains(word, ".yiz-ai/revisar") && strings.Contains(word, "*") {
				return true
			}
		}
	}
	return false
}

// split cuts a line into its commands and words, as a shell does. Expansions
// stay as they are written, so what depends on them is not recognised.
func split(line string) [][]string {
	var all [][]string
	var words []string
	var word strings.Builder
	open, quote := false, rune(0)
	endWord := func() {
		if open {
			words = append(words, word.String())
		}
		word.Reset()
		open = false
	}
	endCommand := func() {
		endWord()
		if len(words) > 0 {
			all = append(all, words)
		}
		words = nil
	}
	runes := []rune(line)
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		switch {
		case quote == '\'' && r != '\'', quote == '"' && r != '"' && r != '\\':
			word.WriteRune(r)
		case quote != 0 && r == quote:
			quote = 0
		case r == '\\' && i+1 < len(runes):
			i++
			if runes[i] != '\n' {
				word.WriteRune(runes[i])
				open = true
			}
		case r == '\'' || r == '"':
			quote, open = r, true
		case strings.ContainsRune(";|&\n()`", r):
			endCommand()
		case r == '#' && !open:
			for i+1 < len(runes) && runes[i+1] != '\n' {
				i++
			}
		case r == ' ' || r == '\t' || r == '\r':
			endWord()
		default:
			word.WriteRune(r)
			open = true
		}
	}
	endCommand()
	return all
}

// unwrap removes what goes before the real program.
func unwrap(words []string) []string {
	wrapped := false
	for len(words) > 0 {
		word := words[0]
		switch {
		case assignment.MatchString(word), slices.Contains(wrappers, filepath.Base(word)):
			wrapped = true
		case filepath.Base(word) == "timeout" && len(words) > 1:
			words = words[1:]
			for len(words) > 1 && strings.HasPrefix(words[0], "-") {
				words = words[1:]
			}
		case wrapped && strings.HasPrefix(word, "-"):
		default:
			return words
		}
		words = words[1:]
	}
	return words
}

// positional returns the arguments that are not options. withValue are the
// options whose next word is their value.
func positional(args []string, withValue ...string) []string {
	var found []string
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--":
			return append(found, args[i+1:]...)
		case slices.Contains(withValue, args[i]):
			i++
		case strings.HasPrefix(args[i], "-"):
		default:
			found = append(found, args[i])
		}
	}
	return found
}

func option(args []string, names ...string) string {
	for i, arg := range args {
		for _, name := range names {
			if arg == name && i+1 < len(args) {
				return args[i+1]
			}
			if value, ok := strings.CutPrefix(arg, name+"="); ok {
				return value
			}
		}
	}
	return ""
}

func one(program string, args []string) []Install {
	verb := ""
	if len(args) > 0 {
		verb = args[0]
	}
	is := func(options ...string) bool { return slices.Contains(options, verb) }
	switch program {
	case "npm", "pnpm", "yarn", "bun":
		rest := positional(args, "-C", "--prefix", "--cwd", "--dir", "--filter", "-w", "--workspace", "--registry", "--cache")
		if len(rest) == 0 {
			return nil
		}
		verb = rest[0]
		switch {
		case is("install", "i", "add", "in", "ins", "isntall"):
			return packages(rest[1:], false)
		case verb == "global" && len(rest) > 1 && rest[1] == "add":
			return packages(rest[2:], false)
		case is("exec", "x", "dlx"):
			return remote(slices.DeleteFunc(slices.Clone(args), func(arg string) bool { return arg == verb }))
		}
	case "npx", "bunx", "pnpx":
		return remote(args)
	case "pip", "pip2", "pip3", "pipx", "uv", "uvx", "python", "python3":
		return python(program, args)
	case "claude":
		return claude(args)
	case "gemini", "agy", "codex", "opencode":
		if rest := positional(args); len(rest) > 2 && slices.Contains([]string{"extensions", "extension", "plugin", "plugins", "skills", "skill"}, rest[0]) && slices.Contains([]string{"install", "add", "link"}, rest[1]) {
			return []Install{{Source: source(rest[2]), Extension: true}}
		}
	case "git":
		rest := positional(args, "-C", "-c", "-b", "--branch", "--depth", "-o", "--origin", "--config", "-j", "--jobs", "--reference", "--filter")
		if len(rest) > 1 && rest[0] == "clone" && inSkills(append(rest[2:], option(args, "-C"))) {
			from := source(rest[1])
			if branch := option(args, "-b", "--branch"); branch != "" && from != "" {
				from += "#" + branch
			}
			return []Install{{Source: from, Extension: true}}
		}
	case "cp", "mv", "ln", "rsync", "install":
		rest := positional(args, "-t", "--target-directory")
		if into := option(args, "-t", "--target-directory"); into != "" {
			rest = append(rest, into)
		}
		if len(rest) > 1 && inSkills(rest[len(rest)-1:]) {
			var found []Install
			for _, from := range rest[:len(rest)-1] {
				if !skillsDir.MatchString(from) { // Not one that is already there.
					found = append(found, Install{Source: from, Extension: true})
				}
			}
			return found
		}
	case "unzip", "tar", "curl", "wget", "degit", "tiged":
		if inSkills(args) {
			return []Install{{Extension: true}}
		}
	}
	return nil
}

func inSkills(paths []string) bool { return slices.ContainsFunc(paths, skillsDir.MatchString) }

// packages turns the arguments of npm into sources.
func packages(names []string, extension bool) []Install {
	var found []Install
	for _, name := range names {
		found = append(found, Install{Source: npm(name), Extension: extension})
	}
	return found
}

func npm(name string) string {
	if at := strings.Index(name, "@npm:"); at > 0 { // An alias.
		name = name[at+len("@npm:"):]
	}
	switch {
	case strings.HasPrefix(name, "."), strings.HasPrefix(name, "/"), strings.HasPrefix(name, "~"):
		return name
	case strings.HasPrefix(name, "file:"):
		return strings.TrimPrefix(name, "file:")
	case strings.Contains(name, "://"), strings.HasPrefix(name, "github:"), strings.HasPrefix(name, "git@"):
		return source(name)
	case !strings.HasPrefix(name, "@") && strings.Contains(name, "/"):
		return source(name)
	}
	return "npm:" + name
}

// source turns an address into one that the review understands.
func source(address string) string {
	address = strings.TrimPrefix(strings.TrimPrefix(address, "git+"), "github:")
	if rest, ok := strings.CutPrefix(address, "git@github.com:"); ok {
		address = strings.TrimSuffix(rest, ".git")
	}
	if rest, ok := strings.CutPrefix(address, "ssh://git@github.com/"); ok {
		address = strings.TrimSuffix(rest, ".git")
	}
	return address
}

// remote handles npx and its relatives, which download a program and run it.
func remote(args []string) []Install {
	var found []Install
	for _, name := range []string{"-p", "--package"} {
		for i, arg := range args {
			if arg == name && i+1 < len(args) {
				found = append(found, Install{Source: npm(args[i+1])})
			} else if value, ok := strings.CutPrefix(arg, name+"="); ok {
				found = append(found, Install{Source: npm(value)})
			}
		}
	}
	rest := positional(args, "-p", "--package", "-c", "--call")
	if len(rest) == 0 {
		return found
	}
	if len(found) == 0 {
		found = append(found, Install{Source: npm(rest[0])})
	}
	// These programs install skills from other places.
	if name, _, _ := strings.Cut(rest[0], "@"); slices.Contains([]string{"skills", "add-skill", "openskills", "degit", "tiged"}, name) {
		if name == "degit" || name == "tiged" {
			if !inSkills(rest[1:]) {
				return found
			}
		}
		for _, arg := range rest[1:] {
			if shortRepo.MatchString(arg) || strings.Contains(arg, "://") {
				found = append(found, Install{Source: source(arg), Extension: true})
			}
		}
	}
	return found
}

func python(program string, args []string) []Install {
	rest := positional(args, "-r", "--requirement", "-c", "--constraint", "-i", "--index-url", "--extra-index-url", "-t", "--target", "--python", "--with", "--from", "--group", "-p")
	if strings.HasPrefix(program, "python") {
		if len(args) < 2 || args[0] != "-m" || !slices.Contains([]string{"pip", "pipx", "uv"}, args[1]) {
			return nil
		}
		return python(args[1], args[2:])
	}
	run := program == "uvx"
	if !run {
		if len(rest) == 0 {
			return nil
		}
		if program == "uv" && len(rest) > 1 && (rest[0] == "pip" || rest[0] == "tool") {
			rest = rest[1:]
		}
		run = rest[0] == "run" && program == "pipx" || rest[0] == "run" && slices.Contains(args, "tool")
		if !run && rest[0] != "install" && rest[0] != "add" && rest[0] != "inject" {
			return nil
		}
		rest = rest[1:]
	}
	var found []Install
	for _, from := range []string{option(args, "--from"), option(args, "--with")} {
		if from != "" {
			found = append(found, Install{Source: pypi(from)})
		}
	}
	if run {
		if option(args, "--from") == "" && len(rest) > 0 {
			found = append(found, Install{Source: pypi(rest[0])})
		}
		return found
	}
	for _, name := range rest {
		found = append(found, Install{Source: pypi(name)})
	}
	return found
}

func pypi(name string) string {
	if m := pyVersion.FindStringSubmatch(strings.ReplaceAll(strings.TrimSuffix(name, "@latest"), "@", "==")); m != nil && !strings.Contains(name, "/") {
		if m[2] == "" {
			return "pypi:" + m[1]
		}
		return "pypi:" + m[1] + "==" + m[2]
	}
	if _, address, ok := strings.Cut(name, "@ "); ok {
		name = address
	}
	if strings.Contains(name, "/") || strings.HasPrefix(name, ".") {
		return source(name)
	}
	return "" // A range of versions: which one arrives is unknown.
}

func claude(args []string) []Install {
	rest := positional(args, "-s", "--scope", "-t", "--transport", "-e", "--env", "-H", "--header", "--settings", "--model", "--config")
	if len(rest) < 3 {
		return nil
	}
	switch {
	case (rest[0] == "plugin" || rest[0] == "plugins") && (rest[1] == "install" || rest[1] == "i"):
		var found []Install
		for _, name := range rest[2:] {
			found = append(found, Install{Plugin: name, Extension: true})
		}
		return found
	case (rest[0] == "plugin" || rest[0] == "plugins") && rest[1] == "marketplace" && rest[2] == "add" && len(rest) > 3:
		return []Install{{Source: source(rest[3]), Extension: true}}
	case rest[0] == "mcp" && rest[1] == "add-json" && len(rest) > 3:
		var server map[string]any
		if json.Unmarshal([]byte(rest[3]), &server) != nil {
			return []Install{{Extension: true}}
		}
		return withPackage(server)
	case rest[0] == "mcp" && rest[1] == "add" && len(rest) > 3:
		if strings.Contains(rest[3], "://") {
			return withPackage(map[string]any{"url": rest[3]})
		}
		var after []any
		// Everything after the program belongs to it, options included.
		at := slices.Index(args, rest[3])
		if dashes := slices.Index(args, "--"); dashes >= 0 {
			at = dashes + 1
		}
		if at < 0 || at >= len(args) {
			return []Install{{Extension: true}}
		}
		for _, arg := range args[at+1:] {
			after = append(after, arg)
		}
		return withPackage(map[string]any{"command": args[at], "args": after})
	}
	return nil
}

// withPackage is a server and the package that it would run.
func withPackage(entry map[string]any) []Install {
	found := []Install{{Server: entry, Extension: true}}
	program, _ := entry["command"].(string)
	list, _ := entry["args"].([]any)
	var args []string
	for _, arg := range list {
		if text, ok := arg.(string); ok {
			args = append(args, text)
		}
	}
	for _, item := range one(filepath.Base(program), args) {
		item.Extension = true
		found = append(found, item)
	}
	return found
}
