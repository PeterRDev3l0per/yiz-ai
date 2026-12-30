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
	"time"
)

var (
	pinnedLine  = regexp.MustCompile(`^\s*([A-Za-z0-9][A-Za-z0-9._-]*)(?:\[[^\]]*\])?\s*==\s*([\w.+!-]+)`)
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
			found = append(found, npmLock(file)...)
			declares = true
		case strings.HasPrefix(name, "requirements") && strings.HasSuffix(name, ".txt"):
			data, _ := os.ReadFile(file)
			for _, line := range strings.Split(string(data), "\n") {
				if m := pinnedLine.FindStringSubmatch(line); m != nil {
					found = append(found, Package{"PyPI", m[1], m[2]})
				}
			}
		case name == "go.mod":
			data, _ := os.ReadFile(file)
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
	if data, err := os.ReadFile(filepath.Join(root, "package.json")); err == nil && !declares && json.Unmarshal(data, &manifest) == nil && len(manifest.Dependencies) > 0 {
		unread = append(unread, fmt.Sprintf("las dependencias que instala (%d), porque no dice sus versiones exactas", len(manifest.Dependencies)))
	}
	slices.Sort(unread)
	return found, slices.Compact(unread)
}

func npmLock(file string) []Package {
	var lock struct {
		Packages map[string]struct {
			Name, Version string
			Dev, Link     bool
		}
	}
	data, err := os.ReadFile(file)
	if err != nil || json.Unmarshal(data, &lock) != nil {
		return nil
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
	return found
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
			Results []struct{ Vulns []struct{ ID string } }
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
			for _, flaw := range result.Vulns {
				if strings.HasPrefix(flaw.ID, "MAL-") {
					report.add(Stop, "Es, o usa, un paquete reportado como malicioso", where)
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
	ctx, cancel := context.WithTimeout(ctx, 100*time.Second)
	defer cancel()
	// The isolated wrapper takes the folder; the original program needs "scan".
	for _, args := range [][]string{{root, "--format", "json"}, {"scan", root, "--no-llm", "--format", "json"}} {
		out, _ := exec.CommandContext(ctx, program, args...).Output() // It exits with 1 on findings.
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
	source, err := Fetch(ctx, spec, dir)
	if err != nil {
		return source, Report{}, "", err
	}
	report, err := Scan(source.Root)
	if err != nil {
		return source, report, "", err
	}
	packages, unread := dependencies(source.Root)
	for _, what := range unread {
		report.unread(what)
	}
	if source.Remote {
		if source.Package != nil {
			packages = append(packages, *source.Package)
		}
		if _, err := os.Stat(filepath.Join(source.Root, ".gitmodules")); err == nil {
			report.unread("los submódulos de git")
		}
		if len(packages) > 0 {
			known(ctx, packages, &report)
		}
	} else if len(packages) > 0 {
		report.unread("las fallas conocidas de sus dependencias, para no mandar tus datos a internet")
	}
	opinion, risky := secondOpinion(ctx, source.Root)
	if risky {
		report.add(Ask, "SkillSpector le da un riesgo alto", "")
	}
	report.Findings = append(report.Findings, source.Findings...)
	slices.SortStableFunc(report.Findings, func(a, b Finding) int { return int(b.Level) - int(a.Level) })
	return source, report, opinion, nil
}
