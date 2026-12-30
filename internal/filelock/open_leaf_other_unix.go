//go:build unix && !darwin

package filelock

import "golang.org/x/sys/unix"

func openLeaf(parentFD int, name string, flags int, mode uint32) (int, error) {
	return unix.Openat(parentFD, name, flags, mode)
}
