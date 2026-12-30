package engramimport

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
)

// merger runs the merge statements on one connection with the source attached
// as "src", keeping the first error.
type merger struct {
	ctx  context.Context
	conn *sql.Conn
	err  error
}

func (m *merger) exec(query string, args ...any) int {
	if m.err != nil {
		return 0
	}
	result, err := m.conn.ExecContext(m.ctx, query, args...)
	if err != nil {
		m.err = fmt.Errorf("importar: %w", err)
		return 0
	}
	n, err := result.RowsAffected()
	m.err = err
	return int(n)
}

func (m *merger) total(table string) int {
	var n int
	if m.err == nil {
		m.err = m.conn.QueryRowContext(m.ctx, "SELECT COUNT(*) FROM src."+table).Scan(&n)
	}
	return n
}

// columns lists the columns both databases have for table.
func (m *merger) columns(table string) []string {
	if m.err != nil {
		return nil
	}
	dest, err := tableColumns(m.ctx, m.conn, "main", table)
	if err != nil {
		m.err = err
		return nil
	}
	source, err := tableColumns(m.ctx, m.conn, "src", table)
	m.err = err
	return slices.DeleteFunc(dest, func(column string) bool { return !slices.Contains(source, column) })
}

// insertMissing copies the source rows whose sync_id the destination does not
// have. A row keeps its numeric id when it is free; the rest get new ones.
func (m *merger) insertMissing(table, skip string) int {
	columns := m.columns(table)
	if m.err != nil {
		return 0
	}
	others := slices.DeleteFunc(columns, func(column string) bool { return column == "id" })
	list := strings.Join(others, ", ")
	selected := "s." + strings.Join(others, ", s.")
	missing := fmt.Sprintf("NOT EXISTS (SELECT 1 FROM main.%s d WHERE d.sync_id = s.sync_id)", table)
	if skip != "" {
		missing += " AND " + skip
	}
	added := m.exec(fmt.Sprintf("INSERT INTO main.%[1]s (id, %[2]s) SELECT s.id, %[3]s FROM src.%[1]s s WHERE %[4]s AND NOT EXISTS (SELECT 1 FROM main.%[1]s d WHERE d.id = s.id)", table, list, selected, missing))
	return added + m.exec(fmt.Sprintf("INSERT INTO main.%[1]s (%[2]s) SELECT %[3]s FROM src.%[1]s s WHERE %[4]s ORDER BY s.id", table, list, selected, missing))
}

// updateNewer overwrites destination rows with the source revision when the
// source one is newer.
func (m *merger) updateNewer(table, newer string) int {
	columns := m.columns(table)
	if m.err != nil {
		return 0
	}
	columns = slices.DeleteFunc(columns, func(column string) bool {
		return column == "id" || column == "sync_id" || column == "superseded_by_relation_id"
	})
	list := strings.Join(columns, ", ")
	return m.exec(fmt.Sprintf("UPDATE main.%[1]s AS d SET (%[2]s) = (SELECT %[2]s FROM src.%[1]s s WHERE s.sync_id = d.sync_id LIMIT 1) WHERE EXISTS (SELECT 1 FROM src.%[1]s s WHERE s.sync_id = d.sync_id AND %[3]s)", table, list, newer))
}

