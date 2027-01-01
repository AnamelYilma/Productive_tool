package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"todo-calendar/internal/store"
)

// The user's own Postgres database holds a copy of the tasks, in tables apart from everything else in it.
// Every changed row there gets a higher rev, so a device only asks for what is newer than what it has seen.

const (
	cloudIDKey  = "cloud_id"  // which database cloud_rev belongs to
	cloudRevKey = "cloud_rev" // the last rev seen
	lastSyncKey = "last_sync_at"

	// shortcut: a device that was offline for longer than this misses what was finished or deleted meanwhile.
	// Keep more, or compare all ids, if that ever matters.
	cloudRetention = 90 * 24 * time.Hour

	cloudLock = 7203115481 // any number, the same on every device: one sync or table creation at a time
)

type cloudColumn struct {
	name   string
	number bool
}

type cloudTable struct {
	name    string
	columns []cloudColumn // as in the local table, id first
}

// Parents come before the rows that point at them.
var cloudTables = []cloudTable{
	{"lists", cloudColumns("id name sort_order# created_at updated_at deleted_at")},
	{"tasks", cloudColumns("id title note date_type start_date end_date done# completed_at priority recurrence reminder_at " +
		"reminder_sent# sort_order# parent_recur_id list_id recur_day# created_at updated_at deleted_at")},
	{"subtasks", cloudColumns("id task_id title done# sort_order# created_at updated_at deleted_at")},
}

func cloudColumns(names string) []cloudColumn {
	var out []cloudColumn
	for _, n := range strings.Fields(names) {
		name, number := strings.CutSuffix(n, "#")
		out = append(out, cloudColumn{name, number})
	}
	return out
}

func (t cloudTable) list(each func(cloudColumn) string) string {
	var out []string
	for _, c := range t.columns {
		out = append(out, each(c))
	}
	return strings.Join(out, ", ")
}

func (t cloudTable) names() string { return t.list(func(c cloudColumn) string { return c.name }) }

func (t cloudTable) index(name string) int {
	return slices.IndexFunc(t.columns, func(c cloudColumn) bool { return c.name == name })
}

func (c cloudColumn) sqlType() string {
	if c.number {
		return "bigint"
	}
	return "text"
}

// updates sets every column but the id to the new value, in SQLite and in Postgres.
func (t cloudTable) updates() string {
	return cloudTable{columns: t.columns[1:]}.list(func(c cloudColumn) string { return c.name + " = excluded." + c.name })
}

var errNoTables = errors.New("the database has no ProA tables")

// userError is a problem the user can fix, in their words.
type userError string

func (e userError) Error() string { return string(e) }

// cloudConfig checks a connection string. Its errors never contain the password.
func cloudConfig(conn string) (*pgx.ConnConfig, error) {
	conn = strings.TrimSpace(conn)
	if !strings.HasPrefix(conn, "postgres://") && !strings.HasPrefix(conn, "postgresql://") {
		return nil, userError("This is not a connection string. It starts with postgresql://")
	}
	if strings.Contains(strings.ToUpper(conn), "[YOUR-PASSWORD]") || strings.Contains(strings.ToUpper(conn), "[YOUR-DATABASE-PASSWORD]") {
		return nil, userError("Replace the password placeholder with your database password.")
	}
	cfg, err := pgx.ParseConfig(conn)
	if err != nil {
		return nil, userError("This connection string cannot be read. If the password has special characters like @ # / %, choose one with letters and numbers only.")
	}
	if cfg.Host != "localhost" && !net.ParseIP(cfg.Host).IsLoopback() {
		cfg.Fallbacks = slices.DeleteFunc(cfg.Fallbacks, func(f *pgconn.FallbackConfig) bool { return f.TLSConfig == nil })
		if cfg.TLSConfig == nil {
			return nil, userError("This connection is not encrypted. Remove sslmode from the connection string.")
		}
	}
	cfg.ConnectTimeout = 12 * time.Second
	cfg.DefaultQueryExecMode = pgx.QueryExecModeExec // poolers do not keep prepared statements
	return cfg, nil
}

func cloudHost(conn string) string {
	if cfg, err := cloudConfig(conn); err == nil {
		return cfg.Host
	}
	return ""
}

