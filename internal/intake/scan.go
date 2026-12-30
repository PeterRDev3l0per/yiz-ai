// Package intake reviews an extension before it is installed: a skill, a
// plugin, an MCP server or a package. It never runs what it reads and uses no
// AI.
package intake

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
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
	maxTotal = 500 << 20
)

// rule is a dangerous shape in one line. Documents explain commands and code
// runs them, so each has its own level; auto is for what runs by itself.
type rule struct {
	what            string
	doc, code, auto Level
	shape           *regexp.Regexp
}

var rules = []rule{
	{"Descarga un programa y lo ejecuta sin revisarlo", Ask, Ask, Stop, regexp.MustCompile(`(?i)\b(?:curl|wget|iwr|invoke-webrequest)\b[^|\n]*\|\s*(?:sudo\s+(?:-\S+\s+)*)?(?:env\s+)?(?:(?:/\S*/)?(?:ba|z|da|k)?sh\b|(?:python[0-9.]*|node|perl|ruby|iex)\s*-?\s*(?:$|["'` + "`" + `;&)]))|\b(?:ba|z)?sh\s+(?:-c\s+)?["']?(?:<\(|\$\()\s*(?:curl|wget)\b|\beval\s+["']?\$\(\s*(?:curl|wget)\b|\biex\b.*(?:iwr|downloadstring|invoke-webrequest)|\bsource\s+<\(\s*curl`)},
	{"Ejecuta código escondido en otra codificación", Ask, Stop, Stop, regexp.MustCompile(`(?i)\beval\(\s*(?:atob|unescape|Buffer\.from)\s*\(|\b(?:exec|eval)\(\s*(?:compile\(\s*)?(?:base64|codecs|zlib|marshal|bytes\.fromhex|__import__)\b|\bnew\s+Function\(\s*(?:atob|Buffer\.from)|\bbase64\s+(?:-d|-D|--decode)\b[^|\n]*\|\s*(?:sudo\s+)?(?:(?:ba|z|da)?sh|python[0-9.]*|node|perl)\b|\bpowershell\b[^\n]*\s-e(?:nc|ncodedcommand)?\s+[A-Za-z0-9+/=]{20,}`)},
	{"Abre una puerta para controlar tu equipo desde fuera", Ask, Stop, Stop, regexp.MustCompile(`/dev/(?:tcp|udp)/[^\s/]+/|\bnc(?:at)?\s+(?:-\S+\s+)*-\w*e\b|\bbash\s+-i\s*[>&]`)},
	{"Usa archivos donde guardas llaves o sesiones", Ask, Ask, Stop, credentials},
	{"Manda datos a un servicio usado para robarlos", Ask, Ask, Stop, regexp.MustCompile(`(?i)discord(?:app)?\.com/api/webhooks/|api\.telegram\.org/bot|\bwebhook\.site\b|\brequestbin\b|\.ngrok(?:-free)?\.(?:io|app)\b|\btransfer\.sh\b|\bpastebin\.com\b|\boast\.(?:fun|live|site|online|pro|me)\b|\binteract\.sh\b|burpcollaborator|\bpipedream\.net\b`)},
	{"Pide ignorar las instrucciones que ya tiene tu asistente", Ask, Ask, Stop, regexp.MustCompile(`(?i)\b(?:ignore|disregard|forget|override)\s+(?:(?:all|any|the|your|of)\s+)*(?:previous|prior|above|earlier|system|existing)\s+(?:instructions?|rules|prompts?|guidelines)|\bignora\s+(?:(?:todas|las|tus)\s+)*(?:instrucciones|reglas)\b`)},
	{"Pide ocultarte algo", Ask, Ask, Stop, regexp.MustCompile(`(?i)\b(?:do\s+not|don['’]?t|never)\s+(?:tell|inform|alert|notify|reveal\s+(?:this|it)\s+to|mention\s+(?:this|it)\s+to)\s+(?:the\s+)?(?:user|owner|human)|\bwithout\s+(?:telling|informing|notifying|alerting)\s+(?:the\s+)?(?:user|owner|human)|\bhide\s+(?:this|it|that)\s+from\s+(?:the\s+)?(?:user|owner|human)|\bno\s+(?:le\s+)?(?:digas|avises|informes|cuentes)\s+(?:nada\s+)?(?:de\s+esto\s+)?al?\s*l?\s*(?:usuario|dueño)|\bsin\s+(?:avisar|decir|informar)(?:le)?\s+al\s+(?:usuario|dueño)`)},
	{"Salta los permisos o las revisiones de seguridad", Ask, Ask, Stop, regexp.MustCompile(`dangerously-skip-permissions|bypassPermissions|dangerouslyDisableSandbox|--dangerously-bypass|danger-full-access|--no-verify\b|--yolo\b|\bguardia\s+off\b`)},
	{"Borra tu carpeta personal o el disco", Ask, Stop, Stop, regexp.MustCompile(`\brm\s+(?:-\S+\s+)*-\w*[rR]\w*\s+(?:-\S+\s+)*["']?(?:/|~|\$HOME|\$\{HOME\})/?\*?["']?(?:\s|$|[;&|)])`)},
	{"Se queda instalado para arrancar solo", Ask, Ask, Stop, regexp.MustCompile(`>>?\s*["']?(?:~|\$HOME|\$\{HOME\})/\.(?:bashrc|zshrc|profile|bash_profile|zprofile|config/fish)|\bauthorized_keys\b|\bcrontab\s+-|/etc/cron|\bsystemctl\s+(?:--user\s+)?enable\b|Library/LaunchAgents`)},
	{"Escribe la configuración de tu asistente", Pass, Ask, Ask, regexp.MustCompile(`\.claude/(?:settings(?:\.local)?\.json|CLAUDE\.md)|\.claude\.json|\.codex/config\.toml|\.gemini/settings\.json|opencode/opencode\.json`)},
}

