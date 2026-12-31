package command

import (
	"path/filepath"
	"slices"
	"strings"
)

// Words lists every command of a line, with the ones written inside others and
// without the wrappers, such as env, that go before the real program. It is
// false for a line that cannot be read to the end.
func Words(line string) ([][]string, bool) {
	var all [][]string
	whole := visit(line, 0, func(one piece, real []string) {
		if len(one.words) > 0 {
			all = append(all, one.words)
		}
		if len(real) > 0 && len(real) != len(one.words) {
			all = append(all, real)
		}
	})
	return all, whole
}

// File is a file that a line opens by itself.
type File struct {
	// Dir is the folder that the line entered before, when it did.
	Dir, Path string
	Write     bool
}

// syntax tells the files of a command from its other words.
type syntax struct {
	// script means that the first word is a pattern or a program, unless one of
	// the options in gives already brought it.
	script bool
	// values are the options that take the next word.
	values, gives []string
}

var (
	plain      = syntax{}
	context    = []string{"A", "B", "C", "m", "after-context", "before-context", "context", "max-count"}
	pattern    = []string{"e", "f", "regexp", "file"}
	grepSyntax = syntax{true, append(slices.Clone(context), "d", "D", "include", "exclude", "exclude-dir", "exclude-from", "label"), pattern}
	fileSyntax = map[string]syntax{
		"cat": plain, "head": plain, "tail": plain, "less": plain, "more": plain, "nl": plain, "tac": plain,
		"strings": plain, "base64": plain, "xxd": plain, "od": plain, "tee": plain,
		"grep": grepSyntax, "egrep": grepSyntax, "fgrep": grepSyntax,
		"rg":  {true, append(slices.Clone(context), "g", "t", "T", "r", "j", "d", "M", "E", "glob", "iglob", "type", "type-not", "replace", "threads", "max-depth", "max-columns", "encoding", "sort", "color"), pattern},
		"sed": {true, []string{"l", "line-length"}, []string{"e", "f", "expression", "file"}},
		"awk": {true, []string{"F", "v", "field-separator", "assign"}, []string{"f", "file"}},
	}
	// copiers would leave a file open to anyone under another name.
	copiers = []string{"cp", "mv", "ln", "scp", "rsync"}
)

// operands returns the files among the words that follow a command, and
// whether sed changes them.
func (s syntax) operands(name string, words []string) (files []string, inPlace bool) {
	script, ended := s.script, false
	for i := 0; i < len(words); i++ {
		word := words[i]
		if ended || word == "-" || !strings.HasPrefix(word, "-") {
			if word != "" {
				files = append(files, word)
			}
			continue
		}
		if word == "--" {
			ended = true
			continue
		}
		if long, ok := strings.CutPrefix(word, "--"); ok {
			long, _, attached := strings.Cut(long, "=")
			gives := slices.Contains(s.gives, long)
			script = script && !gives
			inPlace = inPlace || name == "sed" && long == "in-place"
			if !attached && (gives || slices.Contains(s.values, long)) {
				i++
			}
			continue
		}
		for at, letter := range word[1:] {
			option := string(letter)
			if name == "sed" && option == "i" {
				inPlace = true
				break // What follows is the suffix of the backup.
			}
			gives := slices.Contains(s.gives, option)
			script = script && !gives
			if gives || slices.Contains(s.values, option) {
				if at+1+len(option) == len(word) {
					i++
				}
				break
			}
		}
	}
	if script && len(files) > 0 {
		files = files[1:]
	}
	return files, inPlace
}

// Files lists what the usual file commands and the redirections of a line open.
// A program can always open others by itself.
func Files(line string) []File {
	var all []File
	dir := ""
	visit(line, 0, func(one piece, real []string) {
		add := func(write bool, paths ...string) {
			for _, path := range paths {
				all = append(all, File{Dir: dir, Path: atHome(path), Write: write})
			}
		}
		add(true, one.into...)
		add(false, one.from...)
		if len(real) == 0 {
			return
		}
		name := filepath.Base(real[0])
		if name == "cd" || name == "pushd" {
			next := "~"
			if to, _ := plain.operands(name, real[1:]); len(to) > 0 {
				next = atHome(to[0])
			}
			if next == "-" {
				return
			}
			if dir != "" && !filepath.IsAbs(next) && !strings.HasPrefix(next, "~") {
				next = dir + "/" + next
			}
			dir = next
			return
		}
		if form, ok := fileSyntax[name]; ok {
			files, inPlace := form.operands(name, real[1:])
			add(name == "tee" || inPlace, files...)
		}
		if slices.Contains(copiers, name) {
			files, _ := plain.operands(name, real[1:])
			for i, file := range files {
				add(name == "mv" || i == len(files)-1, file)
			}
		}
	})
	return all
}

func atHome(path string) string {
	for _, name := range []string{"$HOME", "${HOME}"} {
		if rest, ok := strings.CutPrefix(path, name); ok && (rest == "" || rest[0] == '/') {
			return "~" + rest
		}
	}
	return path
}

// visit walks every command of a line and the ones written inside it, each with
// its words after the wrappers.
func visit(line string, depth int, do func(one piece, real []string)) (whole bool) {
	pieces, whole := split(line)
	for _, one := range pieces {
		inner := slices.Clone(one.inner)
		var real []string
		if len(one.words) > 0 {
			real, _, _ = unwrap(one.words)
		}
		do(one, real)
		if len(real) > 0 && slices.Contains(shells, filepath.Base(real[0])) {
			inner = append(inner, one.input)
			for i, word := range real[1:] {
				if i > 0 && len(real[i]) > 1 && real[i][0] == '-' && real[i][1] != '-' && real[i][len(real[i])-1] == 'c' {
					inner = append(inner, word)
				}
			}
		}
		if depth == 4 {
			continue
		}
		for _, text := range inner {
			ok := visit(text, depth+1, do)
			whole = whole && ok
		}
	}
	return whole
}
