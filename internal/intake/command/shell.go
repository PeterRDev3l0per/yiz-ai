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
	// from are the files that it reads as its input.
	from []string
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
// piece of their own. It is false for a line that never closes what it opens,
// which cannot be trusted.
func split(line string) ([]piece, bool) {
	r := reader{text: []rune(line), closed: true}
	r.commands(false)
	return r.all, r.closed
}

type reader struct {
	text   []rune
	at     int
	closed bool
	depth  int
	all    []piece
}

func (r *reader) next(want string) bool {
	for i, c := range []rune(want) {
		if r.at+1+i >= len(r.text) || r.text[r.at+1+i] != c {
			return false
		}
	}
	return true
}

// inner reads a substitution that starts at the parenthesis, with the same
// rules as the rest, and leaves the reader on the one that closes it.
func (r *reader) inner() string {
	start := r.at + 1
	if r.depth > 20 {
		r.closed, r.at = false, len(r.text)
		return string(r.text[min(start, len(r.text)):])
	}
	if r.next("(") { // Arithmetic, where "<<" is a number moving.
		depth := 0
		for ; r.at < len(r.text); r.at++ {
			switch r.text[r.at] {
			case '(':
				depth++
			case ')':
				if depth--; depth == 0 {
					return string(r.text[start:r.at])
				}
			}
		}
		r.closed = false
		return string(r.text[start:])
	}
	nested := reader{text: r.text, at: start, closed: true, depth: r.depth + 1}
	if !nested.commands(true) || !nested.closed {
		r.closed = false
	}
	r.at = nested.at
	return string(r.text[start:min(r.at, len(r.text))])
}

func (r *reader) ticks() string {
	start := r.at + 1
	for r.at++; r.at < len(r.text) && r.text[r.at] != '`'; r.at++ {
		if r.text[r.at] == '\\' {
			r.at++
		}
	}
	if r.at >= len(r.text) {
		r.closed = false
	}
	return string(r.text[min(start, len(r.text)):min(r.at, len(r.text))])
}

