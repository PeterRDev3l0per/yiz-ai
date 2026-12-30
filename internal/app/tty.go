package app

import "github.com/mattn/go-isatty"

// isTerminal reports whether fd belongs to a native or Cygwin/MSYS2 terminal.
func isTerminal(fd uintptr) bool {
	return isatty.IsTerminal(fd) || isatty.IsCygwinTerminal(fd)
}

// isattyFn is a package-level var for TTY detection, injectable for tests.
var isattyFn = isTerminal
