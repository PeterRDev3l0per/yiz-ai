package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/PeterRDev3l0per/yiz-ai/internal/agents"
	"github.com/PeterRDev3l0per/yiz-ai/internal/components/brain"
	"github.com/PeterRDev3l0per/yiz-ai/internal/doctor"
	"github.com/PeterRDev3l0per/yiz-ai/internal/model"
	"github.com/PeterRDev3l0per/yiz-ai/internal/opencode"
	"github.com/PeterRDev3l0per/yiz-ai/internal/state"
	"github.com/PeterRDev3l0per/yiz-ai/internal/storage"
)

type CheckStatus = doctor.Status
type CheckResult = doctor.Result
type DoctorReport = doctor.Report

const (
	CheckStatusPass = doctor.StatusPass
	CheckStatusWarn = doctor.StatusWarn
	CheckStatusFail = doctor.StatusFail
)

// coreTools are ecosystem-level binaries that yiz-ai always requires
// regardless of which agents the user installed. Agent-specific binaries are
// derived from state.json's InstalledAgents field (see #709) so the doctor
// only reports missing agents the user actually selected.
var coreTools = []string{"yiz-ai", "yiz-brain"}

// agentToolBinaries maps an agent ID from state.json's InstalledAgents to the
// CLI binary name exec.LookPath should resolve.
//
// Keep this map in sync with the agentID → binary convention used by the
// adapters under internal/agents/*/adapter.go. Unknown agent IDs are ignored
// by the doctor so legacy or custom state files do not cause spurious
// failures.
var agentToolBinaries = map[string]string{
	"claude-code": "claude",
	"opencode":    "opencode",
	"codex":       "codex",
	"gemini-cli":  "gemini",
	"antigravity": "antigravity",
}

const (
	brainHealthEnvVar = "YIZ_BRAIN_BASE_URL"
	diskWarnThreshold = int64(100 * 1024 * 1024) // 100 MB
	diskFailThreshold = int64(10 * 1024 * 1024)  // 10 MB
)

// Overridable for testing.
var (
	doctorReadStateFn   = state.Read
	doctorToolProbeFn   = probeDoctorTool
	lookPathFn          = exec.LookPath
	availableBytesFn    = storage.AvailableBytes
	osUserHomeDirDoctor = os.UserHomeDir
	doctorGOOS          = runtime.GOOS
	executableExtsFn    = executableExtensions
	pathDirsFn          = func() []string {
		return filepath.SplitList(os.Getenv("PATH"))
	}
	osExecutableDoctor = os.Executable
	brainProbeStdioFn  = brain.ProbeStdio
	httpGetFn          = func(url string, timeout time.Duration) (int, error) {
		resp, err := (&http.Client{Timeout: timeout}).Get(url) //nolint:noctx
		if err != nil {
			return 0, err
		}
		_ = resp.Body.Close()
		return resp.StatusCode, nil
	}
)

// RunDoctor runs all ecosystem health checks and renders a report to w.
func RunDoctor(ctx context.Context, w io.Writer) error {
	homeDir, err := osUserHomeDirDoctor()
	if err != nil {
		return fmt.Errorf("resolve home directory: %w", err)
	}

	installedState, _ := state.Read(homeDir)
	installedAgents := installedState.InstalledAgents
	// A state read failure (missing/malformed file) is surfaced separately by
	// checkStateJSON. Here we fall back to an empty list so the doctor only
	// reports the always-required core tools — preserving the first-time-install
	// behaviour where the user has not yet selected any agents (#709).

	pathDirs := pathDirsFn()
	requiredTools := requiredDoctorTools(installedAgents)
	checks := make([]doctor.Check, 0, len(requiredTools)+3)
	for _, tool := range requiredTools {
		tool := tool
		checks = append(checks, doctor.Check{ID: doctor.ToolCheckID(tool), Run: func(ctx context.Context) doctor.Result {
			return checkOneToolContext(ctx, tool, pathDirs)
		}})
	}
	checks = append(checks,
		doctor.Check{ID: doctor.CheckStateJSON, Run: func(context.Context) doctor.Result { return checkStateJSON(homeDir) }},
		doctor.Check{ID: doctor.CheckInstalledAssetVersion, Run: func(context.Context) doctor.Result { return checkInstalledAssetVersion(homeDir) }},
		doctor.Check{ID: doctor.CheckBrainReachable, Run: func(ctx context.Context) doctor.Result { return checkBrainReachable(ctx, homeDir, installedAgents) }},
		doctor.Check{ID: doctor.CheckDiskSpace, Run: func(context.Context) doctor.Result { return checkDiskSpace(homeDir) }},
		doctor.Check{ID: doctor.CheckPanel, Run: func(context.Context) doctor.Result { return checkPanel(homeDir) }},
	)
	if result := checkPreferences(homeDir); result != nil {
		checks = append(checks, doctor.Check{ID: doctor.CheckPreferences, Run: func(context.Context) doctor.Result { return *result }})
	}
	if result := checkExtensions(homeDir); result != nil {
		checks = append(checks, doctor.Check{ID: doctor.CheckExtensions, Run: func(context.Context) doctor.Result { return *result }})
	}
	if installedState.BackgroundIntent == model.OpenCodeBackgroundOn && doctorGOOS != "windows" {
		checks = append(checks, doctor.Check{ID: doctor.CheckOpenCodeProfile, Run: func(context.Context) doctor.Result {
			return checkOpenCodeProfile(homeDir, pathDirs)
		}})
	}
	report := (doctor.Runner{Checks: checks}).Run(ctx)

	renderDoctorReport(w, report)
	return nil
}

