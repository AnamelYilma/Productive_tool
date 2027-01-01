package main

import (
	"context"
	"errors"
	"image"
	"sync/atomic"
	"time"

	"gioui.org/layout"
	"gioui.org/widget"
)

const cloudConnKey = "cloud_connection" // encrypted

// cloudState is what the Settings page shows and does about the user's own database.
type cloudState struct {
	ed      widget.Editor
	conn    string // connected to this; "" = not connected
	ask     string // no tables there yet; waits for the user's yes to create them
	busy    string // what is happening now
	problem string

	on, failed atomic.Bool // the same, for keepSynced
}

func (u *ui) loadCloud() {
	u.cloud.ed = line(0)
	raw, err := u.st.GetMeta(cloudConnKey)
	if err != nil || raw == "" {
		return
	}
	if u.cloud.conn, err = unprotect(raw); err != nil { // the file came from another PC or Windows user
		u.cloud.conn, u.cloud.problem = "", "Connect again: the saved connection belongs to another PC."
	}
	u.cloud.on.Store(u.cloud.conn != "")
}

// connectCloud tries a database, with its missing tables created if the user agreed to that, and keeps it if it works.
func (u *ui) connectCloud(conn string, create bool) {
	c := &u.cloud
	if c.busy != "" {
		return
	}
	c.problem, c.ask = "", ""
	if _, err := cloudConfig(conn); err != nil {
		c.problem = err.Error()
		return
	}
	c.busy = "Connecting…"
	if create {
		c.busy = "Creating the tables…"
	} else if conn == c.conn {
		c.busy = "Syncing…"
	}
	now := u.clock()
	go func() {
		ctx, stop := context.WithTimeout(context.Background(), time.Minute)
		defer stop()
		var err error
		if create {
			err = createCloudTables(ctx, conn)
		}
		changed := 0
		if err == nil {
			changed, err = syncCloud(ctx, u.st, conn, now)
		}
		u.later(func() { u.cloudDone(conn, changed, err) })
	}()
}

func (u *ui) cloudDone(conn string, changed int, err error) {
	c := &u.cloud
	c.busy = ""
	c.failed.Store(err != nil)
	switch {
	case errors.Is(err, errNoTables):
		c.ask = conn
		return
	case err != nil:
		c.problem = err.Error()
		return
	}
	if c.conn != conn {
		secret, err := protect(conn)
		if err == nil {
			err = u.st.SetMeta(cloudConnKey, secret)
		}
		if err != nil {
			u.fail(err)
			return
		}
		c.conn = conn
		c.ed.SetText("")
		c.on.Store(true)
		u.say(toast{kind: "info", title: "Connected", detail: "Your tasks are synced."}, 4200*time.Millisecond)
	}
	if changed > 0 || u.view == viewSettings {
		u.refresh()
	}
}

func (u *ui) disconnectCloud() {
	if err := u.st.SetMeta(cloudConnKey, ""); err != nil {
		u.fail(err)
		return
	}
	u.cloud.conn, u.cloud.problem, u.cloud.ask = "", "", ""
	u.cloud.on.Store(false)
}

// keepSynced syncs at the start, soon after a change here, and now and then to get changes from other devices.
func (u *ui) keepSynced() {
	const often, seldom, afterFailure = 20 * time.Second, 5 * time.Minute, 2 * time.Minute
	var last time.Time
	for ; ; time.Sleep(often) {
		wait := seldom
		switch {
		case !u.cloud.on.Load():
			continue
		case u.cloud.failed.Load():
			wait = afterFailure
		case time.Since(last) < seldom && unsynced(u.st.DBPath()):
			wait = 0
		}
		if time.Since(last) < wait {
			continue
		}
		last = time.Now()
		u.later(func() {
			if u.cloud.conn != "" && u.cloud.ask == "" {
				u.connectCloud(u.cloud.conn, false)
			}
		})
	}
}

func (u *ui) cloudCard(gtx gc) dims {
	c := &u.cloud
	text := func(s string) layout.FlexChild { return rigid(u.taskTitle(12.5, pal.muted, s, false, 0)) }
	button := func(key, ic, name string, k kind, do func()) layout.FlexChild {
		return rigid(func(gtx gc) dims {
			gtx.Constraints.Min = image.Point{}
			return u.button(gtx, key, ic, name, k, false, do)
		})
	}
	var items []layout.FlexChild
	switch {
	case c.ask != "":
		conn := c.ask
		items = append(items,
			rigid(u.bold(13.5, pal.text, "Create the tables?")), gapY(4),
			text("This database has no tables for ProA yet, or some are missing. The app can create them now, in their own place named todo_calendar. Nothing else in the database is changed."), gapY(12),
			rigid(func(gtx gc) dims {
				return row(gtx, button("cloud-create", "", "Create tables", primary, func() { u.connectCloud(conn, true) }), gapX(10),
					button("cloud-cancel", "", "Cancel", secondary, func() { c.ask = "" }))
			}))
	case c.conn != "":
		last := "Not synced yet"
		if at, err := time.Parse(time.RFC3339, u.info.LastSyncAt); err == nil {
			last = "Last synced " + at.Local().Format("Jan 2, 3:04 PM")
		}
		items = append(items,
			rigid(u.label(13.5, pal.text, "Connected to "+cloudHost(c.conn))), gapY(2), text(last+". Changes are sent by themselves."), gapY(12),
			rigid(func(gtx gc) dims {
				return row(gtx, button("cloud-sync", "sync", "Sync now", primary, func() { u.connectCloud(c.conn, false) }), gapX(10),
					button("cloud-off", "", "Disconnect", secondary, u.disconnectCloud))
			}))
	default:
		connect := func() { u.connectCloud(c.ed.Text(), false) }
		items = append(items,
			rigid(func(gtx gc) dims {
				if submitted(gtx, &c.ed) {
					u.todo = append(u.todo, connect)
				}
				return u.named(gtx, "Connection string", func(gtx gc) dims {
					return u.field(gtx, &c.ed, "postgresql://user:password@host:5432/postgres", 13, inputFrame())
				})
			}), gapY(6),
			text("In Supabase, choose Connect > Session pooler (port 5432) for an IPv4 network. A Direct string also works if your network supports IPv6. Replace the password placeholder. The string is saved encrypted on this PC."), gapY(12),
			rigid(func(gtx gc) dims { return row(gtx, button("cloud-connect", "", "Connect", primary, connect)) }))
	}
	if c.busy != "" {
		items = append(items, gapY(10), text(c.busy))
	} else if c.problem != "" {
		items = append(items, gapY(10), rigid(u.taskTitle(12.5, pal.late, c.problem, false, 0)))
	}
	return column(gtx, items...)
}
