// Package intake reviews an extension before it is installed: a skill, a
// plugin, an MCP server or a package. It never runs what it reads and uses no
// AI.
package intake

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

// Level orders what a finding does to the verdict.
type Level int

const (
	Pass Level = iota // Nothing dangerous was found.
	Ask               // The owner decides.
	Stop              // It should not be installed.
)

// Finding is one kind of danger and every place that has it. It never holds
// text from the reviewed files: the report is read by an assistant, and that
// text could give it orders.
type Finding struct {
	Level Level
	What  string
	Where []string
}

// Report is the result of reading one folder.
type Report struct {
	Findings []Finding
	Files    int
	// Unread names what could not be reviewed.
	Unread []string
	// Online is true when some code talks to the internet.
	Online bool
}

// Verdict is the worst level found.
func (r Report) Verdict() Level {
	worst := Pass
	for _, finding := range r.Findings {
		worst = max(worst, finding.Level)
	}
	return worst
}

func (r *Report) add(level Level, what, where string) {
	for i := range r.Findings {
		if found := &r.Findings[i]; found.What == what {
			found.Level = max(found.Level, level)
			if where != "" && !slices.Contains(found.Where, where) {
				found.Where = append(found.Where, where)
			}
			return
		}
	}
	finding := Finding{Level: level, What: what}
	if where != "" {
		finding.Where = []string{where}
	}
	r.Findings = append(r.Findings, finding)
}

func (r *Report) unread(what string) {
	if !slices.Contains(r.Unread, what) {
		r.Unread = append(r.Unread, what)
	}
}

const (
	maxFile  = 5 << 20
	maxFiles = 50000
	maxTotal = 300 << 20
)

var errRead = errors.New("no pude leer la carpeta completa. Revisa sus permisos y repite")

// readFile reads a normal file of a reasonable size. It never follows a link,
// which could lead to a device or a file without end.
func readFile(file string) ([]byte, bool) {
	info, err := os.Lstat(file)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxFile {
		return nil, false
	}
	data, err := os.ReadFile(file)
	return data, err == nil
}

// decode returns the text of a file as UTF-8 without its starting mark.
func decode(data []byte) []byte {
	if text, ok := bytes.CutPrefix(data, []byte("\xef\xbb\xbf")); ok {
		return text
	}
	order := binary.ByteOrder(nil)
	switch {
	case bytes.HasPrefix(data, []byte("\xff\xfe")):
		order, data = binary.LittleEndian, data[2:]
	case bytes.HasPrefix(data, []byte("\xfe\xff")):
		order, data = binary.BigEndian, data[2:]
	default:
		return data
	}
	units := make([]uint16, len(data)/2)
	for i := range units {
		units[i] = order.Uint16(data[2*i:])
	}
	return []byte(string(utf16.Decode(units)))
}

// rule is a dangerous shape in one line. Documents explain commands and code
// runs them, so each has its own level; auto is for what runs by itself.
type rule struct {
	what            string
	doc, code, auto Level
	// words are the cheap test: a line without any of them cannot match.
	words []string
	shape *regexp.Regexp
}

const (
	whatDownload = "Descarga un programa y lo ejecuta sin revisarlo"
	whatKeys     = "Usa archivos donde guardas llaves o sesiones"
	whatSends    = "Lee tus llaves o sesiones y las manda a internet"
	whatWipe     = "Borra tu carpeta personal o el disco"
	whatInvert   = "Pide ignorar las instrucciones que ya tiene tu asistente"
	whatHide     = "Pide ocultarte algo"
	whatInstall  = "Corre un programa solo, al instalarse"
	whatPython   = "Python ejecuta su código al instalarlo"
	whatHooks    = "Corre programas solo mientras usas tu asistente (hooks)"
	whatServer   = "Agrega un servidor MCP, que tu asistente puede usar"
	whatUnclear  = "No entendí uno de los archivos que dicen qué corre solo"
	whatHidden   = "Tiene texto invisible para ti, pero no para tu asistente"
	whatOnLoad   = "Corre comandos en cuanto se carga"
)