// checkOpenCodeProfile reports whether a new POSIX login shell runs the
// managed OpenCode launcher for bare `opencode`. It shares activation's
// startup-file model, so a later rc file that puts another OpenCode ahead of
// the launcher is reported instead of trusting the profile block alone.
func checkOpenCodeProfile(homeDir string, pathDirs []string) CheckResult {
	const id = doctor.CheckOpenCodeProfile
	binDir := opencode.BinDir(homeDir)
	resolution := opencode.ResolveLoginShellActivation(homeDir, opencode.ActivationOptions{
		OS:   doctorGOOS,
		Path: strings.Join(pathDirs, string(os.PathListSeparator)),
	})
	switch resolution.Status {
	case opencode.ActivationStatusReady:
		return CheckResult{Name: id, Status: CheckStatusPass, Detail: resolution.Reason}
	case opencode.ActivationStatusUnknown:
		// Informational: the launcher may well be effective; yiz-ai cannot
		// prove it statically.
		return CheckResult{
			Name:   id,
			Status: CheckStatusWarn,
			Detail: "yiz-ai no pudo comprobar que las nuevas sesiones usen el lanzador administrado de OpenCode: " + resolution.Reason,
			Remedy: doctor.NewRemedy(doctor.RemedyEditShellPath, "En una sesión nueva ejecuta `command -v opencode`; debe imprimir "+opencode.POSIXLauncherPath(homeDir)+". Si no, agrega "+opencode.ProfileExportLine(binDir)+" como último cambio de PATH en los archivos de inicio de tu shell y abre una sesión nueva"),
		}
	case opencode.ActivationStatusShadowed:
		remedy := "En " + resolution.Source + ", quita la línea que agrega " + filepath.Dir(resolution.Resolved) + " al PATH, o agrega " + opencode.ProfileExportLine(binDir) + " después de ella; luego abre una sesión nueva"
		if !filepath.IsAbs(resolution.Source) {
			remedy = "Antepón " + binDir + " al PATH con " + opencode.ProfileExportLine(binDir) + " en tu perfil de inicio y abre una sesión nueva"
		}
		return CheckResult{
			Name:   id,
			Status: CheckStatusWarn,
			Detail: "Los subagentes en segundo plano de OpenCode están activos, pero " + resolution.Reason,
			Remedy: doctor.NewRemedy(doctor.RemedyEditShellPath, remedy),
		}
	}
	return CheckResult{
		Name:   id,
		Status: CheckStatusWarn,
		Detail: "Los subagentes en segundo plano de OpenCode están activos, pero las sesiones nuevas se saltan el lanzador administrado: " + resolution.Reason,
		Remedy: doctor.NewRemedy(doctor.RemedySync, "Ejecuta 'yiz-ai sync' desde una sesión zsh o bash, o agrega "+opencode.ProfileExportLine(binDir)+" a tu perfil de inicio y abre una sesión nueva"),
	}
}

// checkToolBinaries checks each required tool for PATH resolution and
// shadowing. The required set is coreTools plus one binary per installed
// agent ID (resolved via agentToolBinaries), so the doctor only flags agents
// the user actually selected (#709). Unknown agent IDs are skipped.
func requiredDoctorTools(installedAgents []string) []string {
	required := make([]string, 0, len(coreTools)+len(installedAgents))
	required = append(required, coreTools...)
	seen := make(map[string]struct{}, len(required))
	for _, tool := range required {
		seen[tool] = struct{}{}
	}
	for _, agentID := range installedAgents {
		bin, ok := agentToolBinaries[agentID]
		if _, err := lookPathFn("agy"); agentID == "antigravity" && err == nil {
			bin = "agy" // The CLI, which may come without the app.
		}
		if !ok || bin == "" {
			continue
		}
		if _, duplicate := seen[bin]; duplicate {
			continue
		}
		seen[bin] = struct{}{}
		required = append(required, bin)
	}
	return required
}

