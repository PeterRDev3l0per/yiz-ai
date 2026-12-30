package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/PeterRDev3l0per/yiz-ai/internal/components/preferences"
	"github.com/PeterRDev3l0per/yiz-ai/internal/doctor"
	"github.com/PeterRDev3l0per/yiz-ai/internal/intake"
	"github.com/PeterRDev3l0per/yiz-ai/internal/versions"
)

const reviewUsage = `uso: yiz-ai revisar [origen]
     yiz-ai revisar aprobar <huella>... [--aun-asi]

Un origen puede ser una carpeta, https://github.com/dueño/repo, dueño/repo#version, npm:paquete@version o pypi:paquete==version.
Sin origen, revisa las extensiones que ya tienes instaladas.`

// copyLife is how long a reviewed download waits to be installed.
const copyLife = 7 * 24 * time.Hour

// refusal:by-design human-authority: the report above lists the reasons, and only the owner can accept them.
var errNotSafe = errors.New("la extensión no pasó la revisión; no la instales")

// RunReview says whether an extension is safe to install. It never installs.
func RunReview(args []string, stdout io.Writer) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	switch {
	case hasHelp(args):
		fmt.Fprintln(stdout, reviewUsage)
		return nil
	case len(args) == 0:
		return reviewInstalled(home, stdout)
	case args[0] == "aprobar" && len(args) > 1:
		anyway := slices.Contains(args, "--aun-asi")
		ids := slices.DeleteFunc(slices.Clone(args[1:]), func(arg string) bool { return arg == "--aun-asi" })
		if len(ids) == 0 {
			return errors.New(reviewUsage)
		}
		approved, err := intake.Approve(home, ids, anyway)
		if err != nil {
			return err
		}
		for _, record := range approved {
			fmt.Fprintf(stdout, "Aprobada: %s (%s). Si cambia, yiz-ai doctor te avisa.\n", record.ID, sourceLabel(record.Source, record.Pin))
		}
		return nil
	case len(args) == 1 && !strings.HasPrefix(args[0], "-") && args[0] != "aprobar":
		return reviewOne(context.Background(), home, args[0], stdout)
	}
	return errors.New(reviewUsage)
}

func hasHelp(args []string) bool {
	return len(args) == 1 && slices.Contains([]string{"--help", "-h", "help"}, args[0])
}

func reviewOne(ctx context.Context, home, spec string, stdout io.Writer) error {
	copies := filepath.Join(intake.Dir(home), "copias")
	if err := os.MkdirAll(copies, 0o700); err != nil {
		return err
	}
	forgetCopies(copies)
	work, err := os.MkdirTemp(copies, "nueva-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)

	source, report, opinion, err := intake.Review(ctx, spec, work)
	if err != nil {
		return fmt.Errorf("revisar %s: %w", spec, err)
	}
	units, err := intake.Units(source.Root)
	if err != nil {
		return err
	}
	id := intake.ID(units[0].Hash)
	kept := ""
	if source.Remote {
		inside, err := filepath.Rel(work, source.Root)
		if err != nil {
			return err
		}
		// The long name cannot be taken by other content.
		final := filepath.Join(copies, units[0].Hash[:40])
		if err := os.RemoveAll(final); err != nil {
			return err
		}
		if err := os.Rename(work, final); err != nil {
			return err
		}
		kept = filepath.Join(final, inside)
	}
	record := intake.Record{ID: id, Source: source.Name, Pin: source.Pin, Verdict: report.Verdict(), Date: time.Now().UTC().Truncate(time.Second), Units: units, Loose: intake.Loose(source.Root)}
	if err := intake.Save(home, record); err != nil {
		return err
	}
	full := filepath.Join(intake.Dir(home), "informes", id+".txt")
	if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
		return err
	}
	var all strings.Builder
	writeReview(&all, source, report, opinion, 0)
	if err := os.WriteFile(full, []byte(all.String()), 0o600); err != nil {
		return err
	}

	var out strings.Builder
	writeReview(&out, source, report, opinion, 8)
	out.WriteString("\nHuella: " + id + "\n")
	if kept != "" {
		out.WriteString("Copia revisada: " + shortHome(home, kept) + "\n")
	}
	if len(report.Findings) > 0 {
		out.WriteString("Informe completo: " + shortHome(home, full) + "\n")
	}
	if report.Verdict() < intake.Stop {
		out.WriteString("Si el dueño dice que sí: instala exactamente esta versión y registra su aprobación con: yiz-ai revisar aprobar " + id + "\n")
	}
	if _, err := io.WriteString(stdout, out.String()); err != nil {
		return err
	}
	if report.Verdict() == intake.Stop {
		return errNotSafe
	}
	return nil
}

