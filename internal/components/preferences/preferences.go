// Package preferences connects the rules and skills the owner keeps in ~/yiz
// to each program. It reads that folder and never writes in it; only Init
// creates it.
package preferences

import (
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/PeterRDev3l0per/yiz-ai/internal/agents"
	"github.com/PeterRDev3l0per/yiz-ai/internal/assets"
	"github.com/PeterRDev3l0per/yiz-ai/internal/components/filemerge"
	"github.com/PeterRDev3l0per/yiz-ai/internal/dirlink"
	"github.com/PeterRDev3l0per/yiz-ai/internal/model"
)

// SectionID marks the managed section that carries the owner's rules.
const SectionID = "preferences"

const (
	rulesName  = "reglas"
	skillsName = "skills"
	sharedName = "_shared"
	openMarker = "<!-- yiz-ai:" + SectionID + " -->"
	syncFix    = "Ejecuta: yiz-ai sync"
)

//go:embed guide.md
var guideFile string

// ownerGuide tells any assistant where the rules live and how to change them.
var ownerGuide = strings.TrimSpace(guideFile)

// Dir is the owner's folder.
func Dir(home string) string { return filepath.Join(home, "yiz") }

// Target is where one program reads its instructions and skills.
type Target struct {
	Prompt string
	Skills string
	// Imports is true when the program loads "@path" lines by itself.
	Imports bool
	// saved is the rules section Remember found.
	saved string
}

// Remember keeps the rules section each target has now. Some writers replace
// the whole instructions file; with the owner's folder missing, this is the
// only copy left to put back.
func Remember(targets []Target) error {
	for i, target := range targets {
		prompt, err := readOptional(target.Prompt)
		if err != nil {
			return err
		}
		if _, rest, found := strings.Cut(prompt, openMarker+"\n"); found {
			targets[i].saved, _, _ = strings.Cut(rest, "\n<!-- /yiz-ai:"+SectionID+" -->")
		}
	}
	return nil
}

// keep puts the remembered section back when another writer dropped it.
func (t Target) keep(current string) []change {
	if t.saved == "" || strings.Contains(current, openMarker) {
		return nil
	}
	text := place(current, t.saved, t.Imports)
	return []change{{t.Prompt, "Faltan tus reglas en " + t.Prompt, func(c *Connection) error { return c.write(t.Prompt, text) }}}
}

// Targets returns the global paths of each program.
func Targets(home string, adapters []agents.Adapter) []Target {
	var targets []Target
	for _, adapter := range adapters {
		target := Target{Imports: adapter.Agent() == model.AgentClaudeCode}
		if adapter.SupportsSystemPrompt() {
			target.Prompt = adapter.SystemPromptFile(home)
		}
		if adapter.SupportsSkills() {
			target.Skills = adapter.SkillsDir(home)
		}
		targets = append(targets, target)
	}
	return targets
}

// Problem says what is wrong and how to correct it.
type Problem struct{ What, Fix string }

func (p Problem) String() string { return p.What + ". " + p.Fix }

// Rule is one file of the rules folder.
type Rule struct {
	Name string
	Size int64
}

// Skill is one folder of the skills folder.
type Skill struct {
	Name string
	// Core is true when yiz-ai ships a skill with the same name.
	Core bool
}

type change struct {
	path string
	what string
	do   func(*Connection) error
}

type content struct {
	data []byte
	mode fs.FileMode
}

// Connection is what Connect did. Undo reverts it.
type Connection struct {
	Files    []string
	Problems []Problem
	undo     []func() error
}

// Undo reverts every change, last one first.
func (c *Connection) Undo() error {
	var failures []error
	for _, step := range slices.Backward(c.undo) {
		failures = append(failures, step())
	}
	c.undo = nil
	return errors.Join(failures...)
}

// Connect makes every target match the owner's folder. On error it reverts
// what it had done.
func Connect(home string, targets []Target) (*Connection, error) {
	changes, problems, err := plan(home, targets)
	if err != nil {
		return nil, err
	}
	connection := &Connection{Problems: problems}
	for _, change := range changes {
		if err := change.do(connection); err != nil {
			return nil, errors.Join(fmt.Errorf("connect %q: %w", change.path, err), connection.Undo())
		}
		connection.Files = append(connection.Files, change.path)
	}
	return connection, nil
}