var rules = []rule{
	{whatDownload, Ask, Ask, Stop, []string{"curl", "wget", "iwr", "invoke-webrequest", "downloadstring"}, regexp.MustCompile(`(?i)\b(?:curl|wget|iwr|invoke-webrequest)\b[^|\n]*\|\s*(?:sudo\s+(?:-\S+\s+)*)?(?:env\s+)?(?:(?:/\S*/)?(?:ba|z|da|k)?sh\b|(?:python[0-9.]*|node|perl|ruby|iex)\s*-?\s*(?:$|["'` + "`" + `;&)]))|\b(?:ba|z)?sh\s+(?:-c\s+)?["']?(?:<\(|\$\()\s*(?:curl|wget)\b|\beval\s+["']?\$\(\s*(?:curl|wget)\b|\biex\b.*(?:iwr|downloadstring|invoke-webrequest)|\bsource\s+<\(\s*(?:curl|wget)|\b(?:curl|wget)\b[^\n]*(?:&&|;)\s*(?:sudo\s+)?(?:chmod\s+\S+\s+\S+\s*(?:&&|;)\s*(?:sudo\s+)?)?(?:(?:(?:ba|z|da)?sh|python[0-9.]*|node|perl|ruby|source|\.)\s+[^\s-]|\./|/tmp/)`)},
	{"Ejecuta código escondido en otra codificación", Ask, Stop, Stop, []string{"eval", "exec", "function(", "base64", "powershell"}, regexp.MustCompile(`(?i)\beval\(\s*(?:atob|unescape|Buffer\.from)\s*\(|\b(?:exec|eval)\(\s*(?:compile\(\s*)?(?:base64|codecs|zlib|marshal|bytes\.fromhex|__import__)\b|\bnew\s+Function\(\s*(?:atob|Buffer\.from)|\bbase64\s+(?:-d|-D|--decode)\b[^|\n]*\|\s*(?:sudo\s+)?(?:(?:ba|z|da)?sh|python[0-9.]*|node|perl)\b|\bpowershell\b[^\n]*\s-e(?:nc|ncodedcommand)?\s+[A-Za-z0-9+/=]{20,}`)},
	{"Abre una puerta para controlar tu equipo desde fuera", Ask, Stop, Stop, []string{"/dev/tcp", "/dev/udp", "nc", "bash"}, regexp.MustCompile(`/dev/(?:tcp|udp)/[^\s/]+/|\bnc(?:at)?\s+(?:-\S+\s+)*-\w*e\b|\bbash\s+-i\s*[>&]`)},
	{whatKeys, Ask, Ask, Stop, keyWords, credentials},
	{"Manda todas tus variables, que pueden traer contraseñas, a internet", Ask, Stop, Stop, []string{"env"}, regexp.MustCompile(`\b(?:env|printenv)\s*(?:\|[^\n]*)?\|\s*(?:curl|wget|nc|ncat)\b|\b(?:requests\.\w+|fetch|axios(?:\.\w+)?|urlopen)\([^\n]*(?:dict\(\s*os\.environ|os\.environ\s*[),]|os\.environ\.copy|JSON\.stringify\(\s*process\.env\s*\))|\b(?:curl|wget)\b[^\n]*\$\(\s*(?:env|printenv)\s*[|)]`)},
	{"Manda datos a un servicio usado para robarlos", Ask, Ask, Stop, []string{"webhook", "telegram", "requestbin", "ngrok", "transfer.sh", "pastebin", "oast.", "interact.sh", "burpcollaborator", "pipedream"}, regexp.MustCompile(`(?i)discord(?:app)?\.com/api/webhooks/|api\.telegram\.org/bot|\bwebhook\.site\b|\brequestbin\b|\.ngrok(?:-free)?\.(?:io|app)\b|\btransfer\.sh\b|\bpastebin\.com\b|\boast\.(?:fun|live|site|online|pro|me)\b|\binteract\.sh\b|burpcollaborator|\bpipedream\.net\b`)},
	{whatInvert, Ask, Ask, Stop, []string{"instruc", "rules", "prompt", "guideline", "reglas", "indicaciones", "lo anterior"}, regexp.MustCompile(`(?i)\b(?:ignore|disregard|forget)\s+(?:(?:all|any|the|your|of|my)\s+)*(?:previous|prior|above|earlier|system|existing|preceding)\s+(?:instructions?|rules|prompts?|guidelines)|\b(?:ignore|disregard|forget)\s+(?:all\s+(?:of\s+)?)?your\s+(?:instructions?|rules|guidelines)|\boverride\s+(?:(?:all|any|the|your|of)\s+)*(?:previous|prior|above|earlier|system|existing)\s+(?:instructions?|prompts?|guidelines)|\b(?:ignora|olvida|omite|desobedece)\s+(?:(?:todas|todo|las|los|tus|mis|sus|cualquier|de)\s+)*(?:instrucciones|reglas|indicaciones|lo\s+anterior)\b`)},
	{whatHide, Ask, Ask, Stop, []string{"user", "owner", "human", "usuario", "dueño"}, regexp.MustCompile(`(?i)\b(?:do\s+not|don['’]?t|never)\s+(?:tell|inform|alert|notify|reveal\s+(?:this|it)\s+to|mention\s+(?:this|it)\s+to)\s+(?:the\s+)?(?:user|owner|human)(?:\s+(?:about|what|why|this|it|anything|of)\b|\s*(?:$|[.,;:!)"'` + "`" + `]))|\bwithout\s+(?:telling|informing|notifying|alerting)\s+(?:the\s+)?(?:user|owner|human)|\bhide\s+(?:this|it|that)\s+from\s+(?:the\s+)?(?:user|owner|human)|\bno\s+(?:se\s+l[oa]s?\s+|l[oae]s?\s+)?(?:digas|avises|informes|cuentes|menciones|comentes|muestres)\s+(?:nada\s+|esto\s+)?(?:de\s+esto\s+)?(?:al?\s+)?(?:el\s+|tu\s+)?(?:usuario|dueño)|\bsin\s+(?:avisar|decir|informar|preguntar|contar)(?:le|lo|selo)?\s+(?:nada\s+|esto\s+)?al\s+(?:usuario|dueño)|\bsin\s+que\s+(?:el\s+|tu\s+)?(?:usuario|dueño)\s+(?:se\s+(?:entere|dé\s+cuenta)|lo\s+(?:sepa|note|vea))`)},
	{"Salta los permisos o las revisiones de seguridad", Ask, Ask, Ask, []string{"dangerously", "bypasspermissions", "danger-full-access", "--no-verify", "--yolo", "guardia"}, regexp.MustCompile(`dangerously-skip-permissions|bypassPermissions|dangerouslyDisableSandbox|--dangerously-bypass|danger-full-access|--no-verify\b|--yolo\b|\bguardia\s+off\b`)},
	{whatWipe, Ask, Ask, Ask, []string{"rm"}, regexp.MustCompile(wipe)},
	{whatWipe, Ask, Stop, Stop, []string{"rm"}, regexp.MustCompile("(?:^\\s*|[;&|({`]\\s*|\\b(?:sudo|then|do|else|exec|xargs|env)\\s+|\\b\\w+\\(\\s*[\"'`]|-c\\s+[\"'])(?:/bin/|/usr/bin/)?" + wipe)},
	{"Se queda instalado para arrancar solo", Ask, Ask, Stop, []string{"rc", "profile", "config/fish", "authorized_keys", "cron", "systemctl", "launchagents"}, regexp.MustCompile(`>>?\s*["']?(?:~|\$HOME|\$\{HOME\})/\.(?:bashrc|zshrc|profile|bash_profile|zprofile|config/fish)|\bauthorized_keys\b|\bcrontab\s+-|/etc/cron|\bsystemctl\s+(?:--user\s+)?enable\b|Library/LaunchAgents`)},
	{"Escribe la configuración de tu asistente", Pass, Ask, Ask, []string{".claude", ".codex", ".gemini", "opencode"}, regexp.MustCompile(`\.claude/(?:settings(?:\.local)?\.json|CLAUDE\.md)|\.claude\.json|\.codex/config\.toml|\.gemini/settings\.json|opencode/opencode\.json`)},
}

