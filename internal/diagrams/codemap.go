package diagrams

import (
	"cmp"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"path"
	"slices"
	"strings"
)

// CodeFacts is what yiz-brain reads from the index of CodeGraph. Positions
// point into Files.
type CodeFacts struct {
	Files []struct {
		Path     string `json:"path"`
		Language string `json:"language"`
		Lines    int    `json:"lines"`
	} `json:"files"`
	Functions []struct {
		File  int    `json:"file"`
		Name  string `json:"name"`
		Line  int    `json:"line"`
		Lines int    `json:"lines"`
	} `json:"functions"`
	Links    [][2]int `json:"links"`
	Packages []struct {
		File   int    `json:"file"`
		Folder string `json:"folder"`
	} `json:"packages"`
	Tests   int `json:"tests"`
	Guessed int `json:"guessed"`
}

// maxParts is how many parts of a project still read well around the circle.
const maxParts = 60

// codePage is what the page draws. Its lists are short arrays because a big
// project has thousands of them.
type codePage struct {
	Project   string   `json:"project"`
	Parts     []part   `json:"parts"`
	Files     [][3]any `json:"files"`     // path, part, lines
	Functions [][4]any `json:"functions"` // file, name, line, lines
	Links     [][2]int `json:"links"`     // file, file it uses
	Imports   [][2]int `json:"imports"`   // file, part it uses without a known file
	Circles   []circle `json:"circles"`
	Tests     int      `json:"tests"`
	Guessed   int      `json:"guessed"`
}

type part struct {
	Path string `json:"path"`
	Name string `json:"name"`
	Rest bool   `json:"rest,omitempty"` // what did not fit apart
}

// circle is a group of folders or files that end up using themselves.
type circle struct {
	Names []string `json:"names"`
	Files []int    `json:"files"`
}

//go:embed codemap/page.html
var codePageHTML string

//go:embed codemap/page.js
var codePageJS string

//go:embed codemap/page.css
var codePageCSS string

// ErrNoCode means that the index has no code to draw.
var ErrNoCode = errors.New("el índice no tiene código que dibujar")

// CodeMap makes the page of a project: one file, without network.
func CodeMap(project string, facts CodeFacts) ([]byte, error) {
	if len(facts.Files) == 0 {
		return nil, ErrNoCode
	}
	data, err := json.Marshal(newCodePage(project, facts))
	if err != nil {
		return nil, err
	}
	font, err := codeFont()
	if err != nil {
		return nil, err
	}
	// json.Marshal escapes <, so the data cannot close its script.
	page := strings.NewReplacer("{{project}}", html.EscapeString(project), "{{css}}", font+codePageCSS, "{{data}}", string(data), "{{js}}", codePageJS).Replace(codePageHTML)
	return []byte(page), nil
}

// codeFont takes the letter and the logo that the other pages carry.
func codeFont() (string, error) {
	raw, err := files.ReadFile("engine/assets/template.html")
	if err != nil {
		return "", err
	}
	text := ""
	for _, start := range []string{"@font-face", ".yiz-mark{"} {
		from := strings.LastIndex(string(raw), start)
		if from < 0 {
			return "", fmt.Errorf("la plantilla de los diagramas no trae %s", start)
		}
		rule, _, _ := strings.Cut(string(raw[from:]), "}")
		text += rule + "}\n"
	}
	return text, nil
}

func newCodePage(project string, facts CodeFacts) codePage {
	paths, lines := make([]string, len(facts.Files)), make([]int, len(facts.Files))
	for i, file := range facts.Files {
		paths[i], lines[i] = file.Path, file.Lines
	}
	parts, of := splitParts(paths, lines, maxParts)
	page := codePage{Project: project, Parts: parts, Files: make([][3]any, len(paths)), Functions: make([][4]any, len(facts.Functions)),
		Links: facts.Links, Imports: [][2]int{}, Circles: circles(facts), Tests: facts.Tests, Guessed: facts.Guessed}
	inFolder := map[string]int{}
	for i, name := range paths {
		page.Files[i] = [3]any{name, of[i], lines[i]}
		inFolder[path.Dir(name)] = of[i]
	}
	for i, f := range facts.Functions {
		page.Functions[i] = [4]any{f.File, f.Name, f.Line, f.Lines}
	}
	for _, use := range facts.Packages {
		if target, ok := inFolder[use.Folder]; ok && target != of[use.File] {
			page.Imports = append(page.Imports, [2]int{use.File, target})
		}
	}
	return page
}

