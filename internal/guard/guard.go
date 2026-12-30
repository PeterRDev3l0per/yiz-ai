// Package guard checks a commit before git makes it: secrets, private files,
// merge marks and the project's own tests. It is a plain program: it calls no
// model, sends nothing out, and gives the same answer for the same commit.
package guard

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const (
	checkLimit  = 15 * time.Minute
	outputLines = 25
)

// Problem is one reason to stop a commit, with what is needed to correct it.
type Problem struct {
	What  string
	Where string
	Fix   string
	// Output is the end of what a failed command printed.
	Output []string
}

// Result is what the guard found.
type Result struct {
	Problems []Problem
	// Passed has one entry per command that ended well.
	Passed []string
	// Empty means that nothing is staged.
	Empty bool
	// Known means that this exact content had already passed.
	Known bool
	// Push means that the commits on their way out were checked.
	Push bool
	// Mixed means that the tests also saw changes outside the commit.
	Mixed bool
	Log   string
}

type repo struct{ cwd, root, dir string }

func open(cwd string) (*repo, error) {
	r := &repo{cwd: cwd}
	var err error
	if r.root, err = r.git("rev-parse", "--show-toplevel"); err != nil {
		return nil, errors.New("aquí no hay un repositorio de git")
	}
	if r.dir, err = r.git("rev-parse", "--absolute-git-dir"); err != nil {
		return nil, err
	}
	return r, nil
}

// git runs in the environment it receives: inside a hook, git points to the
// index of the commit in progress with its own variables.
func (r *repo) git(args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = r.cwd
	var out, problem bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &problem
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(problem.String()))
	}
	return strings.TrimRight(out.String(), "\r\n"), nil
}

func (r *repo) list(args ...string) ([]string, error) {
	out, err := r.git(args...)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(strings.Split(out, "\x00"), func(name string) bool { return name == "" }), nil
}

func (r *repo) config() (Config, error) {
	files, err := r.list("ls-files", "-z", "--full-name", "--cached", "--others", "--exclude-standard", ":/")
	if err != nil {
		return Config{}, err
	}
	return load(r.root, files)
}

// Run checks what is staged in the repository of cwd. Progress goes to notes.
func Run(cwd string, notes io.Writer) (Result, error) {
	r, err := open(cwd)
	if err != nil {
		return Result{}, err
	}
	staged, err := r.list("diff", "--cached", "--name-only", "-z", "--no-renames")
	if err != nil {
		return Result{}, err
	}
	if len(staged) == 0 {
		return Result{Empty: true}, nil
	}
	config, err := r.config()
	if err != nil {
		return Result{}, err
	}
	allowed := func(file string) bool { return matches(config.AllowSecrets, file) }

	result := Result{Log: filepath.Join(r.dir, "yiz-ai", "guardia.log")}
	kept, err := r.list("diff", "--cached", "--name-only", "-z", "--no-renames", "--diff-filter=d")
	if err != nil {
		return Result{}, err
	}
	for _, file := range kept {
		if privateFile(file) && !allowed(file) {
			result.Problems = append(result.Problems, Problem{What: "Archivo privado", Where: file, Fix: "Sácalo del commit con: git rm --cached " + quote(file) + " y agrégalo a .gitignore."})
		}
	}
	leaks, err := r.scan(allowed, append([]string{"-c", "core.quotePath=false", "diff", "--cached"}, patch...)...)
	if err != nil {
		return Result{}, err
	}
	result.Problems = append(result.Problems, leaks...)
	return result, r.runChecks(&result, config, staged, notes)
}

// patch asks git for the added lines in the form scan reads.
var patch = []string{"-U0", "--no-color", "--no-ext-diff", "--no-textconv", "--no-renames", "--src-prefix=a/", "--dst-prefix=b/", "--diff-filter=d"}

// scan reads what git prints as it comes: a first push has the whole history.
func (r *repo) scan(allowed func(string) bool, args ...string) ([]Problem, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = r.cwd
	var problem bytes.Buffer
	cmd.Stderr = &problem
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	problems, scanErr := scan(out, allowed)
	if err := cmd.Wait(); err != nil {
		return nil, fmt.Errorf("git: %w: %s", err, strings.TrimSpace(problem.String()))
	}
	return problems, scanErr
}

