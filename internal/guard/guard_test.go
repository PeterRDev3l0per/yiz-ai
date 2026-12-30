package guard

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// The samples are built in pieces so this file never holds a whole key.
var (
	awsKey    = "AKIA" + "IOSFODNN7QWERTY2"
	modelSkey = "sk-" + "ant-api03-9fK2mQ7xTz4LwB8vRn1cYd"
	passcode  = "hunter9" + "Kx72mPq41z"
)

func TestSecretsAreRecognisedAndSamplesAreNot(t *testing.T) {
	for line, secret := range map[string]bool{
		"id = " + awsKey: true,
		"-----BEGIN OPENSSH " + "PRIVATE KEY-----":           true,
		"export KEY=" + modelSkey:                            true,
		`password: "` + passcode + `"`:                       true,
		`const API_KEY = '` + passcode + `'`:                 true,
		"postgres://app:" + passcode + "@db.empresa.com/app": true,
		"id = " + awsKey + " // " + allowMark:                false,
		`password: "your-password-123456"`:                   false,
		`token: "${GITHUB_TOKEN_2025}"`:                      false,
		`password = os.Getenv("DB_PASSWORD_1")`:              false,
		`tokenLabel := "contraseña del cliente"`:             false,
		"postgres://postgres:postgres@localhost:5432/app":    false,
		".sk-circle-loading-animation-wrapper { top: 0 }":    false,
		"-----BEGIN PUBLIC KEY-----":                         false,
		`"tokenize='trigram_diacritics1'"`:                   false,
		`secretKey: "` + passcode + `"`:                      true,
	} {
		if got := secretIn(line); (got != "") != secret {
			t.Errorf("secretIn(%q) = %q, want secret %v", line, got, secret)
		}
	}
}

func TestPrivateFiles(t *testing.T) {
	for name, private := range map[string]bool{
		".env": true, "api/.env.production": true, ".env.example": false, "id_ed25519": true, "id_ed25519.pub": false,
		"cert.p12": true, "environment.ts": false, "docs/env.md": false,
	} {
		if privateFile(name) != private {
			t.Errorf("privateFile(%q) = %v", name, !private)
		}
	}
}

// project is a real repository with an isolated git configuration.
type project struct {
	t   *testing.T
	dir string
}

