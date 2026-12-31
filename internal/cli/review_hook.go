package cli

import (
	"cmp"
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
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/PeterRDev3l0per/yiz-ai/internal/components/filemerge"
	"github.com/PeterRDev3l0per/yiz-ai/internal/intake"
	"github.com/PeterRDev3l0per/yiz-ai/internal/intake/command"
)

// hookLimit ends before Claude Code gives up, which would let the command run.
const hookLimit = 100 * time.Second

// maxReasons keeps the answer short, because an assistant reads it.
const maxReasons = 6

// maxInstalls ends a line made to take forever.
const maxInstalls = 80

var unknown = map[command.Reason]string{
	command.None:      "no pude saber de dónde viene ni qué versión exacta llega. Pide el enlace o la versión y revísalo con: yiz-ai revisar <origen>",
	command.Elsewhere: "viene de un registro que no es el público, y ese no lo puedo revisar.",
	command.Script:    "descarga un programa y lo ejecuta sin que nadie lo lea. Descárgalo en un archivo, léelo y luego ejecútalo.",
	command.Unclear:   "la orden abre una comilla o un paréntesis que nunca cierra, así que no sé qué instala. Escríbela completa o en partes.",
	command.Unread:    "descarga un proyecto y lo instala en la misma orden, sin tiempo de revisarlo. Descárgalo primero y revísalo con: yiz-ai revisar <carpeta>",
}

type hookInput struct {
	Event string `json:"hook_event_name"`
	Dir   string `json:"cwd"`
	Name  string `json:"tool_name"`
	Tool  struct {
		Command string `json:"command"`
	} `json:"tool_input"`
	// Call is set only by Antigravity.
	Call       *toolCall `json:"toolCall"`
	Workspaces []string  `json:"workspacePaths"`
	ID         string    `json:"conversationId"`
	Transcript string    `json:"transcriptPath"`
	Model      string    `json:"modelName"`
}

const onlyOwnerApproves = "Solo el dueño aprueba extensiones: esto registra su sí."

// runReviewHook answers Claude Code and Antigravity. It says nothing when there is nothing to
// decide, so an ordinary command costs no tokens.
func runReviewHook(home string, stdin io.Reader, stdout io.Writer) error {
	var input hookInput
	if err := json.NewDecoder(io.LimitReader(stdin, 16<<20)).Decode(&input); err != nil {
		return fmt.Errorf("leer lo que mandó el asistente: %w. Este comando lo usan Claude Code y Antigravity; para revisar algo tú: yiz-ai revisar <origen>", err)
	}
	if input.Call != nil {
		return answerAntigravity(home, input, stdout)
	}
	if input.Event != "PreToolUse" {
		return announceExtensions(home, stdout)
	}
	level, reason := intake.Pass, ""
	if input.Name == "PowerShell" {
		level, reason = judgePowerShell(home, input.Dir, input.Tool.Command)
	} else if command.Approves(input.Tool.Command) {
		level, reason = intake.Ask, onlyOwnerApproves
	} else {
		level, reason = judgeInTime(home, input.Dir, input.Tool.Command)
		if onWindows {
			if one, why := judgeWindowsCalls(home, input.Dir, input.Tool.Command); one > level {
				level, reason = one, why
			}
		}
	}
	decision := map[intake.Level]string{intake.Ask: "ask", intake.Stop: "deny"}[level]
	if decision == "" {
		return nil
	}
	return json.NewEncoder(stdout).Encode(map[string]any{"hookSpecificOutput": map[string]any{
		"hookEventName": "PreToolUse", "permissionDecision": decision, "permissionDecisionReason": reason,
	}})
}

// judgeInTime answers before the limit even when a review never ends.
func judgeInTime(home, dir, line string) (intake.Level, string) {
	ctx, cancel := context.WithTimeout(context.Background(), hookLimit-10*time.Second)
	defer cancel()
	type answer struct {
		level  intake.Level
		reason string
	}
	done := make(chan answer, 1)
	failed := answer{intake.Ask, whatFailed}
	go func() {
		defer func() {
			if recover() != nil {
				done <- failed
			}
		}()
		installs := command.Find(line)
		if len(installs) == 0 {
			done <- answer{}
			return
		}
		if len(installs) > maxInstalls {
			done <- answer{intake.Ask, "DECIDE TÚ: instala demasiadas cosas a la vez para revisarlas. Repite en grupos más chicos."}
			return
		}
		level, reason := judgeInstalls(ctx, home, dir, installs)
		done <- answer{level, reason}
	}()
	select {
	case one := <-done:
		return one.level, one.reason
	case <-time.After(hookLimit):
		return intake.Ask, "DECIDE TÚ: la revisión tardó demasiado y no terminó. Repítela con: yiz-ai revisar <origen>"
	}
}