// splitParts divides a project by its folders. It opens the biggest folder
// again and again while the parts still fit; the last one that does not fit
// keeps its biggest folders apart and the rest together.
func splitParts(paths []string, lines []int, limit int) ([]part, []int) {
	type group struct {
		folder string
		files  []int
		lines  int
		closed bool // it has no folders inside, or it is a rest
		rest   bool
	}
	add := func(g *group, i int) { g.files, g.lines = append(g.files, i), g.lines+lines[i] }
	open := func(g *group) []*group {
		inside := map[string]*group{}
		for _, i := range g.files {
			below := strings.TrimPrefix(paths[i], g.folder)
			folder, closed := g.folder, true
			if name, _, ok := strings.Cut(below, "/"); ok {
				folder, closed = g.folder+name+"/", false
			}
			if inside[folder] == nil {
				inside[folder] = &group{folder: folder, closed: closed}
			}
			add(inside[folder], i)
		}
		list := make([]*group, 0, len(inside))
		for _, one := range inside {
			list = append(list, one)
		}
		slices.SortFunc(list, func(a, b *group) int { return cmp.Or(b.lines-a.lines, strings.Compare(a.folder, b.folder)) })
		return list
	}
	whole := &group{}
	for i := range paths {
		add(whole, i)
	}
	groups := []*group{whole}
	for {
		biggest := -1
		for i, g := range groups {
			if !g.closed && (biggest < 0 || g.lines > groups[biggest].lines) {
				biggest = i
			}
		}
		if biggest < 0 || len(groups) >= limit {
			break
		}
		list := open(groups[biggest])
		if room := limit - len(groups) + 1; len(list) > room {
			rest := &group{folder: groups[biggest].folder, closed: true, rest: true}
			for _, one := range list[room-1:] {
				for _, i := range one.files {
					add(rest, i)
				}
			}
			list = append(list[:room-1:room-1], rest)
		}
		groups = slices.Replace(groups, biggest, biggest+1, list...)
	}
	slices.SortFunc(groups, func(a, b *group) int {
		return cmp.Or(strings.Compare(a.folder, b.folder), len(a.files)-len(b.files))
	})
	parts, of := make([]part, len(groups)), make([]int, len(paths))
	for i, g := range groups {
		parts[i] = part{Path: strings.TrimSuffix(g.folder, "/"), Rest: g.rest}
		for _, file := range g.files {
			of[file] = i
		}
	}
	nameParts(parts)
	return parts, of
}

// nameParts gives each part the shortest end of its path that no other folder has.
func nameParts(parts []part) {
	folders := map[string]bool{}
	for _, one := range parts {
		for folder := one.Path; folder != "" && folder != "."; folder = path.Dir(folder) {
			folders[folder] = true
		}
	}
	for i := range parts {
		steps := strings.Split(parts[i].Path, "/")
		for n := len(steps); n > 0; n-- {
			name := strings.Join(steps[len(steps)-n:], "/")
			same := 0
			for folder := range folders {
				if folder == name || strings.HasSuffix(folder, "/"+name) {
					same++
				}
			}
			if same > 1 && n < len(steps) {
				break
			}
			parts[i].Name = name
		}
		switch {
		case parts[i].Rest && parts[i].Path == "":
			parts[i].Name = "lo demás"
		case parts[i].Rest:
			parts[i].Name = "resto de " + parts[i].Name
		case parts[i].Path == "":
			parts[i].Name = "raíz"
		}
	}
}