var verdicts = map[intake.Level]string{intake.Pass: "PASA", intake.Ask: "DECIDE TÚ", intake.Stop: "NO PASA"}

// writeReview lists up to limit reasons, or all of them with every place when
// limit is 0.
func writeReview(out *strings.Builder, source intake.Source, report intake.Report, opinion string, limit int) {
	fmt.Fprintf(out, "%s: %s, %d archivos\n", verdicts[report.Verdict()], sourceLabel(source.Name, source.Pin), report.Files)
	if len(report.Findings) == 0 {
		out.WriteString("No encontré nada peligroso. Ayuda a decidir, pero no es una garantía.\n")
	}
	for i, finding := range report.Findings {
		if limit > 0 && i == limit {
			fmt.Fprintf(out, "Y otros motivos (%d), en el informe completo.\n", len(report.Findings)-limit)
			break
		}
		mark := ""
		if finding.Level == intake.Stop {
			mark = "[grave] "
		}
		fmt.Fprintf(out, "%d. %s%s", i+1, mark, finding.What)
		if limit == 0 {
			for _, where := range finding.Where {
				out.WriteString("\n   " + where)
			}
		} else if len(finding.Where) > 0 {
			out.WriteString(": " + finding.Where[0])
			if more := len(finding.Where) - 1; more == 1 {
				out.WriteString(" y otro lugar")
			} else if more > 1 {
				fmt.Fprintf(out, " y %d lugares más", more)
			}
		}
		out.WriteString("\n")
	}
	if report.Online {
		out.WriteString("Su código usa internet.\n")
	}
	if len(report.Unread) > 0 {
		out.WriteString("No revisé: " + strings.Join(report.Unread, "; ") + ".\n")
	}
	if opinion != "" {
		out.WriteString(opinion + ".\n")
	}
}

func sourceLabel(name, pin string) string {
	if len(pin) == 40 {
		pin = pin[:12]
	}
	if pin == "" {
		return name
	}
	return name + " en " + pin
}

func shortHome(home, path string) string {
	if rest, ok := strings.CutPrefix(path, home+string(filepath.Separator)); ok {
		return filepath.Join("~", rest)
	}
	return path
}

// forgetCopies removes old downloads. They can be fetched again.
func forgetCopies(copies string) {
	entries, _ := os.ReadDir(copies)
	for _, entry := range entries {
		if info, err := entry.Info(); err == nil && time.Since(info.ModTime()) > copyLife {
			_ = os.RemoveAll(filepath.Join(copies, entry.Name()))
		}
	}
}

func installedExtensions(home string) ([]intake.Extension, error) {
	var dirs []string
	for _, target := range installedPreferenceTargets(home) {
		if target.Skills != "" {
			dirs = append(dirs, target.Skills)
		}
	}
	own := preferences.Canonical(preferences.Dir(home)) + string(filepath.Separator)
	return intake.Installed(home, dirs, func(extension intake.Extension) bool {
		kind, name, _ := strings.Cut(extension.Name, ":")
		switch kind {
		case "mcp":
			return shippedServer(name, extension.Server)
		case "skill":
			return strings.HasPrefix(extension.Path, own) || preferences.IsCoreCopy(name, extension.Path)
		}
		return false
	})
}

// shippedServer recognises the MCP servers exactly as yiz-ai configures them.
// Any other field, such as a variable, makes them somebody else's.
func shippedServer(name string, entry map[string]any) bool {
	shipped := map[string][]string{
		"yiz-brain": {"yiz-brain", "mcp", "--tools=agent"},
		"codegraph": {"codegraph", "serve", "--mcp"},
		"context7":  {"npx", "-y", "--package=@upstash/context7-mcp@" + versions.Context7MCP, "--", "context7-mcp"},
	}[name]
	for key, value := range entry {
		empty, _ := value.(map[string]any)
		if key != "command" && key != "args" && (key != "type" || value != "stdio") && (key != "env" || empty == nil || len(empty) > 0) {
			return false
		}
	}
	command, _ := entry["command"].(string)
	args, _ := entry["args"].([]any)
	if len(shipped) != len(args)+1 {
		return false
	}
	if command != shipped[0] {
		if found, err := exec.LookPath(shipped[0]); err != nil || command != found {
			return false
		}
	}
	for i, arg := range args {
		if arg != shipped[i+1] {
			return false
		}
	}
	return true
}