func checkOneToolContext(ctx context.Context, tool string, pathDirs []string) CheckResult {
	resolved, shim, err := resolveDoctorTool(tool)
	if err != nil {
		// resolved is "" here: there is no PATH-resolved copy to name or to
		// compare against, but the executable running THIS check is still
		// independently derivable (osExecutableDoctor does not depend on
		// PATH lookup succeeding). doctorInvokedYizAIClause("") names it
		// without fabricating a comparison that has nothing to compare
		// against (organic-dx recovery: the clause must render on every
		// derivable yiz-ai branch, not only the healthy one).
		detail := tool + " no está en el PATH"
		if tool == "yiz-ai" {
			detail += doctorInvokedYizAIClause(resolved)
		}
		return CheckResult{
			Name:   doctor.ToolCheckID(tool),
			Status: CheckStatusFail,
			Detail: detail,
			Remedy: doctor.NewRemedy(doctor.RemedyInstallTool, "Instala "+tool+" o agrega su carpeta al PATH"),
		}
	}

	copies, shadow := doctorLauncherChain(doctorToolCopies(tool, pathDirs))
	if shadow != nil {
		binDir := filepath.Dir(shadow.launcher)
		return CheckResult{
			Name:   doctor.ToolCheckID(tool),
			Status: CheckStatusWarn,
			Detail: fmt.Sprintf("%s resuelve a %s; %s va antes que el lanzador administrado %s en el PATH, así que %s a secas se salta el lanzador (copias en orden de PATH: %s)", tool, resolved, shadow.target, shadow.launcher, tool, strings.Join(copies, ", ")),
			Remedy: doctor.NewRemedy(doctor.RemedyReorderPath, "Mueve "+binDir+" antes de "+filepath.Dir(shadow.target)+" en el PATH y abre una terminal nueva; conserva ambos archivos, porque el lanzador delega en "+shadow.target+". En Windows el PATH del equipo va antes que el del usuario: reordena o quita esa entrada."),
		}
	}
	if len(copies) > 1 {
		// The duplicate branch is exactly where ambiguity about which build
		// is running is guaranteed, so this is the branch that most needs
		// the invoked-executable clause -- it must not be dropped here.
		detail := fmt.Sprintf("%s resuelve a %s pero hay %d copias en el PATH: %s", tool, resolved, len(copies), strings.Join(copies, ", "))
		if tool == "yiz-ai" {
			detail += doctorInvokedYizAIClause(resolved)
		}
		return CheckResult{
			Name:   doctor.ToolCheckID(tool),
			Status: CheckStatusWarn,
			Detail: detail,
			Remedy: doctor.NewRemedy(doctor.RemedyRemoveDuplicates, "Quita los duplicados; deja una sola copia de "+tool+" en el PATH"),
		}
	}

	detail := tool + " encontrado en " + resolved
	if shim != "" {
		detail += " (" + shim + ")"
	}
	if target, ok := doctorManagedLauncherTarget(resolved); ok {
		detail += " (lanzador administrado por yiz-ai para " + target + ")"
	}
	if tool == "yiz-ai" {
		detail += doctorInvokedYizAIClause(resolved)
	}
	if tool == agentToolBinaries["antigravity"] {
		// Asking a desktop app for its version could open it.
		return CheckResult{Name: doctor.ToolCheckID(tool), Status: CheckStatusPass, Detail: detail}
	}
	if err := doctorToolProbeFn(ctx, tool, resolved); err != nil {
		return CheckResult{
			Name:   doctor.ToolCheckID(tool),
			Status: CheckStatusWarn,
			Detail: detail + "; falló la consulta de versión: " + err.Error(),
			Remedy: doctor.NewRemedy(doctor.RemedyInstallTool, "Repara o reinstala "+tool+" en "+resolved+" y vuelve a ejecutar 'yiz-ai doctor'"),
		}
	}
	return CheckResult{
		Name:   doctor.ToolCheckID(tool),
		Status: CheckStatusPass,
		Detail: detail,
	}
}

// doctorInvokedYizAIClause names the exact executable and version that is
// running THIS doctor check, alongside the PATH-resolved yiz-ai reported
// above. An RC tester who invokes yiz-ai by an absolute path may have a
// different yiz-ai earlier on PATH; without this, doctor would report only
// that other, unexercised copy as healthy, leaving the report ambiguous about
// which build was actually under test (organic-dx Phase 3f task 3f.5).
//
// It must render on every yiz-ai branch where it is derivable -- not only
// the healthy one -- since PATH duplicates are exactly the situation where
// knowing which build is actually running matters most. pathResolved may be
// "" when the tool check has no PATH-resolved copy to name (e.g. yiz-ai
// itself is not found on PATH); in that case the clause still names the
// invoked executable but skips the comparison, since there is honestly
// nothing to compare it against.
func doctorInvokedYizAIClause(pathResolved string) string {
	invoked, err := osExecutableDoctor()
	if err != nil {
		return ""
	}
	version, _ := yizAIVersionAndCommit()
	clause := fmt.Sprintf("; ejecutable invocado: %s (versión %s)", invoked, version)
	if pathResolved != "" && !doctorSameExecutable(invoked, pathResolved) {
		clause += " -- es distinto de la copia del PATH; el estado de esa copia no describe la que se está ejecutando"
	}
	return clause
}

