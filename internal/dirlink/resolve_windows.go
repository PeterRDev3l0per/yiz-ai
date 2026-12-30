package dirlink

import (
	"os"
	"strings"

	"golang.org/x/sys/windows"
)

// Resolve tells where an existing path really is. EvalSymlinks does not follow
// junctions, so Windows itself is asked.
func Resolve(path string) (string, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return "", &os.PathError{Op: "resolve", Path: path, Err: err}
	}
	handle, err := windows.CreateFile(name, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return "", &os.PathError{Op: "resolve", Path: path, Err: err}
	}
	defer windows.CloseHandle(handle)
	buffer := make([]uint16, 512)
	for {
		size, err := windows.GetFinalPathNameByHandle(handle, &buffer[0], uint32(len(buffer)), 0)
		if err != nil {
			return "", &os.PathError{Op: "resolve", Path: path, Err: err}
		}
		if int(size) < len(buffer) {
			real := windows.UTF16ToString(buffer[:size])
			if share, ok := strings.CutPrefix(real, `\\?\UNC\`); ok {
				return `\\` + share, nil
			}
			return strings.TrimPrefix(real, `\\?\`), nil
		}
		buffer = make([]uint16, size+1)
	}
}
