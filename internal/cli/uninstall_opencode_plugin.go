package cli

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/PeterRDev3l0per/yiz-ai/internal/components/opencodeplugin"
	"github.com/PeterRDev3l0per/yiz-ai/internal/model"
)

// UninstallOpenCodePluginFlags are the parsed flags for the
// `yiz-ai uninstall opencode-plugin <id>` sub-command.
type UninstallOpenCodePluginFlags struct {
	PluginID model.OpenCodeCommunityPluginID
	Yes      bool
}

// validOpenCodePluginIDs enumerates the OpenCode community plugin IDs that
// the uninstall CLI accepts. It mirrors the constants in
// internal/model/types.go — kept inline so this module is the single place
// that surfaces the canonical list to a user typing an invalid value.
var validOpenCodePluginIDs = []model.OpenCodeCommunityPluginID{
	model.OpenCodePluginSubAgentStatusline,
	model.OpenCodePluginSDDEngramManage,
	model.OpenCodePluginGentleLogo,
}

// ParseUninstallOpenCodePluginFlags parses the args after "uninstall opencode-plugin".
// Expects exactly one positional argument (the plugin id). --yes/-y are hoisted
// before flag.Parse because Go's flag package stops scanning flags at the
// first non-flag argument, and the natural usage
// `yiz-ai uninstall opencode-plugin <id> --yes` puts the flag after the id.
func ParseUninstallOpenCodePluginFlags(args []string) (UninstallOpenCodePluginFlags, error) {
	var opts UninstallOpenCodePluginFlags

	yesFound, rest, err := hoistBoolFlag(args, "--yes")
	if err != nil {
		return UninstallOpenCodePluginFlags{}, err
	}
	shortFound, rest, err := hoistBoolFlag(rest, "-y")
	if err != nil {
		return UninstallOpenCodePluginFlags{}, err
	}
	opts.Yes = yesFound || shortFound

	fs := flag.NewFlagSet("uninstall opencode-plugin", flag.ContinueOnError)
	fs.SetOutput(ioDiscard{})

	if err := fs.Parse(rest); err != nil {
		return UninstallOpenCodePluginFlags{}, spanishFlagError(err)
	}
	if fs.NArg() != 1 {
		return UninstallOpenCodePluginFlags{}, fmt.Errorf("uso: yiz-ai uninstall opencode-plugin <id> [--yes]")
	}

	id := model.OpenCodeCommunityPluginID(strings.TrimSpace(fs.Arg(0)))
	if !isValidOpenCodePluginID(id) {
		return UninstallOpenCodePluginFlags{}, fmt.Errorf(
			"id de plugin de opencode no válido %q — válidos: %s",
			id,
			strings.Join(validIDsAsStrings(), ", "),
		)
	}
	opts.PluginID = id

	return opts, nil
}

// hoistBoolFlag pulls name out of args. Bare --name means true; assigned values
// use strconv.ParseBool so --yes=false cannot bypass confirmation.
func hoistBoolFlag(args []string, name string) (bool, []string, error) {
	filtered := make([]string, 0, len(args))
	found := false
	for _, arg := range args {
		if arg == name {
			found = true
			continue
		}
		if strings.HasPrefix(arg, name+"=") {
			value, err := strconv.ParseBool(strings.TrimPrefix(arg, name+"="))
			if err != nil {
				return false, nil, fmt.Errorf("la opción %s solo acepta true o false: %w", name, err)
			}
			found = found || value
			continue
		}
		filtered = append(filtered, arg)
	}
	return found, filtered, nil
}

// RunUninstallOpenCodePlugin is the CLI entry point for the sub-command.
// Prompts for confirmation unless flags.Yes, then calls opencodeplugin.Uninstall.
// Writes a report to stdout on success or surfaces the error.
func RunUninstallOpenCodePlugin(args []string, stdout io.Writer) (opencodeplugin.UninstallResult, error) {
	return runUninstallOpenCodePluginWithInput(args, stdout, os.Stdin)
}

func runUninstallOpenCodePluginWithInput(args []string, stdout io.Writer, stdin io.Reader) (opencodeplugin.UninstallResult, error) {
	flags, err := ParseUninstallOpenCodePluginFlags(args)
	if err != nil {
		return opencodeplugin.UninstallResult{}, err
	}

	homeDir, err := osUserHomeDir()
	if err != nil {
		return opencodeplugin.UninstallResult{}, fmt.Errorf("uninstall opencode plugin %q: resolve home directory: %w", flags.PluginID, err)
	}

	if !flags.Yes {
		confirmed, err := promptUninstallOpenCodePluginConfirm(flags.PluginID, stdout, stdin)
		if err != nil {
			return opencodeplugin.UninstallResult{}, err
		}
		if !confirmed {
			_, _ = fmt.Fprintln(stdout, "desinstalación cancelada")
			return opencodeplugin.UninstallResult{}, nil
		}
	}

	result, err := opencodeplugin.Uninstall(homeDir, flags.PluginID)
	if err != nil {
		return result, fmt.Errorf("uninstall opencode plugin %q: %w", flags.PluginID, err)
	}

	_, _ = fmt.Fprintln(stdout, RenderUninstallOpenCodePluginReport(result))
	return result, nil
}