// doctorSameExecutable reports whether two paths resolve to the same file,
// tolerating symlinks and path formatting differences. It fails closed to
// "different" when either path cannot be resolved, so a resolution error
// never silently suppresses the mismatch warning.
func doctorSameExecutable(a, b string) bool {
	resolvedA, errA := filepath.EvalSymlinks(a)
	if errA != nil {
		resolvedA = filepath.Clean(a)
	}
	resolvedB, errB := filepath.EvalSymlinks(b)
	if errB != nil {
		resolvedB = filepath.Clean(b)
	}
	return resolvedA == resolvedB
}

func resolveDoctorTool(tool string) (string, string, error) {
	resolved, err := lookPathFn(tool)
	if err == nil {
		return resolved, "", nil
	}
	if doctorGOOS != "windows" {
		return "", "", err
	}
	resolved, ps1Err := lookPathFn(tool + ".ps1")
	if ps1Err != nil {
		return "", "", err
	}
	return resolved, "PowerShell shim", nil
}

func doctorToolCopies(tool string, pathDirs []string) []string {
	seenCopies := make(map[string]struct{}, len(pathDirs))
	copies := make([]string, 0, len(pathDirs))
	for _, dir := range pathDirs {
		if p := toolInDir(dir, tool); p != "" {
			resolved, err := filepath.EvalSymlinks(p)
			if err != nil {
				resolved = filepath.Clean(p)
			}
			if _, seen := seenCopies[resolved]; seen {
				continue
			}
			seenCopies[resolved] = struct{}{}
			copies = append(copies, p)
		}
	}
	return copies
}

// doctorLauncherShadow is a managed launcher bypassed by the executable it
// delegates to, because that executable comes first on PATH.
type doctorLauncherShadow struct {
	launcher string
	target   string
}

// doctorLauncherChain folds each managed launcher with the executable it
// delegates to. A launcher followed by its target is one installation, so the
// target is dropped (#5238); a target that precedes its launcher bypasses it
// and is reported as a shadow instead.
func doctorLauncherChain(copies []string) ([]string, *doctorLauncherShadow) {
	var shadow *doctorLauncherShadow
	drop := make(map[int]bool)
	for i, p := range copies {
		target, ok := doctorManagedLauncherTarget(p)
		if !ok {
			continue
		}
		for j, candidate := range copies {
			if j == i || !doctorSameFile(candidate, target) {
				continue
			}
			if j > i {
				drop[j] = true
			} else if shadow == nil {
				shadow = &doctorLauncherShadow{launcher: p, target: candidate}
			}
		}
	}
	kept := make([]string, 0, len(copies))
	for i, p := range copies {
		if !drop[i] {
			kept = append(kept, p)
		}
	}
	return kept, shadow
}

// doctorManagedLauncherTarget returns the delegation target when path is the
// Gentle-owned OpenCode launcher: located in the managed bin directory and
// holding exactly the generated launcher bytes.
func doctorManagedLauncherTarget(path string) (string, bool) {
	homeDir, err := osUserHomeDirDoctor()
	if err != nil || !doctorSamePath(filepath.Dir(path), opencode.BinDir(homeDir)) {
		return "", false
	}
	return opencode.ManagedLauncherTarget(path)
}

// doctorSameFile reports whether a and b name the same file, tolerating
// symlinks, short names, and Windows case differences.
func doctorSameFile(a, b string) bool {
	if infoA, err := os.Stat(a); err == nil {
		if infoB, err := os.Stat(b); err == nil {
			return os.SameFile(infoA, infoB)
		}
	}
	resolvedA, err := filepath.EvalSymlinks(a)
	if err != nil {
		resolvedA = a
	}
	resolvedB, err := filepath.EvalSymlinks(b)
	if err != nil {
		resolvedB = b
	}
	return doctorSamePath(resolvedA, resolvedB)
}