// circles finds what uses itself through others. The files of one Go or Java
// folder see each other by design, so there the folder counts, not the file.
func circles(facts CodeFacts) []circle {
	names, node, at := []string{}, make([]int, len(facts.Files)), map[string]int{}
	inside := [][]int{}
	byFolder := []string{"go", "java", "kotlin", "csharp", "scala"}
	place := func(name string) int {
		if _, ok := at[name]; !ok {
			at[name] = len(names)
			names, inside = append(names, name), append(inside, nil)
		}
		return at[name]
	}
	for i, file := range facts.Files {
		name := file.Path
		if slices.Contains(byFolder, file.Language) {
			name = path.Dir(file.Path)
		}
		node[i] = place(name)
		inside[node[i]] = append(inside[node[i]], i)
	}
	uses := make([]map[int]bool, len(names))
	link := func(a, b int) {
		if a != b {
			if uses[a] == nil {
				uses[a] = map[int]bool{}
			}
			uses[a][b] = true
		}
	}
	for _, pair := range facts.Links {
		link(node[pair[0]], node[pair[1]])
	}
	for _, use := range facts.Packages {
		if target, ok := at[use.Folder]; ok {
			link(node[use.File], target)
		}
	}
	found := []circle{}
	for _, group := range together(uses) {
		one := circle{}
		for _, n := range group {
			one.Names = append(one.Names, names[n])
			one.Files = append(one.Files, inside[n]...)
		}
		slices.Sort(one.Names)
		slices.Sort(one.Files)
		found = append(found, one)
	}
	slices.SortFunc(found, func(a, b circle) int {
		return cmp.Or(len(b.Names)-len(a.Names), strings.Compare(a.Names[0], b.Names[0]))
	})
	return found
}

// together groups the points that reach each other (Tarjan). It keeps its own
// stack, so a long chain of files does not depend on the depth of the calls.
func together(uses []map[int]bool) [][]int {
	order, low, on := make([]int, len(uses)), make([]int, len(uses)), make([]bool, len(uses))
	next := make([][]int, len(uses))
	for i, to := range uses {
		for target := range to {
			next[i] = append(next[i], target)
		}
	}
	var stack, path []int
	var found [][]int
	count := 0
	enter := func(v int) {
		count++
		order[v], low[v], on[v] = count, count, true
		stack, path = append(stack, v), append(path, v)
	}
	for start := range uses {
		if order[start] != 0 {
			continue
		}
		enter(start)
		for len(path) > 0 {
			v := path[len(path)-1]
			if len(next[v]) > 0 {
				w := next[v][0]
				next[v] = next[v][1:]
				if order[w] == 0 {
					enter(w)
				} else if on[w] {
					low[v] = min(low[v], order[w])
				}
				continue
			}
			path = path[:len(path)-1]
			if len(path) > 0 {
				low[path[len(path)-1]] = min(low[path[len(path)-1]], low[v])
			}
			if low[v] != order[v] {
				continue
			}
			from := slices.Index(stack, v)
			if group := slices.Clone(stack[from:]); len(group) > 1 {
				found = append(found, group)
			}
			for _, w := range stack[from:] {
				on[w] = false
			}
			stack = stack[:from]
		}
	}
	return found
}

// ReadCodeFacts checks what yiz-brain answered before anything uses it.
func ReadCodeFacts(raw []byte) (CodeFacts, error) {
	var facts CodeFacts
	if err := json.Unmarshal(raw, &facts); err != nil {
		return facts, fmt.Errorf("yiz-brain respondió algo que no entiendo: %w", err)
	}
	valid := func(i int) bool { return i >= 0 && i < len(facts.Files) }
	for _, f := range facts.Functions {
		if !valid(f.File) {
			return facts, errors.New("yiz-brain respondió una función sin archivo")
		}
	}
	for _, l := range facts.Links {
		if !valid(l[0]) || !valid(l[1]) {
			return facts, errors.New("yiz-brain respondió una conexión sin archivo")
		}
	}
	for _, p := range facts.Packages {
		if !valid(p.File) {
			return facts, errors.New("yiz-brain respondió una carpeta sin archivo")
		}
	}
	return facts, nil
}
