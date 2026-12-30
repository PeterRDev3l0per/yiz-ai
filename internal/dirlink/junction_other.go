//go:build !windows

package dirlink

import "os"

// Junction links a folder. Only Windows has a kind of its own.
func Junction(source, path string) error { return os.Symlink(source, path) }