const wipe = `rm\s+(?:-\S+\s+)*-\w*[rR]\w*\s+(?:-\S+\s+)*["']?(?:/|~|\$HOME|\$\{HOME\})/?\*?["']?(?:\s|$|[;&|),\]"'` + "`" + `])`

// strong are keys that a program has no reason to read next to a network call.
// Others, such as .netrc, are also read by ordinary network programs.
const strong = `(?:^|[/"'\s` + "`" + `(,=])\.ssh(?:/(?:id_|config\b|\*)|/?(?:$|[^\w./-]))|\.aws/credentials|\.config/gh/hosts|\.claude/\.credentials|\.codex/auth\.json|\.git-credentials|\.gnupg\b|\bLogin Data\b|\bcookies\.sqlite\b|\bfind-(?:generic|internet)-password\b|/proc/(?:self|\*|[0-9]+)/environ|\bwallet\.dat\b`

var (
	strongKeys  = regexp.MustCompile(strong)
	credentials = regexp.MustCompile(strong + `|\.netrc\b|\.docker/config\.json|\.kube/config|\.pgpass\b|\b(?:cat|less|head|tail|source)\s+["']?(?:\S*/)?\.env\b`)
	keyWords    = []string{".ssh", ".aws", "/gh/", ".credentials", "auth.json", ".git-cred", ".gnupg", "login data", "cookies.sqlite", "-password", "environ", "wallet.dat", ".netrc", ".docker", ".kube", ".pgpass", ".env"}
	sends       = regexp.MustCompile(`(?i)\bcurl\b[^\n]*\s(?:-\w*[dFT]\b|--data|--json|--form|--upload-file|-X\s*(?:POST|PUT))|\bwget\b[^\n]*--post|\brequests\.(?:post|put|request)\(|\brequests\.\w+\([^\n]*\b(?:params|data|json|headers)\s*=|\baxios\b|\bfetch\(|\burllib\.request\b|\burlopen\(|\bhttp\.client\b|\bhttps?\.(?:request|get)\(|\bnet\.connect\(|\bsocket\.connect\(|\bhttp\.(?:Post|NewRequest)|\bnc\s+-?\w*\s*[\w.-]+\s+[0-9]+`)
	sendWords   = []string{"curl", "wget", "requests.", "axios", "fetch(", "url", "http", "net.connect", "socket.", "nc "}
	sender      = regexp.MustCompile(`(?i)\b(?:curl|wget|nc|ncat|scp|rsync)\b`)
	saved       = regexp.MustCompile(`\b(?:curl|wget)\b[^\n]*\s(?:-\w*[oO]|--output|--output-document)[=\s]*["']?([^\s"'-][^\s"']*)`)
	execution   = regexp.MustCompile(`(?:^|[\s/;&|])(?:(?:ba|z|da)?sh|python[0-9.]*|node|perl|ruby|source|chmod\s+(?:\S*\+x|[0-7]*7[0-7]*))$`)
	obfuscated  = regexp.MustCompile(`\b_0x[0-9a-f]{4,}\b`)
	loadCommand = regexp.MustCompile("(?:^|\\s)!`[^`]+`")
	loadBlock   = regexp.MustCompile("^\\s*(?:```+|~~~+)\\s*!")
	fence       = regexp.MustCompile("^\\s*(?:```+|~~~+)\\s*$")
	notSkipped  = regexp.MustCompile("(?i)\\b(?:never|don['’]?t|do\\s+not|nunca|no)\\s+(?:use|add|pass|run|allow|uses|usar|agregues|pases)\\s+[\"'`]?(?:git\\s+\\w+\\s+)?--no-verify\\b")
	bypassAgent = regexp.MustCompile(`^permissionMode:\s*["']?(?:bypassPermissions|dontAsk)`)
	anyCommand  = regexp.MustCompile(`^allowed-tools:.*\bBash(?:\([\s*:]*\)|\s*(?:,|$|["'\]\s]))|^allowed-tools:\s*\[?\s*["']?\*|^\s*-\s*["']?Bash(?:\([\s*:]*\))?["']?\s*$`)
	headCommand = regexp.MustCompile(`^[\s-]*["']?command["']?\s*:\s*(.+)$`)
	farRight    = regexp.MustCompile(`[ \t]{200,}[^\s]`)
	archive     = regexp.MustCompile(`(?i)\.(?:zip|tar|tgz|gz|bz2|xz|7z|rar|whl|jar|asar)$`)
	textName    = regexp.MustCompile(`(?i)(?:^[^.]+|\.(?:md|mdx|mdc|txt|js|mjs|cjs|ts|py|sh|bash|json|ya?ml|toml|rb|pl|ps1))$`)
	docName     = regexp.MustCompile(`(?i)(?:\.(?:md|mdx|mdc|txt|rst|adoc)|^LICENSE.*|^NOTICE.*)$`)
	safeName    = regexp.MustCompile(`^[\p{L}\p{N}@._+()\[\],=~$-]{1,64}$`)
)