func openCloud(ctx context.Context, conn string) (*pgx.Conn, error) {
	cfg, err := cloudConfig(conn)
	if err != nil {
		return nil, err
	}
	c, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		return nil, explainCloud(err, cfg.Host)
	}
	return c, nil
}

func explainCloud(err error, host string) error {
	var pg *pgconn.PgError
	var network net.Error
	var dns *net.DNSError
	switch {
	case errors.As(err, &pg) && (pg.Code == "28P01" || pg.Code == "28000"):
		return userError("The user name or password is wrong.")
	case errors.As(err, &pg) && strings.Contains(strings.ToLower(pg.Message), "tenant or user not found"):
		return userError("Supabase does not know this user or project. Copy the connection string again.")
	case errors.As(err, &pg):
		return userError("The database refused: " + pg.Message)
	case strings.HasPrefix(host, "db.") && strings.HasSuffix(host, ".supabase.co"):
		return userError("Cannot reach this Supabase direct address. It needs IPv6 unless the project has the IPv4 add-on. In Supabase, choose Connect > Session pooler (port 5432) and copy that connection string.")
	case errors.As(err, &dns), errors.As(err, &network), errors.Is(err, context.DeadlineExceeded):
		return userError("Cannot reach the database. Check your internet and the address.")
	}
	return err
}

// checkCloud reports errNoTables when a table or a column that the app needs is missing.
func checkCloud(ctx context.Context, c *pgx.Conn) error {
	rows, err := c.Query(ctx, `SELECT table_name || '.' || column_name FROM information_schema.columns WHERE table_schema = 'todo_calendar'`)
	if err != nil {
		return err
	}
	found, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	needed := []string{"info.id"}
	for _, t := range cloudTables {
		needed = append(needed, t.name+".rev")
		for _, col := range t.columns {
			needed = append(needed, t.name+"."+col.name)
		}
	}
	for _, n := range needed {
		if !slices.Contains(found, n) {
			return errNoTables
		}
	}
	return nil
}

// createCloudTables adds what is missing. It never changes or removes anything that is there.
func createCloudTables(ctx context.Context, conn string) error {
	c, err := openCloud(ctx, conn)
	if err != nil {
		return err
	}
	defer c.Close(context.Background())
	stmts := []string{
		`CREATE SCHEMA IF NOT EXISTS todo_calendar`,
		`CREATE SEQUENCE IF NOT EXISTS todo_calendar.revs`,
		`CREATE TABLE IF NOT EXISTS todo_calendar.info (id text PRIMARY KEY)`,
		// Closed for everyone but the owner, even if the schema is one day opened to a web API
		`ALTER TABLE todo_calendar.info ENABLE ROW LEVEL SECURITY`,
	}
	for _, t := range cloudTables {
		name := "todo_calendar." + t.name
		stmts = append(stmts, `CREATE TABLE IF NOT EXISTS `+name+` (id text PRIMARY KEY)`)
		for _, col := range append(slices.Clone(t.columns[1:]), cloudColumn{"rev", true}) {
			def := "''"
			if col.number {
				def = "0"
			}
			stmts = append(stmts, fmt.Sprintf(`ALTER TABLE %s ADD COLUMN IF NOT EXISTS %s %s NOT NULL DEFAULT %s`, name, col.name, col.sqlType(), def))
		}
		stmts = append(stmts, `CREATE INDEX IF NOT EXISTS `+t.name+`_rev ON `+name+` (rev)`, `ALTER TABLE `+name+` ENABLE ROW LEVEL SECURITY`)
	}
	err = pgx.BeginFunc(ctx, c, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, int64(cloudLock)); err != nil {
			return err
		}
		for _, s := range stmts {
			if _, err := tx.Exec(ctx, s); err != nil {
				return err
			}
		}
		_, err := tx.Exec(ctx, `INSERT INTO todo_calendar.info (id) SELECT $1 WHERE NOT EXISTS (SELECT 1 FROM todo_calendar.info)`, rand.Text())
		return err
	})
	if err != nil {
		return explainCloud(err, "")
	}
	return nil
}

// openLocal opens the app's own database a second time, so that a slow network never holds up the window.
func openLocal(path string) (*sql.DB, error) {
	u := url.URL{Scheme: "file", Path: "/" + filepath.ToSlash(path), RawQuery: "_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_txlock=immediate"}
	db, err := sql.Open("sqlite", u.String())
	if err == nil {
		db.SetMaxOpenConns(1)
	}
	return db, err
}

