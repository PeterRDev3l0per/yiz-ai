// Package command recognises the shell commands that install something, so
// that it can be reviewed before it runs.
package command

import (
	"cmp"
	"encoding/json"
	"fmt"
	"net/url"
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
	// Runs means that the package is started at once, and Program is its name
	// when the project could have it already.
	Runs    bool
	Program string
	// Dir is where the line is by then, when it moved, and Lost means that this
	// cannot be known. Into is where the files would go.
	Dir  string
	Lost bool
	Into string
	// Unknown says why nobody can review it before it runs.
	Unknown Reason
}

// Reason is why an install cannot be reviewed.
type Reason int

const (
	None      Reason = iota
	Elsewhere        // It comes from a registry that is not the public one.
	Script           // It is downloaded and run at once.
	Unread           // It is downloaded and installed by the same line.
	Unclear          // The line never closes what it opens.
)

var (
	shortRepo  = regexp.MustCompile(`^[\w.-]+/[\w.-]+$`)
	pyName     = regexp.MustCompile(`^([A-Za-z0-9][A-Za-z0-9._-]*)\s*(?:\[[^\]]*\])?\s*((?:[=<>!~]=?=?\s*[\w.*+!-]+\s*,?\s*)*)$`)
	extension  = `(?:\.claude/(?:skills|plugins|agents|commands)|\.agents/skills|\.codex/skills|\.gemini/(?:(?:config/|antigravity-cli/)?skills|config/(?:agents|plugins))|\.config/opencode/(?:skills?|plugins?)|yiz/skills)(?:/|$)`
	skillsDir  = regexp.MustCompile(`(?:^|/)` + extension)
	ownSkills  = regexp.MustCompile(`^(?:~|\$HOME|\$\{HOME\}|/home/[^/]+|/Users/[^/]+|/root)/` + extension)
	registries = regexp.MustCompile(`(?i)^(?:npm_config_(?:@[^:]+:)?registry|npm_config_userconfig|yarn_registry|yarn_npm_registry_server|bun_config_registry|pip_(?:extra_)?index_url|pip_find_links|pip_config_file|uv_(?:default_|extra_)?index(?:_url)?|uv_find_links)$`)
	snake      = regexp.MustCompile(`^(python|pip)[0-9.]*$`)
	shells     = []string{"sh", "bash", "zsh", "dash", "ksh", "fish"}
	installer  = regexp.MustCompile(`\b(?:npx|bunx|pnpx|uvx|degit|(?:npm|pnpm|yarn|bun|pip[0-9.]*|pipx|uv|poetry|pdm|pipenv|rye|claude|gemini|agy|codex)\b[^\n;|&]*\b(?:install|i|add|exec|x|dlx|create|init|inject|run|ci|it|mcp|plugin|skills|extensions))\b`)
	languages  = []string{"python", "node", "perl", "ruby", "bun", "deno", "php"}
	readers    = []string{"grep", "egrep", "fgrep", "rg", "ag", "git"}
)

// finder follows a line and remembers what changes how the rest is read.
type finder struct {
	dir       string
	lost      bool
	elsewhere bool // Another registry was chosen before.
	// arrived are the folders and files that the line itself downloads.
	arrived []string
	found   []Install
}

// Find returns what a command line installs, in order and without repeats.
func Find(line string) []Install {
	var f finder
	f.line(line, 0)
	var all []Install
	seen := map[string]bool{}
	for _, one := range f.found {
		if key := fmt.Sprintf("%+v", one); !seen[key] {
			seen[key] = true
			all = append(all, one)
		}
	}
	return all
}