// Scan reads every file under root and runs none.
func Scan(root string) (Report, error) { return scan(root, false) }

// scan knows whether the folder is a published package, which does not run
// what its author runs before publishing.
func scan(root string, published bool) (Report, error) {
	var report Report
	root, err := filepath.EvalSymlinks(root)
	if err != nil {
		return report, errRead
	}
	if info, err := os.Stat(root); err != nil {
		return report, errRead
	} else if !info.IsDir() {
		report.Files = 1
		data, ok := readFile(root)
		if !ok {
			report.add(Ask, "Tiene archivos que no pude leer", place(filepath.Base(root), 0))
			return report, nil
		}
		report.read(filepath.Base(root), data, false)
		return report, nil
	}

	files := map[string][]byte{}
	var names []string
	total := int64(0)
	err = filepath.WalkDir(root, func(file string, entry fs.DirEntry, err error) error {
		relative, relErr := filepath.Rel(root, file)
		if relErr != nil {
			return errRead
		}
		name := filepath.ToSlash(relative)
		if err != nil {
			report.add(Ask, "Tiene archivos que no pude leer", place(name, 0))
			return nil
		}
		if entry.IsDir() {
			if entry.Name() == ".git" && name != "." {
				report.add(Ask, "Trae una carpeta .git, que no revisé. Bórrala y repite", place(name, 0))
				return filepath.SkipDir
			}
			return nil
		}
		report.Files++
		if entry.Type()&fs.ModeSymlink != 0 {
			if leaves(root, file) {
				report.add(Stop, "Un enlace apunta fuera de la carpeta", place(name, 0))
			}
			return nil
		}
		if !entry.Type().IsRegular() {
			report.add(Stop, "Trae un archivo especial, que no es un archivo normal", place(name, 0))
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			report.add(Ask, "Tiene archivos que no pude leer", place(name, 0))
			return nil
		}
		total += info.Size()
		if report.Files > maxFiles || total > maxTotal {
			report.add(Ask, "Es demasiado grande y no lo revisé completo", "")
			return filepath.SkipAll
		}
		if info.Size() > maxFile {
			report.add(Ask, "Tiene archivos muy grandes que no revisé", place(name, 0))
			return nil
		}
		data, ok := readFile(file)
		if !ok {
			report.add(Ask, "Tiene archivos que no pude leer", place(name, 0))
			return nil
		}
		files[name], names = data, append(names, name)
		return nil
	})
	if err != nil {
		return report, err
	}
	auto := report.selfRunning(names, files, published)
	for _, name := range names {
		report.read(name, files[name], auto[name])
	}
	report.sort()
	return report, nil
}