func doctorSamePath(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	if doctorGOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// executableExtensions returns the filename suffixes to probe when scanning a
// PATH directory for a tool binary. On Windows it mirrors exec.LookPath, which
// resolves a bare name like "yiz-ai" to "yiz-ai.exe"/".cmd" via PATHEXT;
// on other platforms the bare name is used as-is. Without this, the duplicate
// scan never matches real Windows binaries and PATH shadowing goes unreported.
func executableExtensions() []string {
	return executableExtensionsFor(doctorGOOS, os.Getenv("PATHEXT"))
}

func executableExtensionsFor(goos, pathext string) []string {
	if goos != "windows" {
		return []string{""}
	}
	if pathext == "" {
		return []string{".com", ".exe", ".bat", ".cmd"}
	}
	var exts []string
	for _, e := range strings.Split(pathext, ";") {
		e = strings.ToLower(strings.TrimSpace(e))
		if e == "" {
			continue
		}
		if !strings.HasPrefix(e, ".") {
			e = "." + e
		}
		exts = append(exts, e)
	}
	return exts
}

// toolInDir returns the path to tool's executable inside dir, or "" if absent.
// It honors Windows executable extensions so the duplicate scan agrees with
// exec.LookPath (used for the resolved path). On non-Windows platforms the
// candidate must also have at least one execute bit set — files without the
// execute bit (or directories whose name happens to match a tool, e.g. a
// PATH entry named "yiz-ai") are not counted as binaries (#709).
//
// Windows executable resolution (#177, PATHEXT gaps) is intentionally out of
// scope here; an extension match is treated as sufficient on Windows because
// LookPath already enforces PATHEXT when reporting the resolved path.
func toolInDir(dir, tool string) string {
	for _, ext := range doctorToolExecutableExts() {
		candidate := filepath.Join(dir, tool+ext)
		info, err := os.Stat(candidate)
		if err != nil {
			continue
		}
		if !info.Mode().IsRegular() {
			continue
		}
		if doctorGOOS != "windows" && info.Mode().Perm()&0o111 == 0 {
			continue
		}
		return candidate
	}
	return ""
}

func doctorToolExecutableExts() []string {
	exts := append([]string(nil), executableExtsFn()...)
	if doctorGOOS == "windows" {
		exts = appendUniqueExt(exts, "")
		exts = appendUniqueExt(exts, ".ps1")
	}
	return exts
}

func appendUniqueExt(exts []string, ext string) []string {
	for _, existing := range exts {
		if strings.EqualFold(existing, ext) {
			return exts
		}
	}
	return append(exts, ext)
}

// checkStateJSON validates ~/.yiz-ai/state.json and agent config dirs.
func checkStateJSON(homeDir string) CheckResult {
	const id = doctor.CheckStateJSON
	statePath := state.Path(homeDir)

	s, err := doctorReadStateFn(homeDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return CheckResult{
				Name:   id,
				Status: CheckStatusWarn,
				Detail: "no existe el archivo de estado en " + statePath + " (normal antes de la primera instalación)",
				Remedy: doctor.NewRemedy(doctor.RemedyInstall, "Ejecuta 'yiz-ai install' para crear el estado inicial"),
			}
		}
		var pathErr *os.PathError
		if errors.Is(err, os.ErrPermission) || errors.As(err, &pathErr) {
			guidance := "Revisa el acceso al archivo y a su carpeta en " + statePath
			if errors.Is(err, os.ErrPermission) {
				guidance = "Revisa permisos y propietario de " + statePath + " y de su carpeta"
			}
			return CheckResult{
				Name:   id,
				Status: CheckStatusFail,
				Detail: "no se pudo leer " + statePath + ": " + err.Error(),
				Remedy: doctor.NewRemedy(doctor.RemedyInspectStateAccess, guidance+", vuelve a ejecutar 'yiz-ai doctor' y conserva el archivo de estado"),
			}
		}
		return CheckResult{
			Name:   id,
			Status: CheckStatusFail,
			Detail: "no se pudo interpretar " + statePath + ": " + err.Error(),
			Remedy: doctor.NewRemedy(doctor.RemedyRepairState, "Restaura un respaldo válido o repara "+statePath+" sin perder tu configuración de instalación y vuelve a ejecutar 'yiz-ai doctor'"),
		}
	}

	if len(s.InstalledAgents) == 0 {
		return CheckResult{
			Name:   id,
			Status: CheckStatusWarn,
			Detail: "el archivo de estado en " + statePath + " no tiene agentes instalados",
			Remedy: doctor.NewRemedy(doctor.RemedyInstall, "Ejecuta 'yiz-ai install' para configurar agentes"),
		}
	}

	var missing []string
	var dangling []string
	var unknown []string
	for _, agentID := range s.InstalledAgents {
		dir, err := agentConfigDir(homeDir, agentID)
		if err != nil {
			unknown = append(unknown, agentID)
			continue
		}
		if dir != "" {
			info, lstatErr := os.Lstat(dir)
			if os.IsNotExist(lstatErr) {
				// A missing final path is only genuinely missing when its
				// ancestors resolve: a dangling ancestor symlink (e.g.
				// ~/.config pointing at a removed target) also yields ENOENT
				// here, and sync cannot restore a path behind a broken link.
				ancestor, ancestorErr := danglingAncestor(homeDir, dir)
				if ancestorErr != nil {
					return CheckResult{
						Name:   id,
						Status: CheckStatusWarn,
						Detail: fmt.Sprintf("no se pudo revisar la ruta administrada %s: %v; revísala o repárala a mano y vuelve a ejecutar 'yiz-ai doctor'", dir, ancestorErr),
					}
				}
				if ancestor != "" {
					dangling = append(dangling, fmt.Sprintf("%s (enlace roto en una carpeta superior: %s)", dir, ancestor))
					continue
				}
				missing = append(missing, agentID)
				continue
			}
			if lstatErr != nil {
				return CheckResult{
					Name:   id,
					Status: CheckStatusWarn,
					Detail: fmt.Sprintf("no se pudo revisar la ruta administrada %s: %v; revísala o repárala a mano y vuelve a ejecutar 'yiz-ai doctor'", dir, lstatErr),
				}
			}
			if info.Mode()&os.ModeSymlink != 0 {
				if _, statErr := os.Stat(dir); os.IsNotExist(statErr) {
					dangling = append(dangling, dir)
				} else if statErr != nil {
					return CheckResult{Name: id, Status: CheckStatusWarn, Detail: fmt.Sprintf("no se pudo revisar el destino del enlace %s: %v; revísalo o repáralo a mano y vuelve a ejecutar 'yiz-ai doctor'", dir, statErr)}
				}
			}
		}
	}

	if len(dangling) > 0 {
		detail := fmt.Sprintf("el estado lista %d agente(s) con rutas que son enlaces rotos: %s; revísalas o repáralas a mano y vuelve a ejecutar 'yiz-ai doctor'", len(dangling), strings.Join(dangling, ", "))
		if len(missing) > 0 {
			detail += "; carpetas de configuración ausentes: " + strings.Join(missing, ", ")
		}
		if len(unknown) > 0 {
			detail += "; IDs de agente desconocidos: " + strings.Join(unknown, ", ")
		}
		return CheckResult{Name: id, Status: CheckStatusWarn, Detail: detail}
	}

	if len(unknown) > 0 {
		detail := fmt.Sprintf("el estado lista IDs de agente desconocidos: %s; revisa o repara el archivo de estado y vuelve a ejecutar 'yiz-ai doctor'", strings.Join(unknown, ", "))
		result := CheckResult{Name: id, Status: CheckStatusWarn, Detail: detail}
		if len(missing) > 0 {
			result.Detail += "; faltan carpetas de configuración: " + strings.Join(missing, ", ")
			result.Remedy = doctor.NewRemedy(doctor.RemedySync, "Ejecuta 'yiz-ai sync' para recuperar los archivos faltantes")
		}
		return result
	}

	if len(missing) > 0 {
		return CheckResult{
			Name:   id,
			Status: CheckStatusWarn,
			Detail: fmt.Sprintf("el estado lista %d agente(s) sin carpeta de configuración: %s", len(missing), strings.Join(missing, ", ")),
			Remedy: doctor.NewRemedy(doctor.RemedySync, "Ejecuta 'yiz-ai sync' para recuperar los archivos faltantes"),
		}
	}

	return CheckResult{
		Name:   id,
		Status: CheckStatusPass,
		Detail: fmt.Sprintf("archivo de estado correcto — %d agente(s) instalados: %s", len(s.InstalledAgents), strings.Join(s.InstalledAgents, ", ")),
	}
}

