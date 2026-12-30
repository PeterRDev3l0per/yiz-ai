// Package dirlink makes and recognises the links that connect the folder of the
// owner. Windows asks for a special right to create symbolic links, but not for
// a junction, which links folders and which Go does not report as a link.
package dirlink

import (
	"fmt"
	"os"
	"runtime"
)

// Is reports whether path is itself a link.
func Is(path string) bool {
	info, err := os.Lstat(path)
	if err != nil {
		return false
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return true
	}
	if info.Mode()&os.ModeIrregular == 0 {
		return false
	}
	_, err = os.Readlink(path)
	return err == nil
}

// Make links path to source.
func Make(source, path string) error {
	err := os.Symlink(source, path)
	if err == nil || runtime.GOOS != "windows" || os.IsExist(err) {
		return err
	}
	info, statErr := os.Stat(source)
	if statErr != nil {
		return err
	}
	if info.IsDir() {
		return Junction(source, path)
	}
	return fmt.Errorf("Windows no permite enlazar el archivo %s: %w. Enciende el modo de desarrollador en Configuración, Sistema, Para desarrolladores, y repite: yiz-ai sync", source, err)
}
