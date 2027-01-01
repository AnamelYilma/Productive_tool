package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"todo-calendar/internal/model"
	"todo-calendar/internal/store"
)

func TestCloudConfig(t *testing.T) {
	for conn, want := range map[string]string{
		"https://abc.supabase.co": "starts with postgresql://",
		"postgresql://postgres:[YOUR-PASSWORD]@h.example:5432/postgres":          "Replace the password placeholder",
		"postgresql://postgres:[YOUR-DATABASE-PASSWORD]@h.example:5432/postgres": "Replace the password placeholder",
		"postgresql://u:hush%@h.example:5432/postgres":                           "cannot be read",
		"postgresql://u:hush@h.example:5432/postgres?sslmode=disable":            "not encrypted",
	} {
		if _, err := cloudConfig(conn); err == nil || !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), "hush") {
			t.Errorf("%s: %v", conn, err)
		}
	}
	cfg, err := cloudConfig(" postgresql://u:hush@h.example:5432/postgres\n")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range cfg.Fallbacks {
		if f.TLSConfig == nil {
			t.Error("the password could be sent without encryption")
		}
	}
	if cfg.TLSConfig == nil {
		t.Error("not encrypted")
	}
	direct, err := cloudConfig("postgresql://postgres:secret@db.example.supabase.co:5432/postgres")
	if err != nil || direct.Host != "db.example.supabase.co" {
		t.Errorf("direct Supabase connection string rejected: %v", err)
	}
}

func TestProtect(t *testing.T) {
	kept, err := protect("postgresql://u:hush@h/db")
	if err != nil || strings.Contains(kept, "hush") {
		t.Fatalf("%q, %v", kept, err)
	}
	if got, err := unprotect(kept); err != nil || got != "postgresql://u:hush@h/db" {
		t.Errorf("%q, %v", got, err)
	}
}