func reviewInstalled(home string, stdout io.Writer) error {
	extensions, err := installedExtensions(home)
	if err != nil {
		return err
	}
	var records []intake.Record
	var list strings.Builder
	var clean []string
	unreadable := 0
	for _, extension := range extensions {
		if extension.Approved {
			continue
		}
		report := intake.Report{}
		units := []intake.Unit{{Name: extension.Name, Hash: extension.Hash}}
		if extension.Server != nil {
			report = intake.ScanServer(extension.Server)
		} else if report, err = intake.Scan(extension.Path); err != nil {
			return err
		}
		if extension.Unreadable {
			unreadable++
			_, name, _ := strings.Cut(extension.Label(), ":")
			fmt.Fprintf(&list, "\n(sin huella)  %s  %s\n  - No la pude leer completa. Revisa los permisos de sus archivos y repite.\n", verdicts[intake.Ask], name)
			continue
		}
		id, origin := intake.ID(extension.Hash), intake.SafePath(extension.Path)
		if origin == "" {
			origin = extension.Name
		}
		records = append(records, intake.Record{ID: id, Source: origin, Verdict: report.Verdict(), Date: time.Now().UTC().Truncate(time.Second), Units: units, Loose: extension.Path != "" && intake.Loose(extension.Path)})
		if report.Verdict() == intake.Pass {
			clean = append(clean, id)
		}
		kind, name, _ := strings.Cut(extension.Label(), ":")
		fmt.Fprintf(&list, "\n%s  %s  %s %s", id, verdicts[report.Verdict()], kind, name)
		if extension.Changed {
			list.WriteString("  (cambió desde que la aprobaste)")
		}
		list.WriteString("\n")
		for i, finding := range report.Findings {
			if i == 3 {
				fmt.Fprintf(&list, "  y otros motivos (%d). Detalle: yiz-ai revisar %s\n", len(report.Findings)-3, shortHome(home, intake.SafePath(extension.Path)))
				break
			}
			list.WriteString("  - " + finding.What)
			if len(finding.Where) > 0 {
				list.WriteString(": " + finding.Where[0])
			}
			list.WriteString("\n")
		}
	}
	if len(records) > 0 {
		if err := intake.Save(home, records...); err != nil {
			return err
		}
	}
	var out strings.Builder
	fmt.Fprintf(&out, "Extensiones instaladas que no son de yiz-ai ni de ~/yiz: %d. Aprobadas y sin cambios: %d. Por aprobar: %d.\n", len(extensions), len(extensions)-len(records)-unreadable, len(records)+unreadable)
	out.WriteString(list.String())
	if len(clean) > 0 {
		out.WriteString("\nPara aprobar las que pasan: yiz-ai revisar aprobar " + strings.Join(clean, " ") + "\n")
	}
	if strings.Contains(list.String(), "  "+verdicts[intake.Stop]+"  ") {
		out.WriteString("\nQuita las que dicen NO PASA, salvo que conozcas el motivo.\n")
	}
	if len(records) > len(clean) {
		out.WriteString("\nLas demás las decide el dueño, una por una, con: yiz-ai revisar aprobar <huella>\n")
	}
	_, err = io.WriteString(stdout, out.String())
	return err
}

// checkExtensions returns nil when nothing was installed apart from yiz-ai.
func checkExtensions(home string) *CheckResult {
	extensions, err := installedExtensions(home)
	if err != nil {
		return &CheckResult{Name: doctor.CheckExtensions, Status: CheckStatusWarn, Detail: "no pude revisar tus extensiones: " + err.Error(),
			Remedy: doctor.NewRemedy(doctor.RemedyReviewExtensions, "Míralas con: yiz-ai revisar")}
	}
	if len(extensions) == 0 {
		return nil
	}
	var changed, unknown []string
	for _, extension := range extensions {
		_, name, _ := strings.Cut(extension.Label(), ":")
		if extension.Changed {
			changed = append(changed, name)
		} else if !extension.Approved {
			unknown = append(unknown, name)
		}
	}
	if len(changed)+len(unknown) == 0 {
		return &CheckResult{Name: doctor.CheckExtensions, Status: CheckStatusPass, Detail: fmt.Sprintf("tus %d extensiones están aprobadas y no han cambiado", len(extensions))}
	}
	var parts []string
	if len(changed) > 0 {
		parts = append(parts, "cambiaron desde que las aprobaste: "+strings.Join(changed, ", "))
	}
	if len(unknown) > 0 {
		parts = append(parts, "sin revisar: "+strings.Join(unknown, ", "))
	}
	return &CheckResult{Name: doctor.CheckExtensions, Status: CheckStatusWarn, Detail: "extensiones " + strings.Join(parts, "; "),
		Remedy: doctor.NewRemedy(doctor.RemedyReviewExtensions, "Revísalas y decide con: yiz-ai revisar")}
}
