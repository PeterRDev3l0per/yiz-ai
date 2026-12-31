package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/PeterRDev3l0per/yiz-ai/brain/internal/store"
)

// graph is what the yiz-ai panel draws: every live memory and the judged links
// between them.
type graph struct {
	Memories []graphMemory `json:"memories"`
	Links    [][2]int64    `json:"links"`
}

type graphMemory struct {
	ID      int64  `json:"id"`
	Project string `json:"project"`
	Type    string `json:"type"`
	Title   string `json:"title"`
	Text    string `json:"text"`
	Created string `json:"created"`
	Updated string `json:"updated"`
}

func cmdGraph(cfg store.Config) {
	if err := writeGraph(context.Background(), filepath.Join(cfg.DataDir, "yiz-brain.db"), os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "yiz-brain:", err)
		exitFunc(1)
	}
}

// openReadOnly never changes, migrates or creates the database.
func openReadOnly(path string, patience time.Duration) (*sql.DB, error) {
	// A leading slash keeps the drive of Windows in the path, not the authority.
	path = filepath.ToSlash(path)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	dsn := url.URL{Scheme: "file", Path: path, RawQuery: fmt.Sprintf("mode=ro&_pragma=busy_timeout(%d)", patience.Milliseconds())}
	return sql.Open("sqlite", dsn.String())
}

// writeGraph opens the database read-only: drawing the memory never changes,
// migrates or creates it.
func writeGraph(ctx context.Context, path string, out io.Writer) error {
	if _, err := os.Stat(path); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return json.NewEncoder(out).Encode(graph{Memories: []graphMemory{}, Links: [][2]int64{}})
		}
		return err
	}
	db, err := openReadOnly(path, 3*time.Second)
	if err != nil {
		return err
	}
	defer db.Close()

	result := graph{Memories: []graphMemory{}, Links: [][2]int64{}}
	rows, err := db.QueryContext(ctx, `SELECT id, COALESCE(project, ''), type, title, content, created_at, updated_at
		FROM observations WHERE deleted_at IS NULL ORDER BY updated_at DESC, id DESC`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var m graphMemory
		if err := rows.Scan(&m.ID, &m.Project, &m.Type, &m.Title, &m.Text, &m.Created, &m.Updated); err != nil {
			return err
		}
		result.Memories = append(result.Memories, m)
	}
	if err := rows.Err(); err != nil {
		return err
	}

	links, err := db.QueryContext(ctx, `SELECT DISTINCT a.id, b.id FROM memory_relations r
		JOIN observations a ON a.sync_id = r.source_id AND a.deleted_at IS NULL
		JOIN observations b ON b.sync_id = r.target_id AND b.deleted_at IS NULL
		WHERE r.judgment_status = 'judged' AND r.relation <> 'not_conflict' AND a.id <> b.id
		ORDER BY a.id, b.id`)
	if err != nil {
		return err
	}
	defer links.Close()
	for links.Next() {
		var link [2]int64
		if err := links.Scan(&link[0], &link[1]); err != nil {
			return err
		}
		result.Links = append(result.Links, link)
	}
	if err := links.Err(); err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(result)
}