// TestCloudSync needs an empty Postgres database: its todo_calendar tables are removed.
func TestCloudSync(t *testing.T) {
	conn := os.Getenv("TODO_TEST_POSTGRES")
	if conn == "" {
		t.Skip("set TODO_TEST_POSTGRES to a throwaway database")
	}
	ctx := context.Background()
	remote := func(sql string, args ...any) {
		t.Helper()
		c, err := openCloud(ctx, conn)
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close(ctx)
		if _, err := c.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	remote(`DROP SCHEMA IF EXISTS todo_calendar CASCADE`)
	device := func() *store.Store {
		st, err := store.Open(filepath.Join(t.TempDir(), "data.db"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { st.Close() })
		return st
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now()
	sync := func(st *store.Store) int {
		t.Helper()
		n, err := syncCloud(ctx, st, conn, now)
		must(err)
		if unsynced(st.DBPath()) {
			t.Error("still marked as changed after a sync")
		}
		return n
	}
	titles := func(st *store.Store) string {
		t.Helper()
		tasks, err := st.ListAllTasks()
		must(err)
		var out []string
		for _, x := range tasks {
			s := x.Title
			if x.Done {
				s += "+"
			}
			for _, sub := range x.Subtasks {
				s += "/" + sub.Title
			}
			out = append(out, s)
		}
		slices.Sort(out) // tasks made in the same second have no fixed order
		return strings.Join(out, ",")
	}
	expect := func(st *store.Store, want string) {
		t.Helper()
		if got := titles(st); got != want {
			t.Errorf("tasks = %q, want %q", got, want)
		}
	}

	a, b := device(), device()
	list, err := a.CreateList("ሥራ")
	must(err)
	milk, err := a.CreateTask(model.TaskInput{Title: "ወተት 'x' \"y\" \\", StartDate: "2026-12-31", ListID: list.ID})
	must(err)
	_, err = a.AddSubtask(milk.ID, "two")
	must(err)

	// Nothing is written before the user agreed
	if _, err := syncCloud(ctx, a, conn, now); !errors.Is(err, errNoTables) {
		t.Fatalf("empty database: %v", err)
	}
	must(createCloudTables(ctx, conn))
	must(createCloudTables(ctx, conn)) // harmless the second time
	remote(`ALTER TABLE todo_calendar.tasks DROP COLUMN note`)
	if _, err := syncCloud(ctx, a, conn, now); !errors.Is(err, errNoTables) {
		t.Fatalf("missing column: %v", err)
	}
	must(createCloudTables(ctx, conn))

	sync(a)
	if n := sync(b); n != 3 {
		t.Errorf("second device got %d rows, want 3", n)
	}
	expect(b, titles(a))
	if got, err := b.GetTask(milk.ID); err != nil || got.ListID != list.ID || got.StartDate != "2026-12-31" {
		t.Errorf("task = %+v, %v", got, err)
	}
	if n := sync(a) + sync(b); n != 0 {
		t.Errorf("%d rows moved without a change", n)
	}

	// Both change the same task: the later change wins on both, whoever syncs first
	edit := func(st *store.Store, title string, at time.Time) {
		t.Helper()
		db, err := openLocal(st.DBPath())
		must(err)
		defer db.Close()
		_, err = db.Exec(`UPDATE tasks SET title = ?, updated_at = ?, dirty = 1 WHERE id = ?`, title, at.UTC().Format(time.RFC3339), milk.ID)
		must(err)
	}
	edit(a, "older", now.Add(time.Minute))
	edit(b, "newer", now.Add(2*time.Minute))
	sync(b)
	sync(a)
	expect(a, "newer/two")
	edit(a, "older again", now.Add(3*time.Minute))
	edit(b, "newest", now.Add(4*time.Minute))
	sync(a)
	sync(b)
	sync(a)
	expect(a, "newest/two")
	expect(b, "newest/two")

	// Adding on both sides, finishing, deleting
	_, err = a.CreateTask(model.TaskInput{Title: "from a"})
	must(err)
	other, err := b.CreateTask(model.TaskInput{Title: "from b"})
	must(err)
	sync(a)
	sync(b)
	sync(a)
	if titles(a) != titles(b) || strings.Count(titles(a), ",") != 2 {
		t.Errorf("a = %q, b = %q", titles(a), titles(b))
	}
	_, err = a.ToggleTaskDone(other.ID, "2026-12-31")
	must(err)
	must(a.DeleteTask(milk.ID))
	sync(a)
	sync(b)
	if got := titles(b); strings.Contains(got, "newest") || !strings.Contains(got, "from b+") {
		t.Errorf("after finishing and deleting: %q", got)
	}

	// Another database gets everything, also what was synced before
	remote(`DROP SCHEMA todo_calendar CASCADE`)
	must(createCloudTables(ctx, conn))
	sync(a)
	c := device()
	sync(c)
	expect(c, titles(a))

	// Old finished and deleted tasks leave the database, not the devices
	now = now.Add(cloudRetention + time.Hour)
	sync(a)
	d := device()
	sync(d)
	expect(d, "from a")
	expect(a, titles(c))
}

func TestAutoSync(t *testing.T) {
	u := newTester(t).u
	if u.syncDue(time.Hour) {
		t.Fatal("sync attempted while disconnected")
	}
	u.cloud.on.Store(true)
	if !u.syncDue(5*time.Minute) || u.syncDue(20*time.Second) {
		t.Fatal("incorrect idle sync schedule")
	}
	if _, err := u.st.CreateTask(model.TaskInput{Title: "offline edit"}); err != nil {
		t.Fatal(err)
	}
	if !u.syncDue(20 * time.Second) {
		t.Fatal("new task did not trigger sync")
	}
	u.cloud.failed.Store(true)
	if u.syncDue(time.Minute) || !u.syncDue(2*time.Minute) {
		t.Fatal("incorrect retry schedule")
	}
}

func TestCloudSettings(t *testing.T) {
	x := newTester(t)
	x.u.goTo(viewSettings, "")
	x.frames()
	x.u.connectCloud("nonsense", false)
	if x.u.cloud.problem == "" || x.u.cloud.busy != "" {
		t.Error("a wrong connection string was not refused")
	}
	// No tables: ask first. Cancel forgets it.
	const conn = "postgresql://u:hush@localhost:5432/db"
	for _, status := range []string{"Connecting…", "Creating tables…", "Syncing…"} {
		x.u.cloud.busy = status
		x.frames()
		if _, ok := x.find(status); !ok {
			t.Fatalf("missing progress for %s", status)
		}
	}
	x.u.goTo(viewHome, "")
	x.u.cloudDone(conn, 0, errNoTables)
	x.u.goTo(viewSettings, "")
	x.frames()
	if x.u.cloud.ask != conn || x.u.cloud.conn != "" {
		t.Errorf("state = %+v", x.u.cloud.ask)
	}
	x.u.pageList.Position.First = 4
	x.frames()
	x.click("Cancel")
	if x.u.cloud.ask != "" {
		t.Error("Cancel did not close the question")
	}
	x.u.cloudDone(conn, 0, nil)
	x.frames()
	raw, _ := x.u.st.GetMeta(cloudConnKey)
	if data, err := x.u.st.ExportJSON(); err != nil || raw == "" || strings.Contains(raw+string(data), "hush") {
		t.Errorf("the connection is not stored safely: %q %v", raw, err)
	}
	x.u.cloud.conn = ""
	x.u.loadCloud()
	if x.u.cloud.conn != conn || !x.u.cloud.on.Load() {
		t.Error("the connection is lost after a restart")
	}
	x.click("Disconnect")
	if raw, _ := x.u.st.GetMeta(cloudConnKey); raw != "" || x.u.cloud.on.Load() {
		t.Error("still connected")
	}
}