func plan(home string, targets []Target) ([]change, []Problem, error) {
	var changes []change
	var problems []Problem
	folder, err := isDir(Dir(home))
	if err != nil {
		return nil, nil, err
	}
	guard, err := NewGuard(home)
	if err != nil {
		return nil, nil, err
	}
	for _, target := range targets {
		if i := slices.IndexFunc(target.Paths(), func(path string) bool { return path != "" && guard.Blocks(path) }); i >= 0 {
			problems = append(problems, guard.problem(target.Paths()[i]))
			continue
		}
		if !folder {
			prompt, err := readOptional(target.Prompt)
			if err != nil {
				return nil, nil, err
			}
			changes = append(changes, target.keep(prompt)...)
			if target.saved != "" || strings.Contains(prompt, openMarker) || target.Skills != "" && len(Links(home, target.Skills)) > 0 {
				problems = append(problems, missing("~/yiz"))
			}
			continue
		}
		for _, part := range []func(string, Target) ([]change, []Problem, error){planRules, planSkills} {
			more, found, err := part(home, target)
			if err != nil {
				return nil, nil, err
			}
			changes = append(changes, more...)
			problems = append(problems, found...)
		}
	}
	return changes, unique(problems), nil
}

func missing(folder string) Problem {
	return Problem{
		"No encuentro " + folder + ", la carpeta de tus preferencias; dejé la conexión como estaba",
		"Recupérala de tu respaldo y ejecuta: yiz-ai sync. Si ya no la quieres, créala vacía",
	}
}

// Rules lists the rule files in alphabetical order.
func Rules(home string) ([]Rule, error) {
	entries, err := os.ReadDir(filepath.Join(Dir(home), rulesName))
	if err != nil {
		return nil, err
	}
	var rules []Rule
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".") || filepath.Ext(entry.Name()) != ".md" {
			continue
		}
		info, err := os.Stat(filepath.Join(Dir(home), rulesName, entry.Name()))
		if err != nil {
			return nil, err
		}
		if info.Mode().IsRegular() {
			rules = append(rules, Rule{entry.Name(), info.Size()})
		}
	}
	return rules, nil
}

func planRules(home string, target Target) ([]change, []Problem, error) {
	if target.Prompt == "" {
		return nil, nil, nil
	}
	current, err := readOptional(target.Prompt)
	if err != nil {
		return nil, nil, err
	}
	rules, err := Rules(home)
	if errors.Is(err, fs.ErrNotExist) {
		if target.saved != "" || strings.Contains(current, openMarker) {
			return target.keep(current), []Problem{missing("~/yiz/" + rulesName)}, nil
		}
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}

	var problems []Problem
	var parts, names []string
	for _, rule := range rules {
		if target.Imports {
			if strings.ContainsAny(rule.Name, " \t") {
				problems = append(problems, Problem{"La regla «" + rule.Name + "» tiene espacios en el nombre y no se puede conectar", "Renómbrala con guiones y ejecuta: yiz-ai sync"})
				continue
			}
			parts = append(parts, "@~/yiz/"+rulesName+"/"+rule.Name)
			names = append(names, rule.Name)
			continue
		}
		text, err := os.ReadFile(filepath.Join(Dir(home), rulesName, rule.Name))
		if err != nil {
			return nil, nil, err
		}
		if strings.Contains(string(text), "<!-- yiz-ai:") || strings.Contains(string(text), "<!-- /yiz-ai:") {
			problems = append(problems, Problem{"La regla «" + rule.Name + "» contiene una marca de yiz-ai y no se puede conectar", "Quita de ella los textos «<!-- yiz-ai:... -->» y ejecuta: yiz-ai sync"})
			continue
		}
		parts = append(parts, strings.TrimSpace(string(text)))
		names = append(names, rule.Name)
	}
	separator := "\n\n"
	if target.Imports {
		separator = "\n"
	}
	body := strings.TrimSpace(strings.Join(parts, separator) + "\n\n" + ownerGuide)
	wanted := place(current, body, target.Imports)
	if wanted == current {
		return nil, problems, nil
	}
	what := "Estas reglas cambiaron y falta conectarlas: " + strings.Join(names, ", ")
	if len(names) == 0 {
		what = "La conexión con ~/yiz/reglas no está al día"
	}
	return []change{{target.Prompt, what, func(c *Connection) error { return c.write(target.Prompt, wanted) }}}, problems, nil
}

