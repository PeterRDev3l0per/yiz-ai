//go:build !windows

package dirlink

import "path/filepath"

// Resolve tells where an existing path really is.
func Resolve(path string) (string, error) { return filepath.EvalSymlinks(path) }