// merge copies the migrated source database into db in one transaction.
func merge(ctx context.Context, db *sql.DB, source string, dryRun bool) (Report, error) {
	var report Report
	conn, err := db.Conn(ctx)
	if err != nil {
		return report, err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, "ATTACH DATABASE ? AS src", source); err != nil {
		return report, fmt.Errorf("adjuntar la copia de Engram: %w", err)
	}
	defer func() { _, _ = conn.ExecContext(context.Background(), "DETACH DATABASE src") }()
	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return report, fmt.Errorf("iniciar la importación (¿hay otro yiz-brain escribiendo?): %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_, _ = conn.ExecContext(context.Background(), "ROLLBACK")
		}
	}()
	m := &merger{ctx: ctx, conn: conn}

	report.Sessions.Total = m.total("sessions")
	sessionColumns := strings.Join(m.columns("sessions"), ", ")
	report.Sessions.Updated = m.exec(`UPDATE main.sessions AS d SET (ended_at, summary) = (SELECT COALESCE(d.ended_at, s.ended_at), COALESCE(d.summary, s.summary) FROM src.sessions s WHERE s.id = d.id)
		WHERE EXISTS (SELECT 1 FROM src.sessions s WHERE s.id = d.id AND ((d.ended_at IS NULL AND s.ended_at IS NOT NULL) OR (d.summary IS NULL AND s.summary IS NOT NULL)))`)
	report.Sessions.New = m.exec(fmt.Sprintf("INSERT INTO main.sessions (%[1]s) SELECT %[1]s FROM src.sessions s WHERE NOT EXISTS (SELECT 1 FROM main.sessions d WHERE d.id = s.id)", sessionColumns))

	report.Memories.Total = m.total("observations")
	const newerRevision = "(julianday(s.updated_at), s.revision_count) > (julianday(d.updated_at), d.revision_count)"
	report.Memories.Updated = m.updateNewer("observations", newerRevision)
	// A memory removed for good in yiz-brain stays removed.
	report.Memories.New = m.insertMissing("observations", "NOT EXISTS (SELECT 1 FROM main.sync_delete_tombstones t WHERE t.entity = 'observation' AND t.entity_key = s.sync_id AND t.active = 1)")

	report.Prompts.Total = m.total("user_prompts")
	report.Prompts.New = m.insertMissing("user_prompts", "NOT EXISTS (SELECT 1 FROM main.prompt_tombstones t WHERE t.sync_id = s.sync_id)")
	m.exec("INSERT OR IGNORE INTO main.prompt_tombstones (sync_id, session_id, project, deleted_at) SELECT s.sync_id, s.session_id, s.project, s.deleted_at FROM src.prompt_tombstones s WHERE NOT EXISTS (SELECT 1 FROM main.user_prompts p WHERE p.sync_id = s.sync_id)")

	report.Relations.Total = m.total("memory_relations")
	report.Relations.Updated = m.updateNewer("memory_relations", "julianday(s.updated_at) > julianday(d.updated_at)")
	report.Relations.New = m.insertMissing("memory_relations", "")
	// superseded_by_relation_id is a local row id: translate it through sync ids.
	m.exec(`UPDATE main.memory_relations AS d SET superseded_by_relation_id = (
			SELECT n.id FROM src.memory_relations s JOIN src.memory_relations sn ON sn.id = s.superseded_by_relation_id
			JOIN main.memory_relations n ON n.sync_id = sn.sync_id WHERE s.sync_id = d.sync_id)
		WHERE d.sync_id IN (SELECT sync_id FROM src.memory_relations WHERE superseded_by_relation_id IS NOT NULL)`)

	m.exec(`INSERT OR IGNORE INTO main.observation_versions (observation_id, title, content, version, created_at)
		SELECT d.id, v.title, v.content, v.version, v.created_at FROM src.observation_versions v
		JOIN src.observations s ON s.id = v.observation_id JOIN main.observations d ON d.sync_id = s.sync_id`)
	m.exec(`INSERT OR IGNORE INTO main.session_finalizations (session_id, summary_id, summary_sync_id)
		SELECT f.session_id, d.id, f.summary_sync_id FROM src.session_finalizations f
		JOIN main.observations d ON d.sync_id = f.summary_sync_id`)
	m.exec("INSERT OR IGNORE INTO main.project_aliases (kind, alias_key, project) SELECT kind, alias_key, project FROM src.project_aliases")

	if m.err != nil {
		return Report{}, m.err
	}
	if !dryRun {
		if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
			return Report{}, fmt.Errorf("guardar la importación: %w", err)
		}
		committed = true
	}
	return report, nil
}
