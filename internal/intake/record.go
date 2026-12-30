package intake

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/PeterRDev3l0per/yiz-ai/internal/components/filemerge"
	"github.com/PeterRDev3l0per/yiz-ai/internal/filelock"
)

// Dir is where the reviews of a person are kept.
func Dir(home string) string { return filepath.Join(home, ".yiz-ai", "revisar") }

// Unit is one thing that can be installed alone, such as a skill of a
// repository that has many.
type Unit struct {
	Name string `json:"name"` // "skill:x", "plugin:x" or "mcp:x"
	Hash string `json:"hash"`
}

// Record is one review.
type Record struct {
	ID       string    `json:"id"`
	Source   string    `json:"source"`
	Pin      string    `json:"pin,omitempty"`
	Verdict  Level     `json:"verdict"`
	Date     time.Time `json:"date"`
	Approved time.Time `json:"approved,omitzero"`
	Units    []Unit    `json:"units"`
}

// ID is the short name of a fingerprint.
func ID(hash string) string { return hash[:min(12, len(hash))] }

// ignored are folders that git and the assistant write next to the content.
var ignored = []string{".git", ".in_use", ".orphaned_at"}

// Fingerprint changes when any file of the folder changes, appears or goes.
func Fingerprint(root string) (string, error) {
	root, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}
	sum := sha256.New()
	err = filepath.WalkDir(root, func(file string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name, err := filepath.Rel(root, file)
		if err != nil {
			return err
		}
		if slices.Contains(ignored, name) {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.IsDir() {
			return nil
		}
		one := sha256.New()
		if entry.Type()&fs.ModeSymlink != 0 {
			target, err := os.Readlink(file)
			if err != nil {
				return err
			}
			io.WriteString(one, "link "+target)
		} else if entry.Type().IsRegular() {
			content, err := os.Open(file)
			if err != nil {
				return err
			}
			_, err = io.Copy(one, content)
			content.Close()
			if err != nil {
				return err
			}
		}
		fmt.Fprintf(sum, "%s\x00%x\x00", filepath.ToSlash(name), one.Sum(nil))
		return nil
	})
	return hex.EncodeToString(sum.Sum(nil)), err
}

// ServerFingerprint covers how an MCP server starts, and never the values of
// its variables, which can be secrets.
func ServerFingerprint(entry map[string]any) string {
	address, _ := entry["url"].(string)
	variables := ""
	if env, ok := entry["env"].(map[string]any); ok {
		var names []string
		for name := range env {
			names = append(names, name)
		}
		slices.Sort(names)
		variables = strings.Join(names, " ")
	}
	sum := sha256.Sum256([]byte(commandLine(entry) + "\x00" + address + "\x00" + variables))
	return hex.EncodeToString(sum[:])
}

// Units lists the root and every skill and plugin inside it.
func Units(root string) ([]Unit, error) {
	hash, err := Fingerprint(root)
	if err != nil {
		return nil, err
	}
	units := []Unit{{"todo", hash}}
	err = filepath.WalkDir(root, func(file string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if entry.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		dir, name := filepath.Dir(file), ""
		switch {
		case entry.Name() == "SKILL.md":
			name = "skill:" + filepath.Base(dir)
		case entry.Name() == "plugin.json" && filepath.Base(dir) == ".claude-plugin":
			dir = filepath.Dir(dir)
			var manifest struct{ Name string }
			if data, err := os.ReadFile(file); err != nil || json.Unmarshal(data, &manifest) != nil {
				return nil
			}
			name = "plugin:" + manifest.Name
		default:
			return nil
		}
		hash, err := Fingerprint(dir)
		units = append(units, Unit{name, hash})
		return err
	})
	return units, err
}

func recordsPath(home string) string { return filepath.Join(Dir(home), "registro.json") }

// Records returns every review kept, oldest first.
func Records(home string) ([]Record, error) {
	data, err := os.ReadFile(recordsPath(home))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	var records []Record
	if err := json.Unmarshal(data, &records); err != nil {
		return nil, fmt.Errorf("el registro de revisiones está dañado: %s. Muévelo a otro lugar y vuelve a revisar tus extensiones", recordsPath(home))
	}
	return records, nil
}

func change(home string, edit func([]Record) ([]Record, error)) error {
	var lock *filelock.Lock
	for wait := 0; ; wait++ {
		var err error
		if lock, err = filelock.Acquire(recordsPath(home) + ".lock"); err == nil {
			break
		} else if !errors.Is(err, filelock.ErrContended) || wait == 50 {
			return fmt.Errorf("guardar la revisión: %w", err)
		}
		time.Sleep(100 * time.Millisecond)
	}
	defer lock.Release()
	records, err := Records(home)
	if err != nil {
		return err
	}
	if records, err = edit(records); err != nil {
		return err
	}
	data, err := json.MarshalIndent(records, "", "  ")
	if err != nil {
		return err
	}
	_, err = filemerge.WriteFileAtomic(recordsPath(home), append(data, '\n'), 0o600)
	return err
}