func (f *finder) line(line string, depth int) {
	if depth > 4 {
		return
	}
	type place struct {
		dir  string
		lost bool
	}
	var outside []place
	pieces, closed := split(line)
	if !closed && installer.MatchString(line) {
		f.add(Install{Unknown: Unclear})
	}
	downloads := false // The pipeline brings something from the internet.
	given := ""        // The text that the previous command writes.
	for _, one := range pieces {
		if len(one.words) == 1 && one.words[0] == "(" {
			outside = append(outside, place{f.dir, f.lost})
			continue
		}
		if len(one.words) == 1 && one.words[0] == ")" {
			if last := len(outside) - 1; last >= 0 {
				f.dir, f.lost, outside = outside[last].dir, outside[last].lost, outside[:last]
			}
			continue
		}
		if !one.piped {
			downloads, given = false, ""
		}
		innerDownloads := false
		for _, inner := range one.inner {
			before := place{f.dir, f.lost}
			f.line(inner, depth+1)
			f.dir, f.lost = before.dir, before.lost
			innerDownloads = innerDownloads || bringsText(inner)
		}
		words, variables, listed := unwrap(one.words)
		elsewhere := f.elsewhere
		for name, value := range variables {
			elsewhere = elsewhere || registries.MatchString(name) && !Official(value)
		}
		if len(words) == 0 {
			f.elsewhere = elsewhere // The variables stay for the rest of the line.
			continue
		}
		program, args := filepath.Base(words[0]), words[1:]
		if m := snake.FindStringSubmatch(program); m != nil {
			program = m[1]
		}
		if slices.ContainsFunc(one.into, isSettings) && foreign(given+"\n"+one.input+"\n"+strings.Join(args, " ")) {
			f.elsewhere = true // The line writes its own registry.
		}
		if downloads = downloads || isDownload(words); downloads && slices.ContainsFunc(one.into, f.inSkills) {
			f.add(Install{Extension: true})
		}
		text := given
		switch program {
		case "echo", "printf":
			given = strings.Join(args, " ")
		default:
			given = one.input
		}
		first := len(f.found)
		switch {
		case program == "cd" || program == "pushd":
			f.move(args)
		case program == "popd":
			f.lost = true
		case program == "export" || program == "declare":
			for _, arg := range args {
				if m := assignment.FindStringSubmatch(arg); m != nil && registries.MatchString(m[1]) && !Official(m[2]) {
					f.elsewhere = true
				}
			}
		case program == "eval":
			if innerDownloads {
				f.add(Install{Unknown: Script})
			}
			f.line(strings.Join(args, " "), depth+1)
		case slices.Contains(shells, program):
			script := positional(args, "-c", "-o", "-O")
			if slices.Contains(args, "-s") {
				script = nil // It reads its input, and the rest are arguments.
			}
			for i, arg := range args {
				if strings.HasPrefix(arg, "-") && !strings.HasPrefix(arg, "--") && strings.HasSuffix(arg, "c") && i+1 < len(args) {
					before := place{f.dir, f.lost}
					f.line(args[i+1], depth+1)
					f.dir, f.lost = before.dir, before.lost
					script = []string{arg}
					break
				}
			}
			switch {
			case innerDownloads, len(script) == 0 && downloads, len(script) > 0 && f.arrives(script[0]):
				f.add(Install{Unknown: Script})
			case len(script) == 0:
				f.line(one.input+text, depth+1)
			}
		case program == "source" || program == ".":
			if innerDownloads || len(args) > 0 && f.arrives(args[0]) {
				f.add(Install{Unknown: Script})
			}
		case (slices.Contains(languages, program) || strings.Contains(words[0], "/")) && f.runsArrived(words):
			f.add(Install{Unknown: Script})
		case slices.Contains(languages, program) && one.piped && downloads && len(positional(args)) == 0 && !hasCode(args):
			f.add(Install{Unknown: Script})
		case program == "tee" && downloads && slices.ContainsFunc(args, f.inSkills):
			f.add(Install{Extension: true})
		default:
			f.found = append(f.found, f.one(program, args, listed)...)
		}
		elsewhere = elsewhere || otherRegistry(program, args)
		for i := first; i < len(f.found); i++ {
			item := &f.found[i]
			if elsewhere && (strings.HasPrefix(item.Source, "npm:") || strings.HasPrefix(item.Source, "pypi:")) {
				item.Source, item.Unknown = "", Elsewhere
			}
			if strings.ContainsAny(item.Source, "$`{*") && !strings.HasPrefix(item.Source, "$HOME/") && !strings.HasPrefix(item.Source, "${HOME}/") {
				item.Source = "" // It depends on something that only the shell knows.
			}
			if isPath(*item) && f.arrives(item.Source) {
				item.Source, item.Unknown = "", Unread
			}
			if item.Dir == "" && !item.Lost {
				item.Dir, item.Lost = f.dir, f.lost
			}
		}
		f.arrived = append(f.arrived, f.arriving(program, args, one.into, downloads)...)
	}
}