func newProject(t *testing.T) project {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	for _, name := range []string{"GIT_DIR", "GIT_INDEX_FILE", "GIT_WORK_TREE", "GIT_PREFIX"} {
		t.Setenv(name, "")
		os.Unsetenv(name)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	p := project{t, t.TempDir()}
	p.git("init", "-q")
	p.git("config", "user.name", "Test")
	p.git("config", "user.email", "test@example.com")
	return p
}

func (p project) git(args ...string) {
	p.t.Helper()
	if out, err := p.try(args...); err != nil {
		p.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func (p project) try(args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = p.dir
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func (p project) write(name, content string) {
	p.t.Helper()
	path := filepath.Join(p.dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		p.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		p.t.Fatal(err)
	}
}

func (p project) read(name string) string {
	p.t.Helper()
	raw, err := os.ReadFile(filepath.Join(p.dir, filepath.FromSlash(name)))
	if err != nil {
		p.t.Fatal(err)
	}
	return string(raw)
}

func (p project) run() Result {
	p.t.Helper()
	result, err := Run(p.dir, io.Discard)
	if err != nil {
		p.t.Fatal(err)
	}
	return result
}

func TestRunSaysWhereEachProblemIsAndNeverShowsTheSecret(t *testing.T) {
	p := newProject(t)
	if !p.run().Empty {
		t.Fatal("an empty index has something to check")
	}
	p.write("con espacio.txt", "uno\ndos\n")
	p.write("old.txt", "id = "+awsKey+"\n")
	p.git("add", ".")
	p.git("commit", "-qm", "base")

	p.write("con espacio.txt", "uno\ndos\ntres\nid = "+awsKey+"\n")
	p.write("merge.txt", "a\n<<<<<<< HEAD\nb\n=======\nc\n>>>>>>> otra\n")
	p.write(".env", "X=1\n")
	p.git("rm", "-q", "old.txt")
	p.git("add", "-A")
	result := p.run()
	var where []string
	for _, problem := range result.Problems {
		where = append(where, problem.Where)
		if strings.Contains(problem.What+problem.Fix, awsKey) {
			t.Errorf("the report shows the secret: %+v", problem)
		}
		if problem.Fix == "" {
			t.Errorf("no way to correct %+v", problem)
		}
	}
	if got, want := strings.Join(where, " | "), ".env | con espacio.txt:4 | merge.txt:2 | merge.txt:6"; got != want {
		t.Fatalf("problems at %q, want %q", got, want)
	}

	p.write(ConfigPath, `{"checks":[],"allow_secrets":["con espacio.txt",".env"]}`)
	p.git("rm", "-qf", "--cached", "merge.txt")
	if problems := p.run().Problems; len(problems) != 0 {
		t.Fatalf("allowed files still stop the commit: %+v", problems)
	}
}

func TestChecksReportTheFailureAndRememberWhatPassed(t *testing.T) {
	p := newProject(t)
	p.write(ConfigPath, `{"checks":[{"name":"Uno","run":"echo x >> ../runs; test -f ok || { printf 'ok  \tbien\nfalta ok\n'; exit 3; }","dir":"app","fix":"touch ok"},{"name":"Docs","run":"exit 1","files":["*.md"]}]}`)
	p.write(".gitignore", "runs\n")
	p.write("app/a.txt", "a\n")
	p.git("add", ".")
	result := p.run()
	if len(result.Problems) != 1 {
		t.Fatalf("problems = %+v", result.Problems)
	}
	problem := result.Problems[0]
	if problem.What != "Uno: falló (código 3)" || strings.Join(problem.Output, "|") != "falta ok" || !strings.Contains(problem.Fix, "touch ok") || !strings.Contains(problem.Fix, "cd app && ") {
		t.Fatalf("problem = %+v", problem)
	}
	if raw, err := os.ReadFile(result.Log); err != nil || !strings.Contains(string(raw), "bien") {
		t.Fatalf("log = %q, %v", raw, err)
	}

	p.write("app/ok", "")
	if result = p.run(); !result.Mixed || len(result.Passed) != 1 {
		t.Fatalf("with a loose file: %+v", result)
	}
	p.git("add", ".")
	if result = p.run(); result.Mixed || result.Known || len(result.Passed) != 1 {
		t.Fatalf("first clean run: %+v", result)
	}
	if result = p.run(); !result.Known {
		t.Fatalf("the same content ran again: %+v", result)
	}
	if runs := strings.Count(p.read("runs"), "x"); runs != 3 {
		t.Fatalf("the command ran %d times, want 3", runs)
	}
	p.write("app/a.txt", "b\n")
	p.git("add", ".")
	if result = p.run(); result.Known {
		t.Fatal("new content was taken as known")
	}
}

func TestBrokenConfigurationStopsInsteadOfPassing(t *testing.T) {
	p := newProject(t)
	p.write("a", "a")
	p.git("add", ".")
	for _, content := range []string{"{", `{"checks":[{"name":"sin comando"}]}`} {
		p.write(ConfigPath, content)
		if _, err := Run(p.dir, io.Discard); err == nil {
			t.Errorf("configuration %q was accepted", content)
		}
	}
}

func TestDetectFindsTheCommandOfEachModule(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"go.mod": "", "brain/go.mod": "", "brain/testdata/x/go.mod": "",
		"web/package.json": `{"scripts":{"test":"vitest"}}`, "web/pnpm-lock.yaml": "",
		"site/package.json": `{"scripts":{"test":"echo \"Error: no test specified\" && exit 1"}}`,
		"py/pyproject.toml": "[tool.pytest.ini_options]", "py/pytest.ini": "[pytest]",
	}
	var tracked []string
	for name, content := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		tracked = append(tracked, name)
	}
	var got []string
	for _, check := range detect(root, tracked) {
		got = append(got, check.Dir+": "+check.Run)
	}
	want := "brain: go test ./...|: go test ./...|py: python3 -m pytest -q|web: pnpm test"
	if strings.Join(got, "|") != want {
		t.Fatalf("detect = %q, want %q", strings.Join(got, "|"), want)
	}

	// The test of a workspace covers its packages.
	os.WriteFile(filepath.Join(root, "package.json"), []byte(`{"workspaces":["web"],"scripts":{"test":"npm test -ws"}}`), 0o644)
	checks := detect(root, []string{"web/package.json", "package.json", "package-lock.json"})
	if len(checks) != 1 || checks[0].Run != "npm test" || checks[0].Dir != "" {
		t.Fatalf("workspace checks = %+v", checks)
	}
}

func TestHookStopsRealCommitsAndKeepsTheOneThatWasThere(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stub program is a shell script")
	}
	p := newProject(t)
	bin := t.TempDir()
	// The stub fails when the index of the commit has the word "malo", and
	// shows that git gives the hook the index of the commit in progress.
	stub := "#!/bin/sh\n[ \"$1\" = guardia ] || exit 9\nif git diff --cached | grep -q malo; then exit 1; fi\n"
	if err := os.WriteFile(filepath.Join(bin, "yiz-ai"), []byte(stub), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	p.git("config", "core.hooksPath", ".githooks")
	previous := "#!/usr/bin/env bash\necho anterior >> hecho\nexit 0\n"
	p.write(".githooks/pre-commit", previous)

	if status, err := Enable(p.dir); err != nil || status.Created {
		t.Fatalf("a project without tests was fixed that way: %+v, %v", status, err)
	}
	p.write("go.mod", "module x\n") // not in git yet
	p.write(".gitignore", "go.mod\n")
	if status, _ := Inspect(p.dir); len(status.Checks) != 0 {
		t.Fatal("an ignored file counts")
	}
	p.write(".gitignore", "")
	if status, err := Enable(p.dir); err != nil || !status.Created || len(status.Checks) != 1 {
		t.Fatalf("Enable = %+v, %v", status, err)
	}
	p.write(ConfigPath, `{"checks":[]}`)
	for range 2 {
		status, err := Enable(p.dir)
		if err != nil || !status.On {
			t.Fatalf("Enable = %+v, %v", status, err)
		}
	}
	hook := p.read(".githooks/pre-commit")
	if strings.Count(hook, blockStart) != 1 || !strings.HasPrefix(hook, "#!/usr/bin/env bash\n"+blockStart) {
		t.Fatalf("hook =\n%s", hook)
	}
	p.write("a.txt", "malo\n")
	p.git("add", "a.txt")
	if out, err := p.try("commit", "-qm", "no"); err == nil {
		t.Fatalf("the commit went through: %s", out)
	}
	p.write("a.txt", "bueno\n")
	p.git("add", "a.txt")
	p.git("commit", "-qm", "yes")
	if p.read("hecho") != "anterior\n" {
		t.Fatal("the previous hook did not run once, after the guard")
	}

	if err := Disable(p.dir); err != nil {
		t.Fatal(err)
	}
	if got := p.read(".githooks/pre-commit"); got != previous {
		t.Fatalf("hook after off =\n%s", got)
	}

	// A hook of our own is removed whole; one in another language is not touched.
	p.git("config", "--unset", "core.hooksPath")
	if _, err := Enable(p.dir); err != nil {
		t.Fatal(err)
	}
	if err := Disable(p.dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(p.dir, ".git", "hooks", "pre-commit")); !os.IsNotExist(err) {
		t.Fatalf("our hook is still there: %v", err)
	}
	p.write(".git/hooks/pre-commit", "#!/usr/bin/env python3\nprint(1)\n")
	if _, err := Enable(p.dir); err == nil {
		t.Fatal("a Python hook was edited")
	}
}

func TestCommandsDoNotSeeTheCommitInProgress(t *testing.T) {
	p := newProject(t)
	p.write(ConfigPath, `{"checks":[{"name":"Env","run":"test -z \"$GIT_INDEX_FILE$GIT_DIR\" && test \"$CI\" = 1"}]}`)
	p.git("add", ".")
	t.Setenv("GIT_INDEX_FILE", filepath.Join(p.dir, ".git", "index"))
	t.Setenv("GIT_DIR", filepath.Join(p.dir, ".git"))
	if problems := p.run().Problems; len(problems) != 0 {
		t.Fatalf("problems = %+v", problems)
	}
}