// RunPush checks every commit that a push would publish, not only the last
// state: what a later commit deletes still travels in the history. refs is what
// git gives a pre-push hook, one "local sha remote sha" line per branch.
func RunPush(cwd, remote string, refs io.Reader) (Result, error) {
	result := Result{Push: true}
	r, err := open(cwd)
	if err != nil {
		return result, err
	}
	raw, err := io.ReadAll(refs)
	if err != nil {
		return result, err
	}
	var leaving []string
	var tags []string
	known := []string{"--not", "--remotes=" + remote}
	for _, line := range strings.Split(string(raw), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 4 {
			continue
		}
		// A branch being deleted or created has a sha of zeros.
		local, published := fields[len(fields)-3], fields[len(fields)-1]
		if strings.Trim(local, "0") == "" {
			continue
		}
		leaving = append(leaving, local)
		if kind, err := r.git("cat-file", "-t", local); err == nil && strings.TrimSpace(kind) == "tag" {
			tags = append(tags, local)
		}
		if _, err := r.git("cat-file", "-e", published); err == nil {
			known = append(known, published)
		}
	}
	if len(leaving) == 0 {
		return result, nil
	}
	config, err := r.config()
	if err != nil {
		return result, err
	}
	allowed := func(file string) bool { return matches(config.AllowSecrets, file) }
	// A merge shows only what it changed by hand; its parents are read apart.
	merges := "--diff-merges=remerge"
	if _, err := r.git("log", "-1", merges); err != nil {
		merges = "--diff-merges=first-parent" // git before 2.35
	}
	history := func(format string, options ...string) []string {
		args := append([]string{"-c", "core.quotePath=false", "-c", "log.showRoot=true", "log", "--format=" + commitMark + "%h %p" + format, merges}, options...)
		return append(append(args, leaving...), known...)
	}
	names, err := r.git(history("", "--name-only", "--no-renames", "--diff-filter=d")...)
	if err != nil {
		return result, err
	}
	commit := ""
	for _, name := range strings.Split(names, "\n") {
		if after, ok := strings.CutPrefix(name, commitMark); ok {
			commit = after
		} else if name != "" && privateFile(name) && !allowed(name) {
			result.Problems = append(result.Problems, Problem{What: "Archivo privado", Where: name + inCommit(commit), Fix: historyFix(commit)})
		}
	}
	messages, err := r.git(history("%n%B", "--no-patch")...)
	if err != nil {
		return result, err
	}
	for _, line := range strings.Split(messages, "\n") {
		if after, ok := strings.CutPrefix(line, commitMark); ok {
			commit = after
		} else if kind := secretIn("", line); kind != "" {
			hash, _, _ := strings.Cut(commit, " ")
			result.Problems = append(result.Problems, Problem{What: "Dato secreto (" + kind + ")", Where: "mensaje del commit " + hash, Fix: historyFix(commit)})
		}
	}
	for _, sha := range tags {
		problems, err := r.tagLeaks(sha)
		if err != nil {
			return result, err
		}
		result.Problems = append(result.Problems, problems...)
	}
	leaks, err := r.scan(allowed, history("", append([]string{"-p"}, patch...)...)...)
	result.Problems = append(result.Problems, leaks...)
	return result, err
}

// tagLeaks reads the message of an annotated tag and of the tags inside it.
func (r *repo) tagLeaks(sha string) ([]Problem, error) {
	var problems []Problem
	var names []string
	for kind := "tag"; kind == "tag"; {
		text, err := r.git("cat-file", "tag", sha)
		if err != nil {
			return nil, err
		}
		header, message, _ := strings.Cut(text, "\n\n")
		for _, line := range strings.Split(header, "\n") {
			switch field, value, _ := strings.Cut(line, " "); field {
			case "object":
				sha = value
			case "type":
				kind = value
			case "tag":
				names = append(names, value)
			}
		}
		for _, line := range strings.Split(message, "\n") {
			if found := secretIn("", line); found != "" {
				problems = append(problems, Problem{What: "Dato secreto (" + found + ")", Where: "mensaje de la etiqueta " + names[len(names)-1],
					Fix: "Todavía no sale de tu equipo. Bórrala con: git tag -d " + strings.Join(names, " ") + ". Luego créala otra vez sin el secreto."})
			}
		}
	}
	return problems, nil
}