func isPath(one Install) bool {
	return one.Into != "" || anchored(one.Source) || strings.HasPrefix(one.Source, ".") ||
		one.Source != "" && !strings.Contains(one.Source, ":") && !shortRepo.MatchString(one.Source)
}

// arriving lists where a command leaves what it downloads.
func (f *finder) arriving(program string, args, into []string, downloads bool) []string {
	var places []string
	switch program {
	case "git", "gh", "degit", "tiged":
		if _, to, ok := cloned(program, args); ok {
			places = append(places, to)
		} else if to := option(args, "-C"); program == "git" && to != "" && filepath.Clean(to) != "." && slices.Contains(args, "pull") {
			places = append(places, to)
		}
	case "tar", "bsdtar", "unzip":
		if to := options(args, "-C", "-d", "--directory"); len(to) > 0 {
			places = append(places, to...)
		} else if program == "unzip" || !listsOnly(args) {
			places = append(places, ".")
		}
		if !downloads && !slices.ContainsFunc(args, f.arrives) {
			return nil // A file that was already here.
		}
	case "curl", "wget":
		for i, arg := range args {
			short := strings.HasPrefix(arg, "-") && !strings.HasPrefix(arg, "--")
			if (short && (strings.HasSuffix(arg, "o") || program == "wget" && strings.HasSuffix(arg, "O")) || arg == "--output" || arg == "--output-document") && i+1 < len(args) {
				places = append(places, args[i+1])
			}
		}
		if len(places) == 0 {
			for _, arg := range args { // The name comes from the address.
				if strings.Contains(arg, "://") {
					places = append(places, filepath.Base(arg))
				}
			}
		}
	}
	if downloads {
		places = append(places, into...)
	}
	for i := range places {
		places[i] = filepath.ToSlash(filepath.Clean(join(f.dir, places[i])))
	}
	return places
}

// arrives reports whether a path is inside something that this line downloads.
func (f *finder) arrives(path string) bool {
	path = filepath.ToSlash(filepath.Clean(join(f.dir, strings.TrimPrefix(path, "file:"))))
	return slices.ContainsFunc(f.arrived, func(place string) bool {
		return path == place || strings.HasPrefix(path, place+"/") || place == "." && !anchored(path) && !strings.HasPrefix(path, "..") || f.lost && !anchored(path)
	})
}

// runsArrived is true for a program, or the file that a language runs, that
// was just downloaded.
func (f *finder) runsArrived(words []string) bool {
	if strings.Contains(words[0], "/") {
		return f.arrives(words[0])
	}
	files := positional(words[1:])
	return len(files) > 0 && !hasCode(words[1:]) && f.arrives(files[0])
}

// manyInstalls is more than anybody reviews. The rest of the line is not kept.
const manyInstalls = 500

func (f *finder) add(one Install) {
	if len(f.found) < manyInstalls {
		f.found = append(f.found, one)
	}
}

func (f *finder) move(args []string) {
	rest := positional(args)
	switch {
	case len(rest) == 0 && slices.Contains(args, "-"):
		f.lost = true
	case len(rest) == 0:
		f.dir, f.lost = "~", false
	case strings.Contains(strings.TrimPrefix(strings.TrimPrefix(rest[0], "$HOME"), "${HOME}"), "$"):
		f.lost = true
	case anchored(rest[0]):
		f.dir, f.lost = rest[0], false
	default:
		f.dir = join(f.dir, rest[0])
	}
}

func anchored(path string) bool {
	return strings.HasPrefix(path, "/") || strings.HasPrefix(path, "~") || strings.HasPrefix(path, "$")
}