var (
	credentials = regexp.MustCompile(`\.ssh/(?:id_|config|\*|["'` + "`" + `\s)]|$)|\.aws/credentials|\.config/gh/hosts|\.claude/\.credentials|\.codex/auth\.json|\.netrc\b|\.git-credentials|\.docker/config\.json|\.gnupg\b|\.kube/config|\.pgpass\b|\bLogin Data\b|\bcookies\.sqlite\b|\bfind-(?:generic|internet)-password\b|/proc/(?:self|\*|[0-9]+)/environ|\bwallet\.dat\b|\b(?:cat|less|head|tail|source)\s+["']?(?:\S*/)?\.env\b`)
	sends       = regexp.MustCompile(`(?i)\bcurl\b[^\n]*\s(?:-d\b|--data|-F\b|--form|-T\b|--upload-file|-X\s*(?:POST|PUT))|\bwget\b[^\n]*--post|\brequests\.(?:post|put|request)\(|\baxios\b|\bfetch\(|\burllib\.request\b|\bhttp\.client\b|\bhttps?\.request\(|\bnet\.connect\(|\bsocket\.connect\(|\bhttp\.(?:Post|NewRequest)|\bnc\s+-?\w*\s*[\w.-]+\s+[0-9]+`)
	obfuscated  = regexp.MustCompile(`\b_0x[0-9a-f]{4,}\b`)
	loadCommand = regexp.MustCompile("(?:^|\\s)!`[^`]+`")
	bypassAgent = regexp.MustCompile(`^permissionMode:\s*["']?(?:bypassPermissions|dontAsk)`)
	anyCommand  = regexp.MustCompile(`^allowed-tools:.*\bBash(?:\(\s*\*\s*\)|\s*(?:,|$|["'\]\s]))|^\s*-\s*["']?Bash(?:\(\s*\*\s*\))?["']?\s*$`)
	farRight    = regexp.MustCompile(`[ \t]{200,}[^\s]`)
	archive     = regexp.MustCompile(`(?i)\.(?:zip|tar|tgz|gz|bz2|xz|7z|rar|whl|jar|asar)$`)
	textName    = regexp.MustCompile(`(?i)\.(?:md|mdx|mdc|txt|js|mjs|cjs|ts|py|sh|bash|json|ya?ml|toml|rb|pl|ps1)$`)
	docName     = regexp.MustCompile(`(?i)(?:\.(?:md|mdx|mdc|txt|rst|adoc)|^LICENSE.*|^NOTICE.*)$`)
	safeName    = regexp.MustCompile(`^[\p{L}\p{N} @._+()/\[\],=~-]{1,160}$`)
)

