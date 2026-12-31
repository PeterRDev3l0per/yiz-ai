package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
)

type InstallFlags struct {
	Agents     []string
	Components []string
	Skills     []string
	Persona    string
	Preset     string
	SDDMode    string
	Scope      string
	DryRun     bool

	ForceCommunityTools bool

	OpenCodeBackgroundSubagents    string
	OpenCodeBackgroundSubagentsSet bool

	ClaudeOrchestratorModules bool
}

func PrintInstallHelp(w io.Writer) {
	fmt.Fprint(w, "USO\n  yiz-ai install [opciones]\n\nOPCIONES\n  --agent, --agents <lista>          Agentes a instalar\n  --component, --components <lista>  Componentes a instalar\n  --skill, --skills <lista>          Skills a instalar (requiere skills en el plan resuelto)\n  --persona <nombre>                 Persona a aplicar (requiere persona en el plan resuelto, salvo custom)\n  --preset <nombre>                  Paquete a aplicar\n  --scope global|workspace           Alcance de la instalación (env: YIZ_AI_INSTALL_SCOPE)\n  --opencode-background-subagents=auto|on|off\n                                     Detecta la capacidad de OpenCode y administra un lanzador si aplica; env: YIZ_AI_OPENCODE_BACKGROUND_SUBAGENTS\n                                     auto hereda el on/off administrado, sin soporte o desconocido queda en primer plano, off quita solo los lanzadores propios\n  --force-community-tools            Reinstala las herramientas de comunidad elegidas en @latest y repite su conciliación\n                                     aunque la CLI instalada ya esté al día; no desinstala nada antes\n  --claude-orchestrator-modules      Sin efecto, se conserva para scripts existentes: Claude global ya carga el ciclo\n                                     de revisión bajo demanda\n  --dry-run                          Muestra el plan sin ejecutarlo\n  --help, -h                         Muestra esta ayuda\n\nINSTALACIONES AISLADAS (rutas absolutas; sin definir por defecto)\n  YIZ_AI_HOME=<dir>               Estado y respaldos de yiz-ai en lugar de ~/.yiz-ai\n  YIZ_AI_BRAIN_BIN=<archivo>      Usa este ejecutable de yiz-brain en lugar del que está en el PATH o junto a yiz-ai,\n                                     y la detección de dependencias no ejecuta git, curl, node, npm, brew ni go\n\nMODIFICADORES SIN CONSUMIDOR\n  Vuelve a ejecutar yiz-ai install agregando el componente requerido a tu lista,\n  o quita el modificador. Los componentes no se agregan automáticamente.\n")
}

func ParseInstallFlags(args []string) (InstallFlags, error) {
	var opts InstallFlags

	fs := flag.NewFlagSet("install", flag.ContinueOnError)
	fs.SetOutput(ioDiscard{})
	registerListFlag(fs, "agent", &opts.Agents)
	registerListFlag(fs, "agents", &opts.Agents)
	registerListFlag(fs, "component", &opts.Components)
	registerListFlag(fs, "components", &opts.Components)
	registerListFlag(fs, "skill", &opts.Skills)
	registerListFlag(fs, "skills", &opts.Skills)
	fs.StringVar(&opts.Persona, "persona", "", "persona a aplicar")
	fs.StringVar(&opts.Preset, "preset", "", "paquete a aplicar")
	fs.StringVar(&opts.Scope, "scope", "", "alcance de la instalación: global (por defecto) o workspace — env: YIZ_AI_INSTALL_SCOPE")
	fs.StringVar(&opts.OpenCodeBackgroundSubagents, "opencode-background-subagents", "", "--opencode-background-subagents=auto|on|off; env: YIZ_AI_OPENCODE_BACKGROUND_SUBAGENTS; las versiones compatibles usan un lanzador administrado")
	fs.BoolVar(&opts.ClaudeOrchestratorModules, "claude-orchestrator-modules", false, "sin efecto, se conserva para scripts existentes: Claude global ya carga el ciclo de revisión bajo demanda")
	fs.BoolVar(&opts.ForceCommunityTools, "force-community-tools", false, "reinstala las herramientas de comunidad elegidas en @latest y repite su conciliación aunque la CLI instalada esté al día")
	fs.BoolVar(&opts.DryRun, "dry-run", false, "muestra el plan sin ejecutarlo")

	if err := fs.Parse(args); err != nil {
		if !errors.Is(err, flag.ErrHelp) {
			err = fmt.Errorf("%w — ejecuta `yiz-ai install --help` para ver las opciones soportadas", spanishFlagError(err))
		}
		return InstallFlags{}, err
	}

	if fs.NArg() > 0 {
		return InstallFlags{}, fmt.Errorf("argumento de install no esperado %q", fs.Arg(0))
	}
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "opencode-background-subagents":
			opts.OpenCodeBackgroundSubagentsSet = true
		}
	})

	return opts, nil
}

type csvListFlag struct {
	values *[]string
}

func (f csvListFlag) String() string {
	if f.values == nil {
		return ""
	}

	return strings.Join(*f.values, ",")
}

func (f csvListFlag) Set(value string) error {
	for _, part := range strings.Split(value, ",") {
		item := strings.TrimSpace(part)
		if item == "" {
			continue
		}
		*f.values = append(*f.values, item)
	}

	return nil
}

func registerListFlag(fs *flag.FlagSet, name string, values *[]string) {
	fs.Var(csvListFlag{values: values}, name, "`lista` separada por comas")
}

type ioDiscard struct{}

func (ioDiscard) Write(p []byte) (int, error) {
	return len(p), nil
}