func (r *repo) runChecks(result *Result, config Config, staged []string, notes io.Writer) error {
	checks := slices.DeleteFunc(slices.Clone(config.Checks), func(c Check) bool { return !c.touches(staged) })
	if len(checks) == 0 {
		return nil
	}
	// The commands read the files on disk. What they prove is about this
	// commit only when the disk has nothing else.
	loose, err := r.git("status", "--porcelain", "--untracked-files=normal")
	if err != nil {
		return err
	}
	for _, line := range strings.Split(loose, "\n") {
		result.Mixed = result.Mixed || len(line) > 1 && line[1] != ' '
	}
	tree, err := r.git("write-tree")
	if err != nil {
		return err
	}
	raw, err := json.Marshal(checks)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(append([]byte(tree), raw...))
	key, memory := hex.EncodeToString(sum[:]), filepath.Join(r.dir, "yiz-ai", "guardia.ok")
	if known, err := os.ReadFile(memory); err == nil && string(known) == key && !result.Mixed {
		result.Known = true
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(memory), 0o755); err != nil {
		return err
	}
	log, err := os.Create(result.Log)
	if err != nil {
		return err
	}
	defer log.Close()
	env, err := r.cleanEnv()
	if err != nil {
		return err
	}
	good := true
	for _, check := range checks {
		_, _ = fmt.Fprintf(notes, "guardia: %s...\n", check.Name)
		start := time.Now()
		out, err := r.run(check, env)
		_, _ = fmt.Fprintf(log, "== %s: %s\n%s\n", check.Name, check.Run, out)
		took := time.Since(start).Round(time.Second)
		if err == nil {
			result.Passed = append(result.Passed, fmt.Sprintf("%s (%s)", check.Name, took))
			continue
		}
		good = false
		repeat := check.Run
		if check.Dir != "" {
			repeat = "cd " + quote(check.Dir) + " && " + repeat
		}
		problem := Problem{What: check.Name + ": falló (" + err.Error() + ")", Fix: "Corrige y repite con: " + repeat, Output: tail(string(out))}
		if check.Fix != "" {
			problem.Fix = "Se corrige con: " + check.Fix + ". Para repetir: " + repeat
		}
		result.Problems = append(result.Problems, problem)
	}
	if good && !result.Mixed {
		return os.WriteFile(memory, []byte(key), 0o644)
	}
	return nil
}

func (r *repo) run(check Check, env []string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), checkLimit)
	defer cancel()
	cmd := exec.CommandContext(ctx, shell(), "-c", check.Run)
	cmd.Dir, cmd.Env, cmd.WaitDelay = filepath.Join(r.root, filepath.FromSlash(check.Dir)), env, 5*time.Second
	out, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		return out, fmt.Errorf("pasó de %d minutos", int(checkLimit.Minutes()))
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return out, fmt.Errorf("código %d", exit.ExitCode())
	}
	return out, err
}

// cleanEnv drops the variables that point git to the commit in progress, so a
// test that uses git cannot touch it.
func (r *repo) cleanEnv() ([]string, error) {
	names, err := r.git("rev-parse", "--local-env-vars")
	if err != nil {
		return nil, err
	}
	local := strings.Fields(names)
	env := slices.DeleteFunc(os.Environ(), func(pair string) bool {
		name, _, _ := strings.Cut(pair, "=")
		return slices.Contains(local, name) || name == "GIT_INDEX_FILE" || name == "GIT_PREFIX" || name == "CI"
	})
	return append(env, "CI=1"), nil
}

// tail keeps the end of an output, without the lines of what went well.
func tail(out string) []string {
	var lines []string
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimRight(line, " \t\r")
		if line != "" && !strings.HasPrefix(line, "ok  \t") && !strings.HasPrefix(line, "?   \t") {
			lines = append(lines, line)
		}
	}
	return lines[max(0, len(lines)-outputLines):]
}

func quote(value string) string {
	if strings.ContainsAny(value, " '\"$`\\&;()<>|*?[]#~") {
		return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
	}
	return value
}