// danglingAncestor reports the nearest existing ancestor of path — walking
// upward but staying strictly below homeDir — that is a symlink whose target
// is missing. It returns "" when every existing ancestor resolves (the path is
// then genuinely missing) and an error when an ancestor exists but cannot be
// inspected, mirroring the unreadable treatment of the final path. Ancestors
// at or above homeDir are never inspected: they are not managed by yiz-ai,
// and a broken home directory would have failed the state read already.
func danglingAncestor(homeDir, path string) (string, error) {
	home := filepath.Clean(homeDir)
	boundary := home + string(filepath.Separator)
	for ancestor := filepath.Dir(filepath.Clean(path)); ancestor != home && strings.HasPrefix(ancestor, boundary); ancestor = filepath.Dir(ancestor) {
		info, err := os.Lstat(ancestor)
		if os.IsNotExist(err) {
			continue // ancestor missing too; keep walking up
		}
		if err != nil {
			return "", err
		}
		if info.Mode()&os.ModeSymlink == 0 {
			if info.IsDir() {
				return "", nil // nearest existing ancestor is real; path is genuinely missing
			}
			// A non-directory ancestor blocks both inspection and restoration:
			// sync cannot mkdir below a regular file. POSIX surfaces this as
			// ENOTDIR at the final lstat, but Windows reports it as not-exist,
			// which is how the walk gets here.
			return "", fmt.Errorf("%s, una ruta superior, no es una carpeta", ancestor) // refusal:by-design world-action: the caller embeds this cause in a warn that already names the continuation (inspect or repair the path, re-run 'yiz-ai doctor'); the repair itself happens on the filesystem, not through a command
		}
		if _, err := os.Stat(ancestor); os.IsNotExist(err) {
			return ancestor, nil
		} else if err != nil {
			return "", err
		}
		return "", nil // symlink resolves; path is genuinely missing below it
	}
	return "", nil
}

// agentConfigDir uses the same adapter paths as installation and sync.
func agentConfigDir(homeDir, agentID string) (string, error) {
	adapter, err := agents.NewAdapter(model.AgentID(agentID))
	if err != nil {
		return "", err
	}
	return adapter.GlobalConfigDir(homeDir), nil
}

