package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PeterRDev3l0per/yiz-ai/brain/internal/store"
)

func TestWriteGraphReadsMemoriesAndJudgedLinksOnly(t *testing.T) {
	cfg := testConfig(t)
	s, err := store.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.CreateSession("s1", "demo", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	var ids []int64
	for _, title := range []string{"uno", "dos", "borrada"} {
		id, err := s.AddObservation(store.AddObservationParams{SessionID: "s1", Type: "decision", Title: title, Content: strings.Repeat("texto ", 500) + title, Project: "demo"})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	for _, q := range []string{
		`INSERT INTO memory_relations (sync_id, source_id, target_id, relation, judgment_status) SELECT 'r1', a.sync_id, b.sync_id, 'related', 'judged' FROM observations a, observations b WHERE a.title='uno' AND b.title='dos'`,
		`INSERT INTO memory_relations (sync_id, source_id, target_id, relation, judgment_status) SELECT 'r2', a.sync_id, b.sync_id, 'pending', 'pending' FROM observations a, observations b WHERE a.title='dos' AND b.title='uno'`,
		`UPDATE observations SET deleted_at = datetime('now') WHERE title = 'borrada'`,
	} {
		if _, err := s.DB().Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := writeGraph(context.Background(), filepath.Join(cfg.DataDir, "yiz-brain.db"), &out); err != nil {
		t.Fatal(err)
	}
	var got graph
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Memories) != 2 || got.Memories[0].Project != "demo" || !strings.HasSuffix(got.Memories[0].Text, " dos") {
		t.Fatalf("memories = %+v", got.Memories)
	}
	if len(got.Links) != 1 || got.Links[0] != [2]int64{ids[0], ids[1]} {
		t.Fatalf("links = %v, want one from %d to %d", got.Links, ids[0], ids[1])
	}
}

func TestWriteGraphWithoutADatabaseIsEmptyAndCreatesNothing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "yiz-brain.db")
	var out bytes.Buffer
	if err := writeGraph(context.Background(), path, &out); err != nil {
		t.Fatal(err)
	}
	if out.String() != "{\"memories\":[],\"links\":[]}\n" {
		t.Fatalf("output = %q", out.String())
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("the database was created: %v", err)
	}
}