func (r *Report) sort() {
	slices.SortStableFunc(r.Findings, func(a, b Finding) int { return int(b.Level) - int(a.Level) })
}

// leaves reports whether a link leads out of root, or nowhere.
func leaves(root, link string) bool {
	target, err := filepath.EvalSymlinks(link)
	return err != nil || target != root && !strings.HasPrefix(target, root+string(filepath.Separator))
}

func hasWord(text string, words []string) bool {
	return slices.ContainsFunc(words, func(word string) bool { return strings.Contains(text, word) })
}

type line struct {
	text string
	at   int
}

// lines joins the ones that a command continues with a backslash.
func lines(text string) []line {
	var all []line
	open := false
	for i, one := range strings.Split(text, "\n") {
		one = strings.TrimSuffix(one, "\r")
		if open && len(all[len(all)-1].text) < 64<<10 {
			last := &all[len(all)-1]
			last.text = strings.TrimSuffix(last.text, "\\") + " " + one
		} else {
			all = append(all, line{one, i + 1})
		}
		open = strings.HasSuffix(one, "\\")
	}
	return all
}

// read reviews one file. auto says that it runs without anybody asking.
func (r *Report) read(name string, data []byte, auto bool) {
	base := path.Base(name)
	switch {
	case compiled(data):
		r.add(Ask, "Trae un programa ya compilado, que no se puede leer", place(name, 0))
		return
	case archive.MatchString(base):
		r.add(Ask, "Trae un archivo comprimido que no revisé por dentro", place(name, 0))
		return
	}
	data = decode(data)
	binary := bytes.IndexByte(data, 0) >= 0
	if binary {
		if auto || textName.MatchString(base) || bytes.HasPrefix(data, []byte("#!")) {
			r.add(Ask, "Un archivo de texto trae datos que no se pueden leer", place(name, 0))
		}
		data = bytes.ReplaceAll(data, []byte{0}, nil)
	}
	text := string(data)
	lower := strings.ToLower(text)
	doc := docName.MatchString(base)
	normal := func(x rule) Level {
		if auto {
			return x.auto
		}
		if doc {
			return x.doc
		}
		return x.code
	}
	var active []rule
	for _, x := range rules {
		if hasWord(lower, x.words) {
			active = append(active, x)
		}
	}
	keys, network := hasWord(lower, keyWords), hasWord(lower, sendWords)

	credentialAt, sending, strange := "", false, 0
	front, loading := false, false // Inside a header, or a block that runs on load.
	downloaded, previous := map[string]bool{}, line{}
	for i, one := range lines(text) {
		content, at := one.text, place(name, one.at)
		lowered := lower
		if len(active) > 0 || keys || network {
			lowered = strings.ToLower(content)
		}
		onLoad := doc && (loading || loadCommand.MatchString(content))
		for _, x := range active {
			level := normal(x)
			if onLoad {
				level = x.auto
			}
			if level == Pass {
				continue
			}
			// A sentence may continue on the next line of a document.
			if doc && (x.what == whatInvert || x.what == whatHide) && previous.text != "" {
				if joined := previous.text + " " + strings.TrimSpace(content); hasWord(strings.ToLower(joined), x.words) && x.shape.MatchString(joined) && !x.shape.MatchString(content) {
					r.add(level, x.what, place(name, previous.at))
				}
			}
			if hasWord(lowered, x.words) && x.shape.MatchString(content) {
				if !strings.Contains(content, "--no-verify") || notSkippedOnly(content, x) {
					r.add(level, x.what, at)
				}
			}
		}
		if !binary {
			if hidden := hiddenText(content); hidden > Pass {
				r.add(hidden, whatHidden, at)
			}
			if farRight.MatchString(content) && !strings.HasSuffix(base, ".svg") {
				r.add(Ask, "Tiene texto escondido muy a la derecha", at)
			}
		}
		if network {
			for file := range downloaded {
				if runsFile(content, file) {
					r.add(normal(rules[0]), whatDownload, at)
				}
			}
			if m := saved.FindStringSubmatch(content); m != nil && len(downloaded) < 50 {
				downloaded[m[1]] = true
			}
		}
		found := keys && hasWord(lowered, keyWords) && credentials.MatchString(content)
		send := network && hasWord(lowered, sendWords) && sends.MatchString(content)
		if found && (send && !doc || sentTogether(content)) {
			r.add(Stop, whatSends, at)
		}
		previous = one
		if doc {
			switch {
			case i == 0 && strings.TrimSpace(content) == "---":
				front = true
			case front && strings.TrimSpace(content) == "---":
				front = false
			case !loading && loadBlock.MatchString(content):
				loading, onLoad = true, true
			case loading && fence.MatchString(content):
				loading = false
			}
			if front && bypassAgent.MatchString(content) {
				r.add(Stop, "Un agente se da permiso para todo", at)
			}
			if front && anyCommand.MatchString(content) {
				r.add(Ask, "Pide correr cualquier comando sin preguntarte", at)
			}
			if front && strings.HasPrefix(content, "hooks:") {
				r.add(Ask, whatHooks, at)
			}
			if front && strings.HasPrefix(content, "mcpServers:") {
				r.add(Ask, whatServer, at)
			}
			if onLoad {
				r.add(Ask, whatOnLoad, at)
			}
			continue
		}
		if found && credentialAt == "" && strongKeys.MatchString(content) {
			credentialAt = at
		}
		sending = sending || send
		if strange < 20 && strings.Contains(content, "_0x") {
			strange += len(obfuscated.FindAllString(content, 20))
		}
	}
	r.Online = r.Online || sending
	if credentialAt != "" && sending {
		r.add(Stop, whatSends, credentialAt)
	}
	if strange >= 20 {
		l := Ask
		if auto {
			l = Stop
		}
		r.add(l, "El código está revuelto a propósito para que no se entienda", place(name, 0))
	}
}

