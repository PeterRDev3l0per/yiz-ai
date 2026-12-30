package cli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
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

type hookInput struct {
	Event string `json:"hook_event_name"`
	Dir   string `json:"cwd"`
	Tool  struct {
		Command string `json:"command"`
	} `json:"tool_input"`
}

// runReviewHook answers Claude Code. It says nothing when there is nothing to
// decide, so an ordinary command costs no tokens.
func runReviewHook(home string, stdin io.Reader, stdout io.Writer) error {
	var input hookInput
	if err := json.NewDecoder(io.LimitReader(stdin, 16<<20)).Decode(&input); err != nil {
		return fmt.Errorf("leer lo que mandó Claude Code: %w. Este comando lo usa Claude Code; para revisar algo tú: yiz-ai revisar <origen>", err)
	}
	if input.Event != "PreToolUse" {
		return announceExtensions(home, stdout)
	}
	level, reason := intake.Pass, ""
	if command.Approves(input.Tool.Command) {
		level, reason = intake.Ask, "Solo el dueño aprueba extensiones: esto registra su sí."
	} else if installs := command.Find(input.Tool.Command); len(installs) > 0 {
		level, reason = judgeInTime(home, input.Dir, installs)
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
func judgeInTime(home, dir string, installs []command.Install) (intake.Level, string) {
	ctx, cancel := context.WithTimeout(context.Background(), hookLimit-10*time.Second)
	defer cancel()
	type answer struct {
		level  intake.Level
		reason string
	}
	done := make(chan answer, 1)
	go func() {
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

// judgeInstalls reviews everything a command would install, at the same time.
func judgeInstalls(ctx context.Context, home, dir string, installs []command.Install) (intake.Level, string) {
	levels, reasons := make([]intake.Level, len(installs)), make([]string, len(installs))
	var wait sync.WaitGroup
	turns := make(chan struct{}, 6)
	for i, install := range installs {
		wait.Go(func() {
			turns <- struct{}{}
			defer func() { <-turns }()
			levels[i], reasons[i] = judgeInstall(ctx, home, dir, install)
		})
	}
	wait.Wait()
	worst := slices.Max(levels)
	var all []string
	for i, reason := range reasons {
		if reason != "" && levels[i] > intake.Pass {
			all = append(all, reason)
		}
	}
	return worst, "yiz-ai revisó lo que se va a instalar.\n" + strings.Join(all, "\n")
}

func judgeInstall(ctx context.Context, home, dir string, install command.Install) (intake.Level, string) {
	if install.Server != nil {
		report := intake.ScanServer(install.Server)
		// A server that yiz-ai does not know always needs a yes.
		return max(report.Verdict(), intake.Ask), summary("Servidor MCP", max(report.Verdict(), intake.Ask), report, "")
	}
	spec := install.Source
	if install.Plugin != "" {
		spec = pluginSource(home, install.Plugin)
	}
	if spec == "" {
		return intake.Ask, "DECIDE TÚ: no pude saber de dónde viene ni qué versión exacta llega. Pide el enlace o la versión y revísalo con: yiz-ai revisar <origen>"
	}
	if local, ok := localPath(home, dir, spec); ok {
		if !install.Extension && (local == dir || strings.HasPrefix(local, dir+string(filepath.Separator))) {
			return intake.Pass, "" // It is part of the project already.
		}
		if _, err := os.Stat(local); err != nil {
			return intake.Ask, "DECIDE TÚ: no encontré la carpeta que se va a instalar."
		}
		spec = local
	}
	result, err := reviewSource(ctx, home, spec, install.Extension)
	switch {
	case errors.Is(err, intake.ErrInvented):
		return intake.Stop, "NO PASA: " + strings.TrimPrefix(err.Error(), "revisar ")
	case err != nil:
		return intake.Ask, "DECIDE TÚ: no lo pude " + err.Error()
	}
	return decide(spec, install.Extension, result)
}

func decide(spec string, extension bool, result outcome) (intake.Level, string) {
	level := result.report.Verdict()
	name := sourceLabel(result.source.Name, result.source.Pin)
	switch {
	case result.approved:
		return intake.Pass, ""
	case !extension && level == intake.Ask && len(result.report.Findings) == 1 && result.source.New && result.source.Settled != "" && result.source.Name == spec:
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
func pluginSource(home, plugin string) string {
	name, from, _ := strings.Cut(plugin, "@")
	var markets map[string]struct {
		Folder string `json:"installLocation"`
	}
	data, err := os.ReadFile(filepath.Join(home, ".claude", "plugins", "known_marketplaces.json"))
	if err != nil || json.Unmarshal(data, &markets) != nil {
		return ""
	}
	found := ""
	for market, place := range markets {
		if from != "" && market != from {
			continue
		}
		var list struct {
			Metadata struct {
				Root string `json:"pluginRoot"`
			} `json:"metadata"`
			Plugins []struct {
				Name   string          `json:"name"`
				Source json.RawMessage `json:"source"`
			} `json:"plugins"`
		}
		data, err := os.ReadFile(filepath.Join(place.Folder, ".claude-plugin", "marketplace.json"))
		if err != nil || json.Unmarshal(data, &list) != nil {
			continue
		}
		for _, one := range list.Plugins {
			if one.Name != name {
				continue
			}
			if found != "" {
				return "" // Two marketplaces have it: which one is unknown.
			}
			var local string
			if json.Unmarshal(one.Source, &local) == nil {
				found = filepath.Join(place.Folder, list.Metadata.Root, local)
				continue
			}
			var remote struct{ Source, Repo, URL, Path, Ref, SHA, Package, Version string }
			if json.Unmarshal(one.Source, &remote) != nil {
				return ""
			}
			found = remoteSource(remote.Source, remote.Repo, remote.URL, remote.Path, remote.Ref, remote.SHA, remote.Package, remote.Version)
		}
	}
	return found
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
