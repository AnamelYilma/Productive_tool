package main

import (
	"fmt"
	"image"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"todo-calendar/internal/model"
)

// navItem is one line of the sidebar. A one-letter end is drawn as a shortcut key.
func (u *ui) navItem(gtx gc, key, ic, text, end string, active bool, do func()) dims {
	return u.press(gtx, key, text, do, func(gtx gc, hover bool) dims {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		f, ink, iconInk, label := frame{h: 34, padX: 10, radius: 6}, pal.muted, pal.muted, u.label
		if hover {
			f.bg, ink, iconInk = pal.hover, pal.text, pal.text
		}
		if active {
			f.bg, f.border, ink, iconInk, label = pal.elev, pal.strong, pal.text, pal.accent, u.bold
		}
		return box(gtx, f, func(gtx gc) dims {
			return row(gtx,
				rigid(func(gtx gc) dims { return icon(gtx, ic, 16, iconInk) }), gapX(9),
				layout.Flexed(1, label(13.5, ink, text)),
				rigid(func(gtx gc) dims {
					switch end {
					case "":
						return dims{}
					case "/", "C":
						return box(gtx, frame{padX: 5, padY: 1, radius: 4, bg: pal.bg, border: pal.border}, u.label(10.5, pal.faint, end))
					}
					return u.label(11.5, pal.muted, end)(gtx)
				}))
		})
	})
}

func (u *ui) sidebarWidth(gtx gc) int {
	if u.narrow() {
		return min(gtx.Dp(260), u.size.X*4/5)
	}
	w := u.prefs.SidebarWidth
	if w == 0 {
		w = 212
		if u.size.X < gtx.Dp(960) {
			w = 188
		}
	}
	return min(gtx.Dp(unit.Dp(w)), u.size.X*2/5)
}

func (u *ui) sidebar(gtx gc) dims {
	size := gtx.Constraints.Max
	fill(gtx, pal.rail, image.Rectangle{Max: size}, 0)
	fill(gtx, pal.border, image.Rect(size.X-max(1, gtx.Dp(1)), 0, size.X, size.Y), 0)

	var items []layout.Widget
	add := func(w layout.Widget) {
		items = append(items, func(gtx gc) dims { return layout.Inset{Bottom: 3}.Layout(gtx, w) })
	}
	for _, n := range []struct{ view, icon, name string }{
		{viewHome, "home", "Home"}, {viewTasks, "list", "Task List"}, {viewToday, "today", "Today"}, {viewCalendar, "calendar", "Calendar"},
	} {
		active := u.view == n.view || (n.view == viewTasks && u.view == viewOverdue)
		add(func(gtx gc) dims {
			return u.navItem(gtx, "nav:"+n.view, n.icon, n.name, "", active, func() { u.goTo(n.view, "") })
		})
	}
	newList := func() { u.addingList, u.focus = true, &u.newListEd }
	add(func(gtx gc) dims {
		return layout.Inset{Top: 14, Left: 10, Right: 2}.Layout(gtx, func(gtx gc) dims {
			return row(gtx, layout.Flexed(1, u.bold(11, pal.muted, "MY LISTS")), rigid(func(gtx gc) dims {
				return u.iconButton(gtx, "new-list", "New list", "plus", newList)
			}))
		})
	})
	for _, l := range u.lists {
		open := countOpen(u.pick(func(t model.Task) bool { return t.ListID == l.ID }))
		add(func(gtx gc) dims {
			return u.navItem(gtx, "list:"+l.ID, "folder", l.Name, fmt.Sprint(open), u.view == viewList && u.listID == l.ID, func() { u.goTo(viewList, l.ID) })
		})
	}
	if u.addingList {
		add(u.newListForm)
	} else if len(u.lists) == 0 {
		add(func(gtx gc) dims {
			return u.press(gtx, "first-list", "Create your first list", newList, func(gtx gc, hover bool) dims {
				ink := pal.muted
				if hover {
					ink = pal.text
				}
				return layout.Inset{Top: 6, Bottom: 6, Left: 10}.Layout(gtx, u.label(12.5, ink, "+ Create your first list"))
			})
		})
	}

	system, themeName, themeIcon := "Gregorian", "Light", "sun"
	if u.settings.CalendarSystem == model.CalendarEthiopian {
		system = "Ethiopian"
	}
	if u.dark() {
		themeName, themeIcon = "Dark", "moon"
	}
	layout.Inset{Top: 14, Bottom: 12, Left: 10, Right: 10}.Layout(gtx, func(gtx gc) dims {
		return column(gtx,
			rigid(func(gtx gc) dims {
				return layout.Inset{Left: 10, Top: 2, Bottom: 12}.Layout(gtx, func(gtx gc) dims {
					return row(gtx,
						rigid(func(gtx gc) dims { return logo(gtx, 22) }), gapX(9),
						layout.Flexed(1, u.bold(14, pal.text, "ProA")),
						rigid(func(gtx gc) dims { return u.iconButton(gtx, "hide-sidebar", "Hide sidebar", "panel", u.toggleSidebar) }))
				})
			}),
			layout.Flexed(1, func(gtx gc) dims {
				u.sideList.Axis = layout.Vertical
				return u.sideList.List.Layout(gtx, len(items), func(gtx gc, i int) dims { return items[i](gtx) })
			}),
			rigid(func(gtx gc) dims {
				if u.cloud.busy != "" {
					return layout.Inset{Left: 8, Bottom: 10}.Layout(gtx, u.cloudProgress)
				}
				if u.cloud.ask != "" {
					return u.label(12, pal.late, "Setup needs confirmation")(gtx)
				}
				if u.cloud.conn != "" && u.cloud.problem != "" {
					return u.label(12, pal.late, "Sync failed · Retrying soon")(gtx)
				}
				return dims{}
			}),
			rigid(func(gtx gc) dims {
				fill(gtx, pal.border, image.Rect(0, 0, gtx.Constraints.Max.X, max(1, gtx.Dp(1))), 0)
				return dims{Size: image.Pt(gtx.Constraints.Max.X, gtx.Dp(10))}
			}),
			rigid(func(gtx gc) dims {
				return u.navItem(gtx, "nav:search", "search", "Search", "/", u.view == viewSearch, func() { u.goTo(viewSearch, "") })
			}), gapY(3),
			rigid(func(gtx gc) dims {
				return u.navItem(gtx, "switch-calendar", "globe", system, "C", false, u.switchCalendar)
			}), gapY(3),
			rigid(func(gtx gc) dims {
				return u.navItem(gtx, "switch-theme", themeIcon, themeName, "", false, u.switchTheme)
			}), gapY(3),
			rigid(func(gtx gc) dims {
				return u.navItem(gtx, "nav:settings", "settings", "Settings", "", u.view == viewSettings, func() { u.goTo(viewSettings, "") })
			}))
	})
	if u.narrow() {
		return dims{Size: size}
	}
	u.edgeHandle(gtx, "sidebar-edge", image.Rect(size.X-gtx.Dp(6), 0, size.X, size.Y), func(moved float32) {
		w := float32(u.sidebarWidth(gtx))/gtx.Metric.PxPerDp + moved
		u.prefs.SidebarWidth = min(400, max(150, round(w)))
	}, func() { u.prefs.SidebarWidth = 0 })
	return dims{Size: size}
}