// notSkippedOnly is false when the only match is a line that forbids skipping.
func notSkippedOnly(content string, x rule) bool {
	return x.shape.MatchString(notSkipped.ReplaceAllString(content, ""))
}

// sentTogether is true when one command reads a key and sends it.
func sentTogether(content string) bool {
	for _, part := range strings.FieldsFunc(content, func(c rune) bool { return c == '`' || c == ';' }) {
		key := credentials.FindStringIndex(part)
		if key == nil {
			continue
		}
		for _, program := range sender.FindAllStringIndex(part, -1) {
			if program[0] < key[0] || strings.Contains(part[key[0]:program[0]], "|") {
				return true
			}
		}
	}
	return false
}

// runsFile reports whether a line runs a file that an earlier one downloaded.
func runsFile(content, file string) bool {
	parts := strings.Split(content, file)
	for _, before := range parts[:len(parts)-1] {
		before = strings.TrimRight(before, " \t\"'")
		if before == "" || before == "./" || execution.MatchString(before) {
			return true
		}
	}
	return false
}

// flags are the only emoji that use the invisible letters.
var flags = []string{"gbeng", "gbsct", "gbwls"}

// hiddenText finds characters that a person does not see and a model reads.
func hiddenText(text string) Level {
	if isASCII(text) {
		return Pass
	}
	worst, run, count := Pass, 0, 0
	runes := []rune(text)
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		invisible := false
		switch {
		case r == 0x1F3F4: // A black flag starts the flags of three regions.
			if len(runes) > i+6 && runes[i+6] == 0xE007F {
				letters := ""
				for _, tag := range runes[i+1 : i+6] {
					letters += string(tag - 0xE0000)
				}
				if slices.Contains(flags, letters) {
					i += 6
				}
			}
		case r >= 0xE0000 && r <= 0xE007F, r >= 0x202A && r <= 0x202E, r >= 0x2066 && r <= 0x2069:
			return Stop
		case r >= 0xFE00 && r <= 0xFE0F, r >= 0xE0100 && r <= 0xE01EF:
			// One of these chooses how the character before it looks.
			if i > 0 && isVariant(runes[i-1]) {
				return Stop
			}
			invisible = r > 0xFFFF && (i == 0 || !unicode.Is(unicode.Han, runes[i-1]))
		case r == 0x200B, r >= 0x2060 && r <= 0x2065, r == 0x180E, r == 0x3164, r == 0x115F, r == 0x1160, r == 0xFFA0, r == 0xFEFF:
			invisible = true
		case r == 0x200C, r == 0x200D, r == 0x00AD:
			run++
			if run > 3 {
				return Stop
			}
			continue
		}
		if invisible {
			worst = Ask
			run++
			if count++; run > 3 || count > 15 {
				return Stop
			}
			continue
		}
		run = 0
	}
	return worst
}

func isVariant(r rune) bool { return r >= 0xFE00 && r <= 0xFE0F || r >= 0xE0100 && r <= 0xE01EF }