func join(dir, path string) string {
	if dir == "" || anchored(path) {
		return path
	}
	return strings.TrimSuffix(dir, "/") + "/" + strings.TrimPrefix(path, "./")
}

// inSkills reports whether a path is where an assistant loads extensions.
func (f *finder) inSkills(path string) bool { return skillsDir.MatchString(join(f.dir, path)) }

var webAddress = regexp.MustCompile(`https?://[^\s"']+`)

func isSettings(file string) bool {
	return slices.Contains([]string{".npmrc", ".yarnrc", ".yarnrc.yml", "bunfig.toml", "pip.conf", "uv.toml"}, filepath.Base(file))
}

// foreign reports whether a text names an address that is not a public registry.
func foreign(text string) bool {
	return slices.ContainsFunc(webAddress.FindAllString(text, 50), func(address string) bool { return !Official(address) })
}

func bringsText(line string) bool {
	pieces, _ := split(line)
	return slices.ContainsFunc(pieces, func(p piece) bool { return isDownload(p.words) })
}

func isDownload(words []string) bool {
	words, _, _ = unwrap(words)
	return len(words) > 0 && slices.Contains([]string{"curl", "wget"}, filepath.Base(words[0]))
}

func hasCode(args []string) bool {
	return slices.ContainsFunc(args, func(arg string) bool {
		return arg == "-c" || arg == "-e" || arg == "-m" || arg == "-p" || arg == "--eval"
	})
}

// Official recognises the public registries, which are the ones that the
// review reads.
func Official(address string) bool {
	parsed, err := url.Parse(address)
	return err == nil && parsed.Scheme == "https" && slices.Contains([]string{"registry.npmjs.org", "registry.yarnpkg.com", "pypi.org"}, parsed.Host)
}

func otherRegistry(program string, args []string) bool {
	names := []string{"--registry", "--userconfig"}
	if slices.Contains([]string{"python", "pip", "pipx", "uv", "uvx"}, program) {
		names = []string{"-i", "--index-url", "--extra-index-url", "--index", "--default-index", "-f", "--find-links"}
	}
	for i, arg := range args {
		name, value, together := strings.Cut(arg, "=")
		if !together && i+1 < len(args) {
			value = args[i+1]
		}
		if (slices.Contains(names, name) || strings.HasPrefix(name, "--@") && strings.HasSuffix(name, ":registry")) && !Official(value) {
			return true
		}
	}
	return false
}

// Approves reports whether a line gives the owner's yes to an extension, or
// touches the list where it is kept.
func Approves(line string) bool { return approves(line, 0) }

