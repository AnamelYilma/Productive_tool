package main

import (
	"fmt"
	"image"
	"os"
	"time"

	"gioui.org/layout"

	"todo-calendar/internal/model"
)

const appVersion = "0.1.1"

func (u *ui) settingsPage(gtx gc) dims {
	card := func(title, desc string, rows ...layout.Widget) layout.Widget {
		return func(gtx gc) dims {
			return layout.Inset{Bottom: 16}.Layout(gtx, func(gtx gc) dims {
				return box(gtx, frame{padX: 20, padY: 18, radius: 9, bg: pal.surface, border: pal.border}, func(gtx gc) dims {
					items := []layout.FlexChild{rigid(u.bold(14.5, pal.text, title)), gapY(8)}
					if desc != "" {
						items = append(items, rigid(u.taskTitle(12.5, pal.muted, desc, false, 0)), gapY(10))
					}
					for i, w := range rows {
						items = append(items, rigid(func(gtx gc) dims {
							if i > 0 && desc == "" {
								fill(gtx, pal.border, image.Rect(0, 0, gtx.Constraints.Max.X, max(1, gtx.Dp(1))), 0)
							}
							return layout.Inset{Top: 10, Bottom: 6}.Layout(gtx, w)
						}))
					}
					return column(gtx, items...)
				})
			})
		}
	}
	setting := func(name, desc string, control layout.Widget) layout.Widget {
		return func(gtx gc) dims {
			text := func(gtx gc) dims {
				return column(gtx, rigid(u.label(13.5, pal.text, name)), gapY(2), rigid(u.taskTitle(12, pal.muted, desc, false, 0)))
			}
			choice := rigid(func(gtx gc) dims { gtx.Constraints.Min = image.Point{}; return control(gtx) })
			if gtx.Constraints.Max.X < gtx.Dp(400) {
				return column(gtx, rigid(text), gapY(8), choice)
			}
			return row(gtx, layout.Flexed(1, text), gapX(16), choice)
		}
	}
	info := func(name, value string) layout.Widget {
		return func(gtx gc) dims {
			return column(gtx, rigid(u.label(11.5, pal.faint, name)), gapY(3), rigid(u.taskTitle(12.5, pal.text, value, false, 0)))
		}
	}
	week := "1"
	if u.settings.WeekStartsOn == 0 {
		week = "0"
	}
	return u.centered(gtx, 720, []layout.Widget{
		func(gtx gc) dims {
			return layout.Inset{Top: 28, Bottom: 18}.Layout(gtx, func(gtx gc) dims {
				return column(gtx, rigid(u.bold(22, pal.text, "Settings")), gapY(3), rigid(u.label(13, pal.muted, "Keep it simple. Everything saves to this device first.")))
			})
		},
		card("Calendar", "",
			setting("Default calendar system", "Switch anytime with the sidebar button or pressing C.", func(gtx gc) dims { return u.systemChoice(gtx, "setting-system") }),
			setting("Show Gregorian dates too", "Small dates beside the Ethiopian calendar.", func(gtx gc) dims {
				return u.toggle(gtx, "setting-second", "Show Gregorian dates too", u.settings.ShowSecondaryCalendar, func() {
					u.saveSettings(func(s *model.Settings) { s.ShowSecondaryCalendar = !s.ShowSecondaryCalendar })
				})
			}),
			setting("Week starts on", "Used in the calendar grid.", func(gtx gc) dims {
				gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(120), gtx.Dp(120)
				return u.dropdown(gtx, "setting-week", "Week starts on", week, inputFrame(), 13, []choice{{"1", "Monday"}, {"0", "Sunday"}}, func(v string) {
					u.saveSettings(func(s *model.Settings) { s.WeekStartsOn = atoi(v) })
				})
			})),
		card("Appearance", "",
			setting("Theme", "Calm warm paper light mode or soft slate dark mode.", func(gtx gc) dims {
				return u.segmented(gtx, "setting-theme", u.settings.Theme, false, []choice{{themeLight, "Light"}, {themeDark, "Dark"}, {themeSystem, "System"}},
					func(v string) { u.saveSettings(func(s *model.Settings) { s.Theme = v }) })
			})),
		card("Local Storage & Backup", "",
			func(gtx gc) dims {
				return layout.Flex{}.Layout(gtx, layout.Flexed(1, info("Database path", u.st.DBPath())), gapX(14),
					rigid(info("Stored tasks", fmt.Sprint(u.info.TaskCount))), gapX(14), rigid(info("Version", appVersion)))
			},
			setting("Export JSON backup", "Download a plain copy of all local tasks and settings.", func(gtx gc) dims {
				return u.button(gtx, "export", "download", "Export JSON Backup", secondary, false, u.exportBackup)
			}),
			setting("Restore from backup", "Adds back tasks and lists that are missing. Tasks you have now are not changed.", func(gtx gc) dims {
				return u.button(gtx, "import", "", "Choose backup file", secondary, false, u.importBackup)
			})),
		card("Sync with your own database", "Optional. The app works offline without it. Connect the same Postgres database on each device, for example a free Supabase project, and your tasks stay the same on all of them.",
			u.cloudCard),
	})
}

func (u *ui) exportBackup() {
	name, owner := "proa-backup-"+u.today+".json", u.hwnd
	data, err := u.st.ExportJSON()
	if err != nil {
		u.fail(err)
		return
	}
	go func() {
		path, err := jsonFileDialog(owner, true, "Export ProA Backup", name)
		if err == nil && path != "" {
			err = os.WriteFile(path, data, 0o600)
		}
		u.later(func() {
			if err != nil {
				u.fail(err)
			} else if path != "" {
				u.say(toast{kind: "info", title: "Backup exported", detail: path}, 4200*time.Millisecond)
			}
		})
	}()
}

func (u *ui) importBackup() {
	owner := u.hwnd
	go func() {
		path, err := jsonFileDialog(owner, false, "Restore ProA Backup", "")
		var data []byte
		if err == nil && path != "" {
			data, err = os.ReadFile(path)
		}
		if err == nil && path == "" {
			return
		}
		u.later(func() {
			if err != nil {
				u.fail(err)
				return
			}
			u.restoreBackup(data)
		})
	}()
}

func (u *ui) restoreBackup(data []byte) {
	added, err := u.st.ImportJSON(data)
	if err != nil {
		u.fail(err)
		return
	}
	u.refresh()
	t := toast{kind: "info", title: fmt.Sprintf("%d tasks restored", added)}
	switch added {
	case 0:
		t.title, t.detail = "Nothing to restore", "Every task in this backup is already here."
	case 1:
		t.title = "1 task restored"
	}
	u.say(t, 4200*time.Millisecond)
}