// Save keeps reviews. Reviewing the same content again does not remove its
// approval, and one that nobody approved is forgotten after a month.
func Save(home string, reviewed ...Record) error {
	return change(home, func(records []Record) ([]Record, error) {
		for _, record := range reviewed {
			for _, old := range records {
				if old.ID == record.ID && (record.Verdict < Stop || old.Verdict == Stop) {
					record.Approved = old.Approved
				}
			}
			records = slices.DeleteFunc(records, func(old Record) bool { return old.ID == record.ID })
			records = append(records, record)
		}
		return slices.DeleteFunc(records, func(old Record) bool {
			return old.Approved.IsZero() && now().Sub(old.Date) > 30*24*time.Hour
		}), nil
	})
}

// Approve writes the owner's yes for reviews already made.
func Approve(home string, ids []string, anyway bool) ([]Record, error) {
	var approved []Record
	err := change(home, func(records []Record) ([]Record, error) {
		for _, id := range ids {
			at := slices.IndexFunc(records, func(record Record) bool { return record.ID == id })
			if at < 0 {
				return nil, fmt.Errorf("no hay una revisión con la huella %q. Revisa primero la extensión con: yiz-ai revisar <origen>", id)
			}
			if records[at].Verdict == Stop && !anyway {
				return nil, fmt.Errorf("la huella %s no pasó la revisión. Si el dueño leyó los motivos y aun así la quiere: yiz-ai revisar aprobar %s --aun-asi", id, id)
			}
			records[at].Approved = now().UTC().Truncate(time.Second)
			approved = append(approved, records[at])
		}
		return records, nil
	})
	return approved, err
}

// Extension is something an assistant loads now.
type Extension struct {
	Name, Path, Hash string
	// Server is the configuration of an MCP server; it has no path.
	Server            map[string]any
	Approved, Changed bool
}

// Label is the name in a form that cannot give orders to who reads it.
func (e Extension) Label() string {
	kind, name, _ := strings.Cut(e.Name, ":")
	return kind + ":" + place(name, 0)
}

// Installed lists the skills, plugins and MCP servers that load now, except
// those skip recognises: what yiz-ai ships and what the owner writes.
func Installed(home string, skillDirs []string, skip func(name, path string) bool) ([]Extension, error) {
	records, err := Records(home)
	if err != nil {
		return nil, err
	}
	hashes, names := map[string]bool{}, map[string]bool{}
	for _, record := range records {
		if !record.Approved.IsZero() {
			for _, unit := range record.Units {
				hashes[unit.Hash], names[unit.Name] = true, true
			}
		}
	}
	var found []Extension
	add := func(extension Extension) error {
		if slices.ContainsFunc(found, func(other Extension) bool { return other.Name == extension.Name && other.Path == extension.Path }) {
			return nil
		}
		var err error
		if extension.Server != nil {
			extension.Hash = ServerFingerprint(extension.Server)
		} else if extension.Hash, err = Fingerprint(extension.Path); err != nil {
			return fmt.Errorf("leer %s: %w", extension.Path, err)
		}
		extension.Approved = hashes[extension.Hash]
		extension.Changed = !extension.Approved && names[extension.Name]
		found = append(found, extension)
		return nil
	}
	for _, dir := range skillDirs {
		entries, err := os.ReadDir(dir)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		for _, entry := range entries {
			path := filepath.Join(dir, entry.Name())
			real, err := filepath.EvalSymlinks(path)
			if err != nil {
				continue // A broken link loads nothing.
			}
			if _, err := os.Stat(filepath.Join(real, "SKILL.md")); err != nil || skip(entry.Name(), real) {
				continue
			}
			if err := add(Extension{Name: "skill:" + entry.Name(), Path: real}); err != nil {
				return nil, err
			}
		}
	}

	var plugins struct {
		Plugins map[string][]struct {
			InstallPath string `json:"installPath"`
		} `json:"plugins"`
	}
	if data, err := os.ReadFile(filepath.Join(home, ".claude", "plugins", "installed_plugins.json")); err == nil && json.Unmarshal(data, &plugins) == nil {
		for name, places := range plugins.Plugins {
			name, _, _ = strings.Cut(name, "@")
			for _, one := range places {
				if info, err := os.Stat(one.InstallPath); err != nil || !info.IsDir() {
					continue
				}
				if err := add(Extension{Name: "plugin:" + name, Path: one.InstallPath}); err != nil {
					return nil, err
				}
			}
		}
	}
	var settings struct {
		Servers map[string]map[string]any `json:"mcpServers"`
	}
	if data, err := os.ReadFile(filepath.Join(home, ".claude.json")); err == nil && json.Unmarshal(data, &settings) == nil {
		for name, entry := range settings.Servers {
			if entry == nil || skip("mcp:"+name, commandLine(entry)) {
				continue
			}
			if err := add(Extension{Name: "mcp:" + name, Server: entry}); err != nil {
				return nil, err
			}
		}
	}
	slices.SortFunc(found, func(a, b Extension) int { return strings.Compare(a.Name+a.Path, b.Name+b.Path) })
	return found, nil
}
