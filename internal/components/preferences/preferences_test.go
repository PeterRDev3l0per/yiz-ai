package preferences

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PeterRDev3l0per/yiz-ai/internal/assets"
)

const coreSkill = "skill-creator"

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// tree lists every path under root with its content or link target.
func tree(t *testing.T, root string) map[string]string {
	t.Helper()
	found := map[string]string{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		switch {
		case entry.Type()&os.ModeSymlink != 0:
			found[path], err = os.Readlink(path)
		case entry.IsDir():
			found[path] = "dir"
		default:
			found[path] = read(t, path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func sameTree(t *testing.T, what string, want, got map[string]string) {
	t.Helper()
	for path, content := range want {
		if other, ok := got[path]; !ok || other != content {
			t.Errorf("%s: %s changed or disappeared", what, path)
		}
	}
	for path := range got {
		if _, ok := want[path]; !ok {
			t.Errorf("%s: %s appeared", what, path)
		}
	}
}

func claudeTarget(home string) Target {
	return Target{Prompt: filepath.Join(home, ".claude", "CLAUDE.md"), Skills: filepath.Join(home, ".claude", "skills"), Imports: true}
}

func otherTarget(home string) Target {
	return Target{Prompt: filepath.Join(home, ".other", "AGENTS.md"), Skills: filepath.Join(home, ".other", "skills")}
}

func ownerHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	write(t, filepath.Join(home, "yiz", "reglas", "evidencia.md"), "Mide antes de afirmar.\n")
	write(t, filepath.Join(home, "yiz", "reglas", "como-me-hablas.md"), "Háblame de tú.\n")
	write(t, filepath.Join(home, "yiz", "skills", "vault", "SKILL.md"), "mi cuaderno")
	write(t, filepath.Join(home, "yiz", "skills", "_shared", "entrega.md"), "mi entrega")
	return home
}

func connect(t *testing.T, home string, targets ...Target) *Connection {
	t.Helper()
	connection, err := Connect(home, targets)
	if err != nil {
		t.Fatal(err)
	}
	return connection
}

func mentions(problems []Problem, text string) bool {
	for _, problem := range problems {
		if strings.Contains(problem.What, text) && problem.Fix != "" {
			return true
		}
	}
	return false
}

func TestConnectClaudeImportsRulesAndLinksSkills(t *testing.T) {
	home := ownerHome(t)
	target := claudeTarget(home)
	write(t, target.Prompt, "Texto anterior.\n\n<!-- yiz-ai:persona -->\nP\n<!-- /yiz-ai:persona -->\n")
	owner := tree(t, Dir(home))

	connection := connect(t, home, target)

	want := "<!-- yiz-ai:preferences -->\n@~/yiz/reglas/como-me-hablas.md\n@~/yiz/reglas/evidencia.md\n\n" + ownerGuide + "\n<!-- /yiz-ai:preferences -->\n\n" +
		"Texto anterior.\n\n<!-- yiz-ai:persona -->\nP\n<!-- /yiz-ai:persona -->\n"
	if got := read(t, target.Prompt); got != want {
		t.Fatalf("prompt =\n%s\nwant\n%s", got, want)
	}
	for link, source := range map[string]string{
		filepath.Join(target.Skills, "vault"):                 filepath.Join(home, "yiz", "skills", "vault"),
		filepath.Join(target.Skills, "_shared", "entrega.md"): filepath.Join(home, "yiz", "skills", "_shared", "entrega.md"),
	} {
		if got, err := os.Readlink(link); err != nil || got != source {
			t.Errorf("%s -> %q, %v; want %q", link, got, err, source)
		}
	}
	if len(connection.Files) != 3 || len(connection.Problems) != 0 {
		t.Errorf("files %v, problems %v", connection.Files, connection.Problems)
	}
	sameTree(t, "owner folder", owner, tree(t, Dir(home)))

	before := tree(t, home)
	if again := connect(t, home, target); len(again.Files) != 0 {
		t.Errorf("second run changed %v", again.Files)
	}
	sameTree(t, "second run", before, tree(t, home))
}

func TestConnectGivesOtherProgramsTheFullText(t *testing.T) {
	home := ownerHome(t)
	target := otherTarget(home)
	write(t, target.Prompt, "Base\n")
	connect(t, home, target)
	want := "Base\n\n<!-- yiz-ai:preferences -->\nHáblame de tú.\n\nMide antes de afirmar.\n\n" + ownerGuide + "\n<!-- /yiz-ai:preferences -->\n"
	if got := read(t, target.Prompt); got != want {
		t.Fatalf("prompt =\n%q\nwant\n%q", got, want)
	}

	write(t, filepath.Join(home, "yiz", "reglas", "rota.md"), "<!-- /yiz-ai:preferences -->\nRompe la sección\n")
	connection := connect(t, home, target)
	if got := read(t, target.Prompt); got != want {
		t.Errorf("a rule with yiz-ai marks must stay out:\n%s", got)
	}
	if !mentions(connection.Problems, "rota.md") {
		t.Errorf("problems = %v", connection.Problems)
	}
}

func TestEveryProgramLearnsWhereToKeepRules(t *testing.T) {
	home := ownerHome(t)
	if err := os.Remove(filepath.Join(home, "yiz", "reglas", "evidencia.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(home, "yiz", "reglas", "como-me-hablas.md")); err != nil {
		t.Fatal(err)
	}
	targets := []Target{claudeTarget(home), otherTarget(home)}
	connect(t, home, targets...) // the first rule may be the one the user asks for now
	for _, target := range targets {
		got := read(t, target.Prompt)
		for _, needed := range []string{"~/yiz/reglas/", "~/yiz/skills/", "~/yiz/archivo", "`yiz-ai sync`", "local commit"} {
			if !strings.Contains(got, needed) {
				t.Errorf("%s does not mention %s", target.Prompt, needed)
			}
		}
	}
	if len(connect(t, home, targets...).Files) != 0 {
		t.Error("second run changed files")
	}
}

func TestConnectWithoutTheFolderDoesNothing(t *testing.T) {
	home := t.TempDir()
	target := claudeTarget(home)
	write(t, target.Prompt, "Texto\n")
	before := tree(t, home)
	connection := connect(t, home, target)
	if len(connection.Files) != 0 || len(connection.Problems) != 0 {
		t.Errorf("connection = %+v", connection)
	}
	sameTree(t, "home", before, tree(t, home))
}

func TestConnectKeepsTheConnectionWhenTheFolderDisappears(t *testing.T) {
	for _, missing := range []string{"yiz", "yiz/reglas", "yiz/skills"} {
		t.Run(missing, func(t *testing.T) {
			home := ownerHome(t)
			target := claudeTarget(home)
			connect(t, home, target)
			if err := os.RemoveAll(filepath.Join(home, missing)); err != nil {
				t.Fatal(err)
			}
			before := tree(t, home)
			connection := connect(t, home, target)
			sameTree(t, "home", before, tree(t, home))
			if !mentions(connection.Problems, "~/"+missing) {
				t.Errorf("problems = %v", connection.Problems)
			}
		})
	}
}

func TestConnectDropsWhatTheOwnerRemoved(t *testing.T) {
	home := ownerHome(t)
	target := claudeTarget(home)
	write(t, target.Prompt, "Texto\n")
	connect(t, home, target)
	for _, gone := range []string{"reglas/evidencia.md", "reglas/como-me-hablas.md", "skills/vault", "skills/_shared/entrega.md"} {
		if err := os.RemoveAll(filepath.Join(home, "yiz", gone)); err != nil {
			t.Fatal(err)
		}
	}
	connect(t, home, target)
	want := "<!-- yiz-ai:preferences -->\n" + ownerGuide + "\n<!-- /yiz-ai:preferences -->\n\nTexto\n"
	if got := read(t, target.Prompt); got != want {
		t.Errorf("prompt = %q", got)
	}
	if left := Links(home, target.Skills); len(left) != 0 {
		t.Errorf("links left: %v", left)
	}
}

func coreCopy(t *testing.T, dir string) {
	t.Helper()
	err := fs.WalkDir(assets.FS, "skills/"+coreSkill, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		write(t, filepath.Join(dir, filepath.FromSlash(strings.TrimPrefix(path, "skills/"+coreSkill+"/"))), assets.MustRead(path))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestConnectReplacesOnlyKnownCopies(t *testing.T) {
	home := ownerHome(t)
	target := claudeTarget(home)
	write(t, filepath.Join(home, "yiz", "skills", coreSkill, "SKILL.md"), "la mía")
	write(t, filepath.Join(home, "yiz", "skills", "editada", "SKILL.md"), "nueva")
	coreCopy(t, filepath.Join(target.Skills, coreSkill))
	write(t, filepath.Join(target.Skills, "vault", "SKILL.md"), "mi cuaderno")
	write(t, filepath.Join(target.Skills, "editada", "SKILL.md"), "con cambios")
	write(t, filepath.Join(target.Skills, "_shared", "entrega.md"), "otra entrega")
	elsewhere := filepath.Join(home, "otro")
	write(t, filepath.Join(home, "yiz", "skills", "ajena", "SKILL.md"), "mía")
	write(t, filepath.Join(elsewhere, "SKILL.md"), "de otro lado")
	if err := os.Symlink(elsewhere, filepath.Join(target.Skills, "ajena")); err != nil {
		t.Fatal(err)
	}

	connection := connect(t, home, target)

	for name, want := range map[string]string{coreSkill: "la mía", "vault": "mi cuaderno", "editada": "con cambios", "ajena": "de otro lado"} {
		if got := read(t, filepath.Join(target.Skills, name, "SKILL.md")); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	if got := read(t, filepath.Join(target.Skills, "_shared", "entrega.md")); got != "otra entrega" {
		t.Errorf("shared file = %q", got)
	}
	for _, name := range []string{"editada", "ajena", "entrega.md"} {
		if !mentions(connection.Problems, name) {
			t.Errorf("no problem about %s: %v", name, connection.Problems)
		}
	}
	if len(connection.Problems) != 3 {
		t.Errorf("problems = %v", connection.Problems)
	}
}

func TestCoreWinsInShared(t *testing.T) {
	home := ownerHome(t)
	target := claudeTarget(home)
	write(t, filepath.Join(home, "yiz", "skills", "_shared", "persistence-contract.md"), "el mío")
	connection := connect(t, home, target)
	if _, err := os.Lstat(filepath.Join(target.Skills, "_shared", "persistence-contract.md")); !os.IsNotExist(err) {
		t.Errorf("a core name must not be linked: %v", err)
	}
	if !mentions(connection.Problems, "persistence-contract.md") {
		t.Errorf("problems = %v", connection.Problems)
	}
}

func TestUndoRestoresEverything(t *testing.T) {
	home := ownerHome(t)
	target := claudeTarget(home)
	write(t, target.Prompt, "Texto\n")
	write(t, filepath.Join(home, "yiz", "skills", coreSkill, "SKILL.md"), "la mía")
	coreCopy(t, filepath.Join(target.Skills, coreSkill))
	before := tree(t, home)
	connection := connect(t, home, target)
	if err := connection.Undo(); err != nil {
		t.Fatal(err)
	}
	sameTree(t, "home", before, tree(t, home))
}

func TestCheckFindsProblems(t *testing.T) {
	home := ownerHome(t)
	target := claudeTarget(home)
	if problems := Check(home, []Target{target}); !mentions(problems, "evidencia.md") || !mentions(problems, "vault") {
		t.Errorf("unconnected parts: %v", problems)
	}
	connect(t, home, target)
	if err := Init(home); err != nil {
		t.Fatal(err)
	}
	if problems := Check(home, []Target{target}); len(problems) != 1 || !mentions(problems, "historial") {
		t.Errorf("only the unsaved changes should remain: %v", problems)
	}
	write(t, filepath.Join(home, "yiz", "reglas", "arroba.md"), "Lee @~/secreto.md\n\n`@~/codigo.md` y a@b.com\n\n```\n@./bloque.md\n```\n")
	write(t, filepath.Join(home, "yiz", "reglas", "con espacio.md"), "x")
	write(t, filepath.Join(home, "yiz", "skills", "vault", "SKILL.md"), "Lee ../_shared/no-existe.md, ../_shared/entrega.md y ../vault/SKILL.md")
	write(t, filepath.Join(home, "yiz", "skills", "vacia", "nota.txt"), "x")
	problems := connect(t, home, target).Problems
	problems = append(problems, Check(home, []Target{target})...)
	for _, want := range []string{"@~/secreto.md", "con espacio.md", "no-existe.md", "vacia"} {
		if !mentions(problems, want) {
			t.Errorf("no problem about %q: %v", want, problems)
		}
	}
	for _, unwanted := range []string{"codigo.md", "bloque.md", "b.com", "entrega.md"} {
		if mentions(problems, unwanted) {
			t.Errorf("false problem about %q: %v", unwanted, problems)
		}
	}
}

func TestInitNeverOverwrites(t *testing.T) {
	home := t.TempDir()
	write(t, filepath.Join(home, "yiz", "LEEME.md"), "el mío")
	for range 2 {
		if err := Init(home); err != nil {
			t.Fatal(err)
		}
	}
	if got := read(t, filepath.Join(home, "yiz", "LEEME.md")); got != "el mío" {
		t.Errorf("LEEME.md = %q", got)
	}
	for _, dir := range []string{"reglas", "skills", "archivo", ".git"} {
		if info, err := os.Stat(filepath.Join(home, "yiz", dir)); err != nil || !info.IsDir() {
			t.Errorf("%s: %v", dir, err)
		}
	}
}

func TestAnAliasTheOwnerMadeStays(t *testing.T) {
	home := t.TempDir()
	skill := filepath.Join(home, "yiz", "skills", "vault")
	dir := filepath.Join(home, ".claude", "skills")
	alias := filepath.Join(dir, "mi-alias")
	for _, err := range []error{
		os.MkdirAll(skill, 0o755), os.WriteFile(filepath.Join(skill, "SKILL.md"), []byte("x"), 0o644),
		os.MkdirAll(dir, 0o755), os.Symlink(skill, alias),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	if _, err := Connect(home, []Target{{Skills: dir}}); err != nil {
		t.Fatal(err)
	}
	if destination, err := os.Readlink(alias); err != nil || destination != skill {
		t.Errorf("alias = %q, %v", destination, err)
	}
	if links := Links(home, dir); len(links) != 1 || filepath.Base(links[0]) != "vault" {
		t.Errorf("links = %v", links)
	}
}
