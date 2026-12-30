// Package engramimport copies the memories of an Engram database into yiz-brain.
package engramimport

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/PeterRDev3l0per/yiz-ai/brain/internal/store"
)

// Options describes one import.
type Options struct {
	From   string // Engram data folder
	DryRun bool
	Config store.Config // destination yiz-brain store
}

// Count summarizes one kind of record.
type Count struct{ Total, New, Updated int }

// Report is the outcome of an import.
type Report struct{ Sessions, Memories, Prompts, Relations Count }

// The file names each program uses inside its data folder.
const (
	sourceDB = "engram.db"
	destDB   = "yiz-brain.db"
)

// Run copies the Engram memories found in opts.From into the yiz-brain database
// described by opts.Config. The source is only ever read: every step works on a
// private copy. A second run merges by sync id, and the newest revision wins.
func Run(ctx context.Context, opts Options) (Report, error) {
	var report Report
	source := filepath.Join(opts.From, sourceDB)
	if info, err := os.Stat(source); err != nil || !info.Mode().IsRegular() {
		return report, fmt.Errorf("no se encontró la base de datos de Engram en %s", source)
	}
	tmp := filepath.Join(opts.Config.DataDir, "tmp")
	if err := os.MkdirAll(tmp, 0o700); err != nil {
		return report, fmt.Errorf("crear la carpeta temporal: %w", err)
	}
	work, err := os.MkdirTemp(tmp, "import-")
	if err != nil {
		return report, fmt.Errorf("crear la carpeta temporal: %w", err)
	}
	defer func() { _ = os.RemoveAll(work) }()

	copied, err := prepareSource(ctx, opts.Config, source, filepath.Join(work, "source"))
	if err != nil {
		return report, err
	}

	// A new database is built aside and published only when it is complete.
	config := opts.Config
	final := filepath.Join(config.DataDir, destDB)
	_, statErr := os.Stat(final)
	fresh := errors.Is(statErr, fs.ErrNotExist)
	if statErr != nil && !fresh {
		return report, fmt.Errorf("revisar %s: %w", final, statErr)
	}
	if fresh {
		config.DataDir = filepath.Join(work, "dest")
	}
	dest, err := store.New(config)
	if err != nil {
		return report, fmt.Errorf("abrir la base de datos de yiz-brain: %w", err)
	}
	report, err = merge(ctx, dest.DB(), copied, opts.DryRun)
	if err == nil && fresh {
		_, err = dest.DB().ExecContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)")
	}
	if closeErr := dest.Close(); err == nil {
		err = closeErr
	}
	if err != nil || !fresh || opts.DryRun {
		return report, err
	}
	built := filepath.Join(config.DataDir, destDB)
	if err := os.Chmod(built, 0o600); err != nil {
		return report, err
	}
	// Link refuses to replace a database another process created meanwhile.
	if err := os.Link(built, final); err != nil {
		return report, fmt.Errorf("publicar la base de datos importada (vuelve a ejecutar el comando): %w", err)
	}
	return report, nil
}

// prepareSource copies the Engram database into dir, checks it and migrates the
// copy. It returns the path of the migrated copy.
func prepareSource(ctx context.Context, config store.Config, source, dir string) (string, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	copied := filepath.Join(dir, destDB)
	if err := copyStable(source, copied); err != nil {
		return "", fmt.Errorf("copiar la base de datos de Engram: %w", err)
	}
	if err := inspect(ctx, copied); err != nil {
		return "", err
	}
	config.DataDir = dir
	migrated, err := store.New(config)
	if err != nil {
		return "", fmt.Errorf("migrar la copia de la base de datos de Engram: %w", err)
	}
	return copied, migrated.Close()
}

// copyStable copies the database and its journals without opening the source.
// Engram may be writing, so it retries until no file changed during the copy.
func copyStable(source, target string) error {
	suffixes := []string{"", "-wal", "-journal"}
	stamp := func() string {
		var out strings.Builder
		for _, suffix := range suffixes {
			if info, err := os.Stat(source + suffix); err == nil {
				fmt.Fprintf(&out, "%s:%d:%d;", suffix, info.Size(), info.ModTime().UnixNano())
			}
		}
		return out.String()
	}
	for range 20 {
		before := stamp()
		for _, suffix := range suffixes {
			if err := os.Remove(target + suffix); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return err
			}
			if err := copyFile(source+suffix, target+suffix); err != nil && !(suffix != "" && errors.Is(err, fs.ErrNotExist)) {
				return err
			}
		}
		if stamp() == before {
			return nil
		}
		time.Sleep(250 * time.Millisecond)
	}
	return errors.New("Engram no dejó de escribir; ciérralo y vuelve a intentarlo")
}

func copyFile(source, target string) (err error) {
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := out.Close(); err == nil {
			err = closeErr
		}
	}()
	_, err = io.Copy(out, in)
	return err
}

// inspect rejects files that are not an Engram database this binary can read,
// and gives records without a sync id a stable one, so a later run matches them.
func inspect(ctx context.Context, path string) error {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return err
	}
	defer db.Close()
	invalid := func(cause error) error {
		return fmt.Errorf("el archivo no es una base de datos de Engram válida: no es una base de datos legible (%v)", cause)
	}
	var check string
	if err := db.QueryRowContext(ctx, "PRAGMA quick_check(1)").Scan(&check); err != nil {
		return invalid(err)
	}
	if check != "ok" {
		return invalid(errors.New(check))
	}
	var version int
	if err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return invalid(err)
	}
	if version > store.SchemaVersion() {
		return fmt.Errorf("la base de datos de Engram es de una versión más nueva (esquema %d) que la que entiende este yiz-brain (esquema %d)", version, store.SchemaVersion())
	}
	var tables int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name IN ('sessions', 'observations')").Scan(&tables); err != nil {
		return invalid(err)
	}
	if tables != 2 {
		return invalid(errors.New("faltan las tablas de Engram"))
	}
	for table, prefix := range map[string]string{"observations": "obs-engram-", "user_prompts": "prompt-engram-"} {
		columns, err := tableColumns(ctx, db, "main", table)
		if err != nil {
			return invalid(err)
		}
		if !slices.Contains(columns, "sync_id") {
			continue
		}
		if _, err := db.ExecContext(ctx, "UPDATE "+table+" SET sync_id = '"+prefix+"' || id || '-' || hex(created_at) WHERE sync_id IS NULL OR sync_id = ''"); err != nil {
			return invalid(err)
		}
	}
	return nil
}

type queryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func tableColumns(ctx context.Context, db queryer, schema, table string) ([]string, error) {
	rows, err := db.QueryContext(ctx, "SELECT name FROM pragma_table_info(?, ?)", table, schema)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var columns []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		columns = append(columns, name)
	}
	return columns, rows.Err()
}
