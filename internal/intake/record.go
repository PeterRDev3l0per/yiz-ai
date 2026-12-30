package intake

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/PeterRDev3l0per/yiz-ai/internal/components/filemerge"
	"github.com/PeterRDev3l0per/yiz-ai/internal/dirlink"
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
	// Loose means that a link leads out of the folder, where a change would
	// not be noticed. It cannot be approved.
	Loose bool `json:"loose,omitempty"`
}

func (r Record) hash() string {
	if len(r.Units) == 0 {
		return r.ID
	}
	return r.Units[0].Hash
}

// ID is the short name of a fingerprint.
func ID(hash string) string { return hash[:min(12, len(hash))] }

var (
	inUse      = regexp.MustCompile(`^\{"pid":[0-9]{1,10},"procStart":"[0-9]{1,20}"\}$`)
	orphanedAt = regexp.MustCompile(`^[0-9]{1,20}$`)
)

// isMark recognises the notes that Claude Code writes inside a plugin, by
// their exact content: anything else there counts.
func isMark(name, file string) bool {
	name = filepath.ToSlash(name)
	shape := inUse
	if name == ".orphaned_at" {
		shape = orphanedAt
	} else if path.Dir(name) != ".in_use" {
		return false
	}
	data, ok := readFile(file)
	return ok && len(data) < 100 && shape.Match(bytes.TrimSpace(data))
}

// Loose reports whether a link leads out of the folder.
func Loose(root string) bool {
	root, err := dirlink.Resolve(root)
	if err != nil {
		return true
	}
	loose := false
	_ = filepath.WalkDir(root, func(file string, entry fs.DirEntry, err error) error {
		if err == nil && entry.Type()&(fs.ModeSymlink|fs.ModeIrregular) != 0 && leaves(root, file) {
			loose = true
			return filepath.SkipAll
		}
		return nil
	})
	return loose
}

// Fingerprint changes when any file of the folder changes, appears or goes.
func Fingerprint(root string) (string, error) {
	root, err := dirlink.Resolve(root)
	if err != nil {
		return "", err
	}
	sum := sha256.New()
	keepsGit := sync.OnceValue(func() bool { return usesGit(root) })
	err = filepath.WalkDir(root, func(file string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name, err := filepath.Rel(root, file)
		if err != nil {
			return err
		}
		if entry.IsDir() || isMark(name, file) {
			return nil
		}
		if own := gitFile(filepath.ToSlash(name)); own != "" && entry.Type().IsRegular() && gitWrites(own, file) && !keepsGit() {
			return nil
		}
		runs := 0
		one := sha256.New()
		if entry.Type()&fs.ModeSymlink != 0 {
			target, err := os.Readlink(file)
			if err != nil {
				return err
			}
			io.WriteString(one, "link "+target)
		} else if entry.Type().IsRegular() {
			info, err := entry.Info()
			if err != nil {
				return err
			}
			if info.Mode()&0o111 != 0 {
				runs = 1
			}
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
		fmt.Fprintf(sum, "%s\x00%d%x\x00", filepath.ToSlash(name), runs, one.Sum(nil))
		return nil
	})
	if err != nil {
		return "", errRead
	}
	return hex.EncodeToString(sum.Sum(nil)), nil
}

// ServerFingerprint covers the whole entry of an MCP server: a variable or a
// folder can also change what it runs. Only the fingerprint is kept.
func ServerFingerprint(entry map[string]any) string {
	all, _ := json.Marshal(entry) // It came from JSON, and the keys are sorted.
	sum := sha256.Sum256(all)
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
			return errRead
		}
		if entry.IsDir() {
			return nil
		}
		dir, name := filepath.Dir(file), ""
		switch {
		case entry.Name() == "SKILL.md":
			name = "skill:" + filepath.Base(dir)
		case entry.Name() == "plugin.json" && filepath.Base(dir) == ".claude-plugin":
			dir = filepath.Dir(dir)
			var manifest struct{ Name string }
			if data, ok := readFile(file); !ok || json.Unmarshal(decode(data), &manifest) != nil {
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
				if old.hash() == record.hash() && !record.Loose && (record.Verdict < Stop || old.Verdict == Stop) {
					record.Approved = old.Approved
				}
			}
			records = slices.DeleteFunc(records, func(old Record) bool { return old.hash() == record.hash() })
			records = append(records, record)
		}
		return slices.DeleteFunc(records, func(old Record) bool {
			return old.Approved.IsZero() && now().Sub(old.Date) > 30*24*time.Hour
		}), nil
	})
}