func promptUninstallOpenCodePluginConfirm(id model.OpenCodeCommunityPluginID, stdout io.Writer, stdin io.Reader) (bool, error) {
	name := pluginDisplayName(id)
	def, hasDef := opencodeplugin.DefinitionFor(id)
	pkg := string(id)
	if hasDef {
		pkg = def.PackageName
	}

	_, _ = fmt.Fprintf(stdout, "Se desinstalará el plugin de comunidad: %s\n", name)
	_, _ = fmt.Fprintf(stdout, "  Capa 1: quita la entrada de ~/.config/opencode/tui.json\n")
	if hasDef {
		_, _ = fmt.Fprintf(stdout, "  Capa 2: quita %s de las dependencias de package.json\n", pkg)
		_, _ = fmt.Fprintf(stdout, "  Capa 3: borra ~/.config/opencode/node_modules/%s/\n", pkg)
		_, _ = fmt.Fprintf(stdout, "  Capa 4: borra ~/.cache/opencode/packages/%s@latest\n", pkg)
	} else if id == model.OpenCodePluginGentleLogo {
		_, _ = fmt.Fprintf(stdout, "  Además: borra el archivo local ~/.config/opencode/tui-plugins/gentle-logo.tsx\n")
	}
	_, _ = fmt.Fprintln(stdout, "Los cambios se preparan y se revierten si la operación falla.")
	_, _ = fmt.Fprint(stdout, "Escribe 'yes' para confirmar: ")

	scanner := bufio.NewScanner(stdin)
	if !scanner.Scan() {
		if scanErr := scanner.Err(); scanErr != nil {
			return false, fmt.Errorf("no se pudo leer la confirmación: %w", scanErr)
		}
		return false, nil
	}
	return strings.EqualFold(strings.TrimSpace(scanner.Text()), "yes"), nil
}

// RenderUninstallOpenCodePluginReport renders a human-readable report of
// what the 4-layer engine touched.
func RenderUninstallOpenCodePluginReport(result opencodeplugin.UninstallResult) string {
	var b strings.Builder

	name := pluginDisplayName(result.PluginID)
	_, _ = fmt.Fprintf(&b, "Plugin de comunidad desinstalado: %s\n", name)
	_, _ = fmt.Fprintf(&b, "  Id del plugin: %s\n", string(result.PluginID))

	def, hasDef := opencodeplugin.DefinitionFor(result.PluginID)
	pkg := string(result.PluginID)
	if hasDef {
		pkg = def.PackageName
	}

	if result.ChangedTUI {
		_, _ = fmt.Fprintln(&b, "  Capa 1 (tui.json): actualizado — entrada quitada")
	} else {
		_, _ = fmt.Fprintln(&b, "  Capa 1 (tui.json): sin cambios")
	}

	if result.PluginID == model.OpenCodePluginGentleLogo {
		if result.TSXPath != "" {
			_, _ = fmt.Fprintf(&b, "  Capa TSX: se borró %s\n", result.TSXPath)
		} else {
			_, _ = fmt.Fprintln(&b, "  Capa TSX: no había archivo")
		}
		return strings.TrimRight(b.String(), "\n")
	}

	if result.ChangedPackageJSON {
		_, _ = fmt.Fprintf(&b, "  Capa 2 (package.json): actualizado — %s quitado de las dependencias\n", pkg)
	} else {
		_, _ = fmt.Fprintln(&b, "  Capa 2 (package.json): sin cambios")
	}

	if result.ChangedNodeModules {
		_, _ = fmt.Fprintf(&b, "  Capa 3 (node_modules): se borró %s\n", result.NodeModulesPath)
	} else {
		_, _ = fmt.Fprintln(&b, "  Capa 3 (node_modules): no había carpeta")
	}

	if result.CacheEntryRemoved != "" {
		_, _ = fmt.Fprintf(&b, "  Capa 4 (caché): se borró %s\n", result.CacheEntryRemoved)
	} else {
		_, _ = fmt.Fprintln(&b, "  Capa 4 (caché): no había entrada")
	}

	if hasDef {
		_, _ = fmt.Fprintf(&b, "  Repositorio: %s\n", def.RepoURL)
	}
	for _, path := range result.CleanupPending {
		_, _ = fmt.Fprintf(&b, "  Limpieza pendiente: borra %s a mano\n", path)
	}

	return strings.TrimRight(b.String(), "\n")
}

func pluginDisplayName(id model.OpenCodeCommunityPluginID) string {
	if def, ok := opencodeplugin.DefinitionFor(id); ok {
		return def.Name
	}
	switch id {
	case model.OpenCodePluginGentleLogo:
		return "Gentle Logo"
	}
	return string(id)
}

func isValidOpenCodePluginID(id model.OpenCodeCommunityPluginID) bool {
	for _, candidate := range validOpenCodePluginIDs {
		if candidate == id {
			return true
		}
	}
	return false
}

func validIDsAsStrings() []string {
	out := make([]string, 0, len(validOpenCodePluginIDs))
	for _, id := range validOpenCodePluginIDs {
		out = append(out, string(id))
	}
	return out
}
