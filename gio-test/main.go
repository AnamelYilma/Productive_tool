// Command gio-test is ProA, the native version of Todo Calendar built with Gio. It works on its own copy of the
// tasks; the current app and its data are only read, once, to make that copy.
package main

import (
	"context"
	"flag"
	"fmt"
	"image/color"
	"log"
	"os"
	"path/filepath"
	"runtime/debug"
	"time"

	"gioui.org/app"
	"gioui.org/font"
	"gioui.org/font/opentype"
	"gioui.org/io/system"
	"gioui.org/op"
	"gioui.org/text"

	"todo-calendar/internal/model"
	"todo-calendar/internal/reminder"
	"todo-calendar/internal/store"
)

func loadFonts() ([]font.FontFace, error) {
	var out []font.FontFace
	// Only these files are loaded: scanning every installed font would cost memory. Ebrima covers Amharic.
	for _, name := range []string{"segoeui.ttf", "seguisb.ttf", "ebrima.ttf"} {
		data, err := os.ReadFile(filepath.Join(os.Getenv("WINDIR"), "Fonts", name))
		if err != nil {
			return nil, err
		}
		faces, err := opentype.ParseCollection(data)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", name, err)
		}
		out = append(out, faces...)
	}
	return out, nil
}

func newShaper(faces []font.FontFace) *text.Shaper {
	return text.NewShaper(text.NoSystemFonts(), text.WithCollection(faces))
}

func run(dbPath string) error {
	source, err := store.DefaultDBPath()
	if err != nil {
		return err
	}
	if dbPath == "" {
		// The folder keeps the name it had before the app was renamed, or people would lose their tasks
		dbPath = filepath.Join(filepath.Dir(filepath.Dir(source)), "TodoCalendarGio", "data.db")
	}
	faces, err := loadFonts()
	if err != nil {
		return err
	}
	st, err := openCopy(source, dbPath)
	if err != nil {
		return err
	}
	defer st.Close()

	u := newUI(st, newShaper(faces), time.Now)
	u.motion, u.systemDark = animationsOn(), systemDark()
	u.applyTheme()
	w := new(app.Window)
	u.wake = w.Invalidate
	w.Option(app.Title("ProA"), app.Size(1180, 760), app.MinSize(340, 340))

	reminders := reminder.New(st, func(t model.Task) {
		if err := notify(t.Title, "Reminder due"); err != nil {
			log.Printf("send windows notification: %v", err)
		}
		u.later(func() { u.remind(t) })
	}, 0)
	defer reminders.Stop()
	go watch(u, time.Now().Format(isoDate), u.systemDark)

	started := false
	var barColor color.NRGBA
	var ops op.Ops
	for {
		switch e := w.Event().(type) {
		case app.DestroyEvent:
			u.save() // an open task editor is saved when the window closes
			u.wake = func() {}
			return e.Err
		case app.Win32ViewEvent:
			u.hwnd = e.HWND
		case app.FrameEvent:
			u.frame(app.NewContext(&ops, e))
			if barColor != pal.rail && u.hwnd != 0 {
				barColor = pal.rail
				// Not from here: it waits for the window, and the window waits for this frame
				go colorTitleBar(u.hwnd, pal.rail, pal.text, pal.border, u.dark())
			}
			e.Frame(&ops)
			if !started {
				started = true // the window is up; the rest can follow
				setupNotifications(func() { w.Perform(system.ActionRaise) })
				reminders.Start(context.Background())
				go u.keepSynced()
			}
		}
	}
}

// watch looks for a new day or another Windows theme, and only then has the window redrawn.
func watch(u *ui, day string, dark bool) {
	for range time.Tick(30 * time.Second) {
		nowDay, nowDark := time.Now().Format(isoDate), systemDark()
		if nowDay == day && nowDark == dark {
			continue
		}
		day, dark = nowDay, nowDark
		u.later(func() {
			u.systemDark = nowDark
			u.checkDate()
			u.refresh()
		})
	}
}

func main() {
	dbPath := flag.String("db", "", "database file to use; a missing one is filled with a copy of the current app's tasks")
	flag.Parse()
	sharpPixels()
	// Collect garbage more often: a little CPU for less RAM
	debug.SetGCPercent(25)
	go func() {
		if err := run(*dbPath); err != nil {
			showError(err)
			log.Fatal(err)
		}
		os.Exit(0)
	}()
	app.Main()
}