// whatFailed is for an error of this program: it never lets something pass, and
// never blocks an ordinary command.
const whatFailed = "DECIDE TÚ: yiz-ai falló al revisar esto, así que nadie lo ha revisado."

// judgeInstalls reviews everything a command would install, at the same time.
func judgeInstalls(ctx context.Context, home, dir string, installs []command.Install) (intake.Level, string) {
	levels, reasons := make([]intake.Level, len(installs)), make([]string, len(installs))
	var wait sync.WaitGroup
	turns := make(chan struct{}, 6)
	for i, install := range installs {
		wait.Go(func() {
			turns <- struct{}{}
			defer func() { <-turns }()
			defer func() {
				if recover() != nil {
					levels[i], reasons[i] = intake.Ask, whatFailed
				}
			}()
			levels[i], reasons[i] = judgeInstall(ctx, home, dir, install)
		})
	}
	wait.Wait()
	worst := slices.Max(levels)
	var all []string
	hidden := 0
	for _, level := range []intake.Level{intake.Stop, intake.Ask} { // The worst first.
		for i, reason := range reasons {
			if levels[i] != level || slices.Contains(all, reason) {
				continue
			}
			if len(all) == maxReasons {
				hidden++
				continue
			}
			all = append(all, reason)
		}
	}
	if hidden > 0 {
		all = append(all, fmt.Sprintf("Y otros %d. Instala menos a la vez para verlos.", hidden))
	}
	return worst, "yiz-ai revisó lo que se va a instalar.\n" + strings.Join(all, "\n")
}

func judgeInstall(ctx context.Context, home, dir string, install command.Install) (intake.Level, string) {
	if install.Server != nil {
		report := intake.ScanServer(install.Server)
		// A server that yiz-ai does not know always needs a yes.
		return max(report.Verdict(), intake.Ask), summary("Servidor MCP", max(report.Verdict(), intake.Ask), report, "")
	}
	spec, entry := install.Source, map[string]any(nil)
	if install.Plugin != "" {
		spec, entry = pluginSource(home, install.Plugin)
	}
	if spec == "" {
		return intake.Ask, "DECIDE TÚ: " + unknown[install.Unknown]
	}
	project := dir
	if root := os.Getenv("CLAUDE_PROJECT_DIR"); root != "" {
		project = root
	}
	at := dir
	if install.Dir != "" {
		at, _ = localPath(home, dir, install.Dir)
		at = cmp.Or(at, filepath.Join(dir, install.Dir))
	}
	if install.Program != "" && hasProgram(at, install.Program) {
		return intake.Pass, "" // The project has it, and that one runs.
	}
	if otherRegistry(home, project, at, spec) {
		return intake.Ask, "DECIDE TÚ: " + unknown[command.Elsewhere]
	}
	if local, ok := localPath(home, at, spec); ok {
		if install.Lost && !filepath.IsAbs(spec) && !strings.HasPrefix(spec, "~") && !strings.HasPrefix(spec, "$") {
			return intake.Ask, "DECIDE TÚ: " + unknown[command.None]
		}
		if _, err := os.Stat(local); err != nil {
			return intake.Ask, "DECIDE TÚ: no encontré lo que se va a instalar. Si lo descarga la misma orden, descárgalo primero y repite."
		}
		into, _ := localPath(home, dir, install.Into)
		if (!install.Extension || install.Into != "" && within(project, into)) && ownFile(project, local) {
			return intake.Pass, "" // It is part of the project already.
		}
		spec = local
	}
	result, err := reviewSource(ctx, home, spec, install.Extension, install.Runs)
	switch {
	case errors.Is(err, intake.ErrInvented):
		return intake.Stop, "NO PASA: " + strings.TrimPrefix(err.Error(), "revisar ")
	case err != nil:
		return intake.Ask, "DECIDE TÚ: no lo pude " + err.Error()
	}
	if extra := intake.ScanEntry(entry); len(extra.Findings) > 0 {
		result.approved = false // The approval covers the folder, and this is not in it.
		result.report.Findings = append(extra.Findings, result.report.Findings...)
	}
	return decide(install.Extension, result)
}

func within(root, path string) bool {
	return path == root || strings.HasPrefix(path, root+string(filepath.Separator))
}