// checkBrainReachable probes the configured yiz-brain transport. An explicit
// YIZ_BRAIN_BASE_URL selects HTTP; otherwise the doctor reads the stdio command
// and arguments persisted in installed agent configurations. It never guesses
// an HTTP address or replaces a persisted command with its current PATH.
func checkBrainReachable(ctx context.Context, homeDir string, installedAgents []string) CheckResult {
	const id = doctor.CheckBrainReachable

	if baseURL := strings.TrimSpace(os.Getenv(brainHealthEnvVar)); baseURL != "" {
		return checkBrainHTTP(id, baseURL)
	}

	commands, err := brain.ReadPersistedStdioCommands(homeDir, installedAgents)
	if err != nil {
		return CheckResult{
			Name:   id,
			Status: CheckStatusFail,
			Detail: "la configuración MCP guardada de yiz-brain no es válida: " + err.Error(),
			Remedy: doctor.NewRemedy(doctor.RemedyInspectBrain, "Repara la configuración MCP de yiz-brain y ejecuta 'yiz-ai sync'"),
		}
	}
	if len(commands) == 0 {
		return CheckResult{
			Name:   id,
			Status: CheckStatusWarn,
			Detail: "no se probó yiz-brain MCP: ningún agente instalado tiene configuración MCP",
			Remedy: doctor.NewRemedy(doctor.RemedySync, "Ejecuta 'yiz-ai sync' para recuperar la configuración MCP de yiz-brain"),
		}
	}

	sources := make([]string, 0, len(commands))
	for _, command := range commands {
		err := brainProbeStdioFn(ctx, command.Timeout, command.Command, command.Args...)
		switch {
		case errors.Is(err, brain.ErrNotInstalled):
			return CheckResult{
				Name:   id,
				Status: CheckStatusWarn,
				Detail: "no se probó yiz-brain MCP: el comando guardado en " + command.Source + " no está en el PATH (ver la revisión tool:yiz-brain)",
			}
		// A deadline that elapsed is not evidence that the transport is
		// broken, and #3068 showed what the old wording cost: the reporter's
		// arguments were correct and their store answered in about five
		// seconds, but they were told the handshake failed and sent to inspect
		// the command and arguments, which the evidence did not implicate.
		// Failing stays, because a probe that never answered is not a pass.
		case errors.Is(err, context.DeadlineExceeded):
			return CheckResult{
				Name:   id,
				Status: CheckStatusFail,
				Detail: "yiz-brain MCP (stdio) no respondió en " + brain.StdioProbeDeadline(command.Timeout).String() +
					" con la configuración guardada en " + command.Source,
				Remedy: doctor.NewRemedy(doctor.RemedyInspectBrain,
					"Aumenta el tiempo de espera del servidor MCP yiz-brain en "+command.Source+" si la base tarda en abrir, o revisa si el proceso se quedó colgado"),
			}
		case err != nil:
			return CheckResult{
				Name:   id,
				Status: CheckStatusFail,
				Detail: "falló el saludo initialize de yiz-brain MCP (stdio) con la configuración guardada en " + command.Source + ": " + err.Error(),
				Remedy: doctor.NewRemedy(doctor.RemedyInspectBrain, "Revisa el comando y los argumentos de yiz-brain MCP en "+command.Source),
			}
		}
		sources = append(sources, command.Source)
	}

	return CheckResult{
		Name:   id,
		Status: CheckStatusPass,
		Detail: "yiz-brain MCP (stdio) respondió el saludo initialize con la configuración guardada: " + strings.Join(sources, ", "),
	}
}

// checkBrainHTTP probes the HTTP deployment the user declared via
// YIZ_BRAIN_BASE_URL. It never invents a URL of its own.
func checkBrainHTTP(id doctor.CheckID, baseURL string) CheckResult {
	baseURL = strings.TrimSpace(baseURL)
	healthURL := strings.TrimRight(baseURL, "/") + "/health"

	statusCode, err := httpGetFn(healthURL, 3*time.Second)
	if err != nil {
		return CheckResult{
			Name:   id,
			Status: CheckStatusFail,
			Detail: "no responde la revisión de salud de yiz-brain en " + healthURL + " (desde " + brainHealthEnvVar + "): " + err.Error(),
			Remedy: doctor.NewRemedy(doctor.RemedyStartBrain, "Inicia 'yiz-brain serve' o corrige "+brainHealthEnvVar),
		}
	}
	if statusCode < 200 || statusCode >= 300 {
		return CheckResult{
			Name:   id,
			Status: CheckStatusWarn,
			Detail: fmt.Sprintf("la revisión de salud de yiz-brain %s devolvió HTTP %d", healthURL, statusCode),
			Remedy: doctor.NewRemedy(doctor.RemedyInspectBrain, "Revisa los registros de yiz-brain"),
		}
	}
	return CheckResult{
		Name:   id,
		Status: CheckStatusPass,
		Detail: fmt.Sprintf("revisión de salud de yiz-brain correcta en %s (HTTP %d)", healthURL, statusCode),
	}
}

