// Package nativeagents installs and owns the native sub-agent files yiz-ai
// ships: the Judgment Day agents.
package nativeagents

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/PeterRDev3l0per/yiz-ai/internal/managedownership"
	"github.com/PeterRDev3l0per/yiz-ai/internal/model"
)

// OwnershipLedgerFilename identifies the native rendered-agent ownership record.
const OwnershipLedgerFilename = ".yiz-ai-native-agent-ownership.json"

// The shared managed-ownership ledger reads and validates the native-agent
// ledger; these wrappers keep the installer reading as it did before the move.
const ownershipVersion = managedownership.Version

// ownershipLedger stays a package type so JSON decode errors keep naming it.
type ownershipLedger struct {
	Version int               `json:"version"`
	Files   map[string]string `json:"files"`
}

func installedHash(data []byte) string { return managedownership.Hash(data) }

func readOwnership(path string, names []string) (ownershipLedger, bool, error) {
	return managedownership.Read[ownershipLedger](path, names)
}

func nativeFile(path string) ([]byte, bool, error) {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("stat native agent %s: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return nil, false, fmt.Errorf("native agent is not a regular file: %s", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, false, fmt.Errorf("read native agent %s: %w", path, err)
	}
	return data, true, nil
}

func ledgerPath(dir string) string { return filepath.Join(dir, OwnershipLedgerFilename) }

// OwnedFile is an installed agent and the hash of the bytes this program wrote.
type OwnedFile struct {
	Path string
	hash string
}

// Unchanged reports whether the file still has the bytes this program wrote.
func (f OwnedFile) Unchanged() (bool, error) {
	data, exists, err := nativeFile(f.Path)
	return exists && installedHash(data) == f.hash, err
}

// Owned lists the agents this program recorded in dir and the path of the
// record itself, which is empty when there is none.
func Owned(dir string, agent model.AgentID) (files []OwnedFile, ledgerFile string, err error) {
	path := ledgerPath(dir)
	ledger, exists, err := readOwnership(path, NativeAgentFileNames(agent))
	if err != nil || !exists {
		return nil, "", err
	}
	for name, hash := range ledger.Files {
		files = append(files, OwnedFile{Path: filepath.Join(dir, name), hash: hash})
	}
	return files, path, nil
}