// ownFile reports whether a path is the project, or git keeps it as part of
// it. What was just downloaded inside is not.
func ownFile(project, path string) bool {
	if path == project {
		return true
	}
	if !within(project, path) {
		return false
	}
	// Reading the list runs nothing that the project configures.
	cmd := exec.Command("git", "-C", project, "-c", "core.fsmonitor=false", "ls-files", "-z", "--", path)
	out, err := cmd.Output()
	return err == nil && len(out) > 0
}

// hasProgram looks for the program where npx does before downloading it.
func hasProgram(dir, name string) bool {
	for {
		if _, err := os.Stat(filepath.Join(dir, "node_modules", ".bin", name)); err == nil {
			return true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return false
		}
		dir = parent
	}
}

var (
	registryLine = regexp.MustCompile(`(?m)^\s*["']?(?:(@[^:\s"']+):)?(?:registry|npmRegistryServer)["']?\s*[:= ]\s*["']?(https?://[^\s"']+)`)
	indexLine    = regexp.MustCompile(`(?m)^\s*(?:extra[-_])?(?:index[-_]url|default-index|find-links)\s*=\s*\[?\s*["']?(\S+)`)
	uvIndex      = regexp.MustCompile(`(?ms)^\s*\[\[(?:tool\.uv\.)?index\]\](?:[^\[]*?)^\s*url\s*=\s*["'](https?://[^"']+)`)
)

// otherRegistry reports whether a file of the owner or of the project sends a
// package to a registry that is not the public one.
func otherRegistry(home, project, at, spec string) bool {
	folders := []string{home}
	for dir := at; within(project, dir); dir = filepath.Dir(dir) {
		folders = append(folders, dir)
		if dir == filepath.Dir(dir) {
			break
		}
	}
	if !within(project, at) {
		folders = append(folders, at)
	}
	read := func(names ...string) (all []string) {
		for _, folder := range folders {
			for _, name := range names {
				if data, err := os.ReadFile(filepath.Join(folder, name)); err == nil {
					all = append(all, string(data))
				}
			}
		}
		return all
	}
	if name, ok := strings.CutPrefix(spec, "npm:"); ok {
		for _, text := range read(".npmrc", ".yarnrc", ".yarnrc.yml", "bunfig.toml") {
			for _, m := range registryLine.FindAllStringSubmatch(text, -1) {
				if (m[1] == "" || strings.HasPrefix(name, m[1]+"/")) && !command.Official(m[2]) {
					return true
				}
			}
		}
	}
	if strings.HasPrefix(spec, "pypi:") {
		texts := read("uv.toml", "pyproject.toml", ".config/pip/pip.conf", ".pip/pip.conf", ".config/uv/uv.toml", "Library/Application Support/pip/pip.conf", "pip/pip.ini")
		for _, text := range texts {
			for _, m := range append(indexLine.FindAllStringSubmatch(text, -1), uvIndex.FindAllStringSubmatch(text, -1)...) {
				if !command.Official(m[1]) {
					return true
				}
			}
		}
	}
	return false
}

func decide(extension bool, result outcome) (intake.Level, string) {
	level := result.report.Verdict()
	name := sourceLabel(result.source.Name, result.source.Pin)
	switch {
	case result.approved:
		return intake.Pass, ""
	case !extension && (level == intake.Ask && len(result.report.Findings) == 1 || level == intake.Stop && result.source.Veteran && !result.report.Reported()) && result.source.New && result.source.Settled != "" && !result.source.Exact:
		// Nobody asked for this exact version, so the assistant can correct it.
		return intake.Stop, fmt.Sprintf("USA OTRA VERSIÓN: %s se publicó hace menos de una semana, cuando suelen descubrirse las maliciosas. Repite con la versión %s. Si el dueño quiere la nueva, escribe su número completo y él decide.", name, result.source.Settled)
	case level == intake.Stop:
		return level, summary(name, level, result.report, "No lo instales por otro camino. Si el dueño conoce los motivos y aun así lo quiere, lo aprueba con: yiz-ai revisar aprobar "+result.id+" --aun-asi")
	case level == intake.Pass && !extension:
		return level, "" // The usual permissions of the project decide.
	}
	return intake.Ask, summary(name, level, result.report, "Para no volver a preguntar por este contenido: yiz-ai revisar aprobar "+result.id)
}

func summary(name string, level intake.Level, report intake.Report, after string) string {
	out := verdicts[level] + ": " + name + "."
	for i, finding := range report.Findings {
		if i == 4 {
			out += fmt.Sprintf("\n- Y otros motivos (%d).", len(report.Findings)-4)
			break
		}
		out += "\n- " + finding.What
		if len(finding.Where) > 0 {
			out += ": " + finding.Where[0]
		}
	}
	if len(report.Findings) == 0 {
		out += " No encontré nada peligroso, pero no es una garantía."
	}
	if after != "" {
		out += "\n" + after
	}
	return out
}

