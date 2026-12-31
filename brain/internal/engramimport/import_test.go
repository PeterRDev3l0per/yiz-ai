package engramimport

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/PeterRDev3l0per/yiz-ai/brain/internal/store"
)

// open creates or opens a store in dir under the file name yiz-brain uses.
func open(t *testing.T, dir string) *store.Store {
	t.Helper()
	s, err := store.New(store.FallbackConfig(dir))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func save(t *testing.T, s *store.Store, session, title, topic string) int64 {
	t.Helper()
	if err := s.CreateSession(session, "proj", "/work/proj"); err != nil {
		t.Fatal(err)
	}
	id, err := s.AddObservation(store.AddObservationParams{SessionID: session, Type: "decision", Title: title, Content: "content of " + title, Project: "proj", Scope: "project", TopicKey: topic})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func exec(t *testing.T, db *sql.DB, query string, args ...any) {
	t.Helper()
	if _, err := db.Exec(query, args...); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
}

// engramSource builds a synthetic Engram data folder. The store stays open, as a
// running Engram would, so the memories are still in the -wal file.
func engramSource(t *testing.T) (string, *store.Store) {
	t.Helper()
	built := t.TempDir()
	s := open(t, built)
	first := save(t, s, "s1", "first", "topic/one")
	save(t, s, "s1", "second", "")
	if err := s.PinObservation(first); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddPrompt(store.AddPromptParams{SessionID: "s1", Content: "a prompt", Project: "proj"}); err != nil {
		t.Fatal(err)
	}
	a, _ := s.GetObservation(first)
	b, _ := s.GetObservation(first + 1)
	if _, err := s.SaveRelation(store.SaveRelationParams{SyncID: "rel-0000000000000001", SourceID: a.SyncID, TargetID: b.SyncID}); err != nil {
		t.Fatal(err)
	}
	// Give the files Engram's names through links, so writes keep reaching them.
	from := t.TempDir()
	for _, suffix := range []string{"", "-wal", "-shm"} {
		if err := os.Link(filepath.Join(built, "yiz-brain.db"+suffix), filepath.Join(from, "engram.db"+suffix)); err != nil {
			t.Fatal(err)
		}
	}
	return from, s
}

func hashes(t *testing.T, dir string) string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	for _, entry := range entries {
		data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&out, "%s %x\n", entry.Name(), sha256.Sum256(data))
	}
	return out.String()
}

func run(t *testing.T, from, dest string, dryRun bool) Report {
	t.Helper()
	report, err := Run(context.Background(), Options{From: from, DryRun: dryRun, Config: store.FallbackConfig(dest)})
	if err != nil {
		t.Fatal(err)
	}
	return report
}

func dump(t *testing.T, db *sql.DB, query string) string {
	t.Helper()
	rows, err := db.Query(query)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	columns, _ := rows.Columns()
	var out strings.Builder
	for rows.Next() {
		values := make([]any, len(columns))
		for i := range values {
			values[i] = new(sql.NullString)
		}
		if err := rows.Scan(values...); err != nil {
			t.Fatal(err)
		}
		for _, value := range values {
			fmt.Fprintf(&out, "%v|", value.(*sql.NullString).String)
		}
		out.WriteString("\n")
	}
	return out.String()
}

var preserved = []string{
	`SELECT id, project, directory, started_at FROM sessions ORDER BY id`,
	`SELECT id, sync_id, session_id, title, content, project, topic_key, pinned, created_at, updated_at, review_after, expires_at, deleted_at FROM observations ORDER BY id`,
	`SELECT id, sync_id, session_id, content, project, created_at FROM user_prompts ORDER BY id`,
	`SELECT id, sync_id, source_id, target_id, relation, judgment_status FROM memory_relations ORDER BY id`,
}

func TestImportCopiesEverythingAndLeavesTheSourceUntouched(t *testing.T) {
	from, source := engramSource(t)
	dest := filepath.Join(t.TempDir(), "brain")
	before := hashes(t, from)

	report := run(t, from, dest, false)

	want := Report{Sessions: Count{1, 1, 0}, Memories: Count{2, 2, 0}, Prompts: Count{1, 1, 0}, Relations: Count{1, 1, 0}}
	if report != want {
		t.Fatalf("report = %+v, want %+v", report, want)
	}
	if after := hashes(t, from); after != before {
		t.Fatalf("source changed:\n%s\n%s", before, after)
	}
	imported := open(t, dest)
	for _, query := range preserved {
		if got, want := dump(t, imported.DB(), query), dump(t, source.DB(), query); got != want {
			t.Errorf("%s\n got %q\nwant %q", query, got, want)
		}
	}
	if results, err := imported.Search("second", store.SearchOptions{}); err != nil || len(results) != 1 {
		t.Fatalf("search after import = %v, %v", results, err)
	}
	info, err := os.Stat(filepath.Join(dest, "yiz-brain.db"))
	if err != nil || runtime.GOOS != "windows" && info.Mode().Perm()&0o077 != 0 {
		t.Fatalf("database permissions = %v, %v", info.Mode(), err)
	}
	if left, _ := filepath.Glob(filepath.Join(dest, "tmp", "import-*")); len(left) != 0 {
		t.Fatalf("temporary folders left behind: %v", left)
	}
}

