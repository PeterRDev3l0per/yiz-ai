//go:build unix

package filelock

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

func secureOpen(path string) (*os.File, error) {
	runBeforeOpen(path)

	absPath, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	parentFD, err := openParent(filepath.Dir(absPath))
	if err != nil {
		return nil, err
	}
	defer unix.Close(parentFD)

	fd, err := openLeaf(parentFD, filepath.Base(absPath), unix.O_RDWR|unix.O_CREAT|unix.O_CLOEXEC|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0o600)
	if err != nil {
		return nil, err
	}

	var stat unix.Stat_t
	if err := unix.Fstat(fd, &stat); err != nil {
		_ = unix.Close(fd)
		return nil, err
	}
	if stat.Mode&unix.S_IFMT != unix.S_IFREG {
		_ = unix.Close(fd)
		return nil, fmt.Errorf("file lock %q is not a regular file", path)
	}

	return os.NewFile(uintptr(fd), path), nil
}

// openParent walks from the filesystem root to path, opening every component
// with O_NOFOLLOW so a symlinked component is refused instead of traversed.
func openParent(path string) (int, error) {
	fd, err := unix.Open(string(filepath.Separator), secureDirectoryOpenFlags(), 0)
	if err != nil {
		return -1, err
	}
	for _, component := range strings.Split(strings.TrimPrefix(path, string(filepath.Separator)), string(filepath.Separator)) {
		if component == "" || component == "." {
			continue
		}
		nextFD, err := unix.Openat(fd, component, secureDirectoryOpenFlags()|unix.O_NOFOLLOW, 0)
		if err != nil {
			_ = unix.Close(fd)
			return -1, err
		}
		_ = unix.Close(fd)
		fd = nextFD
	}
	return fd, nil
}