// checkDiskSpace reports free space on the ~/.yiz-ai filesystem.
func checkDiskSpace(homeDir string) CheckResult {
	const id = doctor.CheckDiskSpace
	dir := filepath.Join(homeDir, ".yiz-ai")

	free, err := availableBytesFn(dir)
	if err != nil {
		return CheckResult{Name: id, Status: CheckStatusWarn, Detail: "no se pudo medir el espacio libre de " + dir + ": " + err.Error()}
	}

	freeMB := free / (1024 * 1024)
	switch {
	case free < diskFailThreshold:
		return CheckResult{
			Name:   id,
			Status: CheckStatusFail,
			Detail: fmt.Sprintf("espacio en disco crítico: %d MB libres en el disco de %s", freeMB, dir),
			Remedy: doctor.NewRemedy(doctor.RemedyFreeDiskSpace, "Libera espacio antes de instalar o sincronizar"),
		}
	case free < diskWarnThreshold:
		return CheckResult{
			Name:   id,
			Status: CheckStatusWarn,
			Detail: fmt.Sprintf("poco espacio en disco: %d MB libres en el disco de %s", freeMB, dir),
			Remedy: doctor.NewRemedy(doctor.RemedyFreeDiskSpace, "Conviene liberar espacio en disco"),
		}
	default:
		return CheckResult{
			Name:   id,
			Status: CheckStatusPass,
			Detail: fmt.Sprintf("%d MB libres en el disco de %s", freeMB, dir),
		}
	}
}

// renderDoctorReport writes a human-readable report to w.
func renderDoctorReport(w io.Writer, report DoctorReport) {
	var passed, warned, failed int
	for _, c := range report.Checks {
		switch c.Status {
		case CheckStatusPass:
			passed++
		case CheckStatusWarn:
			warned++
		case CheckStatusFail:
			failed++
		}
	}

	fmt.Fprintln(w, "yiz-ai doctor — revisión del sistema")
	fmt.Fprintln(w, "=======================================")
	fmt.Fprintln(w)

	for _, c := range report.Checks {
		fmt.Fprintf(w, "  %s  %-30s %s\n", statusIcon(c.Status), c.Name, c.Detail)
		if c.Remedy != nil {
			fmt.Fprintf(w, "       Solución: %s\n", c.Remedy.Description)
		}
	}

	fmt.Fprintln(w)
	fmt.Fprintf(w, "Resumen: %d correctas, %d fallidas, %d avisos\n", passed, failed, warned)

	status := "correcto"
	if failed > 0 {
		status = "con fallas"
	} else if warned > 0 {
		status = "con avisos"
	}
	fmt.Fprintf(w, "Estado:  %s\n", status)
}

func statusIcon(s CheckStatus) string {
	switch s {
	case CheckStatusPass:
		return "[ok]"
	case CheckStatusWarn:
		return "[!!]"
	case CheckStatusFail:
		return "[xx]"
	default:
		return "[??]"
	}
}

// doctorAssetSyncRemediation keeps the remedy anchored to the build that
// diagnosed the skew. A bare PATH fallback could sync a different build's
// assets and leave this warning unchanged (#4782).
func doctorAssetSyncRemediation() string {
	invoked, err := osExecutableDoctor()
	if err != nil || !managedAssetsArgvZeroIdentity(invoked) {
		return "no se puede determinar la ruta absoluta del ejecutable; ejecuta sync con la ruta absoluta de este programa para actualizar lo instalado"
	}
	remedy := fmt.Sprintf("ejecuta `%s sync` para actualizar lo instalado", managedAssetsExecutableToken(invoked))
	if resolved, _, err := resolveDoctorTool("yiz-ai"); err == nil && !doctorSameExecutable(invoked, resolved) {
		remedy += fmt.Sprintf("; el yiz-ai del PATH es %s, distinto del que se está ejecutando; usa la ruta invocada de arriba", resolved)
	}
	return remedy
}

func checkInstalledAssetVersion(homeDir string) CheckResult {
	s, err := state.Read(homeDir)
	if err != nil {
		return CheckResult{
			Status: CheckStatusPass,
			Detail: "no hay archivo de estado — se omite la revisión de versión",
		}
	}
	if s.InstalledBinaryVersion == "" {
		return CheckResult{
			Status: CheckStatusPass,
			Detail: "el estado no registra la versión instalada — se omite la revisión",
		}
	}
	if s.InstalledBinaryVersion != AppVersion {
		return CheckResult{
			Status: CheckStatusWarn,
			Detail: fmt.Sprintf("lo instalado lo configuró yiz-ai %s, pero el programa actual es %s — %s", s.InstalledBinaryVersion, AppVersion, doctorAssetSyncRemediation()),
		}
	}
	return CheckResult{
		Status: CheckStatusPass,
		Detail: fmt.Sprintf("lo instalado coincide con la versión del programa (%s)", AppVersion),
	}
}