// SaveOne saves a review and reports whether the owner had approved it.
func SaveOne(home string, record Record) (bool, error) {
	if err := Save(home, record); err != nil {
		return false, err
	}
	records, err := Records(home)
	at := slices.IndexFunc(records, func(old Record) bool { return old.hash() == record.hash() })
	return err == nil && at >= 0 && !records[at].Approved.IsZero(), err
}

// Approve writes the owner's yes for reviews already made.
func Approve(home string, ids []string, anyway bool) ([]Record, error) {
	var approved []Record
	err := change(home, func(records []Record) ([]Record, error) {
		for _, id := range ids {
			at := -1
			for i, record := range records {
				if len(id) < 12 || !strings.HasPrefix(record.hash(), id) {
					continue
				}
				if at >= 0 {
					return nil, fmt.Errorf("dos revisiones distintas empiezan con la huella %q. Es muy raro y puede ser un engaño: no instales ninguna", id)
				}
				at = i
			}
			if at < 0 {
				return nil, fmt.Errorf("no hay una revisión con la huella %q. Revisa primero la extensión con: yiz-ai revisar <origen>", id)
			}
			if records[at].Loose {
				return nil, fmt.Errorf("la huella %s trae un enlace que sale de su carpeta, y no podría avisarte si cambia. Cambia el enlace por una copia y repite: yiz-ai revisar <carpeta>", id)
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
	// Unreadable means that some file could not be read.
	Unreadable bool
	// Own is what the owner writes. It needs no approval while it is clean.
	Own bool
}

// Label is the name in a form that cannot give orders to who reads it.
func (e Extension) Label() string {
	kind, name, _ := strings.Cut(e.Name, ":")
	return kind + ":" + SafeName(name)
}

// Installed lists the skills, plugins and MCP servers that load now, except
// those skip recognises: what yiz-ai ships. It also marks what the owner writes.
func Installed(home string, skillDirs []string, skip func(*Extension) bool) ([]Extension, error) {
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
	add := func(extension Extension) {
		if slices.ContainsFunc(found, func(other Extension) bool { return other.Name == extension.Name && other.Path == extension.Path }) || skip(&extension) {
			return
		}
		var err error
		if extension.Server != nil {
			extension.Hash = ServerFingerprint(extension.Server)
		} else if extension.Hash, err = Fingerprint(extension.Path); err != nil {
			extension.Unreadable = true
		}
		extension.Approved = hashes[extension.Hash] && (extension.Server != nil || !Loose(extension.Path))
		extension.Changed = !extension.Approved && names[extension.Name]
		found = append(found, extension)
	}
	for _, dir := range skillDirs {
		entries, err := os.ReadDir(dir)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		for _, entry := range entries {
			path := filepath.Join(dir, entry.Name())
			real, err := dirlink.Resolve(path)
			if err != nil {
				continue // A broken link loads nothing.
			}
			if _, err := os.Stat(filepath.Join(real, "SKILL.md")); err != nil {
				continue
			}
			add(Extension{Name: "skill:" + entry.Name(), Path: real})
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
				add(Extension{Name: "plugin:" + name, Path: one.InstallPath})
			}
		}
	}
	for _, file := range []string{".claude.json", filepath.Join(".gemini", "config", "mcp_config.json")} {
		var settings struct {
			Servers map[string]map[string]any `json:"mcpServers"`
		}
		if data, err := os.ReadFile(filepath.Join(home, file)); err == nil && json.Unmarshal(data, &settings) == nil {
			for name, entry := range settings.Servers {
				if entry != nil {
					add(Extension{Name: "mcp:" + name, Server: entry})
				}
			}
		}
	}
	slices.SortFunc(found, func(a, b Extension) int { return strings.Compare(a.Name+a.Path, b.Name+b.Path) })
	return found, nil
}