// commands reads until the end, or until the parenthesis that closes a
// substitution. It is false when that one never comes.
func (r *reader) commands(nested bool) bool {
	var now piece
	var word strings.Builder
	var waiting []heredoc
	open, quoted, quote, redirect, parentheses := false, false, rune(0), "", 0

	endWord := func() {
		text := word.String()
		if open {
			switch {
			case redirect == "":
				now.words = append(now.words, text)
			case redirect == "<<" || redirect == "<<-":
				waiting = append(waiting, heredoc{text, redirect == "<<-", !quoted, len(r.all)})
			case redirect == "<<<":
				now.input += text + "\n"
			case strings.HasPrefix(redirect, ">") && strings.Trim(text, "0123456789-") != "":
				now.into = append(now.into, text)
			case redirect == "<" || redirect == "<>":
				now.from = append(now.from, text)
				if redirect == "<>" {
					now.into = append(now.into, text)
				}
			}
			redirect = ""
		}
		word.Reset()
		open, quoted = false, false
	}
	endPiece := func(pipe bool) {
		endWord()
		redirect = ""
		if len(now.words)+len(now.into)+len(now.from)+len(now.inner) > 0 || now.input != "" || len(waiting) > 0 && waiting[len(waiting)-1].at == len(r.all) {
			r.all = append(r.all, now)
		}
		now = piece{piped: pipe}
	}
	expand := func(text string) {
		now.inner = append(now.inner, text)
		word.WriteRune('$')
		open = true
	}
	braces := 0 // Inside ${…}, where only quotes and substitutions matter.

	for ; r.at < len(r.text); r.at++ {
		c := r.text[r.at]
		switch {
		case quote == '\'':
			if c == quote {
				quote = 0
			} else {
				word.WriteRune(c)
			}
		case c == '\\':
			if r.at++; r.at < len(r.text) && r.text[r.at] != '\n' {
				if quote != 0 && !strings.ContainsRune("$`\"\\", r.text[r.at]) {
					word.WriteRune('\\')
				}
				word.WriteRune(r.text[r.at])
				open = true
			}
		case c == '$' && r.next("("), quote == 0 && braces == 0 && (c == '<' || c == '>') && r.next("("):
			r.at++
			expand(r.inner())
		case c == '`':
			expand(r.ticks())
		case c == '$' && r.next("{"):
			r.at++
			braces++
			word.WriteString("${")
			open = true
		case braces > 0 && c == '}':
			braces--
			word.WriteRune(c)
		case quote != 0:
			if c == quote {
				quote = 0
			} else {
				word.WriteRune(c)
			}
		case c == '$' && r.next("'"): // Here a backslash protects the quote.
			for r.at += 2; r.at < len(r.text) && r.text[r.at] != '\''; r.at++ {
				if r.text[r.at] == '\\' && r.at+1 < len(r.text) {
					r.at++
				}
				word.WriteRune(r.text[r.at])
			}
			if r.at >= len(r.text) {
				r.closed = false
			}
			open, quoted = true, true
		case c == '$' && r.next(`"`):
		case c == '\'' && braces > 0 && quote == '"':
			word.WriteRune(c)
		case c == '\'' || c == '"':
			quote, open, quoted = c, true, true
		case braces > 0:
			word.WriteRune(c)
		case c == '&' && r.next(">"):
			endWord()
		case c == '<' || c == '>':
			if open && !quoted && strings.Trim(word.String(), "0123456789") == "" {
				word.Reset() // The number of the output.
				open = false
			}
			endWord()
			operator := string(c)
			for r.at+1 < len(r.text) && len(operator) < 3 && strings.ContainsRune("<>&|-", r.text[r.at+1]) {
				if r.text[r.at+1] == '-' && operator != "<<" {
					break
				}
				r.at++
				operator += string(r.text[r.at])
			}
			redirect = operator
		case c == '\n':
			endPiece(false)
			if len(waiting) > 0 {
				r.bodies(waiting)
				waiting = nil
			}
		case c == ';':
			endPiece(false)
		case c == '&':
			if r.next("&") {
				r.at++
			}
			endPiece(false)
		case c == '|':
			pipe := !r.next("|")
			if !pipe || r.next("&") {
				r.at++
			}
			endPiece(pipe)
		case c == '(' && !open && len(now.words) == 0 && r.next("("):
			now.inner = append(now.inner, r.inner())
			endPiece(false)
		case c == '(':
			parentheses++
			endPiece(false)
			r.all = append(r.all, piece{words: []string{"("}})
		case c == ')':
			endPiece(false)
			if nested && parentheses == 0 {
				return true
			}
			parentheses--
			r.all = append(r.all, piece{words: []string{")"}})
		case c == '#' && !open:
			for r.at+1 < len(r.text) && r.text[r.at+1] != '\n' {
				r.at++
			}
		case c == ' ' || c == '\t' || c == '\r':
			endWord()
		default:
			word.WriteRune(c)
			open = true
		}
	}
	r.closed = r.closed && quote == 0 && braces == 0
	endPiece(false)
	return false
}

// bodies gives each piece the text written below its line, and leaves the
// reader on the end of the last one.
func (r *reader) bodies(waiting []heredoc) {
	at := r.at + 1
	for _, one := range waiting {
		var body strings.Builder
		found := false
		for at < len(r.text) && !found {
			end := at
			for end < len(r.text) && r.text[end] != '\n' {
				end++
			}
			text := string(r.text[at:end])
			if one.tabs {
				text = strings.TrimLeft(text, "\t")
			}
			if found = text == one.end; !found {
				body.WriteString(text + "\n")
			}
			at = end + 1
		}
		r.closed = r.closed && found
		if one.at >= len(r.all) {
			continue
		}
		r.all[one.at].input += body.String()
		if one.expanded && strings.ContainsAny(body.String(), "`$") {
			// As between double quotes, only the substitutions are read.
			pieces, closed := split(`"` + strings.ReplaceAll(body.String(), `"`, "") + `"`)
			r.closed = r.closed && closed
			for _, found := range pieces {
				r.all[one.at].inner = append(r.all[one.at].inner, found.inner...)
			}
		}
	}
	r.at = min(at, len(r.text)) - 1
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
