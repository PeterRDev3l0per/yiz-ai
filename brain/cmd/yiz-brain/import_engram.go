package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/PeterRDev3l0per/yiz-ai/brain/internal/engramimport"
	"github.com/PeterRDev3l0per/yiz-ai/brain/internal/store"
)

const importEngramUsage = "uso: yiz-brain import-engram [--from <carpeta>] [--dry-run]"

// parseImportEngramArgs reads the flags of import-engram. The default source is
// Engram's data folder, ~/.engram.
func parseImportEngramArgs(args []string) (engramimport.Options, error) {
	var opts engramimport.Options
	for i := 0; i < len(args); i++ {
		switch arg := args[i]; {
		case arg == "--dry-run":
			opts.DryRun = true
		case arg == "--from" && i+1 < len(args):
			i++
			opts.From = args[i]
		case strings.HasPrefix(arg, "--from="):
			opts.From = strings.TrimPrefix(arg, "--from=")
		default:
			return opts, fmt.Errorf("argumento no válido: %s\n%s", arg, importEngramUsage)
		}
	}
	if opts.From == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return opts, errors.New("no se pudo ubicar tu carpeta personal; usa --from <carpeta>")
		}
		opts.From = filepath.Join(home, ".engram")
	}
	return opts, nil
}

func cmdImportEngram(cfg store.Config) {
	opts, err := parseImportEngramArgs(os.Args[2:])
	if err != nil {
		fmt.Fprintln(os.Stderr, "yiz-brain:", err)
		exitFunc(1)
		return
	}
	opts.Config = cfg
	report, err := engramimport.Run(context.Background(), opts)
	if err != nil {
		fmt.Fprintln(os.Stderr, "yiz-brain: no se importó nada:", err)
		exitFunc(1)
		return
	}
	title := "Importación terminada"
	if opts.DryRun {
		title = "Simulación (no se escribió nada)"
	}
	fmt.Printf("%s desde %s\n", title, opts.From)
	line := func(kind, gender string, count engramimport.Count) {
		fmt.Printf("  %s: %d nuev%ss, %d actualizad%ss (%d en Engram)\n", kind, count.New, gender, count.Updated, gender, count.Total)
	}
	line("Sesiones", "a", report.Sessions)
	line("Memorias", "a", report.Memories)
	line("Prompts", "o", report.Prompts)
	line("Relaciones", "a", report.Relations)
}