// unsynced reports whether something changed here since the last sync.
func unsynced(path string) bool {
	db, err := openLocal(path)
	if err != nil {
		return false
	}
	defer db.Close()
	var n int
	err = db.QueryRow(`SELECT EXISTS (SELECT 1 FROM tasks WHERE dirty = 1) + EXISTS (SELECT 1 FROM subtasks WHERE dirty = 1) + EXISTS (SELECT 1 FROM lists WHERE dirty = 1)`).Scan(&n)
	return err == nil && n > 0
}

type cloudRow struct {
	values []any // string or int64, in the order of the columns
	dirty  bool
}

func (r cloudRow) id() string { return r.values[0].(string) }

type rowScanner interface {
	Query(query string, args ...any) (*sql.Rows, error)
}

func localRows(q rowScanner, t cloudTable) (map[string]cloudRow, error) {
	rows, err := q.Query(`SELECT ` + t.names() + `, dirty FROM ` + t.name)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]cloudRow{}
	for rows.Next() {
		texts, numbers := make([]string, len(t.columns)), make([]int64, len(t.columns))
		into := make([]any, 0, len(t.columns)+1)
		for i, c := range t.columns {
			if c.number {
				into = append(into, &numbers[i])
			} else {
				into = append(into, &texts[i])
			}
		}
		var r cloudRow
		if err := rows.Scan(append(into, &r.dirty)...); err != nil {
			return nil, err
		}
		for i, c := range t.columns {
			if c.number {
				r.values = append(r.values, numbers[i])
			} else {
				r.values = append(r.values, texts[i])
			}
		}
		out[r.id()] = r
	}
	return out, rows.Err()
}

func newer(a, b any) bool {
	x, errX := time.Parse(time.RFC3339, a.(string))
	y, errY := time.Parse(time.RFC3339, b.(string))
	if errX != nil || errY != nil {
		return errX == nil
	}
	return x.After(y)
}