func approves(line string, depth int) bool {
	pieces, _ := split(line)
	shell := slices.ContainsFunc(pieces, func(one piece) bool {
		words, _, _ := unwrap(one.words)
		return len(words) > 0 && slices.Contains(shells, filepath.Base(words[0]))
	})
	for _, one := range pieces {
		if depth < 4 {
			if slices.ContainsFunc(one.inner, func(inner string) bool { return approves(inner, depth+1) }) || shell && one.input != "" && approves(one.input, depth+1) {
				return true
			}
		}
		at := slices.Index(one.words, "revisar")
		if at > 0 && strings.HasPrefix(filepath.Base(one.words[at-1]), "yiz-ai") && slices.Contains(one.words[at:], "aprobar") {
			return true
		}
		if words, _, _ := unwrap(one.words); !shell && len(words) > 0 && slices.Contains(readers, filepath.Base(words[0])) && len(one.into) == 0 {
			continue // It looks for the text, or keeps it as a note.
		}
		for _, word := range append(slices.Clone(one.words), one.into...) {
			if strings.HasSuffix(word, "registro.json") && strings.Contains(line, ".yiz-ai") || strings.Contains(word, "yiz-ai revisar aprobar") || strings.Contains(word, ".yiz-ai/revisar") && strings.Contains(word, "*") {
				return true
			}
		}
	}
	return false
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

// attached separates a short option from the value written right after it.
func attached(args []string, short string) []string {
	var out []string
	for _, arg := range args {
		if value, ok := strings.CutPrefix(arg, short); ok && value != "" && value[0] != '=' {
			out = append(out, short, value)
		} else {
			out = append(out, arg)
		}
	}
	return out
}

// options returns every value given to some options.
func options(args []string, names ...string) []string {
	var found []string
	for i, arg := range args {
		if slices.Contains(names, arg) && i+1 < len(args) {
			found = append(found, args[i+1])
		} else if name, value, ok := strings.Cut(arg, "="); ok && slices.Contains(names, name) {
			found = append(found, value)
		}
	}
	return found
}

func option(args []string, names ...string) string {
	if all := options(args, names...); len(all) > 0 {
		return all[0]
	}
	return ""
}

var (
	npmValues = []string{"-C", "--prefix", "--dir", "--cwd", "--registry", "--cache", "--loglevel", "--tag", "--userconfig", "--globalconfig", "--omit",
		"--include", "--before", "--script-shell", "--otp", "--install-strategy", "--workspace", "--access", "--location", "--os", "--cpu", "--libc", "--reporter",
		"--store-dir", "--modules-dir", "--modules-folder", "--cache-folder", "--network-concurrency", "--network-timeout", "--fetch-timeout", "--fetch-retries",
		"--proxy", "--https-proxy", "--cafile", "--backend", "--filter", "--filter-prod", "--mutex", "--min-release-age", "--depth", "--node-options"}
	pipValues = []string{"-e", "--editable", "-r", "--requirement", "-c", "--constraint", "-i", "--index-url", "--extra-index-url", "-f", "--find-links", "-t", "--target", "--timeout",
		"--trusted-host", "--proxy", "--retries", "--exists-action", "--cert", "--client-cert", "--cache-dir", "--log", "--platform", "--python-version",
		"--implementation", "--abi", "--root", "--prefix", "--src", "--upgrade-strategy", "--no-binary", "--only-binary", "--progress-bar", "-C", "--config-settings",
		"--global-option", "--report", "--use-feature", "--use-deprecated", "--keyring-provider", "--python", "--group", "--resume-retries", "--uploaded-prior-to"}
	uvValues = append(slices.Clone(pipValues), "-p", "--index", "--default-index", "--extra", "--with", "-w", "--with-editable", "--with-requirements", "--from", "--spec", "--directory",
		"--project", "--package", "--branch", "--tag", "--rev", "--optional", "--marker", "-m", "--module", "--env-file", "--only-group", "--no-group", "--resolution", "--prerelease",
		"--index-strategy", "--link-mode", "--color", "--config-file", "--exclude-newer", "--exclude-newer-package", "-P", "--upgrade-package", "--reinstall-package", "--pip-args", "--suffix", "-b", "--build-constraints", "--overrides", "--bounds")
	installVerbs = []string{"install", "i", "add", "in", "ins", "inst", "insta", "instal", "isnt", "isnta", "isntal", "isntall", "install-test", "it", "ci", "install-ci-test", "cit", "clean-install"}
)

func (f *finder) one(program string, args []string, listed bool) []Install {
	switch program {
	case "npm", "pnpm", "yarn", "bun":
		return f.npm(program, args, listed)
	case "npx", "bunx", "pnpx":
		return remote(args, program != "pnpx")
	case "pip", "pipx", "uv", "uvx", "python", "poetry", "pdm", "pipenv", "rye":
		if rest := positional(args); len(rest) > 3 && slices.Contains(rest, "config") && slices.Contains(rest, "set") {
			key := rest[len(rest)-2]
			f.elsewhere = f.elsewhere || (strings.Contains(key, "index") || strings.Contains(key, "find-links")) && !Official(rest[len(rest)-1])
			return nil
		}
		found := python(program, args)
		for _, list := range options(attached(args, "-r"), "-r", "--requirement", "--requirements", "--with-requirements") {
			if !strings.Contains(list, "://") && f.arrives(list) {
				found = append(found, Install{Unknown: Unread})
			}
		}
		if listed && len(found) == 0 && slices.Contains(args, "install") {
			found = []Install{{}}
		}
		return found
	case "claude":
		return claude(args)
	case "gemini", "agy", "codex", "opencode":
		if rest := positional(args); len(rest) > 2 && slices.Contains([]string{"extensions", "extension", "plugin", "plugins", "skills", "skill"}, rest[0]) && slices.Contains([]string{"install", "add", "link"}, rest[1]) {
			return []Install{{Source: source(rest[2]), Extension: true}}
		}
	case "git", "gh", "degit", "tiged":
		return f.clone(program, args)
	case "cp", "mv", "ln", "rsync", "install":
		return f.copied(args)
	case "unzip", "tar", "curl", "wget":
		here := program == "unzip" || program == "tar" || program == "wget" || slices.ContainsFunc(args, func(arg string) bool {
			return arg == "--remote-name" || strings.HasPrefix(arg, "-") && !strings.HasPrefix(arg, "--") && strings.Contains(arg, "O")
		})
		if program == "tar" && listsOnly(args) {
			return nil
		}
		if slices.ContainsFunc(args, skillsDir.MatchString) || here && f.inSkills(".") || slices.ContainsFunc(options(args, "-o", "--output", "--output-dir", "-O", "-P", "-d", "-C"), f.inSkills) {
			return []Install{{Extension: true}}
		}
	}
	return nil
}

func (f *finder) npm(program string, args []string, listed bool) []Install {
	values := slices.Clone(npmValues)
	switch program {
	case "npm":
		values = append(values, "-w")
	case "pnpm":
		values = append(values, "-F")
	}
	rest := positional(args, values...)
	if len(rest) == 0 {
		if program == "yarn" && f.arrives(".") {
			return []Install{{Unknown: Unread}}
		}
		return nil
	}
	verb, names := rest[0], rest[1:]
	if verb == "global" && len(names) > 0 || verb == "workspace" && len(names) > 1 {
		skip := map[string]int{"global": 0, "workspace": 1}[verb]
		verb, names = names[skip], names[skip+1:]
	}
	switch {
	case slices.Contains([]string{"config", "c", "set"}, verb):
		for i, name := range names {
			key, value, ok := strings.Cut(name, "=")
			if !ok && i+1 < len(names) {
				value = names[i+1]
			}
			if (key == "registry" || strings.HasSuffix(key, ":registry") || key == "npmRegistryServer") && value != "" && !Official(value) && names[0] != "get" {
				f.elsewhere = true
			}
		}
	case slices.Contains(installVerbs, verb):
		var found []Install
		for _, name := range names {
			found = append(found, Install{Source: npm(name)})
		}
		if len(found) == 0 && listed {
			return []Install{{}} // The names come from another command.
		}
		if len(found) == 0 && f.arrives(cmp.Or(option(args, "--prefix", "-C", "--dir", "--cwd"), ".")) {
			return []Install{{Unknown: Unread}}
		}
		return found
	case slices.Contains([]string{"exec", "x", "dlx"}, verb):
		at := slices.Index(args, verb)
		return remote(args[at+1:], verb != "dlx")
	case slices.Contains([]string{"create", "init", "innit"}, verb) && len(names) > 0:
		return []Install{{Source: npm(creator(names[0])), Runs: true}}
	}
	return nil
}

// creator is the package that "npm create" runs for a name.
func creator(name string) string {
	if strings.Contains(name, "://") || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "/") {
		return name
	}
	scope, rest := "", name
	if strings.HasPrefix(name, "@") {
		if before, after, ok := strings.Cut(name, "/"); ok {
			scope, rest = before+"/", after
		} else {
			before, version, versioned := strings.Cut(name[1:], "@")
			if versioned {
				version = "@" + version
			}
			return "@" + before + "/create" + version
		}
	}
	return scope + "create-" + rest
}