// edgeHandle is a strip that is dragged sideways to change a width. It moves along with that width,
// so every step is measured from where the strip is now. moved is in dp.
func (u *ui) edgeHandle(gtx gc, key string, r image.Rectangle, move func(moved float32), reset func()) {
	z := u.zone(key)
	u.zoneEvents(gtx, z, nil)
	if z.double {
		z.double = false
		u.todo = append(u.todo, func() { reset(); u.savePrefs() })
	}
	var last *dragStep
	u.drags(gtx, z, func(s dragStep) {
		if s.kind == pointer.Drag {
			last = &s
			return
		}
		u.todo = append(u.todo, u.savePrefs)
	})
	if last != nil {
		move((last.at.X - z.from.X) / gtx.Metric.PxPerDp)
		gtx.Execute(op.InvalidateCmd{})
	}
	defer op.Offset(r.Min).Push(gtx.Ops).Pop()
	defer clip.Rect{Max: r.Size()}.Push(gtx.Ops).Pop()
	pointer.CursorColResize.Add(gtx.Ops)
	z.add(gtx.Ops, true)
	if z.hover || z.moved {
		fill(gtx, pal.accent, image.Rect(r.Dx()-max(2, gtx.Dp(3)), 0, r.Dx(), r.Dy()), 0)
	}
}

func (u *ui) newListForm(gtx gc) dims {
	create := func() {
		if u.newListEd.Text() == "" {
			u.addingList = false
			return
		}
		l, err := u.st.CreateList(u.newListEd.Text())
		if err != nil {
			u.fail(err)
			return
		}
		u.newListEd.SetText("")
		u.refresh()
		u.goTo(viewList, l.ID)
	}
	if submitted(gtx, &u.newListEd) {
		u.todo = append(u.todo, create)
	}
	return row(gtx,
		layout.Flexed(1, func(gtx gc) dims {
			f := inputFrame()
			f.h, f.padX = 30, 9
			return u.field(gtx, &u.newListEd, "List name…", 12.5, f)
		}),
		gapX(6),
		rigid(func(gtx gc) dims { return u.button(gtx, "create-list", "", "Add", primary, true, create) }))
}
