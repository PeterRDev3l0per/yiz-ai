package guard

import (
	"math"
	"path"
	"regexp"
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
	{"llave de Stripe", regexp.MustCompile(`\b[rs]k_live_[0-9A-Za-z]{20}`)},
}

// These need a second look at the value, which is always the last group.
var (
	modelKey   = regexp.MustCompile(`\b(sk-[A-Za-z0-9_-]{24,})`)
	assignment = regexp.MustCompile(`(?i)(?:passw(?:or)?d|contrase[nñ]a|secret|token|api[_-]?key|access[_-]?key|private[_-]?key)(?:key|value|[_-][a-z0-9_-]*|[0-9]+)?["']?\s*(?::=|=>|[:=])\s*["'` + "`" + `]([^"'` + "`" + `\s]{12,})["'` + "`" + `]`)
	urlSecret  = regexp.MustCompile(`\b[a-z][a-z0-9+.-]*://[^/\s:@"']+:([^/\s:@"']{6,})@([A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)+)`)
	sample     = regexp.MustCompile(`(?i)example|ejemplo|sample|dummy|fake|placeholder|changeme|change-me|your[_-]|tu[_-]|xxxx|\*\*\*|\.\.\.|^[<$%{]|\$\{|\{\{`)
)

// secretIn names the kind of secret in a line, or returns an empty string.
func secretIn(line string) string {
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
		if !sample.MatchString(m[1]) && !sample.MatchString(m[2]) && m[2] != "127.0.0.1" {
			return "contraseña dentro de una dirección"
		}
	}
	for _, m := range assignment.FindAllStringSubmatch(line, -1) {
		if random(m[1]) {
			return "contraseña o llave escrita en el código"
		}
	}
	return ""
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
	return base == "id_rsa" || base == "id_ed25519" || base == "id_ecdsa"
}

var hunk = regexp.MustCompile(`^@@ -\S+ \+(\d+)`)

// scan reads a `git diff -U0` and reports what must not be committed.
func scan(diff string, allowed func(string) bool) []Problem {
	var problems []Problem
	file, number, header := "", 0, false
	add := func(what, fix string) {
		problems = append(problems, Problem{What: what, Where: file + ":" + strconv.Itoa(number), Fix: fix})
	}
	for _, line := range strings.Split(diff, "\n") {
		switch {
		case strings.HasPrefix(line, "diff --git "):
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
			if kind := secretIn(text); kind != "" && !allowed(file) {
				add("Dato secreto ("+kind+")", "Quítalo del código y guárdalo fuera del repositorio. Si es un ejemplo, agrega en esa línea: "+allowMark)
			} else if strings.HasPrefix(text, "<<<<<<< ") || strings.HasPrefix(text, ">>>>>>> ") {
				add("Marca de un conflicto sin resolver", "Elige qué versión se queda y borra las marcas <<<<<<<, ======= y >>>>>>>.")
			}
			number++
		}
	}
	return problems
}
