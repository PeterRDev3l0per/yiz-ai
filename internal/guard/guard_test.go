package guard

import (
	"io"
	"math/rand"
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
		if got := secretIn("x.yml", line); (got != "") != secret {
			t.Errorf("secretIn(%q) = %q, want secret %v", line, got, secret)
		}
	}
}

// Every shape that got through on 2026-12-30, and what looks like it.
func TestSecretsWithoutQuotesAndServiceKeys(t *testing.T) {
	random := "q8Zt3Lw9" + "Vb2Nc7Xk4Rm6Pj1Hd5Gs0Fa"
	for line, secret := range map[string]bool{
		"DB_PASSWORD=" + random:                                           true,
		"export STRIPE_SECRET=" + random + " # x":                         true,
		"  db_password: " + random:                                        true,
		"- API_TOKEN=" + random:                                           true,
		"eyJhbGciOiJIUzI1NiJ9" + ".eyJzdWIiOiIxMjM0NTY3ODkwIn0." + random: true,
		"hf_" + random + "abc":                                            true,
		"npm_" + random + "abcde":                                         true,
		"glpat-" + random[:20]:                                            true,
		"bot 123456789:AA" + random + "ab":                                true,

		"postgres://app:" + random + "@db:5432/app": true,
		"postgres://app:app_password@db:5432/app":   false,

		"DB_PASSWORD=${DB_PASSWORD_2025}":          false,
		"DB_PASSWORD=your-password-1234":           false,
		"JWT_SECRET=replace-with-32-random-chars1": false,
		"API_TOKEN=":         false,
		"api_key: string":    false,
		"max_tokens: 128000": false,
		"PASSWORD_FILE=/run/secrets/db_password_1": false,
		"token := next9TokenValue2":                false,
		"npm_config_registry=https://registry.x":   false,
	} {
		if got := secretIn("x.yml", line); (got != "") != secret {
			t.Errorf("secretIn(%q) = %q, want secret %v", line, got, secret)
		}
	}
}

