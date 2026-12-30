package guard

import (
	"bufio"
	"io"
	"math"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// allowMark on a line says that what looks like a secret there is not one.
const allowMark = "guardia:permitir"

// secretShapes are keys that are recognised by their own form.
var secretShapes = []struct {
	name    string
	pattern *regexp.Regexp
}{
	{"llave privada", regexp.MustCompile(`-----BEGIN (?:[A-Z0-9]+ )*PRIVATE KEY(?: BLOCK)?-----`)},
	{"llave de AWS", regexp.MustCompile(`\b(?:AKIA|ASIA)[0-9A-Z]{16}\b`)},
	{"llave de GitHub", regexp.MustCompile(`\b(?:gh[pousr]_[A-Za-z0-9]{36}|github_pat_[A-Za-z0-9_]{40})`)},
	{"llave de Slack", regexp.MustCompile(`\bxox[abeoprs]-[A-Za-z0-9-]{20}`)},
	{"llave de Google", regexp.MustCompile(`\bAIza[0-9A-Za-z_-]{35}`)},
	{"llave de Hugging Face", regexp.MustCompile(`\bhf_[A-Za-z0-9]{34}`)},
	{"llave de npm", regexp.MustCompile(`\bnpm_[A-Za-z0-9]{36}`)},
	{"llave de GitLab", regexp.MustCompile(`\bglpat-[A-Za-z0-9_-]{20}`)},
	{"llave de Telegram", regexp.MustCompile(`(?:^|[^0-9])[0-9]{8,10}:AA[A-Za-z0-9_-]{33}`)},
	{"sesión firmada (JWT)", regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{10,}\.eyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{20,}`)},
	{"llave de Stripe", regexp.MustCompile(`\b[rs]k_live_[0-9A-Za-z]{20}`)},
}

// These need a second look at the value, which is always the last group.
var (
	modelKey   = regexp.MustCompile(`\b(sk-[A-Za-z0-9_-]{24,})`)
	assignment = regexp.MustCompile(`(?i)(?:passw(?:or)?d|contrase[nñ]a|secret|token|api[_-]?key|access[_-]?key|private[_-]?key)(?:key|value|[_-][a-z0-9_-]*|[0-9]+)?["']?\s*(?::=|=>|[:=])\s*["'` + "`" + `]([^"'` + "`" + `\s]{12,})["'` + "`" + `]`)
	// settingLine is an assignment without quotes, as in .env, YAML, INI, npm and
	// Docker files: its name and its value.
	settingLine = regexp.MustCompile("(?i)^\\s*(?:#+\\s*)?(?:-\\s+)?(?:(?:export|env|arg|set)\\s+)?(?://[^\\s=]+:)?([\\p{L}0-9_.-]+)\\s*[:=]\\s*([^\\s\"'`]{12,})(?:\\s|$)")
	secretName  = regexp.MustCompile(`(?i)passw(?:or)?d|passphrase|pwd|contrase[nñ]a|secret|token|credential|(?:api|access|private|encryption|signing|master|auth|app)[_.-]?key`)
	notSecret   = regexp.MustCompile(`^(?:ssh-|ecdsa-|arn:)`)
	codeFile    = regexp.MustCompile(`(?i)\.(?:go|[cm]?[jt]sx?|vue|svelte|astro|py|rb|rs|java|kts?|swift|scala|cs|c|h|cc|cpp|hpp|m|php|dart|tf|hcl|graphqls?|gql|gradle|groovy|proto|lua|ex|exs|sql|html?|css|scss)$`)
	call        = regexp.MustCompile(`^[A-Za-z_][\w.]*\(.*\)[,;]?$`)
	// wordPart keeps one style: lower case, upper case or capitalised words.
	wordPart  = regexp.MustCompile(`^(?:[a-z]*|[A-Z]*|(?:[A-Z]?[a-z]{2,})*)[0-9]{0,4}$`)
	letters   = regexp.MustCompile(`[A-Z]?[a-z]+|[A-Z]+`)
	urlSecret = regexp.MustCompile(`\b[a-z][a-z0-9+.-]*://[^/\s:@"']+:([^/\s:@"']{6,})@([A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)*)`)
	sample    = regexp.MustCompile(`(?i)example|ejemplo|sample|dummy|fake|placeholder|changeme|change-me|replace[_-]|your[_-]|tu[_-]|xxxx|\*\*\*|\.\.\.|^[<$%{]|\$\{|\{\{`)
)

// secretIn names the kind of secret in a line of a file, or returns an empty
// string.
func secretIn(file, line string) string {
	if strings.Contains(line, allowMark) {
		return ""
	}
	for _, shape := range secretShapes {
		if shape.pattern.MatchString(line) {
			return shape.name
		}
	}
	for _, m := range modelKey.FindAllStringSubmatch(line, -1) {
		if random(m[1]) {
			return "llave de un modelo de IA"
		}
	}
	for _, m := range urlSecret.FindAllStringSubmatch(line, -1) {
		// A host without a dot is local or a container, where "app:app" is usual.
		local := !strings.Contains(m[2], ".") || m[2] == "127.0.0.1"
		if !sample.MatchString(m[1]) && !sample.MatchString(m[2]) && (!local || random(m[1])) {
			return "contraseña dentro de una dirección"
		}
	}
	for _, m := range assignment.FindAllStringSubmatch(line, -1) {
		if random(m[1]) {
			return "contraseña o llave escrita en el archivo"
		}
	}
	// In code a text has quotes; without them it is a name or a type.
	m := settingLine.FindStringSubmatch(line)
	if m == nil || codeFile.MatchString(file) || !holdsSecret(m[1]) {
		return ""
	}
	if value := m[2]; random(value) && !readable(value) && !call.MatchString(value) && !notSecret.MatchString(value) {
		return "contraseña o llave escrita en el archivo"
	}
	return ""
}

// describes ends the name of a setting that tells something about a secret and
// does not hold it, such as "secretName" or "token_type".
var describes = strings.Fields("name names ref env var header type class policy template arn suffix prefix file path dir url uri endpoint host ttl expires expiry expiration age length limit format alg algorithm kind provider issuer audience scope scopes label description field column hint regex pattern version count")

// holdsSecret reports whether a setting with this name keeps a secret.
func holdsSecret(name string) bool {
	words := letters.FindAllString(name, -1)
	for i, word := range words {
		words[i] = strings.ToLower(word)
	}
	if len(words) > 0 && slices.Contains(describes, words[len(words)-1]) {
		return false
	}
	joined := strings.Join(words, "-")
	if strings.HasSuffix(joined, "key-id") || strings.Contains(joined, "public") || strings.Contains(joined, "tokenizer") {
		return false
	}
	return secretName.MatchString(name) || slices.Contains(words, "pass")
}

// readable reports whether a value is words joined by signs, such as a path or
// the name of another setting.
func readable(value string) bool {
	parts := strings.FieldsFunc(value, func(r rune) bool { return strings.ContainsRune("-_/.:", r) })
	if len(parts) < 2 {
		return false
	}
	for _, part := range parts {
		if !wordPart.MatchString(part) {
			return false
		}
	}
	words := letters.FindAllString(value, -1)
	return len(strings.Join(words, "")) >= 3*len(words)
}

// random tells a generated value from a name or a sentence.
func random(value string) bool {
	if sample.MatchString(value) || !strings.ContainsAny(value, "0123456789") || !strings.ContainsAny(strings.ToLower(value), "abcdefghijklmnopqrstuvwxyz") {
		return false
	}
	count := map[rune]float64{}
	total := 0.0
	for _, r := range value {
		count[r]++
		total++
	}
	bits := 0.0
	for _, n := range count {
		bits -= n / total * math.Log2(n/total)
	}
	return bits >= 3.3
}

// privateFile reports a file that should never be in a repository.
func privateFile(name string) bool {
	base := strings.ToLower(path.Base(name))
	if base == ".env" || strings.HasPrefix(base, ".env.") {
		for _, public := range []string{"example", "sample", "template", "dist", "ejemplo"} {
			if strings.HasSuffix(base, "."+public) {
				return false
			}
		}
		return true
	}
	switch path.Ext(base) {
	case ".p12", ".pfx", ".jks", ".keystore":
		return true
	}
	if strings.HasPrefix(base, "client_secret") && path.Ext(base) == ".json" {
		return true
	}
	return slices.Contains([]string{"id_rsa", "id_ed25519", "id_ecdsa", "credentials.json", ".netrc", ".pgpass"}, base)
}

var hunk = regexp.MustCompile(`^@@ -\S+ \+(\d+)`)

// commitMark starts the line that names each commit in the log scan reads.
const commitMark = "\x01"

// scan reads the output of `git diff -U0`, or of a log with patches, and
// reports what must not leave this machine.
func scan(diff io.Reader, allowed func(string) bool) ([]Problem, error) {
	var problems []Problem
	commit, file, number, header := "", "", 0, false
	add := func(what, fix string) {
		problems = append(problems, Problem{What: what, Where: file + ":" + strconv.Itoa(number) + inCommit(commit), Fix: fix})
	}
	lines := bufio.NewReader(diff)
	for {
		line, err := lines.ReadString('\n')
		if err != nil && err != io.EOF {
			return nil, err
		}
		line = strings.TrimSuffix(line, "\n")
		switch {
		case strings.HasPrefix(line, commitMark):
			commit, file, header = line[len(commitMark):], "", true
		case strings.HasPrefix(line, "diff --git "), strings.HasPrefix(line, "diff --cc "):
			file, header = "", true
		case header && strings.HasPrefix(line, "+++ "):
			file = strings.TrimPrefix(strings.TrimSuffix(line[4:], "\t"), "b/")
		case strings.HasPrefix(line, "@@ "):
			header = false
			if m := hunk.FindStringSubmatch(line); m != nil {
				number, _ = strconv.Atoi(m[1])
			}
		case !header && strings.HasPrefix(line, "+"):
			text := strings.TrimSuffix(line[1:], "\r")
			if kind := secretIn(file, text); kind != "" && !allowed(file) {
				fix := "Quítalo del código y guárdalo fuera del repositorio. Si es un ejemplo, agrega en esa línea: " + allowMark
				if commit != "" {
					fix = historyFix(commit)
				}
				add("Dato secreto ("+kind+")", fix)
			} else if commit == "" && (strings.HasPrefix(text, "<<<<<<< ") || strings.HasPrefix(text, ">>>>>>> ")) {
				add("Marca de un conflicto sin resolver", "Elige qué versión se queda y borra las marcas <<<<<<<, ======= y >>>>>>>.")
			}
			number++
		}
		if err == io.EOF {
			return problems, nil
		}
	}
}

// inCommit names a commit given as git prints it: its hash and its parents.
func inCommit(commit string) string {
	hash, _, _ := strings.Cut(commit, " ")
	if hash == "" {
		return ""
	}
	return " (commit " + hash + ")"
}

func historyFix(commit string) string {
	// The hash comes with its parents; the first commit has none.
	from := "--root"
	if hash, parents, _ := strings.Cut(commit, " "); parents != "" {
		from = hash + "^"
	}
	return "Todavía no sale de tu equipo. Quítalo del historial antes de subir, con: git rebase -i --rebase-merges " + from + ". Si ya se compartió, cámbialo en el servicio. Si es un ejemplo, agrega el archivo a allow_secrets en " + ConfigPath + "."
}
