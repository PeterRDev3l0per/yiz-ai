// Package filelock provides one hardened advisory file lock: the lock file is
// opened without following symlinks or reparse points, ownership is the kernel
// lock and never the residue left in the file, and acquisition never blocks.
package filelock

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

const ownerSchema = "yiz-ai.file-lock/v1"

// ErrContended reports that another holder owns the lock.
var ErrContended = errors.New("advisory file lock is held")

// owner is diagnostic metadata only; it is never proof of a current holder.
type owner struct {
	Schema     string    `json:"schema"`
	OwnerID    string    `json:"owner_id"`
	PID        int       `json:"pid"`
	Host       string    `json:"host"`
	AcquiredAt time.Time `json:"acquired_at"`
}

// Lock is a held advisory lock.
type Lock struct{ file *os.File }

// PreAcquisitionError wraps a failure that happened before ownership could be
// decided, such as an unsafe path. It is never contention.
type PreAcquisitionError struct{ Err error }

func (err *PreAcquisitionError) Error() string {
	if err == nil || err.Err == nil {
		return "file lock could not be acquired"
	}
	return fmt.Sprintf("file lock could not be acquired: %v", err.Err)
}

func (err *PreAcquisitionError) Unwrap() error {
	if err == nil {
		return nil
	}
	return err.Err
}

type busyError struct{}

func (busyError) Error() string {
	return fmt.Sprintf("%v; persisted PID and host metadata are not current-holder proof", ErrContended)
}

func (busyError) Unwrap() error { return ErrContended }

// Acquire takes the lock at path without waiting. It creates missing parent
// directories and returns an error wrapping ErrContended when it is held.
func Acquire(path string) (*Lock, error) { return acquire(path) }

func acquire(path string) (*Lock, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, &PreAcquisitionError{Err: err}
	}
	file, err := secureOpen(path)
	if err != nil {
		return nil, &PreAcquisitionError{Err: err}
	}
	locked, err := tryLockFile(file)
	if err != nil {
		_ = file.Close()
		return nil, &PreAcquisitionError{Err: fmt.Errorf("acquire advisory file lock: %w", err)}
	}
	if !locked {
		_ = file.Close()
		return nil, busyError{}
	}
	if err := writeOwner(file); err != nil {
		_ = unlockFile(file)
		_ = file.Close()
		return nil, err
	}
	return &Lock{file: file}, nil
}

func writeOwner(file *os.File) error {
	var token [16]byte
	if _, err := rand.Read(token[:]); err != nil {
		return fmt.Errorf("generate file lock owner: %w", err)
	}
	host, err := os.Hostname()
	if err != nil {
		host = "unknown"
	}
	payload, err := json.Marshal(owner{
		Schema: ownerSchema, OwnerID: hex.EncodeToString(token[:]), PID: os.Getpid(),
		Host: host, AcquiredAt: time.Now().UTC(),
	})
	if err != nil {
		return err
	}
	if err := file.Truncate(0); err != nil {
		return fmt.Errorf("write file lock owner: %w", err)
	}
	if _, err := file.WriteAt(append(payload, '\n'), 0); err != nil {
		return fmt.Errorf("write file lock owner: %w", err)
	}
	if err := file.Sync(); err != nil {
		return fmt.Errorf("write file lock owner: %w", err)
	}
	return nil
}

// Release clears the owner metadata and drops the lock. It is safe to call
// more than once.
func (lock *Lock) Release() error {
	if lock == nil || lock.file == nil {
		return nil
	}
	truncateErr := lock.file.Truncate(0)
	unlockErr := unlockFile(lock.file)
	closeErr := lock.file.Close()
	lock.file = nil
	return errors.Join(truncateErr, unlockErr, closeErr)
}