func TestImportMergesAgainWithoutLosingMemories(t *testing.T) {
	from, source := engramSource(t)
	dest := t.TempDir()
	run(t, from, dest, false)

	if again := run(t, from, dest, false); again.Memories != (Count{2, 0, 0}) || again.Sessions != (Count{1, 0, 0}) || again.Prompts != (Count{1, 0, 0}) || again.Relations != (Count{1, 0, 0}) {
		t.Fatalf("second run = %+v, want nothing new", again)
	}

	brain := open(t, dest)
	// Each side adds one memory and revises one of the shared ones.
	save(t, brain, "mine", "only in yiz-brain", "")
	save(t, source, "theirs", "only in engram", "")
	exec(t, source.DB(), `UPDATE observations SET content = 'newer in engram', updated_at = '2099-01-01 00:00:00' WHERE title = 'first'`)
	exec(t, brain.DB(), `UPDATE observations SET content = 'newer in yiz-brain', updated_at = '2099-01-01 00:00:00' WHERE title = 'second'`)

	report := run(t, from, dest, false)

	if report.Memories != (Count{3, 1, 1}) || report.Sessions != (Count{2, 1, 0}) {
		t.Fatalf("merge = %+v", report)
	}
	got := dump(t, brain.DB(), `SELECT title, content FROM observations ORDER BY title`)
	want := "first|newer in engram|\nonly in engram|content of only in engram|\nonly in yiz-brain|content of only in yiz-brain|\nsecond|newer in yiz-brain|\n"
	if got != want {
		t.Fatalf("memories = %q, want %q", got, want)
	}
}

func TestImportDoesNotBringBackWhatWasDeletedInYizBrain(t *testing.T) {
	from, _ := engramSource(t)
	dest := t.TempDir()
	run(t, from, dest, false)
	brain := open(t, dest)
	if err := brain.DeleteObservation(2, true); err != nil {
		t.Fatal(err)
	}

	if report := run(t, from, dest, false); report.Memories.New != 0 {
		t.Fatalf("report = %+v, want the deleted memory to stay deleted", report)
	}
}

func TestImportDryRunWritesNothing(t *testing.T) {
	from, _ := engramSource(t)
	dest := filepath.Join(t.TempDir(), "brain")
	if report := run(t, from, dest, true); report.Memories != (Count{2, 2, 0}) {
		t.Fatalf("report = %+v", report)
	}
	if _, err := os.Stat(filepath.Join(dest, "yiz-brain.db")); !os.IsNotExist(err) {
		t.Fatalf("dry run created a database: %v", err)
	}

	existing := t.TempDir()
	save(t, open(t, existing), "mine", "mine", "")
	run(t, from, existing, true)
	if got := dump(t, open(t, existing).DB(), `SELECT COUNT(*) FROM observations`); got != "1|\n" {
		t.Fatalf("dry run changed the database: %q", got)
	}
}

func TestImportGivesOldRecordsAStableIdentity(t *testing.T) {
	from, source := engramSource(t)
	exec(t, source.DB(), `UPDATE observations SET sync_id = NULL`)
	exec(t, source.DB(), `UPDATE user_prompts SET sync_id = ''`)
	dest := t.TempDir()
	run(t, from, dest, false)

	if report := run(t, from, dest, false); report.Memories.New != 0 || report.Prompts.New != 0 {
		t.Fatalf("second run duplicated records without a sync id: %+v", report)
	}
}

func TestImportRejectsBadSources(t *testing.T) {
	garbage := t.TempDir()
	if err := os.WriteFile(filepath.Join(garbage, "engram.db"), []byte("this is not a database, not even close"), 0o600); err != nil {
		t.Fatal(err)
	}
	future, source := engramSource(t)
	exec(t, source.DB(), `PRAGMA user_version = 99`)

	for name, tc := range map[string]struct{ from, want string }{
		"missing":        {t.TempDir(), "no se encontró"},
		"not a database": {garbage, "no es una base de datos"},
		"too new":        {future, "más nueva"},
	} {
		t.Run(name, func(t *testing.T) {
			dest := filepath.Join(t.TempDir(), "brain")
			_, err := Run(context.Background(), Options{From: tc.from, Config: store.FallbackConfig(dest)})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
			if _, statErr := os.Stat(filepath.Join(dest, "yiz-brain.db")); !os.IsNotExist(statErr) {
				t.Fatalf("a failed import left a database behind: %v", statErr)
			}
		})
	}
}
