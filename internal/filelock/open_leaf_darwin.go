//go:build darwin

package filelock

import (
	"errors"

	"golang.org/x/sys/unix"
)

type leafOperation func(parentFD int, name string, flags int, mode uint32) (int, error)

func openLeaf(parentFD int, name string, flags int, mode uint32) (int, error) {
	return openLeafWith(parentFD, name, flags, mode, unix.Openat)
}

func openLeafWith(parentFD int, name string, flags int, mode uint32, openat leafOperation) (int, error) {
	var fd int
	var err error
	for attempt := 0; attempt < 3; attempt++ {
		fd, err = openat(parentFD, name, flags, mode)
		if err == nil || !errors.Is(err, unix.ENOENT) || attempt == 2 {
			return fd, err
		}
	}
	return fd, err
}
