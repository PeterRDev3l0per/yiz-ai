package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestAntigravityWaitingReadsOnlyTheState(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a b#1.db") // a name that a URL would cut
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(filepath.Join(dir, "app.db"))+"?_pragma=journal_mode(WAL)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE steps (idx integer PRIMARY KEY, status integer NOT NULL DEFAULT 0, step_payload blob); INSERT INTO steps VALUES (1, 3, 'x'), (2, 9, 'x')`); err != nil {
		t.Fatal(err)
	}
	live := filepath.Join(dir, "app.db")
	other := filepath.Join(dir, "other.db")
	if err := os.WriteFile(other, []byte("this is not a database, it is a text"), 0o600); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(dir, "missing.db")
	ask := func(paths ...string) map[string]bool {
		t.Helper()
		var out bytes.Buffer
		if err := writeAntigravityWaiting(context.Background(), paths, &out); err != nil {
			t.Fatal(err)
		}
		got := map[string]bool{}
		if err := json.Unmarshal(out.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		return got
	}

	got := ask(live, other, missing)
	if waiting, known := got[live]; !waiting || !known || len(got) != 1 {
		t.Fatalf("got %v, want only %s waiting", got, live)
	}
	if _, err := os.Stat(missing); err == nil {
		t.Error("it created a database")
	}
	// The app writes while the panel looks.
	if _, err := db.Exec(`UPDATE steps SET status = 3 WHERE idx = 2`); err != nil {
		t.Fatal(err)
	}
	if waiting, known := ask(live)[live]; waiting || !known {
		t.Errorf("after the answer = %v %v", waiting, known)
	}
	if _, err := db.Exec(`VACUUM INTO ?`, path); err != nil {
		t.Fatal(err)
	}
	if _, known := ask(path)[path]; !known {
		t.Error("a name with spaces was not read")
	}
}