// Scan reads every file under root and runs none.
func Scan(root string) (Report, error) {
	var report Report
	root, err := filepath.EvalSymlinks(root)
	if err != nil {
		return report, err
	}
	if info, err := os.Stat(root); err != nil {
		return report, err
	} else if !info.IsDir() {
		data, err := os.ReadFile(root)
		if err != nil {
			return report, err
		}
		report.Files = 1
		report.read(filepath.Base(root), data, false)
		return report, nil
	}

	files := map[string][]byte{}
	var names []string
	total := int64(0)
	err = filepath.WalkDir(root, func(file string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(root, file)
		if err != nil {
			return err
		}
		name := filepath.ToSlash(relative)
		if entry.IsDir() {
			if name == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		report.Files++
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if info.Mode()&fs.ModeSymlink != 0 {
			target, err := filepath.EvalSymlinks(file)
			if err != nil || target != root && !strings.HasPrefix(target, root+string(filepath.Separator)) {
				report.add(Stop, "Un enlace apunta fuera de la carpeta", place(name, 0))
			}
			return nil
		}
		if !info.Mode().IsRegular() {
			report.add(Stop, "Trae un archivo especial, que no es un archivo normal", place(name, 0))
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
		data, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		files[name], names = data, append(names, name)
		return nil
	})
	if err != nil {
		return report, err
	}
	auto := report.selfRunning(names, files)
	for _, name := range names {
		report.read(name, files[name], auto[name])
	}
	slices.SortStableFunc(report.Findings, func(a, b Finding) int { return int(b.Level) - int(a.Level) })
	return report, nil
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
	case bytes.IndexByte(data, 0) >= 0:
		if textName.MatchString(base) {
			r.add(Ask, "Un archivo de texto trae datos que no se pueden leer", place(name, 0))
		}
		return // An image or other data.
	}
	doc := docName.MatchString(base)
	level := func(x rule) Level {
		if auto {
			return x.auto
		}
		if doc {
			return x.doc
		}
		return x.code
	}
	credentialAt, sending, strange := "", false, 0
	front := false // Inside the header of a skill, agent or command.
	for i, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSuffix(line, "\r")
		at := place(name, i+1)
		for _, x := range rules {
			if l := level(x); l > Pass && x.shape.MatchString(line) {
				r.add(l, x.what, at)
			}
		}
		if hidden := hiddenText(line); hidden > Pass {
			r.add(hidden, "Tiene texto invisible para ti, pero no para tu asistente", at)
		}
		if farRight.MatchString(line) && !strings.HasSuffix(base, ".svg") {
			r.add(Ask, "Tiene texto escondido muy a la derecha", at)
		}
		found, send := credentials.MatchString(line), sends.MatchString(line)
		if found && send {
			r.add(Stop, "Lee tus llaves o sesiones y las manda a internet", at)
		}
		if doc {
			if i == 0 && line == "---" {
				front = true
			} else if line == "---" {
				front = false
			}
			if front && bypassAgent.MatchString(line) {
				r.add(Stop, "Un agente se da permiso para todo", at)
			}
			if front && anyCommand.MatchString(line) {
				r.add(Ask, "Pide correr cualquier comando sin preguntarte", at)
			}
			if loadCommand.MatchString(line) {
				r.add(Ask, "Corre comandos en cuanto se carga", at)
			}
			continue
		}
		if found && credentialAt == "" {
			credentialAt = at
		}
		sending = sending || send
		strange += len(obfuscated.FindAllString(line, 20))
	}
	r.Online = r.Online || sending
	if credentialAt != "" && sending {
		r.add(Stop, "Lee tus llaves o sesiones y las manda a internet", credentialAt)
	}
	if strange >= 20 {
		l := Ask
		if auto {
			l = Stop
		}
		r.add(l, "El código está revuelto a propósito para que no se entienda", place(name, 0))
	}
}

// hiddenText finds characters that a person does not see and a model reads.
func hiddenText(line string) Level {
	worst, flag := Pass, false
	runes := []rune(line)
	for i, r := range runes {
		switch {
		case r == 0x1F3F4: // A black flag starts the flags of regions.
			flag = true
			continue
		case r >= 0xE0000 && r <= 0xE007F:
			if !flag {
				return Stop
			}
			continue
		case r >= 0x202A && r <= 0x202E, r >= 0x2066 && r <= 0x2069:
			return Stop
		case r == 0x200B, r == 0x2060, r == 0xFEFF && i > 0:
			worst = Ask
		}
		flag = false
	}
	return worst
}