// Without quotes a value can hold any sign and sit in many kinds of line. In
// code a text has quotes, so there the same shape is a name or a call.
func TestSecretsInSettingFiles(t *testing.T) {
	r, s := "q7Rz2Mn4"+"Pl8Wx", "Kd93hfQz"+"81LmWp"
	stopped := []string{
		"password: " + r + "." + s, "password: " + r + "?" + s, "password: " + r + "," + s, "password: " + r + ":" + s, "password: " + r + "(" + s,
		"SENDGRID_API_KEY=SG." + r + s + "." + s + r, "secret_key: /" + r + s, "password: " + r + s + ";", "export TOKEN=" + r + s + ";",
		"ENV API_KEY=" + r + s, "ARG TOKEN=" + r + s, "password = " + r + s, "aws_secret_access_key = " + r + s, "//registry.npmjs.org/:_authToken=" + r + "-" + s,
		"SMTP_PASS=" + r + s, "# DB_PASSWORD=" + r + s, "SECRET_KEY_BASE=" + r + s, "DB_PASSWORD_PROD=" + r + s, "API_KEY=k3j9x2m7q1w8e5r4t6y0",
		"TOKEN_GITHUB=" + r + s, "PASSWORD_ADMIN=" + r + s, "DB_PASSWORD_ROOT=" + r + s, "SECRET_VALUE=" + r + s, "API_KEY_STRIPE=" + r + s,
		"apiKeyValue=" + r + s, "dbPass: " + r + s, "APIKey: " + r + s, "PASSWORD_PROFILE=" + r + s, "contraseña: " + r + s, "VAULT_SECRET_ID=" + r + s,
		"https://api.telegram.org/bot123456789:AA" + r + s + r[:6] + "/send",
	}
	for _, line := range stopped {
		if secretIn(".env.example", line) == "" {
			t.Errorf("%q got through", line)
		}
	}
	for _, line := range []string{
		"secretName: myapp-tls-cert-v2", "SECRET_FILE=" + r + s, "secretKeyRef: postgres-auth-secret-v1", "secret_name: prod-db-credentials-01",
		"api_key_env: OPENAI_API_KEY_V2", "apiKeyHeader: X-Api-Key-V2-Header", "tokenizer: cl100k_base-v2", "tokenizer_class: LlamaTokenizerFast4",
		"token_type: urn-ietf-params-oauth2", "password_policy: min12-upper-lower-digit", "secretsmanager_arn_suffix: prod-AbC123xyz",
		"PASSWORD_RESET_TEMPLATE=password-reset-v2", "JWT_SECRET_NAME=prod/app-2/jwt-signing", "secret: prod/app-2/jwt-signing",
		"password: /run/secrets/db_password_1", "password = var.db_password_1", "api_key: OPENAI_API_KEY_V2", "bypass: rule12Something34x",
		"token = createSession12(user1)", "token: ${{ secrets.TOKEN_12_ABC }}", "public_key: " + r + s,
		"auth_key: ssh-ed25519-AAAAC3", "secret: arn:aws:secretsmanager:us-east-1:123456789012:secret:prod/db", "AWS_ACCESS_KEY_ID=" + r + s, "PASSWORD_FILE=/run/secrets/db1",
	} {
		if kind := secretIn("values.yaml", line); kind != "" {
			t.Errorf("%q was stopped: %s", line, kind)
		}
	}
	for _, line := range []string{"  apiKey: config2ApiKeyValue,", "token: Base64UrlEncodedString2", "token = next9TokenValue2x", "token = createSessionToken12(user, time9)", "token: sessionToken12Value,"} {
		for _, file := range []string{"a.ts", "b/c.PY", "d.go"} {
			if kind := secretIn(file, line); kind != "" {
				t.Errorf("%s: %q was stopped: %s", file, line, kind)
			}
		}
	}
	for file, line := range map[string]string{
		"main.tf": "token = data.x.y2[0].token", "schema.graphql": "token: Oauth2AccessTokenPayload!", "build.gradle": "password = findProperty2OrEnv",
	} {
		if kind := secretIn(file, line); kind != "" {
			t.Errorf("%s: %q was stopped: %s", file, line, kind)
		}
	}
	if secretIn("a.ts", "hf_"+r+s+r) == "" {
		t.Error("a service key in code got through")
	}
}

// A generated value is not taken for words joined by signs.
func TestGeneratedValuesAreNotReadable(t *testing.T) {
	source := rand.New(rand.NewSource(1))
	const alnum = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"
	for _, shape := range []struct {
		signs  string
		length int
	}{{"+/", 40}, {"-_", 43}, {"-_", 22}, {"-_/.!@#%", 16}} {
		passed := 0
		for range 20000 {
			value := make([]byte, shape.length)
			for i := range value {
				value[i] = (alnum + shape.signs)[source.Intn(len(alnum)+len(shape.signs))]
			}
			if readable(string(value)) {
				passed++
			}
		}
		if passed > 10 {
			t.Errorf("%d of 20000 values of %d characters with %q look readable", passed, shape.length, shape.signs)
		}
	}
}

