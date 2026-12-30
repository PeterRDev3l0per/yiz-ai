package cli

import (
	"encoding/json"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/PeterRDev3l0per/yiz-ai/internal/components/permissions"
	"github.com/PeterRDev3l0per/yiz-ai/internal/intake"
	"github.com/PeterRDev3l0per/yiz-ai/internal/intake/command"
)

// toolCall is what Antigravity is about to run.
// https://antigravity.google/docs/hooks
type toolCall struct {
	Name string         `json:"name"`
	Args map[string]any `json:"args"`
}

// Antigravity has no list of rules that a program can write for its app, so
// the hook enforces the ones of Claude Code there, for the app and the CLI.
const (
	antigravityAsk = "ask"
	// antigravityForce prompts even for a command that the owner always allows.
	antigravityForce = "force_ask"
	antigravityDeny  = "deny"
)

const protectedReason = "yiz-ai protege este archivo porque guarda secretos o sus aprobaciones. Pide al dueño que lo vea o lo cambie él."

func answerAntigravity(home, dir string, call toolCall, stdout io.Writer) error {
	answer := map[string]string{}
	if decision, reason := judgeAntigravity(home, dir, call); decision != "" {
		answer = map[string]string{"decision": decision, "reason": reason}
	}
	return json.NewEncoder(stdout).Encode(answer)
}

func judgeAntigravity(home, dir string, call toolCall) (decision, reason string) {
	switch call.Name {
	case "run_command":
		line, _ := call.Args["CommandLine"].(string)
		if line == "" {
			return antigravityForce, "yiz-ai no pudo leer la orden, así que nadie la ha revisado."
		}
		return judgeAntigravityCommand(home, dir, line)
	case "read_file", "write_file", "edit_file":
		file, _ := call.Args["Path"].(string)
		if file == "" {
			return antigravityForce, "yiz-ai no pudo leer qué archivo es, así que nadie lo ha revisado."
		}
		if protectedFile(home, dir, file, call.Name != "read_file") {
			return antigravityDeny, protectedReason
		}
	}
	return "", ""
}

// onWindows tells how to read the commands of Antigravity, which does not say
// what shell runs them.
var onWindows = runtime.GOOS == "windows"

// judgePowerShell applies every rule, because the ones that yiz-ai writes for
// Claude Code only cover Bash.
func judgePowerShell(home, dir, line string) (intake.Level, string) {
	return asLevel(judgeShell(home, dir, command.FromWindows(line, false)))
}

// judgeWindowsCalls judges what a line of Git Bash gives to PowerShell or cmd,
// which the rules of Claude Code do not read.
func judgeWindowsCalls(home, dir, line string) (level intake.Level, reason string) {
	for _, call := range command.WindowsCalls(line) {
		if one, why := asLevel(judgeShell(home, dir, call)); one > level {
			level, reason = one, why
		}
	}
	return level, reason
}

func asLevel(decision, reason string) (intake.Level, string) {
	switch decision {
	case antigravityDeny:
		return intake.Stop, reason
	case antigravityAsk, antigravityForce:
		return intake.Ask, reason
	}
	return intake.Pass, ""
}

func judgeAntigravityCommand(home, dir, line string) (decision, reason string) {
	if !onWindows {
		return judgeShell(home, dir, line)
	}
	// The shell is not known, and each one reads quotes in its own way.
	order := []string{"", antigravityAsk, antigravityForce, antigravityDeny}
	for _, cmd := range []bool{false, true} {
		if one, why := judgeShell(home, dir, command.FromWindows(line, cmd)); slices.Index(order, one) > slices.Index(order, decision) {
			decision, reason = one, why
		}
	}
	return decision, reason
}

func judgeShell(home, dir, line string) (decision, reason string) {
	effect := permissions.NoRule
	all, _ := command.Words(line)
	for _, words := range all {
		effect = max(effect, permissions.ForCommand(words))
	}
	if effect == permissions.Deny {
		return antigravityDeny, "yiz-ai no permite esta orden: borra todo o se salta las revisiones. Corrige lo que la revisión señala en lugar de evitarla."
	}
	for _, file := range command.Files(line) {
		if protectedFile(home, absolute(home, dir, file.Dir), file.Path, file.Write) {
			return antigravityDeny, protectedReason
		}
	}
	if command.Approves(line) {
		return antigravityForce, onlyOwnerApproves
	}
	switch level, why := judgeInTime(home, dir, line); level {
	case intake.Stop:
		return antigravityDeny, why
	case intake.Ask:
		return antigravityForce, why
	}
	switch effect {
	case permissions.AlwaysAsk:
		return antigravityForce, "Esta orden cambia las protecciones de yiz-ai. Solo el dueño decide."
	case permissions.Ask:
		return antigravityAsk, "Esta orden publica, instala, borra o sale de este equipo."
	}
	return "", ""
}

// protectedFile checks the path as written and where its links lead.
func protectedFile(home, dir, file string, write bool) bool {
	if address, err := url.Parse(file); err == nil && address.Scheme == "file" {
		file = address.Path
		if onWindows {
			file = strings.TrimPrefix(file, "/")
		}
	}
	var paths []string
	for _, one := range withMatches(absolute(home, dir, file)) {
		paths = append(paths, one, followLinks(one))
	}
	homes := []string{home}
	if real, err := filepath.EvalSymlinks(home); err == nil {
		homes = append(homes, real)
	}
	for _, path := range paths {
		for _, home := range homes {
			if permissions.ForFile(filepath.ToSlash(home), filepath.ToSlash(path), write) == permissions.Deny {
				return true
			}
		}
	}
	return false
}

// absolute keeps every "..", because after a link it does not lead back to the
// folder that is written.
func absolute(home, dir, file string) string {
	if file == "~" || strings.HasPrefix(file, "~/") {
		return home + file[1:]
	}
	if !filepath.IsAbs(file) {
		return dir + string(filepath.Separator) + file
	}
	return file
}

// withMatches adds the files that a pattern such as .env* stands for. Only the
// last part of a path is read as a pattern, so the search stays in one folder.
func withMatches(file string) []string {
	files := []string{file}
	folder, name := filepath.Split(file)
	if !strings.ContainsAny(name, "*?[") || strings.ContainsAny(folder, "*?[") {
		return files
	}
	matches, _ := filepath.Glob(file)
	for _, match := range matches {
		// The shell leaves hidden files out unless the pattern names the dot.
		if name[0] == '.' || filepath.Base(match)[0] != '.' {
			files = append(files, match)
		}
	}
	return files
}

// followLinks tells where a file really is, or would be once it is created.
func followLinks(file string) string {
	at, rest := root(file)
	for links := 0; len(rest) > 0; {
		part := rest[0]
		rest = rest[1:]
		if part == "" || part == "." {
			continue
		}
		if part == ".." {
			at = filepath.Dir(at)
			continue
		}
		next := filepath.Join(at, part)
		target, err := os.Readlink(next)
		if err != nil || links == 40 { // The limit of Linux.
			at = next
			continue
		}
		links++
		if filepath.IsAbs(target) {
			var more []string
			at, more = root(target)
			rest = append(more, rest...)
		} else {
			rest = append(strings.Split(filepath.ToSlash(target), "/"), rest...)
		}
	}
	return at
}

func root(file string) (string, []string) {
	volume := filepath.VolumeName(file)
	return volume + string(filepath.Separator), strings.Split(filepath.ToSlash(file[len(volume):]), "/")
}