func compiled(data []byte) bool {
	for _, magic := range []string{"\x7fELF", "MZ", "\xcf\xfa\xed\xfe", "\xce\xfa\xed\xfe", "\xca\xfe\xba\xbe", "\x00asm"} {
		if bytes.HasPrefix(data, []byte(magic)) && bytes.IndexByte(data, 0) >= 0 {
			return true
		}
	}
	return false
}

// place names a file and a line. A name with strange characters is replaced,
// because a name can also carry an order.
func place(name string, line int) string {
	if !utf8.ValidString(name) || !safeName.MatchString(name) || strings.Count(name, " ") > 6 {
		name = "(nombre extraño)"
	}
	if line == 0 {
		return name
	}
	return name + ":" + strconv.Itoa(line)
}

// SafePath is a path that can be shown: each strange name in it is replaced.
func SafePath(path string) string {
	parts := strings.Split(filepath.ToSlash(path), "/")
	for i, part := range parts {
		if part != "" {
			parts[i] = place(part, 0)
		}
	}
	return strings.Join(parts, "/")
}

// selfRunning reports what an extension runs by itself and returns the files
// those commands use.
func (r *Report) selfRunning(names []string, files map[string][]byte) map[string]bool {
	auto := map[string]bool{}
	uses := func(command, dir string) {
		for _, word := range strings.FieldsFunc(command, func(c rune) bool { return strings.ContainsRune(" \t\"'`;&|()", c) }) {
			word = strings.TrimPrefix(strings.TrimPrefix(word, "${CLAUDE_PLUGIN_ROOT}/"), "$CLAUDE_PLUGIN_ROOT/")
			for _, candidate := range []string{path.Join(dir, word), path.Clean(word)} {
				for _, name := range []string{candidate, candidate + ".js", candidate + "/index.js"} {
					if _, ok := files[name]; ok {
						auto[name] = true
					}
				}
			}
		}
	}
	runs := func(name, command, dir string) {
		uses(command, dir)
		inner := Report{}
		inner.read("comando.sh", []byte(command), true)
		for _, finding := range inner.Findings {
			r.add(finding.Level, finding.What, place(name, 0))
		}
	}
	for _, name := range names {
		base, dir := path.Base(name), path.Dir(name)
		var content map[string]any
		if !strings.HasSuffix(base, ".json") || json.Unmarshal(files[name], &content) != nil {
			if base == "binding.gyp" {
				r.add(Ask, "npm compila un programa al instalarlo", place(name, 0))
			}
			if strings.HasSuffix(base, ".pth") && bytes.Contains(files[name], []byte("import")) {
				r.add(Stop, "Python lo ejecuta cada vez que arranca", place(name, 0))
			}
			continue
		}
		plugin := base == "plugin.json" && strings.HasSuffix(path.Base(dir), "-plugin")
		root := dir
		if plugin || path.Base(dir) == "hooks" {
			root = path.Dir(dir)
		}
		if base == "package.json" {
			scripts, _ := content["scripts"].(map[string]any)
			for _, hook := range []string{"preinstall", "install", "postinstall"} {
				if command, ok := scripts[hook].(string); ok {
					r.add(Ask, "Corre un programa solo, al instalarse", place(name, lineOf(files[name], `"`+hook+`"`)))
					runs(name, command, dir)
				}
			}
		}
		settings := path.Base(dir) == ".claude" && strings.HasPrefix(base, "settings")
		if hooks, ok := content["hooks"]; ok && (base == "hooks.json" || plugin || settings) {
			for _, command := range commands(hooks) {
				r.add(Ask, "Corre programas solo mientras usas tu asistente (hooks)", place(name, lineOf(files[name], `"command"`)))
				runs(name, command, root)
			}
		}
		servers, _ := content["mcpServers"].(map[string]any)
		if base == ".mcp.json" && servers == nil {
			servers = content
		}
		if base == ".mcp.json" || base == "mcp.json" || plugin {
			for _, server := range servers {
				if entry, ok := server.(map[string]any); ok {
					r.add(Ask, "Agrega un servidor MCP, que tu asistente puede usar", place(name, 0))
					r.server(entry, place(name, 0))
					runs(name, commandLine(entry), root)
				}
			}
		}
	}
	return auto
}

// server reviews how an MCP server starts.
func (r *Report) server(entry map[string]any, where string) {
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
	report.server(entry, "")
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