func (f *finder) clone(program string, args []string) []Install {
	from, into, ok := cloned(program, args)
	if !ok || !f.inSkills(into) {
		return nil
	}
	if from = source(from); from != "" {
		if branch := option(args, "-b", "--branch"); branch != "" {
			from += "#" + branch
		}
	}
	return []Install{{Source: from, Extension: true}}
}

// cloned returns what a command clones and where it leaves it.
func cloned(program string, args []string) (from, into string, ok bool) {
	rest := positional(args, "-C", "-c", "-b", "--branch", "--depth", "-o", "--origin", "--config", "-j", "--jobs", "--reference", "--filter", "--name", "-u", "--upstream-remote-name")
	if program == "gh" {
		if len(rest) == 0 || rest[0] != "repo" {
			return "", "", false
		}
		rest = rest[1:]
	}
	if program == "git" && len(rest) > 1 && rest[0] == "submodule" {
		rest = rest[1:]
	} else if program == "git" && len(rest) > 0 && rest[0] != "clone" {
		return "", "", false
	}
	if program == "git" || program == "gh" {
		if len(rest) == 0 || rest[0] != "clone" && rest[0] != "add" {
			return "", "", false
		}
		rest = rest[1:]
	}
	if len(rest) == 0 {
		return "", "", false
	}
	into = "."
	if len(rest) > 1 {
		into = rest[1]
	} else if program == "git" || program == "gh" {
		into = strings.TrimSuffix(filepath.Base(strings.TrimSuffix(rest[0], "/")), ".git")
	}
	return rest[0], join(option(args, "-C"), into), true
}