// syncCloud brings this device and the database to the same state and returns how many rows changed here.
// When both changed the same row, the later change wins.
func syncCloud(ctx context.Context, st *store.Store, conn string, now time.Time) (int, error) {
	c, err := openCloud(ctx, conn)
	if err != nil {
		return 0, err
	}
	defer c.Close(context.Background())
	if err := checkCloud(ctx, c); err != nil {
		return 0, err
	}
	db, err := openLocal(st.DBPath())
	if err != nil {
		return 0, err
	}
	defer db.Close()

	var id string
	var rev int64
	before, pulled, pushed := make([]map[string]cloudRow, len(cloudTables)), make([][]cloudRow, len(cloudTables)), make([][]cloudRow, len(cloudTables))
	err = pgx.BeginFunc(ctx, c, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, int64(cloudLock)); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT id FROM todo_calendar.info LIMIT 1`).Scan(&id); err != nil {
			return err
		}
		knownID, err := st.GetMeta(cloudIDKey)
		if err != nil {
			return err
		}
		known := knownID == id
		if known {
			raw, err := st.GetMeta(cloudRevKey)
			if err != nil {
				return err
			}
			if _, err := fmt.Sscan(raw, &rev); err != nil {
				known, rev = false, 0
			}
		}
		since := rev
		for i, t := range cloudTables {
			if before[i], err = localRows(db, t); err != nil {
				return err
			}
			rows, err := tx.Query(ctx, `SELECT `+t.names()+`, rev FROM todo_calendar.`+t.name+` WHERE rev > $1`, since)
			if err != nil {
				return err
			}
			theirs, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) ([]any, error) { return r.Values() })
			if err != nil {
				return err
			}
			updated, seen := t.index("updated_at"), map[string]bool{}
			for _, v := range theirs {
				last := len(v) - 1
				rev = max(rev, v[last].(int64))
				r := cloudRow{values: v[:last]}
				mine, here := before[i][r.id()]
				if here && (mine.dirty || !known) && newer(mine.values[updated], r.values[updated]) {
					continue // ours goes up instead
				}
				seen[r.id()] = true
				if !here || mine.dirty || !slices.Equal(mine.values, r.values) {
					pulled[i] = append(pulled[i], r)
				}
			}
			for id, r := range before[i] {
				// A database not seen before gets everything
				if (r.dirty || !known) && !seen[id] {
					pushed[i] = append(pushed[i], r)
				}
			}
			top, err := pushCloud(ctx, tx, t, pushed[i])
			if err != nil {
				return err
			}
			rev = max(rev, top)
		}
		old := now.Add(-cloudRetention).UTC().Format(time.RFC3339)
		for _, s := range []string{
			`DELETE FROM todo_calendar.tasks WHERE (done = 1 AND completed_at <> '' AND completed_at < $1) OR (deleted_at <> '' AND deleted_at < $1)`,
			`DELETE FROM todo_calendar.subtasks s WHERE (deleted_at <> '' AND deleted_at < $1) OR NOT EXISTS (SELECT 1 FROM todo_calendar.tasks t WHERE t.id = s.task_id)`,
			`DELETE FROM todo_calendar.lists WHERE deleted_at <> '' AND deleted_at < $1`,
		} {
			if _, err := tx.Exec(ctx, s, old); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return 0, explainCloud(err, "")
	}

	// The database has it all now. If this part fails, the next sync simply sends the same rows again.
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	changed := 0
	for i, t := range cloudTables {
		current, err := localRows(tx, t)
		if err != nil {
			return 0, err
		}
		// A row edited while the network was busy stays as it is, marked as changed, for the next sync
		untouched := func(id string) bool {
			was, had := before[i][id]
			is, has := current[id]
			return had == has && (!had || was.dirty == is.dirty && slices.Equal(was.values, is.values))
		}
		insert := `INSERT INTO ` + t.name + ` (` + t.names() + `, dirty) SELECT ` + strings.Repeat("?, ", len(t.columns)) + `0`
		if t.name == "subtasks" {
			insert += ` WHERE EXISTS (SELECT 1 FROM tasks WHERE id = ?2)`
		} else {
			insert += ` WHERE true` // SQLite needs it to tell ON CONFLICT from a join
		}
		insert += ` ON CONFLICT (id) DO UPDATE SET ` + t.updates() + `, dirty = 0`
		for _, r := range pulled[i] {
			if !untouched(r.id()) {
				continue
			}
			if _, err := tx.ExecContext(ctx, insert, r.values...); err != nil {
				return 0, fmt.Errorf("save %s from the database: %w", t.name, err)
			}
			changed++
		}
		for _, r := range pushed[i] {
			if !untouched(r.id()) {
				continue
			}
			if _, err := tx.ExecContext(ctx, `UPDATE `+t.name+` SET dirty = 0 WHERE id = ?`, r.id()); err != nil {
				return 0, err
			}
		}
	}
	for k, v := range map[string]string{cloudIDKey: id, cloudRevKey: fmt.Sprint(rev), lastSyncKey: now.UTC().Format(time.RFC3339)} {
		if _, err := tx.ExecContext(ctx, `INSERT INTO meta (key, value) VALUES (?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value`, k, v); err != nil {
			return 0, err
		}
	}
	return changed, tx.Commit()
}

// pushCloud writes the rows to the database and returns the highest rev they got.
func pushCloud(ctx context.Context, tx pgx.Tx, t cloudTable, rows []cloudRow) (int64, error) {
	if len(rows) == 0 {
		return 0, nil
	}
	list := make([]map[string]any, len(rows))
	for i, r := range rows {
		list[i] = map[string]any{}
		for j, c := range t.columns {
			v := r.values[j]
			if s, ok := v.(string); ok {
				v = strings.ReplaceAll(s, "\x00", "") // Postgres refuses it
			}
			list[i][c.name] = v
		}
	}
	data, err := json.Marshal(list)
	if err != nil {
		return 0, err
	}
	var top int64
	err = tx.QueryRow(ctx, `WITH sent AS (
		INSERT INTO todo_calendar.`+t.name+` (`+t.names()+`, rev)
		SELECT `+t.names()+`, nextval('todo_calendar.revs') FROM json_to_recordset($1::text::json) AS r(`+
		t.list(func(c cloudColumn) string { return c.name + " " + c.sqlType() })+`)
		ON CONFLICT (id) DO UPDATE SET `+t.updates()+`, rev = excluded.rev RETURNING rev)
		SELECT max(rev) FROM sent`, string(data)).Scan(&top)
	return top, err
}
