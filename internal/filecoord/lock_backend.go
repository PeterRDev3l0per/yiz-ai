package filecoord

import (
	"errors"
	"os"

	"github.com/gentleman-programming/gentle-ai/v5/internal/filelock"
)

// acquireCooperativeLock backs the cooperative contract with filelock, the one
// hardened lock mechanism in the product. Symlinked roots and lock paths are
// rejected by its open walk, so callers must pass canonical lock roots.
func acquireCooperativeLock(path string) (*Lease, error) {
	lock, err := filelock.Acquire(path)
	if err != nil {
		if errors.Is(err, filelock.ErrContended) {
			return nil, &BusyError{Cause: err}
		}
		return nil, &OperationalError{Cause: err}
	}
	return &Lease{unlock: func(*os.File) error { return lock.Release() }}, nil
}