// place writes the section first for programs with imports, so the owner's
// rules lead. The others may rewrite the text before the first section, so
// there it goes where it already was or at the end.
func place(current, body string, first bool) string {
	if !first {
		if body == "" {
			return Remove(current)
		}
		return filemerge.InjectMarkdownSection(current, SectionID, body)
	}
	rest := Remove(current)
	if body == "" {
		return rest
	}
	section := filemerge.InjectMarkdownSection("", SectionID, body)
	if rest == "" {
		return section
	}
	return section + "\n" + rest
}

// Remove takes the rules section out of an instructions file.
func Remove(current string) string {
	if !strings.Contains(current, SectionID+" -->") {
		return current
	}
	rest := filemerge.InjectMarkdownSection(current, SectionID, "")
	if strings.HasPrefix(current, openMarker) {
		rest = strings.TrimLeft(rest, "\n")
	}
	return rest
}

// Skills lists the owner's skills in alphabetical order.
func Skills(home string) ([]Skill, []Problem, error) {
	entries, err := os.ReadDir(filepath.Join(Dir(home), skillsName))
	if err != nil {
		return nil, nil, err
	}
	var skills []Skill
	var problems []Problem
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".") || name == sharedName {
			continue
		}
		dir := filepath.Join(Dir(home), skillsName, name)
		if ok, err := isDir(dir); err != nil {
			return nil, nil, err
		} else if !ok {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, "SKILL.md")); err != nil {
			problems = append(problems, Problem{"La skill «" + name + "» no tiene SKILL.md y no se puede conectar", "Agrega ~/yiz/skills/" + name + "/SKILL.md o quita la carpeta"})
			continue
		}
		skills = append(skills, Skill{name, coreFiles(name) != nil})
	}
	return skills, problems, nil
}

func planSkills(home string, target Target) ([]change, []Problem, error) {
	if target.Skills == "" {
		return nil, nil, nil
	}
	skills, problems, err := Skills(home)
	if errors.Is(err, fs.ErrNotExist) {
		if len(Links(home, target.Skills)) > 0 {
			return nil, []Problem{missing("~/yiz/" + skillsName)}, nil
		}
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}

	var changes []change
	wanted := map[string]bool{}
	link := func(name string, core map[string]content) error {
		source := filepath.Join(Dir(home), skillsName, name)
		path := filepath.Join(target.Skills, name)
		wanted[path] = true
		what := "La skill «" + name + "» no está conectada"
		info, err := os.Lstat(path)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			changes = append(changes, change{path, what, func(c *Connection) error { return c.link(source, path) }})
			return nil
		case err != nil:
			return err
		case dirlink.Is(path):
			destination, err := os.Readlink(path)
			if err != nil {
				return err
			}
			if destination != source {
				problems = append(problems, Problem{"«" + name + "» ya es un enlace a otro lugar: " + destination, "Quita " + path + " si quieres usar la tuya y ejecuta: yiz-ai sync"})
			}
			return nil
		}
		// Only bytes that exist somewhere else may be replaced.
		there, err := snapshot(path)
		if err != nil {
			return err
		}
		mine, err := snapshot(source)
		if err != nil {
			return err
		}
		if there == nil || !(sameFiles(there, mine) || sameFiles(there, core)) {
			problems = append(problems, Problem{"Ya existe otra versión de «" + name + "» en " + path + " y no la toqué", "Pasa a ~/yiz/skills lo que quieras conservar, quita esa copia y ejecuta: yiz-ai sync"})
			return nil
		}
		changes = append(changes, change{path, what, func(c *Connection) error {
			if err := c.remove(path, there, info); err != nil {
				return err
			}
			return c.link(source, path)
		}})
		return nil
	}

	for _, skill := range skills {
		if err := link(skill.Name, coreFiles(skill.Name)); err != nil {
			return nil, nil, err
		}
	}
	shared, err := os.ReadDir(filepath.Join(Dir(home), skillsName, sharedName))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, nil, err
	}
	coreShared, err := assets.SharedSkillFileNames()
	if err != nil {
		return nil, nil, err
	}
	for _, entry := range shared {
		if strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		if slices.Contains(coreShared, entry.Name()) {
			problems = append(problems, Problem{"«_shared/" + entry.Name() + "» se llama igual que un archivo de yiz-ai y no se conectó", "Cámbiale el nombre en ~/yiz/skills/_shared y en las skills que lo mencionan"})
			continue
		}
		if err := link(filepath.Join(sharedName, entry.Name()), nil); err != nil {
			return nil, nil, err
		}
	}

	for _, path := range Links(home, target.Skills) {
		if !wanted[path] {
			destination, err := os.Readlink(path)
			if err != nil {
				return nil, nil, err
			}
			changes = append(changes, change{path, "Queda un enlace a una skill que ya no existe: " + filepath.Base(path), func(c *Connection) error {
				if err := os.Remove(path); err != nil {
					return err
				}
				c.undo = append(c.undo, func() error { return dirlink.Make(destination, path) })
				return nil
			}})
		}
	}
	return changes, problems, nil
}

