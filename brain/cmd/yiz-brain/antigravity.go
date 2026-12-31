package main

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"time"
)

// antigravityWaits is the number that Antigravity saves for a step that waits
// for its owner. Measured with version 2.43.1; it is not documented.
const antigravityWaits = 9

func cmdAntigravityWaiting() {
	if err := writeAntigravityWaiting(context.Background(), os.Args[2:], os.Stdout); err != nil {
		fatal(err)
	}
}

// writeAntigravityWaiting says whether each conversation waits for its owner.
// It reads the state of the last steps and nothing of what they say. A file
// that is busy, missing or different is left out of the answer.
func writeAntigravityWaiting(ctx context.Context, paths []string, out io.Writer) error {
	found := map[string]bool{}
	for _, path := range paths {
		if waiting, err := antigravityWaiting(ctx, path); err == nil {
			found[path] = waiting
		}
	}
	return json.NewEncoder(out).Encode(found)
}

func antigravityWaiting(ctx context.Context, path string) (waiting bool, err error) {
	if _, err := os.Stat(path); err != nil {
		return false, err
	}
	db, err := openReadOnly(path, 200*time.Millisecond)
	if err != nil {
		return false, err
	}
	defer db.Close()
	err = db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM (SELECT status FROM steps ORDER BY idx DESC LIMIT 20) WHERE status = ?)`, antigravityWaits).Scan(&waiting)
	return waiting, err
}