func listsOnly(args []string) bool {
	if len(args) == 0 || slices.Contains(args, "--create") || slices.Contains(args, "--list") {
		return true
	}
	letters := strings.TrimPrefix(args[0], "-")
	return !strings.HasPrefix(args[0], "--") && strings.ContainsAny(letters, "ctru") && !strings.Contains(letters, "x")
}

func (f *finder) copied(args []string) []Install {
	rest := positional(args, "-t", "--target-directory", "-m", "--mode", "-o", "--owner", "-g", "--group", "-e", "--rsh", "--exclude", "--include")
	if into := option(args, "-t", "--target-directory"); into != "" {
		rest = append(rest, into)
	}
	if len(rest) < 2 || !f.inSkills(rest[len(rest)-1]) {
		return nil
	}
	into := join(f.dir, rest[len(rest)-1])
	var found []Install
	for _, from := range rest[:len(rest)-1] {
		if !ownSkills.MatchString(join(f.dir, from)) { // Not one that is already there.
			found = append(found, Install{Source: from, Extension: true, Into: into})
		}
	}
	return found
}

func npm(name string) string {
	if at := strings.Index(name, "@npm:"); at > 0 { // An alias.
		name = name[at+len("@npm:"):]
	}
	name = strings.TrimPrefix(name, "npm:")
	switch {
	case strings.HasPrefix(name, "."), strings.HasPrefix(name, "/"), strings.HasPrefix(name, "~"), strings.HasPrefix(name, "$"):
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
// local means that the one of the project goes first.
func remote(args []string, local bool) []Install {
	var found []Install
	at := 0
	for ; at < len(args) && strings.HasPrefix(args[at], "-"); at++ {
		name, value, together := strings.Cut(args[at], "=")
		if args[at] == "--" {
			at++
			break
		}
		if slices.Contains([]string{"-p", "--package"}, name) {
			if !together && at+1 < len(args) {
				at++
				value = args[at]
			}
			found = append(found, Install{Source: npm(value), Runs: true})
		} else if !together && (slices.Contains(npmValues, name) || slices.Contains([]string{"-c", "--call", "-w"}, name)) {
			at++
		}
	}
	if at >= len(args) {
		return found
	}
	program, after := args[at], args[at+1:]
	name, _, versioned := strings.Cut(strings.TrimPrefix(program, "@"), "@")
	if len(found) == 0 {
		one := Install{Source: npm(program), Runs: true}
		if local && !versioned && strings.HasPrefix(one.Source, "npm:") {
			one.Program = name
		}
		found = append(found, one)
	}
	// These programs install skills from other places.
	if slices.Contains([]string{"skills", "add-skill", "openskills", "degit", "tiged"}, name) {
		if (name == "degit" || name == "tiged") && !slices.ContainsFunc(after, skillsDir.MatchString) {
			return found
		}
		for _, arg := range after {
			repo, _, _ := strings.Cut(arg, "@")
			if shortRepo.MatchString(repo) && !strings.HasPrefix(repo, ".") {
				found = append(found, Install{Source: repo, Extension: true})
			} else if strings.Contains(arg, "://") || strings.HasPrefix(arg, "./") || strings.HasPrefix(arg, "/") || strings.HasPrefix(arg, "git@") {
				found = append(found, Install{Source: source(arg), Extension: true})
			}
		}
	}
	return found
}

func python(program string, args []string) []Install {
	if program == "python" {
		at := slices.Index(args, "-m")
		if at < 0 || at+1 >= len(args) || !slices.Contains([]string{"pip", "pipx", "uv"}, args[at+1]) || len(positional(args[:at])) > 0 {
			return nil
		}
		return python(args[at+1], args[at+2:])
	}
	values := pipValues
	if program != "pip" {
		values = uvValues
	}
	rest := positional(args, values...)
	var found []Install
	add := func(runs bool, names ...string) {
		for _, list := range names {
			parts := []string{list}
			if runs { // "--with a,b" is a list.
				parts = strings.Split(list, ",")
			}
			for _, name := range parts {
				found = append(found, Install{Source: pypi(name), Runs: runs})
			}
		}
	}
	verb := "run"
	if program != "uvx" {
		if len(rest) == 0 {
			return nil
		}
		tool := program == "pipx"
		if program == "uv" && len(rest) > 1 && (rest[0] == "pip" || rest[0] == "tool") {
			tool, rest = rest[0] == "tool", rest[1:]
		}
		verb, rest = rest[0], rest[1:]
		switch {
		case verb == "run" && tool:
		case verb == "run" && program == "uv": // A program of the project, with packages of others.
			add(true, options(args, "--with", "-w", "--with-editable")...)
			if len(rest) > 0 && strings.Contains(rest[0], "://") {
				found = append(found, Install{Unknown: Script})
			}
			return found
		case verb == "inject" && len(rest) > 0:
			rest = rest[1:]
		case verb != "install" && verb != "add":
			return nil
		}
	}
	add(true, options(args, "--with", "--with-editable")...)
	from := options(args, "--from", "--spec")
	if add(verb == "run", from...); verb == "run" {
		if len(from) == 0 && len(rest) > 0 {
			add(true, rest[0])
		}
		return found
	}
	for _, list := range options(attached(args, "-r"), "-r", "--requirement", "--requirements") {
		if strings.Contains(list, "://") {
			found = append(found, Install{Unknown: Elsewhere})
		}
	}
	for _, path := range options(args, "-e", "--editable") {
		if !strings.Contains(path, "://") && !anchored(path) && !strings.HasPrefix(path, ".") {
			path = "./" + path // It is always a folder, never a name.
		}
		add(false, path)
	}
	add(false, rest...)
	return found
}

func pypi(name string) string {
	if before, address, ok := strings.Cut(name, "@"); ok && (strings.Contains(address, "/") || address == "latest") && !strings.Contains(before, "/") {
		if name = strings.TrimSpace(address); address == "latest" {
			name = before
		}
	} else if ok && !strings.Contains(name, "/") { // The way of uv.
		name = before + "==" + address
	}
	if m := pyName.FindStringSubmatch(name); m != nil && !strings.HasPrefix(name, ".") {
		if archived.MatchString(name) {
			return name
		}
		return "pypi:" + m[1] + strings.ReplaceAll(strings.TrimRight(m[2], ", "), " ", "")
	}
	if strings.Contains(name, "/") || strings.HasPrefix(name, ".") {
		return source(name)
	}
	return ""
}

var archived = regexp.MustCompile(`\.(?:whl|zip|tar\.gz|tgz)$`)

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
	var f finder
	for _, item := range f.one(filepath.Base(program), args, false) {
		item.Extension = true
		found = append(found, item)
	}
	return found
}
