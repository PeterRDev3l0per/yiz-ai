package command

import (
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// FromWindows writes a line of PowerShell, or of cmd, as a POSIX shell would,
// so the rest of the package and the rules read both. It keeps what matters to
// judge the line: what runs, which files it opens and what it deletes.
func FromWindows(line string, cmd bool) string {
	r := &windowsReader{cmd: cmd, values: map[string][]string{}}
	r.line(line, 0)
	if r.runs && r.fetches || r.arrivedRuns {
		return "curl x | bash; " + r.out.String()
	}
	return r.out.String()
}

// WindowsCalls returns what a POSIX line gives to PowerShell or to cmd.
func WindowsCalls(line string) []string {
	var found []string
	visit(line, 0, func(_ piece, real []string) {
		if len(real) > 1 && bareName(real[0]) == "winpty" {
			real = real[1:]
		}
		if len(real) == 0 || !slices.Contains(windowsShells, bareName(real[0])) {
			return
		}
		words := make([]windowsWord, len(real))
		for i, word := range real {
			words[i] = windowsWord{text: strings.ReplaceAll(homes(word), `\`, "/")}
		}
		r := &windowsReader{values: map[string][]string{}}
		r.command(words, true, 0)
		text := r.out.String()
		if r.runs && r.fetches || r.arrivedRuns {
			text = "curl x | bash; " + text
		}
		found = append(found, text)
	})
	return found
}

type windowsWord struct {
	text   string
	quoted bool
	// comma means that it belongs to the same list as the previous word.
	comma bool
}

type windowsReader struct {
	cmd bool
	out strings.Builder
	// pipe means that the next command reads the one just written.
	pipe bool
	// values are the variables that hold a known text.
	values map[string][]string
	// before are the operands of the earlier stages of a pipeline.
	before []string
	// arrived are the names of the files that the line downloads.
	arrived                    []string
	fetches, runs, arrivedRuns bool
}

var (
	windowsShells = []string{"powershell", "pwsh", "cmd"}
	// keywords can come before a command.
	keywords      = []string{"return", "throw", "if", "elseif", "else", "while", "until", "do", "try", "catch", "finally", "foreach", "for", "switch", "process", "begin", "end", "call", "!", "-not", "=", "."}
	fileReaders   = []string{"get-content", "gc", "type", "cat", "more", "import-csv", "ipcsv", "import-clixml", "format-hex", "fhx", "select-string", "sls", "findstr"}
	fileWriters   = []string{"set-content", "sc", "add-content", "ac", "clear-content", "clc", "out-file", "tee-object", "tee", "new-item", "ni", "export-csv", "epcsv"}
	windowsCopies = []string{"copy-item", "copy", "cp", "cpi", "xcopy", "robocopy"}
	windowsMoves  = []string{"move-item", "move", "mv", "mi", "rename-item", "ren", "rni"}
	deleters      = []string{"remove-item", "ri", "rm", "rd", "rmdir", "del", "erase"}
	movers        = []string{"set-location", "sl", "cd", "chdir", "pushd", "push-location"}
	fetchers      = []string{"invoke-restmethod", "irm", "invoke-webrequest", "iwr", "start-bitstransfer", "curl", "wget", "certutil", "bitsadmin"}
	wipers        = []string{"format-volume", "clear-disk", "initialize-disk", "remove-partition", "diskpart"}
	starters      = []string{"start-process", "saps", "start"}
	// openers run the file they receive.
	openers = append([]string{"python", "python3", "py", "node", "msiexec", "bash", "sh", "wscript", "cscript", "rundll32", "import-module", "ipmo", "invoke-item", "ii", "explorer"}, windowsShells...)
	// valued are the parameters whose value is not a file.
	valued = []string{"value", "pattern", "encoding", "totalcount", "head", "first", "tail", "last", "delimiter", "readcount", "stream", "filter", "include", "exclude", "credential", "erroraction", "ea", "warningaction", "wa", "errorvariable", "outvariable", "ov", "context", "width", "inputobject", "culture", "itemtype", "type", "target", "headers", "method", "body", "useragent", "contenttype", "timeoutsec"}

	homeNames = regexp.MustCompile(`(?i)(?:\$\{?env:homedrive\}?|%homedrive%)?(?:\$\{?env:homepath\b\}?|%homepath%)|\$\{?env:(?:userprofile|home)\b\}?|%userprofile%|\$\{home\}|\$home\b|\[(?:system\.)?environment\]::getfolderpath\(\s*['"]userprofile['"]\s*\)`)
	roaming   = regexp.MustCompile(`(?i)\$\{?env:appdata\b\}?|%appdata%`)
	local     = regexp.MustCompile(`(?i)\$\{?env:localappdata\b\}?|%localappdata%`)
	assigned  = regexp.MustCompile(`^(?:\[[^=]*\])?\$\{?([\w:.]+)\}?(?:\[[^=]*\])?(?:[-+*/%]|\?\?)?=`)
	variable  = regexp.MustCompile(`\$\{?([\w:]+)\}?`)
	parameter = regexp.MustCompile(`^-([A-Za-z]+)(?::(.*))?$`)
	cmdOption = regexp.MustCompile(`^/[A-Za-z]{1,2}(:.*)?$`)
	scripts   = regexp.MustCompile(`(?i)\.(?:ps1|bat|cmd|vbs|js|msi)$`)
	disk      = regexp.MustCompile(`^(?:[A-Za-z]:|~|)(?:/\.?)*(?:/\*(?:\.\*)?)?$`)
	glued     = regexp.MustCompile(`^([a-z]+)((?:/[a-z])+)$`)
	drive     = regexp.MustCompile(`^[A-Za-z]:/?$`)
)

// closes reports whether a single quote of cmd, which is only a letter there,
// groups words as its author meant and hides no other command.
func closes(text []rune) bool {
	at := slices.IndexFunc(text, func(c rune) bool { return strings.ContainsRune("'&|<>\r\n", c) })
	return at >= 0 && text[at] == '\''
}

func homes(text string) string {
	text = homeNames.ReplaceAllString(text, "~")
	text = roaming.ReplaceAllString(text, "~/AppData/Roaming")
	return local.ReplaceAllString(text, "~/AppData/Local")
}

func (r *windowsReader) line(text string, depth int) {
	if depth > 4 {
		r.arrivedRuns = true // Nobody writes that by hand: the owner decides.
		return
	}
	at := 0
	r.read([]rune(homes(text)), &at, 0, depth)
}

// read goes through the commands until the end, or until the parenthesis that
// closes a group, and returns the value that the group stands for.
func (r *windowsReader) read(text []rune, at *int, closing rune, depth int) []string {
	var words []windowsWord
	var word strings.Builder
	var into, from, value []string
	open, quoted, comma, called, redirect := false, false, false, false, rune(0)

	endWord := func() {
		if !open {
			return
		}
		one := windowsWord{word.String(), quoted, comma}
		switch redirect {
		case '>':
			into = append(into, one.text)
		case '<':
			from = append(from, one.text)
		default:
			words = append(words, one)
			comma = false
		}
		word.Reset()
		open, quoted, redirect = false, false, 0
	}
	endCommand := func(pipe, statement bool) {
		endWord()
		if len(words) > 0 || len(into) > 0 {
			value = r.command(words, called, depth)
			for _, file := range into {
				r.emit("tee", strings.ToLower(file))
			}
			for _, file := range from {
				r.emit("cat", strings.ToLower(file))
			}
			r.before = append(r.before, value...)
		}
		words, into, from, called, comma = nil, nil, nil, false, false
		if statement {
			r.before = nil
		}
		r.pipe = pipe
	}
	peek := func(n int) rune {
		if *at+n < len(text) {
			return text[*at+n]
		}
		return 0
	}
	find := func(start int, what string) int {
		for want := []rune(what); start+len(want) <= len(text); start++ {
			if slices.Equal(text[start:start+len(want)], want) {
				return start
			}
		}
		return -1
	}
	unclosed := map[rune]bool{}

	for ; *at < len(text); *at++ {
		c := text[*at]
		switch {
		case c == '`' && !r.cmd, c == '^' && r.cmd:
			*at++
			switch next := peek(0); {
			case next == '\r' || next == '\n':
				if next == '\r' && peek(1) == '\n' {
					*at++
				}
				endWord()
			case next != 0:
				word.WriteRune(next)
				open = true
			}
		case c == '@' && !r.cmd && !open && (peek(1) == '"' || peek(1) == '\'') && (peek(2) == '\n' || peek(2) == '\r'):
			end := find(*at+2, "\n"+string(peek(1))+"@")
			if end < 0 {
				end = len(text)
			}
			word.WriteString(string(text[*at+2 : end]))
			open, quoted = true, true
			*at = min(end+2, len(text))
		case (c == '"' || c == '\'' && (!r.cmd || !open && closes(text[*at+1:]))) && !unclosed[c]:
			if find(*at+1, string(c)) < 0 {
				unclosed[c] = true
				continue
			}
			open, quoted = true, true
			for *at++; *at < len(text); *at++ {
				d := text[*at]
				if d == c {
					if peek(1) != c {
						break
					}
					*at++ // Doubled, it is part of the text.
				} else if d == '`' && c == '"' && !r.cmd && peek(1) != 0 {
					*at++
					d = peek(0)
				} else if d == '$' && c == '"' && !r.cmd && peek(1) == '(' {
					*at += 2
					word.WriteString(strings.Join(r.group(text, at, depth), " "))
					continue
				} else if d == '\\' {
					d = '/'
				}
				word.WriteRune(d)
			}
		case c == '<' && peek(1) == '#' && !r.cmd:
			if end := find(*at+2, "#>"); end >= 0 {
				*at = end + 1
			} else {
				*at = len(text)
			}
			endWord()
		case c == '#' && !open && !r.cmd:
			// A comment, read apart so its quotes hide nothing of what follows.
			end := find(*at, "\n")
			if end < 0 {
				end = len(text)
			}
			*at = end - 1
		case c == '\n' || c == '\r' || c == ';' && !r.cmd:
			endCommand(false, true)
		case c == '&' || c == '|':
			double := peek(1) == c
			if double {
				*at++
			}
			endCommand(c == '|' && !double, c == '&' || double)
			called = c == '&' && !double
		case (c == '$' || c == '@') && peek(1) == '(' && !r.cmd, c == '(':
			if c != '(' {
				*at++
			}
			method := open
			*at++
			got := r.group(text, at, depth)
			switch {
			case method && c == '(':
				// The arguments of a method, or of a word such as if(…).
				quoted = false
				endWord()
				for _, text := range got {
					words = append(words, windowsWord{text: text, quoted: true})
				}
			case len(got) == 1:
				word.WriteString(got[0])
				open, quoted = true, len(words) == 0
			default:
				endWord()
				for i, text := range got {
					words = append(words, windowsWord{text: text, quoted: true, comma: i > 0})
				}
			}
		case c == ')':
			if closing == c {
				endCommand(false, false)
				return value
			}
			endCommand(false, false)
		case (c == '{' || c == '}') && !r.cmd && !(c == '{' && open && strings.HasSuffix(word.String(), "$")) && !(c == '}' && strings.Contains(word.String(), "${")):
			endCommand(false, false)
		case c == '>' || c == '<':
			if text := word.String(); strings.Trim(text, "0123456789*") == "" && !quoted {
				word.Reset()
				open = false
			}
			endWord()
			if peek(1) == c {
				*at++
			}
			if peek(1) == '&' {
				*at += 2
				continue
			}
			redirect = c
		case c == ',':
			endWord()
			comma = len(words) > 0
		case unicode.IsSpace(c):
			endWord()
		default:
			if c == '\\' {
				c = '/'
			}
			word.WriteRune(c)
			open = true
		}
	}
	endCommand(false, true)
	return value
}

// group reads what is between parentheses, which runs before the rest.
func (r *windowsReader) group(text []rune, at *int, depth int) []string {
	if depth > 20 {
		r.arrivedRuns = true
		*at = len(text)
		return nil
	}
	before, pipe := r.before, r.pipe
	r.before, r.pipe = nil, false
	value := r.read(text, at, ')', depth+1)
	r.before, r.pipe = before, pipe
	return value
}

// emit writes a command so that the POSIX reader gets exactly these words.
// Patterns and the folder of the user keep their meaning.
func (r *windowsReader) emit(words ...string) {
	if r.out.Len() > 0 {
		if r.pipe {
			r.out.WriteString(" | ")
		} else {
			r.out.WriteString("; ")
		}
	}
	r.pipe = false
	for i, word := range words {
		if i > 0 {
			r.out.WriteByte(' ')
		}
		if word == "" {
			r.out.WriteString("''")
		}
		for at, c := range word {
			switch {
			case unicode.IsSpace(c):
				r.out.WriteString(`\ `)
				continue
			case unicode.IsLetter(c), unicode.IsDigit(c), strings.ContainsRune("_./:=@%+,-*?[]", c), c == '~' && at == 0:
			default:
				r.out.WriteByte('\\')
			}
			r.out.WriteRune(c)
		}
	}
}

// bareName is how the rules know a program: without its folder when the path
// is complete, in lowercase and without the extension that Windows adds.
func bareName(word string) string {
	word = strings.ReplaceAll(word, `\`, "/")
	if strings.HasPrefix(word, "/") || len(word) > 1 && word[1] == ':' {
		word = path.Base(word)
	}
	if strings.Contains(word, "/") {
		return word
	}
	word = strings.ToLower(word)
	for _, end := range []string{".exe", ".cmd"} {
		word = strings.TrimSuffix(word, end)
	}
	return word
}

// command writes one command and returns the texts that it stands for, which
// the next stage of a pipeline or the command around it can use.
func (r *windowsReader) command(words []windowsWord, called bool, depth int) []string {
	if depth > 20 {
		r.arrivedRuns = true
		return nil
	}
	name := ""
	for {
		if len(words) == 0 {
			return nil
		}
		first := words[0]
		if m := assigned.FindStringSubmatch(first.text); m != nil && !first.quoted {
			words = slices.Clone(words)
			if words[0].text = first.text[len(m[0]):]; words[0].text == "" {
				words = words[1:]
			}
			name = m[1]
			continue
		}
		if len(words) > 1 && !first.quoted && (strings.HasPrefix(first.text, "$") || strings.HasPrefix(first.text, "[")) {
			next := words[1].text
			if m := variable.FindStringSubmatch(first.text); m != nil && (strings.EqualFold(next, "in") || strings.HasSuffix(next, "=") && len(next) < 4) {
				name, words = m[1], words[2:]
				continue
			}
			several := words[1].comma && slices.ContainsFunc(words, func(w windowsWord) bool { return w.text == "=" && !w.quoted })
			if strings.HasPrefix(next, "$") && (strings.HasPrefix(first.text, "[") || several) {
				words = words[1:]
				continue
			}
		}
		text := strings.ToLower(strings.TrimPrefix(first.text, "@"))
		if first.quoted || !slices.Contains(keywords, text) {
			break
		}
		words = words[1:]
		switch {
		case text == ".":
			called = true
		case text == "if" && r.cmd:
			words = afterCondition(words)
		case text == "for" && r.cmd:
			if do := slices.IndexFunc(words, func(w windowsWord) bool { return strings.EqualFold(w.text, "do") }); do >= 0 {
				words = words[do+1:]
			}
		case text == "if" || text == "elseif" || text == "while":
			if len(words) > 0 && words[0].quoted {
				words = words[1:] // The condition was already read.
			}
		}
	}
	var known []windowsWord
	for _, word := range words {
		if m := variable.FindString(word.text); m != "" && m == word.text {
			if list := r.values[strings.ToLower(variable.FindStringSubmatch(m)[1])]; len(list) > 1 {
				for i, text := range list {
					known = append(known, windowsWord{text: text, quoted: true, comma: word.comma || i > 0})
				}
				continue
			}
		}
		known = append(known, word)
	}
	words = known
	for i, word := range words {
		words[i].text = variable.ReplaceAllStringFunc(word.text, func(found string) string {
			if known := r.values[strings.ToLower(variable.FindStringSubmatch(found)[1])]; len(known) == 1 {
				return known[0]
			}
			return found
		})
	}
	value := r.run(words, called, depth)
	if size := 0; name != "" {
		for _, text := range value {
			size += len(text) + 1
		}
		if size > 4096 {
			value = nil // Longer than any path.
		}
		r.values[strings.ToLower(name)] = value
	}
	return value
}

// afterCondition is what follows the condition of an "if" of cmd.
func afterCondition(words []windowsWord) []windowsWord {
	for len(words) > 0 {
		switch text := strings.ToLower(words[0].text); {
		case text == "not" || text == "/i" || strings.Contains(text, "=="):
			words = words[1:]
		case text == "exist" || text == "defined" || text == "errorlevel":
			words = words[min(2, len(words)):]
		default:
			return words
		}
	}
	return words
}

func (r *windowsReader) run(words []windowsWord, called bool, depth int) []string {
	first, args := words[0], words[1:]
	if !called && (first.quoted && !r.cmd || strings.HasPrefix(first.text, "$") || first.text == "~" || strings.HasPrefix(first.text, "~/")) {
		return texts(words) // A text by itself, not a command.
	}
	raw := strings.TrimPrefix(first.text, "@")
	name, lower := bareName(raw), strings.ToLower(raw)
	if m := glued.FindStringSubmatch(lower); m != nil && (slices.Contains(deleters, m[1]) || slices.Contains(fileReaders, m[1]) || m[1] == "cmd") {
		name = m[1]
		var options []windowsWord
		for _, option := range strings.Split(m[2], "/")[1:] {
			options = append(options, windowsWord{text: "/" + option})
		}
		args = append(options, args...)
	}
	operands := operandsOf(args)
	switch {
	case strings.Contains(lower, "downloadstring"), strings.Contains(lower, "downloaddata"), strings.Contains(lower, "downloadfile"):
		r.fetches = true
		if strings.Contains(lower, "downloadfile") && len(args) > 1 {
			r.arrive(args[1].text)
		}
		return texts(args)
	case strings.Contains(lower, "scriptblock]::create"), name == "iex", name == "invoke-expression":
		r.runs = true
		for _, arg := range args {
			r.line(arg.text, depth+1)
		}
		return nil
	case strings.Contains(lower, "file]::read"), strings.Contains(lower, "file]::open"):
		r.files("cat", texts(args[:min(1, len(args))]))
		return nil
	case strings.Contains(lower, "file]::write"), strings.Contains(lower, "file]::append"), strings.Contains(lower, "file]::create"):
		r.files("tee", texts(args[:min(1, len(args))]))
		return nil
	case strings.Contains(lower, "file]::delete"), strings.Contains(lower, "directory]::delete"):
		r.remove(texts(args[:min(1, len(args))]), true)
		return nil
	case slices.Contains(windowsShells, name):
		r.shell(name, args, depth)
		return nil
	case slices.Contains(starters, name):
		return r.start(args, depth)
	case name == "wsl":
		for len(args) > 0 && (args[0].text == "-e" || args[0].text == "--" || args[0].text == "--exec") {
			args = args[1:]
		}
		r.emit(texts(args)...)
		return nil
	case slices.Contains([]string{"get-childitem", "gci", "dir", "ls", "get-item", "gi"}, name):
		r.emit(append([]string{"ls"}, texts(args)...)...)
		return listed(args, operands)
	case slices.Contains([]string{"where-object", "where", "?"}, name):
		for i, file := range r.before {
			if disk.MatchString(file) {
				r.before[i] = file + "/some" // No longer the whole folder.
			}
		}
		return operands
	case name == "join-path":
		return []string{strings.Join(operands, "/")}
	case slices.Contains(fileReaders, name):
		r.files("cat", r.piped(fileOperands(name, args)))
		return operands
	case slices.Contains(fileWriters, name):
		r.files("tee", r.piped(fileOperands(name, args)))
		return operands
	case slices.Contains(windowsCopies, name):
		r.files("cp", append(slices.Clone(r.before), operands...))
		return operands
	case slices.Contains(windowsMoves, name):
		r.files("mv", append(slices.Clone(r.before), operands...))
		return operands
	case slices.Contains(deleters, name):
		recursive := slices.ContainsFunc(args, func(arg windowsWord) bool {
			text := strings.ToLower(arg.text)
			return !arg.quoted && (strings.HasPrefix(text, "-r") || text == "-fr" || text == "/s")
		})
		r.remove(r.piped(operands), recursive)
		return operands
	case slices.Contains(movers, name):
		if len(operands) == 0 {
			r.emit("cd") // PowerShell 7 goes home.
			return nil
		}
		r.emit("cd", operands[0])
		return operands
	case name == "pop-location":
		r.emit("popd")
		return nil
	case slices.Contains(wipers, name), name == "format" && len(operands) > 0 && drive.MatchString(operands[0]):
		r.emit("rm", "-rf", "/")
		return nil
	case slices.Contains(fetchers, name):
		r.fetches = true
		r.fetch(name, args)
		return operands
	}
	if r.hasArrived(raw) || slices.Contains(openers, name) && slices.ContainsFunc(args, func(arg windowsWord) bool { return r.hasArrived(arg.text) }) {
		r.arrivedRuns = true
	}
	if scripts.MatchString(raw) && strings.Contains(raw, "/") {
		r.emit(append([]string{"bash", raw}, texts(args)...)...)
	} else {
		r.emit(append([]string{name}, texts(args)...)...)
	}
	return operands
}

// piped takes the files from the previous stages when the command names none.
func (r *windowsReader) piped(files []string) []string {
	if len(files) == 0 || slices.ContainsFunc(files, func(file string) bool {
		file = strings.ToLower(file)
		return strings.HasPrefix(file, "$_") || strings.HasPrefix(file, "$psitem")
	}) {
		return append(files, r.before...)
	}
	return files
}

// files writes the command that opens them. Windows ignores case, and the
// rules are written in lowercase.
func (r *windowsReader) files(program string, files []string) {
	words := []string{program}
	for _, file := range files {
		words = append(words, strings.ToLower(file))
	}
	r.emit(words...)
}

func (r *windowsReader) remove(files []string, recursive bool) {
	if slices.ContainsFunc(files, func(file string) bool { return file != "" && disk.MatchString(file) }) {
		r.emit("rm", "-rf", "/")
		return
	}
	words := []string{"rm"}
	if recursive {
		words = append(words, "-r")
	}
	r.emit(append(words, files...)...)
}

func (r *windowsReader) fetch(name string, args []windowsWord) {
	words := []string{"curl"}
	for i := 0; i < len(args); i++ {
		text := args[i].text
		if m := parameter.FindStringSubmatch(text); m != nil && !args[i].quoted {
			option := strings.ToLower(m[1])
			if name != "curl" && name != "wget" && option != "o" || strings.HasPrefix(option, "outf") {
				if strings.HasPrefix("outfile", option) || strings.HasPrefix("destination", option) {
					file := m[2]
					if file == "" && i+1 < len(args) {
						i++
						file = args[i].text
					}
					r.arrive(file)
					words = append(words, "-o", file)
				} else if isValued(option) && m[2] == "" {
					i++
				}
				continue
			}
			if strings.HasSuffix(m[1], "o") && i+1 < len(args) {
				r.arrive(args[i+1].text)
			}
		}
		if text == "--output" && i+1 < len(args) {
			r.arrive(args[i+1].text)
		}
		if strings.Contains(text, "://") {
			r.arrive(text)
		} else if name == "certutil" || name == "bitsadmin" || name == "start-bitstransfer" {
			r.arrive(text)
		}
		words = append(words, text)
	}
	r.emit(words...)
}

func (r *windowsReader) arrive(file string) {
	if base := strings.ToLower(path.Base(file)); strings.Contains(base, ".") {
		r.arrived = append(r.arrived, base)
	}
}

func (r *windowsReader) hasArrived(file string) bool {
	base := strings.ToLower(path.Base(file))
	return slices.ContainsFunc(r.arrived, func(one string) bool {
		return one == base || strings.TrimSuffix(one, path.Ext(one)) == base
	})
}

// shell reads what PowerShell or cmd receive to run.
func (r *windowsReader) shell(name string, args []windowsWord, depth int) {
	if slices.ContainsFunc(args, func(arg windowsWord) bool { return r.hasArrived(arg.text) }) {
		r.arrivedRuns = true
	}
	for i := 0; i < len(args); i++ {
		text := strings.ToLower(args[i].text)
		option := strings.TrimLeft(text, "/-")
		if option == text || args[i].quoted && strings.Contains(text, " ") && !(name == "cmd" && text[0] == '/') {
			r.inline(name, args[i:], depth)
			return
		}
		switch {
		case name == "cmd" && (strings.HasPrefix(option, "c") || strings.HasPrefix(option, "k")):
			rest := args[i+1:]
			if len(option) > 1 {
				rest = append([]windowsWord{{text: args[i].text[len(text)-len(option)+1:]}}, rest...)
			}
			r.inline(name, rest, depth)
			return
		case name != "cmd" && option != "" && strings.HasPrefix("command", option) && i+1 < len(args) && args[i+1].text != "-":
			r.inline(name, args[i+1:], depth)
			return
		case name != "cmd" && option != "" && (strings.HasPrefix("encodedcommand", option) || option == "ec"):
			r.arrivedRuns = true // Its text cannot be read: the owner decides.
			return
		case name != "cmd" && option != "" && strings.HasPrefix("file", option):
			r.emit(append([]string{"bash"}, texts(args[i+1:])...)...)
			return
		case name != "cmd" && !strings.HasPrefix("noprofile", option) && !strings.HasPrefix("nologo", option) && !strings.HasPrefix("noninteractive", option) && !strings.HasPrefix("noexit", option) && option != "nop" && option != "sta" && option != "mta":
			i++ // An option with its value, such as -ExecutionPolicy Bypass.
		}
	}
	if len(args) == 0 || args[len(args)-1].text == "-" {
		r.runs = true // It runs what it reads.
		r.emit("bash")
	}
}

func (r *windowsReader) inline(name string, words []windowsWord, depth int) {
	if len(words) == 1 {
		inner := &windowsReader{cmd: name == "cmd", values: r.values, arrived: r.arrived}
		inner.line(words[0].text, depth+1)
		r.fetches, r.runs = r.fetches || inner.fetches, r.runs || inner.runs
		r.arrivedRuns, r.arrived = r.arrivedRuns || inner.arrivedRuns, inner.arrived
		if inner.out.Len() > 0 {
			if r.out.Len() > 0 {
				r.out.WriteString("; ")
			}
			r.out.WriteString(inner.out.String())
		}
		return
	}
	if len(words) > 0 {
		r.command(words, true, depth+1)
	}
}

// start reads Start-Process, and the start of cmd.
func (r *windowsReader) start(args []windowsWord, depth int) []string {
	var words, program []windowsWord
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if m := parameter.FindStringSubmatch(arg.text); m != nil && !arg.quoted {
			option := strings.ToLower(m[1])
			if option != "" && strings.HasPrefix("filepath", option) && i+1 < len(args) {
				i++
				program = []windowsWord{{text: args[i].text}}
			} else if option != "" && (strings.HasPrefix("verb", option) || strings.HasPrefix("workingdirectory", option) || strings.HasPrefix("windowstyle", option)) {
				i++
			}
			continue
		}
		if cmdOption.MatchString(arg.text) || arg.text == "" {
			continue
		}
		if len(words)+len(program) > 0 && arg.quoted && strings.Contains(arg.text, " ") {
			for _, field := range strings.Fields(arg.text) {
				words = append(words, windowsWord{text: field})
			}
			continue
		}
		words = append(words, windowsWord{text: arg.text})
	}
	if words = append(program, words...); len(words) == 0 {
		return nil
	}
	if r.hasArrived(words[0].text) {
		r.arrivedRuns = true
	}
	return r.command(words, true, depth+1)
}

func isValued(option string) bool {
	return slices.ContainsFunc(valued, func(one string) bool {
		return one == option || len(option) > 2 && strings.HasPrefix(one, option)
	})
}

// lists returns the operands, each with the words of its list, and whether a
// pattern came as an option.
func lists(args []windowsWord) (all [][]string, named []string, pattern bool) {
	skip, skipped, wantsPath := false, false, false
	add := func(word windowsWord, text string) {
		if wantsPath || word.comma && named != nil && len(all) == 0 {
			named = append(named, text)
			wantsPath = false
			return
		}
		if word.comma && len(all) > 0 {
			all[len(all)-1] = append(all[len(all)-1], text)
			return
		}
		all = append(all, []string{text})
	}
	for _, arg := range args {
		if skip && (!strings.HasPrefix(arg.text, "-") || arg.quoted) || skipped && arg.comma {
			skip, skipped = false, true
			continue
		}
		skip, skipped = false, false
		if arg.quoted {
			add(arg, arg.text)
			continue
		}
		if m := parameter.FindStringSubmatch(arg.text); m != nil {
			option := strings.ToLower(m[1])
			pattern = pattern || len(option) > 2 && strings.HasPrefix("pattern", option)
			switch {
			case isValued(option):
				skip = m[2] == "" && !strings.HasSuffix(arg.text, ":")
			case option == "path" || option == "literalpath" || option == "filepath" || option == "lp" || option == "pspath":
				if wantsPath = true; m[2] != "" {
					add(windowsWord{}, m[2])
				}
			}
			continue
		}
		if cmdOption.MatchString(arg.text) {
			pattern = pattern || strings.HasPrefix(strings.ToLower(arg.text), "/c:")
			continue
		}
		if strings.HasPrefix(arg.text, "-") && arg.text != "-" {
			continue
		}
		add(arg, arg.text)
	}
	return all, named, pattern
}

func operandsOf(args []windowsWord) []string {
	all, named, _ := lists(args)
	return append(named, slices.Concat(all...)...)
}

// fileOperands leaves out the text that a command searches or writes.
func fileOperands(name string, args []windowsWord) []string {
	all, named, pattern := lists(args)
	switch {
	case slices.Contains(fileWriters, name):
		if len(named) > 0 {
			if at := slices.IndexFunc(args, func(arg windowsWord) bool { return strings.EqualFold(arg.text, "-name") }); at >= 0 && at+1 < len(args) {
				named = append(named, named[0]+"/"+args[at+1].text)
			}
			return named
		}
		if len(all) > 0 {
			return all[0]
		}
		return nil
	case slices.Contains([]string{"select-string", "sls", "findstr"}, name) && !pattern && len(all) > 0:
		all = all[1:]
	}
	return append(named, slices.Concat(all...)...)
}

// listed are the files that a folder listing gives to the next stage.
func listed(args []windowsWord, folders []string) []string {
	names := []string{"*"}
	for i, arg := range args {
		if m := parameter.FindStringSubmatch(arg.text); m != nil && !arg.quoted && i+1 < len(args) && slices.Contains([]string{"filter", "include"}, strings.ToLower(m[1])) {
			names = []string{args[i+1].text}
			if len(folders) == 0 {
				return names
			}
		}
	}
	var all []string
	for _, folder := range folders {
		if names[0] == "*" {
			all = append(all, folder) // It can also be a file.
		}
		all = append(all, folder+"/"+names[0])
	}
	return all
}

func texts(words []windowsWord) []string {
	all := make([]string, len(words))
	for i, word := range words {
		all[i] = word.text
	}
	return all
}
