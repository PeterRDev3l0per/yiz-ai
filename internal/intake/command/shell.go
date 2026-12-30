package command

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// piece is one command of a line, as a shell would read it.
type piece struct {
	words []string
	// into are the files that its output goes to.
	into []string
	// input is the text that the line itself gives it.
	input string
	// inner are the commands written inside it, as in $(…).
	inner []string
	// piped means that it reads what the previous one writes.
	piped bool
}

type heredoc struct {
	end            string
	tabs, expanded bool
	at             int // The piece that reads it.
}

// split cuts a line into its commands and words. An expansion stays as it is
// written, so a word that depends on one keeps its "$". Parentheses come as a
// piece of their own.
func split(line string) []piece {
	var all []piece
	var now piece
	var word strings.Builder
	var waiting []heredoc
	open, quoted, quote, redirect := false, false, rune(0), ""
	runes := []rune(line)
	i := 0

	endWord := func() {
		text := word.String()
		if open {
			switch {
			case redirect == "":
				now.words = append(now.words, text)
			case redirect == "<<" || redirect == "<<-":
				waiting = append(waiting, heredoc{text, redirect == "<<-", !quoted, len(all)})
			case redirect == "<<<":
				now.input += text + "\n"
			case strings.HasPrefix(redirect, ">") && strings.Trim(text, "0123456789-") != "":
				now.into = append(now.into, text)
			}
			redirect = ""
		}
		word.Reset()
		open, quoted = false, false
	}
	endPiece := func(pipe bool) {
		endWord()
		redirect = ""
		if len(now.words)+len(now.into)+len(now.inner) > 0 || now.input != "" || len(waiting) > 0 && waiting[len(waiting)-1].at == len(all) {
			all = append(all, now)
		}
		now = piece{piped: pipe}
	}
	// inside returns what a substitution holds and leaves i on its last rune.
	inside := func() string {
		start, depth, in := i+1, 0, rune(0)
		for ; i < len(runes); i++ {
			switch r := runes[i]; {
			case r == '\\' && in != '\'':
				i++
			case in != 0:
				if r == in {
					in = 0
				}
			case r == '\'' || r == '"':
				in = r
			case r == '(':
				depth++
			case r == ')':
				if depth--; depth == 0 {
					return string(runes[start:i])
				}
			}
		}
		return string(runes[min(start, len(runes)):])
	}
	ticks := func() string {
		start := i + 1
		for i++; i < len(runes) && runes[i] != '`'; i++ {
			if runes[i] == '\\' {
				i++
			}
		}
		return string(runes[min(start, len(runes)):min(i, len(runes))])
	}

	for ; i < len(runes); i++ {
		r := runes[i]
		next := func(want rune) bool { return i+1 < len(runes) && runes[i+1] == want }
		switch {
		case quote == '\'':
			if r == quote {
				quote = 0
			} else {
				word.WriteRune(r)
			}
		case r == '\\':
			if i++; i < len(runes) && runes[i] != '\n' {
				if quote != 0 && !strings.ContainsRune("$`\"\\", runes[i]) {
					word.WriteRune('\\')
				}
				word.WriteRune(runes[i])
				open = true
			}
		case r == '$' && next('('), quote == 0 && (r == '<' || r == '>') && next('('):
			i++
			now.inner = append(now.inner, inside())
			word.WriteRune('$')
			open = true
		case r == '`':
			now.inner = append(now.inner, ticks())
			word.WriteRune('$')
			open = true
		case r == '$' && next('{'):
			for ; i < len(runes) && runes[i] != '}'; i++ {
				word.WriteRune(runes[i])
			}
			word.WriteRune('}')
			open = true
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				word.WriteRune(r)
			}
		case r == '$' && (next('\'') || next('"')):
		case r == '\'' || r == '"':
			quote, open, quoted = r, true, true
		case r == '&' && next('>'):
			endWord()
		case r == '<' || r == '>':
			if open && !quoted && strings.Trim(word.String(), "0123456789") == "" {
				word.Reset() // The number of the output.
				open = false
			}
			endWord()
			operator := string(r)
			for i+1 < len(runes) && len(operator) < 3 && strings.ContainsRune("<>&|-", runes[i+1]) {
				if runes[i+1] == '-' && operator != "<<" {
					break
				}
				i++
				operator += string(runes[i])
			}
			redirect = operator
		case r == '\n':
			endPiece(false)
			if len(waiting) > 0 {
				i = bodies(runes, i+1, waiting, all) - 1
				waiting = nil
			}
		case r == ';':
			endPiece(false)
		case r == '&':
			if next('&') {
				i++
			}
			endPiece(false)
		case r == '|':
			pipe := !next('|')
			if !pipe || next('&') {
				i++
			}
			endPiece(pipe)
		case r == '(' || r == ')':
			endPiece(false)
			all = append(all, piece{words: []string{string(r)}})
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
	endPiece(false)
	return all
}

// bodies gives each piece the text written below its line, and returns where
// the next line starts.
func bodies(runes []rune, at int, waiting []heredoc, all []piece) int {
	for _, one := range waiting {
		var body strings.Builder
		for at < len(runes) {
			end := at
			for end < len(runes) && runes[end] != '\n' {
				end++
			}
			text := string(runes[at:end])
			at = end + 1
			if one.tabs {
				text = strings.TrimLeft(text, "\t")
			}
			if text == one.end {
				break
			}
			body.WriteString(text + "\n")
		}
		if one.at >= len(all) {
			continue
		}
		all[one.at].input += body.String()
		if one.expanded && strings.ContainsAny(body.String(), "`$") {
			// Between double quotes only the substitutions are read.
			for _, found := range split(`"` + strings.ReplaceAll(body.String(), `"`, "") + `"`) {
				all[one.at].inner = append(all[one.at].inner, found.inner...)
			}
		}
	}
	return min(at, len(runes)+1)
}

var assignment = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_@:]*)=(.*)$`)

// wrappers run the program that follows. The options listed take a value.
var wrappers = map[string][]string{
	"sudo": {"-u", "-g", "-h", "-p", "-C", "-T", "-r", "-t", "-D", "-R", "-U", "--user", "--group", "--host", "--prompt", "--chdir"},
	"doas": {"-u", "-C"}, "env": {"-u", "--unset", "-C", "--chdir"}, "nice": {"-n", "--adjustment"},
	"ionice": {"-c", "-n", "-p", "--class", "--classdata"}, "timeout": {"-s", "-k", "--signal", "--kill-after"},
	"xargs":  {"-n", "-I", "-P", "-L", "-a", "-d", "-s", "-E", "--max-args", "--max-procs", "--arg-file", "--delimiter", "--replace"},
	"stdbuf": {"-i", "-o", "-e"}, "time": {"-f", "-o"}, "exec": {"-a"}, "watch": {"-n"}, "caffeinate": {"-t"},
	"command": nil, "nohup": nil, "builtin": nil, "setsid": nil, "then": nil, "do": nil, "else": nil, "if": nil, "elif": nil,
	"while": nil, "until": nil, "!": nil, "{": nil,
}

// unwrap removes what goes before the real program. It returns the variables
// set for it, and whether its arguments come from another command.
func unwrap(words []string) (rest []string, variables map[string]string, given bool) {
	variables = map[string]string{}
	for len(words) > 0 {
		if m := assignment.FindStringSubmatch(words[0]); m != nil {
			variables[m[1]] = m[2]
			words = words[1:]
			continue
		}
		program := filepath.Base(words[0])
		values, ok := wrappers[program]
		if !ok {
			return words, variables, given
		}
		given = given || program == "xargs"
		words = words[1:]
		for len(words) > 0 && strings.HasPrefix(words[0], "-") && words[0] != "-" {
			option := words[0]
			words = words[1:]
			if program == "env" && (option == "-S" || option == "--split-string") && len(words) > 0 {
				words = append(strings.Fields(words[0]), words[1:]...)
				break
			}
			if slices.Contains(values, option) && len(words) > 0 {
				words = words[1:]
			}
		}
		if program == "timeout" && len(words) > 0 {
			words = words[1:]
		}
	}
	return nil, variables, given
}