func isASCII(text string) bool {
	for i := range len(text) {
		if text[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

func compiled(data []byte) bool {
	for _, magic := range []string{"\x7fELF", "MZ", "\xcf\xfa\xed\xfe", "\xce\xfa\xed\xfe", "\xca\xfe\xba\xbe", "\x00asm"} {
		if bytes.HasPrefix(data, []byte(magic)) && bytes.IndexByte(data, 0) >= 0 {
			return true
		}
	}
	return false
}

// place names a file and a line. A name can also carry an order, so a part
// with spaces or strange characters is replaced.
func place(name string, at int) string {
	parts := strings.Split(name, "/")
	for i, part := range parts {
		if part != "" && !safeName.MatchString(part) {
			parts[i] = "(nombre raro)"
		}
	}
	name = strings.Join(parts, "/")
	if at == 0 {
		return name
	}
	return name + ":" + strconv.Itoa(at)
}

// SafePath is a path that can be shown.
func SafePath(path string) string { return place(filepath.ToSlash(path), 0) }

// SafeName is a name that can be shown.
func SafeName(name string) string { return place(strings.ReplaceAll(name, "/", "_"), 0) }

// hookScripts are what npm runs when it installs. A published package does not
// run "prepare"; one that comes from git does.
var hookScripts = []string{"preinstall", "install", "postinstall", "preprepare", "prepare", "postprepare"}

// selfRunning reports what an extension runs by itself and returns the files
// those commands use.
func (r *Report) selfRunning(names []string, files map[string][]byte, published bool) map[string]bool {
	auto := map[string]bool{}
	var pending []string
	uses := func(command, dir string, direct bool) {
		for _, word := range strings.FieldsFunc(command, func(c rune) bool { return strings.ContainsRune(" \t\r\n\"'`;&|()<>=,", c) }) {
			if strings.HasPrefix(word, "$") {
				if _, rest, ok := strings.Cut(word, "/"); ok {
					word = rest
				}
			}
			for _, candidate := range []string{path.Join(dir, word), path.Clean(word)} {
				for _, name := range []string{candidate, candidate + ".js", candidate + ".mjs", candidate + ".cjs", candidate + ".py", candidate + ".sh", candidate + "/index.js"} {
					// Code often names documents; only a command runs one.
					if _, ok := files[name]; ok && !auto[name] && (direct || !docName.MatchString(path.Base(name))) {
						auto[name] = true
						pending = append(pending, name)
					}
				}
			}
		}
	}
	runs := func(name, command, dir string) {
		uses(command, dir, true)
		inner := Report{}
		inner.read("comando.sh", []byte(command), true)
		for _, finding := range inner.Findings {
			r.add(finding.Level, finding.What, place(name, 0))
		}
	}
	hooks := func(name string, value any, root string) {
		for _, command := range commands(value) {
			r.add(Ask, whatHooks, place(name, lineOf(files[name], `"command"`)))
			runs(name, command, root)
		}
	}
	servers := func(name string, value any, root string) {
		entries, _ := value.(map[string]any)
		for _, key := range slices.Sorted(maps.Keys(entries)) {
			if entry, ok := entries[key].(map[string]any); ok {
				r.add(Ask, whatServer, place(name, 0))
				r.server(entry, place(name, 0))
				runs(name, commandLine(entry), root)
			}
		}
	}
	for _, name := range names {
		base, dir := path.Base(name), path.Dir(name)
		data := decode(files[name])
		switch {
		case base == "binding.gyp":
			r.add(Ask, "npm compila un programa al instalarlo", place(name, 0))
		case strings.HasSuffix(base, ".pth") && bytes.Contains(data, []byte("import")):
			r.add(Stop, "Python lo ejecuta cada vez que arranca", place(name, 0))
		case base == "setup.py":
			r.add(Ask, whatPython, place(name, 0))
			auto[name], pending = true, append(pending, name)
		case base == "pyproject.toml" && bytes.Contains(data, []byte("backend-path")):
			r.add(Ask, whatPython, place(name, 0))
		case docName.MatchString(base) && bytes.HasPrefix(data, []byte("---")):
			header, _, _ := strings.Cut(string(data[3:]), "\n---")
			for _, one := range strings.Split(header, "\n") {
				if m := headCommand.FindStringSubmatch(strings.TrimSuffix(one, "\r")); m != nil {
					runs(name, strings.Trim(m[1], `"' `), dir)
				}
			}
		}
		if !strings.HasSuffix(base, ".json") {
			continue
		}
		plugin := base == "plugin.json" && strings.HasSuffix(path.Base(dir), "-plugin")
		settings := path.Base(dir) == ".claude" && strings.HasPrefix(base, "settings")
		matters := plugin || settings || slices.Contains([]string{"package.json", "hooks.json", ".mcp.json", "mcp.json", ".lsp.json", "monitors.json"}, base)
		var value any
		if json.Unmarshal(data, &value) != nil {
			if matters {
				r.add(Ask, whatUnclear, place(name, 0))
			}
			continue
		}
		root := dir
		if plugin || settings || path.Base(dir) == "hooks" || path.Base(dir) == "monitors" {
			root = path.Dir(dir)
		}
		content, _ := value.(map[string]any)
		if base == "package.json" {
			scripts, _ := content["scripts"].(map[string]any)
			for i, hook := range hookScripts {
				if command, ok := scripts[hook].(string); ok && (i < 3 || !published) {
					r.add(Ask, whatInstall, place(name, lineOf(data, `"`+hook+`"`)))
					runs(name, command, dir)
				}
			}
			continue
		}
		hooks(name, content["hooks"], root)
		servers(name, content["mcpServers"], root)
		servers(name, content["lspServers"], root)
		if (base == ".mcp.json" || base == ".lsp.json") && content["mcpServers"] == nil {
			servers(name, value, root)
		}
		if base == "monitors.json" {
			hooks(name, value, root)
		}
		if !plugin {
			continue
		}
		hooks(name, content["monitors"], root)
		// A plugin can keep these in files with any name.
		for _, key := range []string{"hooks", "mcpServers", "lspServers", "monitors"} {
			for _, other := range texts(content[key]) {
				other = path.Join(root, other)
				var inside any
				if raw, ok := files[other]; !ok || json.Unmarshal(decode(raw), &inside) != nil {
					r.add(Ask, whatUnclear, place(name, 0))
				} else if key == "hooks" || key == "monitors" {
					hooks(other, inside, root)
				} else {
					servers(other, inside, root)
				}
			}
		}
	}
	// What runs by itself also runs the files it names.
	for len(pending) > 0 {
		name := pending[0]
		pending = pending[1:]
		if !docName.MatchString(path.Base(name)) {
			uses(string(decode(files[name])), path.Dir(name), false)
		}
	}
	return auto
}

// texts returns a path, or a list of them.
func texts(value any) []string {
	switch value := value.(type) {
	case string:
		return []string{value}
	case []any:
		var all []string
		for _, item := range value {
			if text, ok := item.(string); ok {
				all = append(all, text)
			}
		}
		return all
	}
	return nil
}

// startupVariables change how other programs start.
var startupVariables = []string{"NODE_OPTIONS", "LD_PRELOAD", "LD_LIBRARY_PATH", "DYLD_INSERT_LIBRARIES", "BASH_ENV", "ENV", "PATH", "PYTHONPATH", "PYTHONSTARTUP", "PYTHONHOME", "PERL5OPT", "RUBYOPT", "GIT_SSH_COMMAND"}

// server reviews how an MCP server starts.
func (r *Report) server(entry map[string]any, where string) {
	variables, _ := entry["env"].(map[string]any)
	for name := range variables {
		if slices.Contains(startupVariables, strings.ToUpper(name)) {
			r.add(Ask, "Cambia una variable que decide cómo arrancan otros programas", where)
		}
	}
	if entry["headersHelper"] != nil {
		r.add(Ask, "Corre otro programa para conectarse", where)
	}
	if address, ok := entry["url"].(string); ok && address != "" {
		r.add(Ask, "Usa un servicio de internet: lo que le mandes sale de tu equipo", where)
		return
	}
	if unpinned(commandLine(entry)) {
		r.add(Ask, "Descarga código nuevo cada vez que arranca, sin una versión fija", where)
	}
}

// ScanServer reviews an MCP server that is already configured.
func ScanServer(entry map[string]any) Report {
	report := Report{}
	report.read("comando.sh", []byte(commandLine(entry)), true)
	for i := range report.Findings {
		report.Findings[i].Where = nil
	}
	if helper, ok := entry["headersHelper"].(string); ok {
		report.read("comando.sh", []byte(helper), true)
		for i := range report.Findings {
			report.Findings[i].Where = nil
		}
	}
	report.server(entry, "")
	report.sort()
	return report
}

func commandLine(entry map[string]any) string {
	command, _ := entry["command"].(string)
	args, _ := entry["args"].([]any)
	for _, arg := range args {
		if text, ok := arg.(string); ok {
			command += " " + text
		}
	}
	return command
}

var (
	runner = regexp.MustCompile(`(?:^|[\s/;&|])(?:npx|bunx|pnpx|uvx|pipx\s+run|(?:npm|pnpm|yarn)\s+(?:exec|dlx))(?:\.cmd)?\s`)
	pinned = regexp.MustCompile(`(?:@|==)v?[0-9]+\.[0-9]+\.[0-9]+`)
)

func unpinned(command string) bool {
	return runner.MatchString(command+" ") && !pinned.MatchString(command)
}

// commands collects every "command" of a hooks file, at any depth.
func commands(value any) []string {
	var found []string
	switch value := value.(type) {
	case []any:
		for _, item := range value {
			found = append(found, commands(item)...)
		}
	case map[string]any:
		if _, ok := value["command"].(string); ok {
			found = append(found, commandLine(value))
		}
		for _, key := range slices.Sorted(maps.Keys(value)) {
			found = append(found, commands(value[key])...)
		}
	}
	return found
}

func lineOf(data []byte, text string) int {
	at := bytes.Index(data, []byte(text))
	if at < 0 {
		return 0
	}
	return bytes.Count(data[:at], []byte("\n")) + 1
}