// Links lists the links in a skills folder that Connect makes: same name, and
// into the owner's folder. An alias the owner made by hand is not one of them.
func Links(home, skillsDir string) []string {
	var links []string
	for _, part := range []string{"", sharedName} {
		dir := filepath.Join(skillsDir, part)
		entries, _ := os.ReadDir(dir)
		for _, entry := range entries {
			path := filepath.Join(dir, entry.Name())
			if destination, err := os.Readlink(path); err == nil && destination == filepath.Join(Dir(home), skillsName, part, entry.Name()) {
				links = append(links, path)
			}
		}
	}
	return links
}

func (c *Connection) write(path, text string) error {
	old, err := os.ReadFile(path)
	existed := err == nil
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := c.makeDir(filepath.Dir(path)); err != nil {
		return err
	}
	if _, err := filemerge.WriteFileAtomic(path, []byte(text), 0o644); err != nil {
		return err
	}
	c.undo = append(c.undo, func() error {
		if !existed {
			return os.Remove(path)
		}
		_, err := filemerge.WriteFileAtomic(path, old, 0o644)
		return err
	})
	return nil
}

func (c *Connection) link(source, path string) error {
	if err := c.makeDir(filepath.Dir(path)); err != nil {
		return err
	}
	if err := dirlink.Make(source, path); err != nil {
		return err
	}
	c.undo = append(c.undo, func() error { return os.Remove(path) })
	return nil
}

func (c *Connection) makeDir(dir string) error {
	var created []string
	for at := dir; ; at = filepath.Dir(at) {
		if _, err := os.Stat(at); err == nil || at == filepath.Dir(at) {
			break
		}
		created = append(created, at)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	c.undo = append(c.undo, func() error {
		for _, dir := range created {
			_ = os.Remove(dir) // Only while empty.
		}
		return nil
	})
	return nil
}

func (c *Connection) remove(path string, files map[string]content, info fs.FileInfo) error {
	c.undo = append(c.undo, func() error {
		for name, file := range files {
			at := filepath.Join(path, name)
			if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(at, file.data, file.mode); err != nil {
				return err
			}
		}
		return os.Chmod(path, info.Mode().Perm())
	})
	return os.RemoveAll(path)
}

// snapshot reads a file or a folder. It returns nil when something in it is
// not a plain file, because that cannot be compared or put back.
func snapshot(root string) (map[string]content, error) {
	resolved, err := dirlink.Resolve(root)
	if err != nil {
		return nil, err
	}
	files := map[string]content{}
	plain := true
	err = filepath.WalkDir(resolved, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			plain = false
			return filepath.SkipAll
		}
		name, err := filepath.Rel(resolved, path)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		files[name] = content{data, info.Mode().Perm()}
		return err
	})
	if err != nil || !plain {
		return nil, err
	}
	return files, nil
}

func sameFiles(a, b map[string]content) bool {
	return b != nil && maps.EqualFunc(a, b, func(x, y content) bool { return string(x.data) == string(y.data) })
}

// IsCoreCopy reports whether a folder is a skill exactly as yiz-ai ships it.
func IsCoreCopy(name, path string) bool {
	core := coreFiles(name)
	if core == nil {
		return false
	}
	files, err := snapshot(path)
	return err == nil && sameFiles(core, files)
}

// coreFiles returns the files of a skill yiz-ai ships, or nil.
func coreFiles(name string) map[string]content {
	root := skillsName + "/" + name
	var files map[string]content
	_ = fs.WalkDir(assets.FS, root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		if files == nil {
			files = map[string]content{}
		}
		files[filepath.FromSlash(strings.TrimPrefix(path, root+"/"))] = content{data: []byte(assets.MustRead(path))}
		return nil
	})
	return files
}

func isDir(path string) (bool, error) {
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil && info.IsDir(), err
}

func readOptional(path string) (string, error) {
	if path == "" {
		return "", nil
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	return string(data), err
}

func unique(problems []Problem) []Problem {
	var result []Problem
	for _, problem := range problems {
		if !slices.Contains(result, problem) {
			result = append(result, problem)
		}
	}
	return result
}