// localPath tells a folder of this computer from an address.
func localPath(home, dir, spec string) (string, bool) {
	for _, prefix := range []string{"~/", "$HOME/", "${HOME}/"} {
		if rest, ok := strings.CutPrefix(spec, prefix); ok {
			return filepath.Join(home, rest), true
		}
	}
	if filepath.IsAbs(spec) {
		return filepath.Clean(spec), true
	}
	if strings.Contains(spec, "://") || strings.HasPrefix(spec, "npm:") || strings.HasPrefix(spec, "pypi:") {
		return "", false
	}
	local := filepath.Join(dir, spec)
	_, err := os.Stat(local)
	return local, err == nil || strings.HasPrefix(spec, ".")
}

// pluginSource finds where a plugin comes from in the marketplaces that Claude
// Code keeps on this computer.
func pluginSource(home, plugin string) (string, map[string]any) {
	name, from, _ := strings.Cut(plugin, "@")
	var markets map[string]struct {
		Folder string `json:"installLocation"`
	}
	data, err := os.ReadFile(filepath.Join(home, ".claude", "plugins", "known_marketplaces.json"))
	if err != nil || json.Unmarshal(data, &markets) != nil {
		return "", nil
	}
	found, added := "", map[string]any(nil)
	for market, place := range markets {
		if from != "" && market != from {
			continue
		}
		var list struct {
			Metadata struct {
				Root string `json:"pluginRoot"`
			} `json:"metadata"`
			Plugins []map[string]any `json:"plugins"`
		}
		data, err := os.ReadFile(filepath.Join(place.Folder, ".claude-plugin", "marketplace.json"))
		if err != nil || json.Unmarshal(data, &list) != nil {
			continue
		}
		for _, one := range list.Plugins {
			if one["name"] != name {
				continue
			}
			if found != "" {
				return "", nil // Two marketplaces have it: which one is unknown.
			}
			added = one
			if local, ok := one["source"].(string); ok {
				found = filepath.Join(place.Folder, list.Metadata.Root, local)
				continue
			}
			var remote struct{ Source, Repo, URL, Path, Ref, SHA, Package, Version string }
			if raw, err := json.Marshal(one["source"]); err != nil || json.Unmarshal(raw, &remote) != nil {
				return "", nil
			}
			found = remoteSource(remote.Source, remote.Repo, remote.URL, remote.Path, remote.Ref, remote.SHA, remote.Package, remote.Version)
		}
	}
	return found, added
}

func remoteSource(kind, repo, url, inside, ref, sha, pack, version string) string {
	if kind == "npm" {
		if version != "" {
			pack += "@" + version
		}
		return "npm:" + pack
	}
	if repo != "" {
		url = "https://github.com/" + repo
	} else if strings.Count(url, "/") == 1 && !strings.Contains(url, ":") {
		url = "https://github.com/" + url
	}
	if url == "" {
		return ""
	}
	if sha != "" {
		ref = sha
	}
	if inside = strings.Trim(strings.TrimPrefix(inside, "./"), "/"); inside != "" {
		if !strings.HasPrefix(url, "https://github.com/") {
			return ""
		}
		if ref == "" {
			ref = "HEAD"
		}
		return strings.TrimSuffix(url, ".git") + "/tree/" + ref + "/" + inside
	}
	if ref != "" {
		url += "#" + ref
	}
	return url
}

// announceExtensions tells the owner, and not the assistant, that something
// new or changed is loading. The same news is given once.
func announceExtensions(home string, stdout io.Writer) error {
	result := checkExtensions(home)
	seen := filepath.Join(intake.Dir(home), "avisado")
	if result == nil || result.Status == CheckStatusPass {
		_ = os.Remove(seen)
		return nil
	}
	extensions, err := installedExtensions(home)
	if err != nil {
		return err
	}
	var hashes []string
	for _, extension := range extensions {
		if !extension.Approved {
			hashes = append(hashes, extension.Name+extension.Hash)
		}
	}
	sum := sha256.Sum256([]byte(strings.Join(hashes, "\n")))
	news := hex.EncodeToString(sum[:])
	if old, err := os.ReadFile(seen); err == nil && string(old) == news {
		return nil
	}
	if err := json.NewEncoder(stdout).Encode(map[string]string{"systemMessage": "yiz-ai: " + result.Detail + ". Míralas con: yiz-ai revisar"}); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(seen), 0o700); err != nil {
		return err
	}
	_, err = filemerge.WriteFileAtomic(seen, []byte(news), 0o600)
	return err
}
