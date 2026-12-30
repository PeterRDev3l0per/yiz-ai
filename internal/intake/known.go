package intake

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"
)

// opinionLimit is a variable only for tests.
var opinionLimit = 45 * time.Second

var (
	pinnedLine  = regexp.MustCompile(`^\s*([A-Za-z0-9][A-Za-z0-9._-]*)(?:\[[^\]]*\])?\s*==\s*([\w.+!-]+)`)
	looseLine   = regexp.MustCompile(`^\s*[A-Za-z0-9]`)
	goRequire   = regexp.MustCompile(`(?m)^\s*(?:require\s+)?([a-z0-9][\w.-]*\.[\w./~-]+)\s+v([\w.+-]+)`)
	unreadLocks = []string{"pnpm-lock.yaml", "yarn.lock", "bun.lock", "bun.lockb", "uv.lock", "poetry.lock", "Pipfile.lock", "Cargo.lock", "Gemfile.lock", "composer.lock"}
)

// dependencies lists the exact versions a folder declares. The second result
// names the lists it cannot read.
func dependencies(root string) (found []Package, unread []string) {
	declares := false
	_ = filepath.WalkDir(root, func(file string, entry fs.DirEntry, err error) error {
		if err != nil {
			return nil // Scan already reported it.
		}
		name := entry.Name()
		if entry.IsDir() {
			if name == ".git" || name == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		switch {
		case !entry.Type().IsRegular():
		case name == "package-lock.json" || name == "npm-shrinkwrap.json":
			packages, ok := npmLock(file)
			if found = append(found, packages...); !ok {
				unread = append(unread, "las dependencias de "+name)
			}
			declares = true
		case strings.HasPrefix(name, "requirements") && strings.HasSuffix(name, ".txt"):
			data, _ := readFile(file)
			for _, line := range strings.Split(string(decode(data)), "\n") {
				if m := pinnedLine.FindStringSubmatch(line); m != nil {
					found = append(found, Package{"PyPI", m[1], m[2]})
				} else if looseLine.MatchString(line) {
					unread = append(unread, "las dependencias sin versión exacta de requirements.txt")
				}
			}
		case name == "pyproject.toml":
			if data, _ := readFile(file); bytes.Contains(data, []byte("dependencies")) {
				unread = append(unread, "las dependencias de pyproject.toml")
			}
		case name == "go.mod":
			data, _ := readFile(file)
			for _, m := range goRequire.FindAllStringSubmatch(string(data), -1) {
				found = append(found, Package{"Go", m[1], m[2]})
			}
		case slices.Contains(unreadLocks, name):
			unread = append(unread, "las dependencias de "+name)
			declares = true
		}
		return nil
	})
	var manifest struct{ Dependencies map[string]string }
	if data, ok := readFile(filepath.Join(root, "package.json")); ok && !declares && json.Unmarshal(decode(data), &manifest) == nil && len(manifest.Dependencies) > 0 {
		unread = append(unread, fmt.Sprintf("las dependencias que instala (%d), porque no dice sus versiones exactas", len(manifest.Dependencies)))
	}
	slices.Sort(unread)
	return found, slices.Compact(unread)
}

type oldLock struct {
	Version      string
	Dev          bool
	Dependencies map[string]oldLock
}

func (l oldLock) packages(found []Package) []Package {
	for name, item := range l.Dependencies {
		if !item.Dev && versionText.MatchString(item.Version) {
			found = append(found, Package{"npm", name, item.Version})
		}
		found = item.packages(found)
	}
	return found
}

// npmLock is false for a list that it does not understand.
func npmLock(file string) ([]Package, bool) {
	var lock struct {
		oldLock
		Packages map[string]struct {
			Name, Version string
			Dev, Link     bool
		}
	}
	data, ok := readFile(file)
	if !ok || json.Unmarshal(decode(data), &lock) != nil {
		return nil, false
	}
	if lock.Packages == nil {
		return lock.packages(nil), true
	}
	var found []Package
	for key, item := range lock.Packages {
		at := strings.LastIndex(key, "node_modules/")
		if at < 0 || item.Dev || item.Link || item.Version == "" {
			continue // The project itself, or what only its author uses.
		}
		name := key[at+len("node_modules/"):]
		if item.Name != "" {
			name = item.Name
		}
		found = append(found, Package{"npm", name, item.Version})
	}
	return found, true
}

const whatReported = "Es, o usa, un paquete reportado como malicioso"

// Reported is true when others already found that it is malicious.
func (r Report) Reported() bool {
	return slices.ContainsFunc(r.Findings, func(f Finding) bool { return f.What == whatReported })
}

// known asks osv.dev, the public list of flaws, about each package.
func known(ctx context.Context, packages []Package, report *Report) {
	slices.SortFunc(packages, func(a, b Package) int {
		return strings.Compare(a.Ecosystem+a.Name+"@"+a.Version, b.Ecosystem+b.Name+"@"+b.Version)
	})
	packages = slices.Compact(packages)
	type query struct {
		Package struct {
			Name      string `json:"name"`
			Ecosystem string `json:"ecosystem"`
		} `json:"package"`
		Version string `json:"version"`
	}
	for chunk := range slices.Chunk(packages, 1000) {
		queries := make([]query, len(chunk))
		for i, item := range chunk {
			queries[i].Package.Name, queries[i].Package.Ecosystem, queries[i].Version = item.Name, item.Ecosystem, item.Version
		}
		body, err := json.Marshal(map[string]any{"queries": queries})
		if err != nil {
			report.unread("las fallas conocidas")
			return
		}
		request, err := http.NewRequestWithContext(ctx, http.MethodPost, osvAddress, bytes.NewReader(body))
		if err != nil {
			report.unread("las fallas conocidas")
			return
		}
		request.Header.Set("Content-Type", "application/json")
		var answer struct {
			Results []struct {
				Vulns []struct{ ID string }
				More  string `json:"next_page_token"`
			}
		}
		response, err := client.Do(request)
		if err == nil {
			if response.StatusCode == http.StatusOK {
				err = json.NewDecoder(response.Body).Decode(&answer)
			}
			response.Body.Close()
		}
		if err != nil || len(answer.Results) != len(chunk) {
			report.unread("las fallas conocidas, porque osv.dev no respondió bien")
			return
		}
		for i, result := range answer.Results {
			item := chunk[i]
			where := place(item.Name+"@"+item.Version, 0)
			if result.More != "" {
				report.unread("parte de las fallas conocidas, porque son demasiadas")
			}
			for _, flaw := range result.Vulns {
				if strings.HasPrefix(flaw.ID, "MAL-") {
					report.add(Stop, whatReported, where)
				} else {
					report.add(Ask, "Es, o usa, una versión con fallas de seguridad conocidas", where)
				}
			}
		}
	}
}

// secondOpinion runs SkillSpector when it is installed. It can only ask for a
// decision: it gives the highest risk to harmless skills that explain commands.
func secondOpinion(ctx context.Context, root string) (string, bool) {
	program, err := exec.LookPath("skillspector")
	if err != nil {
		return "", false
	}
	ctx, cancel := context.WithTimeout(ctx, opinionLimit)
	defer cancel()
	// The isolated wrapper takes the folder; the original program needs "scan".
	for _, args := range [][]string{{root, "--format", "json"}, {"scan", root, "--no-llm", "--format", "json"}} {
		cmd := exec.CommandContext(ctx, program, args...)
		// A sudden stop would leave its container running.
		cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
		cmd.WaitDelay = 15 * time.Second
		out, _ := cmd.Output() // It exits with 1 on findings.
		if ctx.Err() != nil {
			return "SkillSpector no terminó a tiempo", false
		}
		var answer struct {
			Risk struct {
				Score *float64 `json:"score"`
			} `json:"risk_assessment"`
			Issues []json.RawMessage `json:"issues"`
		}
		if json.Unmarshal(out, &answer) == nil && answer.Risk.Score != nil {
			return fmt.Sprintf("SkillSpector: riesgo %.0f de 100, %d avisos", *answer.Risk.Score, len(answer.Issues)), *answer.Risk.Score > 50
		}
	}
	return "SkillSpector no pudo revisarlo", false
}

// Review brings an extension into dir and reads it. The text is the second
// opinion, empty without one.
func Review(ctx context.Context, spec, dir string) (Source, Report, string, error) {
	return review(ctx, spec, dir, true, false)
}

// ReviewLibrary is Review for the packages of a project, which arrive many at a
// time and no assistant reads: without second opinion or rules for documents.
// runs means that its programs start at once, so they are judged in full.
func ReviewLibrary(ctx context.Context, spec, dir string, runs bool) (Source, Report, error) {
	source, report, _, err := review(ctx, spec, dir, false, runs)
	return source, report, err
}

func review(ctx context.Context, spec, dir string, extension, runs bool) (Source, Report, string, error) {
	source, err := Fetch(ctx, spec, dir)
	if err != nil {
		return source, Report{}, "", err
	}
	report, err := scan(source.Root, source.Package != nil, !extension, runs)
	if err != nil {
		return source, report, "", err
	}
	if !extension && source.Veteran && !source.New {
		// A stolen package is usually found in the first week. Before that, or
		// in what an assistant obeys, a suspicion still stops it.
		for i := range report.Findings {
			report.Findings[i].Level = min(report.Findings[i].Level, Ask)
		}
	}
	packages, unread := dependencies(source.Root)
	for _, what := range unread {
		report.unread(what)
	}
	if source.Remote {
		if source.Package != nil {
			packages = append(packages, *source.Package)
		}
		if _, err := os.Lstat(filepath.Join(source.Root, ".gitmodules")); err == nil {
			report.unread("los submódulos de git")
		}
		if len(packages) > 0 {
			known(ctx, packages, &report)
		}
	} else if len(packages) > 0 {
		report.unread("las fallas conocidas de sus dependencias, para no mandar tus datos a internet")
	}
	if source.Needs > 0 {
		report.unread(fmt.Sprintf("las dependencias que instala (%d), porque no dice sus versiones exactas", source.Needs))
	}
	opinion := ""
	if extension {
		text, risky := secondOpinion(ctx, source.Root)
		if opinion = text; risky {
			report.add(Ask, "SkillSpector le da un riesgo alto", "")
		}
	}
	if source.Several && extension {
		source.ask("Tiene archivos distintos para cada sistema y solo revisé uno")
	}
	for _, finding := range source.Findings {
		report.add(finding.Level, finding.What, "")
	}
	report.sort()
	return source, report, opinion, nil
}