func TestPrivateFiles(t *testing.T) {
	for name, private := range map[string]bool{
		".env": true, "api/.env.production": true, ".env.example": false, "id_ed25519": true, "id_ed25519.pub": false,
		"cert.p12": true, "gcp/credentials.json": true, "client_secret_12.json": true, ".netrc": true, "environment.ts": false, "docs/env.md": false,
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

func (p project) head(args ...string) string {
	p.t.Helper()
	out, err := p.try(append(append([]string{"rev-parse"}, args...), "HEAD")...)
	if err != nil {
		p.t.Fatal(out)
	}
	return strings.TrimSpace(out)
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
	want := "brain: go test ./...|: go test ./...|py: " + python + " -m pytest -q|web: pnpm test"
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

// A commit made with --no-verify, or before the guard was on, is checked on its
// way out, with every commit of the push and not only the last state.
func TestPushStopsSecretsInTheHistory(t *testing.T) {
	p := newProject(t)
	remote := t.TempDir()
	p.git("init", "-q", "--bare", remote)
	p.git("remote", "add", "origin", remote)
	p.write("viejo.txt", "id = "+awsKey+"\n")
	p.git("add", ".")
	p.git("commit", "-qm", "already published")
	p.git("push", "-q", "origin", "HEAD:main")

	p.write("a.txt", "uno\nid = "+awsKey+"\n")
	p.write("cert.p12", "")
	p.git("add", ".")
	p.git("commit", "-qm", "leak")
	leak := p.head("--short")
	p.write("a.txt", "uno\n")
	p.git("rm", "-qf", "cert.p12")
	p.git("add", ".")
	p.git("commit", "-qm", "clean")

	push := func(refs string) []Problem {
		t.Helper()
		result, err := RunPush(p.dir, "origin", strings.NewReader(refs))
		if err != nil {
			t.Fatal(err)
		}
		return result.Problems
	}
	zero := strings.Repeat("0", 40)
	refs := "refs/heads/x " + p.head() + " refs/heads/x " + zero + "\n"
	problems := push(refs)
	var where []string
	for _, problem := range problems {
		where = append(where, problem.Where)
		if strings.Contains(problem.What+problem.Fix, awsKey) || !strings.Contains(problem.Fix, leak) {
			t.Errorf("problem = %+v", problem)
		}
	}
	if got, want := strings.Join(where, " | "), "cert.p12 (commit "+leak+") | a.txt:2 (commit "+leak+")"; got != want {
		t.Fatalf("problems at %q, want %q", got, want)
	}
	if problems := push("(delete) " + zero + " refs/heads/x " + p.head() + "\n"); len(problems) != 0 {
		t.Fatalf("deleting a branch was stopped: %+v", problems)
	}
	if problems := push(""); len(problems) != 0 {
		t.Fatalf("an empty push was stopped: %+v", problems)
	}
	p.write(ConfigPath, `{"checks":[],"allow_secrets":["a.txt","cert.p12"]}`)
	if problems := push(refs); len(problems) != 0 {
		t.Fatalf("allowed files still stop the push: %+v", problems)
	}
}

// What a merge adds by hand is in neither of its parents.
func TestPushReadsWhatAMergeAddsByHand(t *testing.T) {
	p := newProject(t)
	p.write("a.txt", "a\n")
	p.git("add", ".")
	p.git("commit", "-qm", "a")
	base := p.head()
	p.git("checkout", "-qb", "otra")
	p.write("b.txt", "b\n")
	p.git("add", ".")
	p.git("commit", "-qm", "b")
	p.git("checkout", "-q", "-")
	p.git("merge", "-q", "--no-ff", "--no-commit", "otra")
	p.write("b.txt", "b\nid = "+awsKey+"\n")
	p.write(".env", "A=1\n")
	p.git("add", ".")
	p.git("commit", "-qm", "merge")
	result, err := RunPush(p.dir, "origin", strings.NewReader("refs/heads/x "+p.head()+" refs/heads/x "+base+"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Problems) != 2 || !strings.HasPrefix(result.Problems[0].Where, ".env ") || !strings.HasPrefix(result.Problems[1].Where, "b.txt:2 ") {
		t.Fatalf("problems = %+v", result.Problems)
	}
}

// Messages leave with the commits, and the command given for each case works.
func TestPushReadsMessagesAndGivesACommandThatWorks(t *testing.T) {
	p := newProject(t)
	p.git("checkout", "-q", "--orphan", "raiz")
	p.write("a.txt", "id = "+awsKey+"\n")
	p.git("add", ".")
	p.git("commit", "-qm", "root")
	root := p.head("--short")
	p.write("b.txt", "b\n")
	p.git("add", ".")
	p.git("commit", "-qm", "b", "-m", "uses "+awsKey)
	message := p.head("--short")
	p.git("tag", "-a", "v1", "-m", "key "+awsKey)
	tag, err := p.try("rev-parse", "v1")
	if err != nil {
		t.Fatal(tag)
	}
	zero := strings.Repeat("0", 40)
	result, err := RunPush(p.dir, "origin", strings.NewReader("refs/heads/x "+p.head()+" refs/heads/x "+zero+"\nrefs/tags/v1 "+strings.TrimSpace(tag)+" refs/tags/v1 "+zero+"\n"))
	if err != nil {
		t.Fatal(err)
	}
	want := []struct{ where, fix string }{
		{"mensaje del commit " + message, "git rebase -i --rebase-merges " + message + "^"},
		{"mensaje de la etiqueta v1", "git tag -d v1"},
		{"a.txt:1 (commit " + root + ")", "git rebase -i --rebase-merges --root"},
	}
	if len(result.Problems) != len(want) {
		t.Fatalf("problems = %+v", result.Problems)
	}
	for i, problem := range result.Problems {
		if problem.Where != want[i].where || !strings.Contains(problem.Fix, want[i].fix+".") && !strings.Contains(problem.Fix, want[i].fix+" ") {
			t.Errorf("problem %d = %+v, want %+v", i, problem, want[i])
		}
	}
}

// A tag can point to another tag, and leave with another name.
func TestPushReadsTagsInsideTags(t *testing.T) {
	p := newProject(t)
	p.git("commit", "-q", "--allow-empty", "-m", "a")
	p.git("tag", "-a", "dentro", "-m", "key "+awsKey)
	p.git("tag", "-a", "fuera", "-m", "clean", "dentro")
	tag, err := p.try("rev-parse", "fuera")
	if err != nil {
		t.Fatal(tag)
	}
	result, err := RunPush(p.dir, "origin", strings.NewReader("refs/tags/fuera "+strings.TrimSpace(tag)+" refs/tags/otro "+strings.Repeat("0", 40)+"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Problems) != 1 || result.Problems[0].Where != "mensaje de la etiqueta dentro" || !strings.Contains(result.Problems[0].Fix, "git tag -d fuera dentro. ") {
		t.Fatalf("problems = %+v", result.Problems)
	}
}

func TestPushHookPassesItsInputToTheOneThatWasThere(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stub program is a shell script")
	}
	p := newProject(t)
	bin, remote := t.TempDir(), t.TempDir()
	stub := "#!/bin/sh\n[ \"$2\" = push ] || exit 0\n[ \"$3\" = origin ] || exit 9\nif grep -q refs/heads/malo; then exit 1; fi\n"
	if err := os.WriteFile(filepath.Join(bin, "yiz-ai"), []byte(stub), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	p.git("init", "-q", "--bare", remote)
	p.git("remote", "add", "origin", remote)
	previous := "#!/bin/sh\ncat > visto\n"
	p.write(".git/hooks/pre-push", previous)
	if err := os.Chmod(filepath.Join(p.dir, ".git/hooks/pre-push"), 0o755); err != nil {
		t.Fatal(err)
	}
	if status, err := Enable(p.dir); err != nil || !status.On {
		t.Fatalf("Enable = %+v, %v", status, err)
	}
	p.write("a.txt", "a\n")
	p.git("add", "a.txt")
	p.git("commit", "-qm", "a")
	if out, err := p.try("push", "-q", "origin", "HEAD:malo"); err == nil {
		t.Fatalf("the push went through: %s", out)
	}
	p.git("push", "-q", "origin", "HEAD:refs/heads/bueno")
	if seen := p.read("visto"); !strings.Contains(seen, "refs/heads/bueno") || strings.Count(seen, "\n") != 1 {
		t.Fatalf("the previous hook read %q", seen)
	}

	// With one of the two hooks gone the guard is not on, and "on" repairs it.
	if err := os.Remove(filepath.Join(p.dir, ".git/hooks/pre-commit")); err != nil {
		t.Fatal(err)
	}
	if status, _ := Inspect(p.dir); status.On || !status.Partial {
		t.Fatalf("half a guard is reported as %+v", status)
	}
	if status, err := Enable(p.dir); err != nil || !status.On {
		t.Fatalf("Enable = %+v, %v", status, err)
	}
	if hook := p.read(".git/hooks/pre-push"); strings.Count(hook, blockStart) != 1 {
		t.Fatalf("hook =\n%s", hook)
	}
	if err := Disable(p.dir); err != nil {
		t.Fatal(err)
	}
	if got := p.read(".git/hooks/pre-push"); got != previous {
		t.Fatalf("hook after off =\n%s", got)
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
