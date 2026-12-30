package preferences

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var (
	codeText     = regexp.MustCompile("(?s)```.*?```|`[^`\n]*`")
	importedPath = regexp.MustCompile(`(?m)(?:^|\s)(@(?:(?:~|\.{0,2})/\S+|\S+\.md))`)
	siblingFile  = regexp.MustCompile(`(?:\.\./)+[\w./-]+\.md`)
)

// Check reports what is not connected and what would not work. It writes
// nothing.
func Check(home string, targets []Target) []Problem {
	changes, problems, err := plan(home, targets)
	if err != nil {
		return []Problem{{"No pude revisar tus preferencias: " + err.Error(), "Revisa los permisos de ~/yiz y repite el comando"}}
	}
	if ok, _ := isDir(Dir(home)); !ok {
		return problems
	}
	for _, change := range changes {
		problems = append(problems, Problem{change.what, syncFix})
	}
	problems = append(problems, checkRules(home)...)
	problems = append(problems, checkSkills(home, targets)...)
	return unique(append(problems, checkHistory(home)...))
}

func checkRules(home string) []Problem {
	var problems []Problem
	rules, _ := Rules(home)
	for _, rule := range rules {
		text, err := os.ReadFile(filepath.Join(Dir(home), rulesName, rule.Name))
		if err != nil {
			problems = append(problems, Problem{"No pude leer la regla «" + rule.Name + "»", "Revisa sus permisos"})
			continue
		}
		for _, match := range importedPath.FindAllStringSubmatch(codeText.ReplaceAllString(string(text), ""), -1) {
			problems = append(problems, Problem{"La regla «" + rule.Name + "» contiene " + match[1] + ", y Claude cargaría ese archivo", "Si no es lo que quieres, enciérralo entre acentos graves: `" + match[1] + "`"})
		}
	}
	return problems
}

func checkSkills(home string, targets []Target) []Problem {
	var problems []Problem
	skills, _, _ := Skills(home)
	for _, skill := range skills {
		text, err := os.ReadFile(filepath.Join(Dir(home), skillsName, skill.Name, "SKILL.md"))
		if err != nil {
			problems = append(problems, Problem{"No pude leer la skill «" + skill.Name + "»", "Revisa sus permisos"})
			continue
		}
		for _, name := range siblingFile.FindAllString(string(text), -1) {
			roots := []string{filepath.Join(Dir(home), skillsName)}
			for _, target := range targets {
				if target.Skills != "" {
					roots = append(roots, target.Skills)
				}
			}
			found := false
			for _, root := range roots {
				if _, err := os.Stat(filepath.Join(root, skill.Name, name)); err == nil {
					found = true
				}
			}
			if !found {
				problems = append(problems, Problem{"La skill «" + skill.Name + "» menciona un archivo que no existe: " + name, "Corrige la ruta o quita la mención en ~/yiz/skills/" + skill.Name + "/SKILL.md"})
			}
		}
	}
	return problems
}

func checkHistory(home string) []Problem {
	if _, err := os.Lstat(filepath.Join(Dir(home), ".git")); err != nil {
		return []Problem{{"~/yiz no tiene historial de cambios", "Ejecuta: yiz-ai preferencias iniciar"}}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, "git", "-C", Dir(home), "status", "--porcelain")
	command.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0")
	output, err := command.Output()
	if err != nil {
		return []Problem{{"No pude leer el historial de ~/yiz", "Ejecuta: git -C ~/yiz status"}}
	}
	if count := len(strings.Split(strings.TrimSpace(string(output)), "\n")); len(bytes.TrimSpace(output)) > 0 {
		return []Problem{{fmt.Sprintf("Hay cambios sin guardar en el historial de ~/yiz: %d", count), "Revísalos con git -C ~/yiz status y guárdalos con un commit"}}
	}
	return nil
}

const readme = `# Mis preferencias

Esta carpeta es tuya. yiz-ai la conecta a tus programas de IA y nunca la modifica.

Pídele a tu asistente que agregue, cambie o quite una regla o una skill para todos tus proyectos: la guarda aquí.

- ` + "`reglas/`" + `: un archivo .md por regla.
- ` + "`skills/`" + `: una carpeta por skill, con su SKILL.md. Los textos que comparten van en ` + "`skills/_shared/`" + `.
- ` + "`archivo/`" + `: lo que ya no usas. Nunca se carga.

En Claude Code, lo que edites vale desde la siguiente sesión. Si agregas, renombras o quitas algo, ejecuta ` + "`yiz-ai sync`" + `.

Guarda tus cambios con git. Para revisar la conexión: ` + "`yiz-ai preferencias`" + `.
`

// Init creates the owner's folder and its history. What exists stays as is.
func Init(home string) error {
	git, err := exec.LookPath("git")
	if err != nil {
		return errors.New("falta git, que guarda el historial de tus preferencias. Instálalo y repite: yiz-ai preferencias iniciar")
	}
	for _, name := range []string{rulesName, skillsName, "archivo"} {
		if err := os.MkdirAll(filepath.Join(Dir(home), name), 0o755); err != nil {
			return err
		}
	}
	file, err := os.OpenFile(filepath.Join(Dir(home), "LEEME.md"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err == nil {
		_, err = file.WriteString(readme)
		err = errors.Join(err, file.Close())
	}
	if err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	if _, err := os.Lstat(filepath.Join(Dir(home), ".git")); err == nil {
		return nil
	}
	if output, err := exec.Command(git, "init", "--quiet", "--initial-branch=main", Dir(home)).CombinedOutput(); err != nil {
		return fmt.Errorf("no pude crear el historial de ~/yiz: %s", strings.TrimSpace(string(output)))
	}
	return nil
}
