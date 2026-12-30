package app

import (
	"fmt"
	"io"
)

func printHelp(w io.Writer, version string) {
	fmt.Fprintf(w, `yiz-ai — yiz-ai: Ecosystem, Frameworks, Workflows (%s)

USAGE
  yiz-ai                     Launch interactive TUI
  yiz-ai <command> [flags]

COMMANDS
  install      Configure AI coding agents on this machine
  uninstall    Remove yiz-ai managed files from this machine
  sync         Sync agent configs and skills to current version
               GGA preserves existing literal providers; initializes only from mapped agents.
               Missing mappings or unsafe shell config leave config unchanged with guidance.
  codegraph init --cwd <project-root>
               Initialize a project's CodeGraph index; codegraph [init] --help shows local help
  skill-registry refresh [--force] [--quiet] [--no-gitignore] [--cwd <project>]
               Rescan disk skills and update the shared index only when bytes change
  skill-registry list [--json] [--cwd <project>]
               List the same disk skill winners without writing
  update       Check for available updates
  upgrade      Apply updates to managed tools
  restore      Restore a config backup
  doctor       Run ecosystem health diagnostics (bounded tool version probes)
  version      Print version

FLAGS
  --help, -h    Show global help

Run 'yiz-ai help' for this message.
Documentation: https://github.com/Gentleman-Programming/gentle-ai
`, version)
}
