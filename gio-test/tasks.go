package main

import (
	"fmt"
	"image"
	"image/color"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"todo-calendar/internal/model"
)

type rowOptions struct {
	list            string // names the list, for its order and button keys
	compact, dates  bool
	reorder         bool // rows can be dragged up and down
	toCalendar      bool // rows can be dropped on a calendar day
	hideList        bool
	mixFinished     bool // finished tasks stay among the others, as in search results
	empty, emptySub string
}

const rowGap = 5

// rows lists open tasks, then finished ones, which stay closed until asked for.
func (u *ui) rows(gtx gc, tasks []model.Task, o rowOptions) []layout.Widget {
	var out []layout.Widget
	var open, finished []model.Task
	for _, t := range tasks {
		if t.Done && !o.mixFinished {
			finished = append(finished, t)
		} else {
			open = append(open, t)
		}
	}
	var order []string
	for i, t := range open {
		order = append(order, t.ID)
		out = append(out, func(gtx gc) dims {
			return u.shifted(gtx, o.list+t.ID, func(gtx gc) dims { return u.taskRow(gtx, t, i, o) })
		})
	}
	u.noteOrder(gtx, o.list, order)
	if len(open) == 0 {
		out = append(out, func(gtx gc) dims { return u.emptyState(gtx, o.empty, o.emptySub, o.compact) })
	}
	if len(finished) == 0 {
		return out
	}
	out = append(out, func(gtx gc) dims {
		return layout.Inset{Top: 9, Bottom: 6}.Layout(gtx, func(gtx gc) dims {
			return u.press(gtx, "finished", "Finished", func() { u.showFinished = !u.showFinished }, func(gtx gc, hover bool) dims {
				ink, arrow := pal.muted, "chevronRight"
				if hover {
					ink = pal.text
				}
				if u.showFinished {
					arrow = "chevronDown"
				}
				return box(gtx, frame{h: 30, padX: 4}, func(gtx gc) dims {
					return row(gtx, rigid(func(gtx gc) dims { return icon(gtx, arrow, 13, ink) }), gapX(6),
						rigid(u.bold(13, ink, "Finished")), gapX(6), rigid(u.label(13, ink, fmt.Sprint(len(finished)))))
				})
			})
		})
	})
	if u.showFinished {
		done := o
		done.list += "-finished"
		done.reorder = false
		for i, t := range finished {
			out = append(out, func(gtx gc) dims { return u.taskRow(gtx, t, i, done) })
		}
		out = append(out, func(gtx gc) dims {
			return layout.Inset{Top: 4, Left: 4}.Layout(gtx, u.label(12, pal.muted, "Deleted for good 7 days after you finish them."))
		})
	}
	return out
}

func (u *ui) emptyState(gtx gc, title, sub string, compact bool) dims {
	pad := unit.Dp(32)
	if compact {
		pad = 18
	}
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return box(gtx, frame{padX: 14, padY: pad, bg: pal.surface, border: pal.strong, dash: true}, func(gtx gc) dims {
		return column(gtx, rigid(centered(u.bold(13.5, pal.text, title))), gapY(4), rigid(centered(u.taskTitle(12, pal.faint, sub, false, 0))))
	})
}

func checkName(t model.Task) string {
	if t.Done {
		return "Mark incomplete: " + t.Title
	}
	return "Mark complete: " + t.Title
}

func subtaskCount(t model.Task) (done, total int) {
	for _, s := range t.Subtasks {
		if s.Done {
			done++
		}
	}
	return done, len(t.Subtasks)
}

// slotAt finds the place in a list for a point y below the top of row i.
func (u *ui) slotAt(list string, i int, y int) int {
	order := u.orders[list]
	top := 0
	for k := i; k > 0 && y < top; k-- {
		top -= u.rowH[list+order[k-1]]
		i = k - 1
	}
	for ; i < len(order); i++ {
		h := u.rowH[list+order[i]]
		if y < top+h/2 {
			return i
		}
		top += h
	}
	return len(order)
}

func (u *ui) moveRow(list, id string, slot int) {
	var ids []string
	for i, other := range u.orders[list] {
		if i == slot {
			ids = append(ids, id)
		}
		if other != id {
			ids = append(ids, other)
		}
	}
	if slot >= len(u.orders[list]) {
		ids = append(ids, id)
	}
	u.fail(u.st.ReorderTasks(ids))
}

func (u *ui) dragRow(gtx gc, z *zone, t model.Task, index int, o rowOptions) {
	width := float32(gtx.Constraints.Max.X)
	u.drags(gtx, z, func(s dragStep) {
		u.drag = nil
		d := &dragState{id: t.ID, title: t.Title, win: s.win, list: o.list, slot: -1}
		if o.toCalendar {
			u.aim(d)
		}
		if d.day == "" && o.reorder && s.at.X >= 0 && s.at.X < width {
			d.slot = u.slotAt(o.list, index, round(s.at.Y))
		}
		switch s.kind {
		case pointer.Drag:
			u.drag = d
		case pointer.Release:
			u.todo = append(u.todo, func() {
				if d.day != "" {
					u.moveTask(t.ID, d.from)
				} else if d.slot >= 0 && d.slot != index && d.slot != index+1 {
					u.moveRow(o.list, t.ID, d.slot)
				}
			})
		}
	})
}

type badge struct {
	icon, text string
	f          frame
	ink        color.NRGBA
}

func (u *ui) badges(t model.Task, o rowOptions) []badge {
	plain := frame{padX: 6, padY: 1, radius: 4, bg: pal.elev, border: pal.border}
	short := func(iso string) string { return shortDate(iso, u.settings.CalendarSystem) }
	var out []badge
	late := overdue(t, u.today)
	date := badge{f: plain, ink: pal.muted}
	switch {
	case t.StartDate == "":
		date.text, date.f.bg, date.f.border, date.f.dash = "No date", pal.bg, pal.strong, true
	case isRange(t):
		date.icon, date.text = "range", short(t.StartDate)+" – "+short(t.EndDate)
		date.f.bg, date.f.border, date.ink = pal.rng, pal.rngBorder, pal.rngInk
	case t.DateType == model.DateTypeDeadline:
		date.icon, date.text, date.f.border, date.ink = "flag", "Due "+short(t.StartDate), pal.strong, pal.text
	case late:
		date.text = "Overdue · " + short(t.StartDate)
	case o.dates || t.StartDate != u.today:
		date.text = short(t.StartDate)
	}
	if late {
		date.f.bg, date.f.border, date.ink = pal.past, pal.pastBorder, pal.pastInk
	}
	if date.text != "" {
		out = append(out, date)
	}
	if l := u.listByID(t.ListID); l != nil && !o.hideList {
		out = append(out, badge{"folder", l.Name, plain, pal.muted})
	}
	if t.Recurrence != model.RecurrenceNone {
		out = append(out, badge{"repeat", repeatText(t.Recurrence, u.settings.WeekStartsOn), plain, pal.muted})
	}
	if _, clock := reminderParts(t.ReminderAt); clock != "" {
		out = append(out, badge{"bell", clock, plain, pal.muted})
	}
	return out
}

func (u *ui) drawBadge(gtx gc, b badge) dims {
	return box(gtx, b.f, func(gtx gc) dims {
		if b.icon == "" {
			return u.label(11, b.ink, b.text)(gtx)
		}
		return row(gtx, rigid(func(gtx gc) dims { return icon(gtx, b.icon, 11, b.ink) }), gapX(4), rigid(u.label(11, b.ink, b.text)))
	})
}

// subtaskButton shows how many subtasks are done and opens them in the row.
func (u *ui) subtaskButton(gtx gc, t model.Task, o rowOptions) dims {
	name := "Show subtasks: " + t.Title
	return u.press(gtx, "subs-"+o.list+t.ID, name, func() {
		u.expanded[t.ID] = !u.expanded[t.ID]
		if u.expanded[t.ID] {
			u.focus = &u.subEditor(o.list + "new:" + t.ID).ed
		}
	}, func(gtx gc, hover bool) dims {
		b := badge{"subtask", "", frame{padX: 6, padY: 1, radius: 4, bg: pal.elev, border: pal.border}, pal.muted}
		done, total := subtaskCount(t)
		if total == 0 {
			b.icon, b.text, b.f.bg, b.f.border, b.ink = "plus", "Subtask", color.NRGBA{}, color.NRGBA{}, pal.faint
		} else {
			b.text = fmt.Sprintf("%d/%d", done, total)
		}
		if done == total && total > 0 {
			b.ink = pal.accent
		} else if hover || u.expanded[t.ID] {
			b.ink = pal.text
		}
		return u.drawBadge(gtx, b)
	})
}

func (u *ui) taskRow(gtx gc, t model.Task, index int, o rowOptions) dims {
	id := o.list + ":" + t.ID
	z := u.zone("row:" + id)
	u.zoneEvents(gtx, z, func() { u.open(t.ID) })
	canDrag := o.reorder && len(u.orders[o.list]) > 1 || o.toCalendar
	if canDrag {
		u.dragRow(gtx, z, t, index, o)
	}

	padX, padY, titleSize, radius, indent := unit.Dp(11), unit.Dp(10), unit.Sp(13.5), unit.Dp(9), unit.Dp(46)
	if o.compact {
		padX, padY, titleSize, radius, indent = 9, 8, 13, 6, 38
	}
	ink := pal.text
	if t.Done {
		ink = pal.faint
	}
	content := []layout.FlexChild{rigid(func(gtx gc) dims {
		return layout.Flex{}.Layout(gtx, rigid(func(gtx gc) dims {
			dot := gtx.Dp(7)
			if t.Priority == model.PriorityHigh {
				at(gtx, image.Pt(gtx.Dp(1), 0), func() { u.bold(titleSize, ink, "!")(gtx) })
				return dims{Size: image.Pt(dot, dot)}
			}
			circle(gtx, priorityColor(t.Priority), image.Pt(0, gtx.Dp(6)), dot)
			return dims{Size: image.Pt(dot, dot)}
		}), gapX(7), layout.Flexed(1, u.taskTitle(titleSize, ink, t.Title, t.Done, 0)))
	})}
	if note := strings.Join(strings.Fields(t.Note), " "); note != "" && !o.compact {
		content = append(content, gapY(2), rigid(func(gtx gc) dims {
			return layout.Inset{Left: 14}.Layout(gtx, u.label(12.5, pal.muted, note))
		}))
	}
	content = append(content, gapY(5), rigid(func(gtx gc) dims {
		return layout.Inset{Left: 14}.Layout(gtx, func(gtx gc) dims {
			var items []layout.Widget
			for _, b := range u.badges(t, o) {
				items = append(items, func(gtx gc) dims { return u.drawBadge(gtx, b) })
			}
			items = append(items, func(gtx gc) dims { return u.subtaskButton(gtx, t, o) })
			return flow(gtx, 5, items...)
		})
	}))

	inner := gtx
	inner.Constraints.Min.X = gtx.Constraints.Max.X
	main, mainSize := record(inner, func(gtx gc) dims {
		return layout.Inset{Top: padY, Bottom: padY, Left: padX, Right: padX}.Layout(gtx, func(gtx gc) dims {
			items := []layout.FlexChild{}
			if canDrag {
				grip := pal.muted
				if !z.hover {
					grip = pal.faint
					grip.A = 115
				}
				items = append(items, rigid(func(gtx gc) dims {
					return layout.Inset{Top: 2}.Layout(gtx, func(gtx gc) dims { return icon(gtx, "grip", 16, grip) })
				}), gapX(6))
			}
			items = append(items,
				rigid(func(gtx gc) dims {
					return u.check(gtx, "check-"+id, checkName(t), t.Done, pal.strong, 18, func() { u.toggleDone(t.ID) })
				}), gapX(8),
				layout.Flexed(1, func(gtx gc) dims { return column(gtx, content...) }))
			trash := func(gtx gc) dims {
				return u.bareIcon(gtx, "delete-"+id, "Delete "+t.Title, "trash", 26, 16, pal.late, pal.lateSoft, func() { u.remove(t.ID) })
			}
			if z.hover || gtx.Focused(u.btn("delete-"+id)) {
				items = append(items, rigid(trash))
			} else {
				items = append(items, gapX(26))
			}
			return layout.Flex{}.Layout(gtx, items...)
		})
	})
	size := mainSize
	var subs func()
	if u.expanded[t.ID] {
		inner := gtx
		inner.Constraints = layout.Constraints{Max: image.Pt(gtx.Constraints.Max.X-gtx.Dp(indent)-gtx.Dp(padX), 1e6)}
		inner.Constraints.Min.X = inner.Constraints.Max.X
		call, d := record(inner, func(gtx gc) dims {
			return u.enter(gtx, "subs:"+id, 0, -4, pal.surface, func(gtx gc) dims { return u.subtasks(gtx, o.list, t, "Add subtask…", false) })
		})
		y := size.Y
		subs = func() { at(gtx, image.Pt(gtx.Dp(indent), y), func() { call.Add(gtx.Ops) }) }
		size.Y += d.Y + gtx.Dp(padX)
	}

	func() {
		defer u.fadedRow(gtx, t)()
		defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
		z.add(gtx.Ops, canDrag)
		// The whole row opens the task; the buttons are drawn above it, so they win where they overlap
		u.press(gtx, "open-"+id, "Open "+t.Title, func() { u.open(t.ID) }, func(gtx gc, _ bool) dims {
			border := pal.border
			if z.hover || u.expanded[t.ID] {
				border = pal.strong
			}
			border = u.tint(gtx, tintKey{"row:" + id, 0}, border)
			fill(gtx, pal.surface, image.Rectangle{Max: size}, radius)
			outline(gtx, border, image.Rectangle{Max: size}, radius, 1)
			return dims{Size: size}
		})
		main.Add(gtx.Ops)
		if subs != nil {
			// Clicks between the subtasks must not open the task
			area := clip.Rect{Min: image.Pt(0, mainSize.Y), Max: size}.Push(gtx.Ops)
			event.Op(gtx.Ops, &z.pressed)
			for {
				if _, ok := gtx.Event(pointer.Filter{Target: &z.pressed, Kinds: pointer.Press}); !ok {
					break
				}
			}
			area.Pop()
			subs()
		}
	}()
	u.noteFocus(gtx, t.ID, "open-"+id, "check-"+id, "delete-"+id)

	size.Y += gtx.Dp(rowGap)
	u.rowH[o.list+t.ID] = size.Y
	if d := u.drag; d != nil && d.list == o.list && d.slot >= 0 {
		line := func(y int) { fill(gtx, pal.accent, image.Rect(gtx.Dp(8), y, size.X-gtx.Dp(8), y+gtx.Dp(2)), 1) }
		if d.slot == index {
			line(0)
		} else if d.slot == index+1 && index == len(u.orders[o.list])-1 {
			line(size.Y - gtx.Dp(3))
		}
	}
	return dims{Size: size}
}

// fadedRow dims a row while it is dragged.
func (u *ui) fadedRow(gtx gc, t model.Task) func() {
	t.Done = false
	return u.faded(gtx, t)
}

type subEditor struct {
	ed      widget.Editor
	focused bool
}

func (u *ui) subEditor(key string) *subEditor {
	e := u.subs[key]
	if e == nil {
		e = &subEditor{ed: wrapped()}
		u.subs[key] = e
	}
	return e
}

// subtasks lists the subtasks of a task, each editable in place, and a field for a new one.
func (u *ui) subtasks(gtx gc, where string, t model.Task, hint string, addButton bool) dims {
	var items []layout.FlexChild
	done, total := subtaskCount(t)
	if total > 0 {
		items = append(items, rigid(func(gtx gc) dims {
			w, h := gtx.Constraints.Max.X, gtx.Dp(3)
			fill(gtx, pal.border, image.Rect(0, 0, w, h), 2)
			fill(gtx, pal.accent, image.Rect(0, 0, w*done/total, h), 2)
			return dims{Size: image.Pt(w, h+gtx.Dp(5))}
		}))
	}
	for _, s := range t.Subtasks {
		e := u.subEditor(where + s.ID)
		focused := gtx.Focused(&e.ed)
		text := oneLine(&e.ed) // read now: the field may be reset before save runs
		save := func() {
			if text != "" && text != s.Title {
				_, err := u.st.UpdateSubtaskTitle(s.ID, text)
				u.fail(err)
			} else if text != s.Title {
				e.ed.SetText(s.Title)
			}
		}
		if submitted(gtx, &e.ed) || e.focused && !focused {
			u.todo = append(u.todo, save)
		} else if !focused && e.ed.Text() != s.Title {
			e.ed.SetText(s.Title)
		}
		e.focused = focused
		z := u.zone("sub:" + where + s.ID)
		u.zoneEvents(gtx, z, nil)
		items = append(items, rigid(func(gtx gc) dims {
			ink := pal.text
			if s.Done {
				ink = pal.faint
			}
			call, size := record(gtx, func(gtx gc) dims {
				gtx.Constraints.Min.Y = gtx.Dp(28)
				return layout.Flex{}.Layout(gtx,
					rigid(func(gtx gc) dims {
						defer op.Offset(image.Pt(0, gtx.Dp(6))).Push(gtx.Ops).Pop() // beside the first line
						return u.check(gtx, "sub-check:"+where+s.ID, "Subtask done: "+s.Title, s.Done, pal.strong, 15, func() {
							_, err := u.st.ToggleSubtaskDone(s.ID)
							u.fail(err)
						})
					}), gapX(8),
					layout.Flexed(1, func(gtx gc) dims { return u.underlined(gtx, &e.ed, "Subtask title", ink, s.Done) }),
					rigid(func(gtx gc) dims {
						if !z.hover && !gtx.Focused(u.btn("sub-delete:"+where+s.ID)) {
							return dims{Size: image.Pt(gtx.Dp(20), 0)}
						}
						defer op.Offset(image.Pt(0, gtx.Dp(3))).Push(gtx.Ops).Pop()
						return u.bareIcon(gtx, "sub-delete:"+where+s.ID, "Delete subtask "+s.Title, "close", 20, 12, pal.late, color.NRGBA{}, func() {
							if err := u.st.DeleteSubtask(s.ID); err != nil {
								u.fail(err)
								return
							}
							u.say(toast{kind: "info", title: "Subtask deleted", detail: s.Title, undo: func() error { return u.st.RestoreSubtask(s.ID) }}, 8*time.Second)
						})
					}))
			})
			defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
			z.add(gtx.Ops, false)
			call.Add(gtx.Ops)
			return dims{Size: size}
		}))
	}

	e := u.subEditor(where + "new:" + t.ID)
	add := func() {
		if oneLine(&e.ed) == "" {
			return
		}
		if _, err := u.st.AddSubtask(t.ID, oneLine(&e.ed)); err != nil {
			u.fail(err)
			return
		}
		e.ed.SetText("")
		u.focus = &e.ed
	}
	if submitted(gtx, &e.ed) {
		u.todo = append(u.todo, add)
	}
	items = append(items, rigid(func(gtx gc) dims {
		gtx.Constraints.Min.Y = gtx.Dp(28)
		cells := []layout.FlexChild{layout.Flexed(1, func(gtx gc) dims { return u.underlined(gtx, &e.ed, hint, pal.text, false) })}
		if addButton {
			cells = append(cells, gapX(6), rigid(func(gtx gc) dims { return u.button(gtx, "sub-add", "", "Add subtask", secondary, true, add) }))
		} else {
			cells = append([]layout.FlexChild{rigid(func(gtx gc) dims {
				return layout.Inset{Left: 1.5}.Layout(gtx, func(gtx gc) dims { return icon(gtx, "plus", 12, pal.faint) })
			}), gapX(9.5)}, cells...)
		}
		return row(gtx, cells...)
	}))

	d := layout.Inset{Left: 14}.Layout(gtx, func(gtx gc) dims { return column(gtx, items...) })
	fill(gtx, pal.border, image.Rect(0, 0, gtx.Dp(2), d.Size.Y), 0)
	return d
}

// underlined is a text field without a box; a line appears under it while typing.
func (u *ui) underlined(gtx gc, ed *widget.Editor, hint string, ink color.NRGBA, struck bool) dims {
	gtx.Constraints.Min.Y = 0
	d := box(gtx, frame{h: 26, padX: 2, padY: 4}, func(gtx gc) dims {
		d := u.edit(gtx, ed, hint, 12.5, ink)
		if struck && !gtx.Focused(ed) {
			for _, r := range ed.Regions(0, ed.Len(), nil) {
				y := (r.Bounds.Min.Y + r.Bounds.Max.Y) / 2
				fill(gtx, ink, image.Rect(r.Bounds.Min.X, y, r.Bounds.Max.X, y+max(1, gtx.Dp(1))), 0)
			}
		}
		return d
	})
	if gtx.Focused(ed) {
		fill(gtx, pal.accent, image.Rect(0, d.Size.Y-max(1, gtx.Dp(1)), d.Size.X, d.Size.Y), 0)
	}
	return d
}

// page draws Task List, Today, Overdue, Search, and single lists.
func (u *ui) page(gtx gc) dims {
	late := u.pick(func(t model.Task) bool { return overdue(t, u.today) })
	list := u.listByID(u.listID)
	sorted := u.prefs.Sort
	tasks, title, sub := u.tasks, "Task List", ""
	o := rowOptions{list: "tasks", dates: true, reorder: sorted == sortManual, empty: "No tasks yet", emptySub: "Add one above. A date is optional."}
	var head []layout.Widget
	stats := func(s model.Stats) { head = append(head, func(gtx gc) dims { return u.statsBar(gtx, s) }) }
	switch u.view {
	case viewToday:
		title, sorted = "Today", sortManual
		main, other := longDate(u.today, u.settings)
		sub = main + " · " + other
		tasks = u.pick(func(t model.Task) bool { return onDay(t, u.today) })
		o = rowOptions{list: "today", reorder: true, empty: "Clear day ahead", emptySub: "Type above or press N to add a task for today."}
		stats(u.stats)
	case viewOverdue:
		title, sub, tasks, sorted = "Overdue", "Incomplete tasks from earlier days.", late, sortDate
		o = rowOptions{list: "overdue", dates: true, empty: "Nothing overdue", emptySub: "You are all caught up."}
		if len(late) > 0 {
			stats(model.Stats{Left: len(late), Overdue: len(late), Total: len(late)})
		}
	case viewSearch:
		if u.searchEd.Text() != u.searched {
			u.search()
		}
		title, sub, tasks = "Search", "Find tasks by title or note across all dates.", u.found
		o = rowOptions{list: "search", dates: true, mixFinished: true, empty: "No matching tasks", emptySub: fmt.Sprintf("No tasks matched \"%s\".", strings.TrimSpace(u.searched))}
		if strings.TrimSpace(u.searched) == "" {
			o.empty, o.emptySub = "Start typing to search", "Matches titles and notes immediately."
		}
		submitted(gtx, &u.searchEd)
		head = append(head, func(gtx gc) dims {
			f := frame{h: 40, padX: 12, radius: 9, bg: pal.surface, border: pal.strong}
			if gtx.Focused(&u.searchEd) {
				f.border = pal.accent
			}
			return box(gtx, f, func(gtx gc) dims {
				return row(gtx, rigid(func(gtx gc) dims { return icon(gtx, "search", 16, pal.muted) }), gapX(10),
					layout.Flexed(1, func(gtx gc) dims { return u.edit(gtx, &u.searchEd, "Search tasks…", 14.5, pal.text) }))
			})
		})
	case viewList:
		if list == nil {
			return dims{Size: gtx.Constraints.Max}
		}
		title = list.Name
		tasks = u.pick(func(t model.Task) bool { return t.ListID == list.ID })
		o.list, o.hideList, o.empty, o.emptySub = "list-"+list.ID, true, "This list is empty", "Add a task above, or open any task and choose this list."
	}
	if u.view == viewTasks {
		if tasks = u.pick(u.inLists); len(tasks) == 0 && len(u.tasks) > 0 {
			o.empty, o.emptySub = "Nothing soon", "Later plans are hidden. The eye button shows them."
		}
	}
	if u.view == viewTasks || u.view == viewList {
		open := countOpen(tasks)
		sub = fmt.Sprintf("%d open · %d done", open, len(tasks)-open)
	}
	if u.view != viewSearch {
		tasks = sortTasks(tasks, sorted)
	}
	if u.view == viewToday || u.view == viewTasks || u.view == viewList {
		head = append(head, u.quickAdd)
	}

	items := []layout.Widget{func(gtx gc) dims {
		cells := []layout.FlexChild{layout.Flexed(1, func(gtx gc) dims {
			name := u.bold(22, pal.text, title)
			under := u.label(13, pal.muted, sub)
			if u.view == viewList {
				name = func(gtx gc) dims { return u.listTitle(gtx, *list) }
				under = func(gtx gc) dims { return u.listActions(gtx, *list, sub) }
			}
			return column(gtx, rigid(name), gapY(3), rigid(under))
		})}
		var tools []layout.FlexChild
		low := gtx.Constraints.Max.X < gtx.Dp(460)
		if u.view == viewTasks {
			tools = append(tools, rigid(func(gtx gc) dims { return u.laterButton(gtx, low) }), gapX(6))
		}
		if u.view == viewTasks && len(late) > 0 {
			tools = append(tools, rigid(func(gtx gc) dims {
				return u.button(gtx, "overdue", "overdue", fmt.Sprintf("%d overdue", len(late)), secondary, true, func() { u.goTo(viewOverdue, "") })
			}), gapX(6))
		}
		if u.view == viewTasks || u.view == viewList {
			tools = append(tools, rigid(u.sortSelect))
		}
		if low && len(tools) > 0 {
			return layout.Inset{Top: 26, Bottom: 18}.Layout(gtx, func(gtx gc) dims {
				return column(gtx, rigid(func(gtx gc) dims { return row(gtx, cells...) }), gapY(10), rigid(func(gtx gc) dims { return row(gtx, tools...) }))
			})
		}
		cells = append(cells, tools...)
		return layout.Inset{Top: 26, Bottom: 18}.Layout(gtx, func(gtx gc) dims { return row(gtx, cells...) })
	}}
	for _, w := range head {
		items = append(items, func(gtx gc) dims { return layout.Inset{Bottom: 18}.Layout(gtx, w) })
	}
	items = append(items, u.rows(gtx, tasks, o)...)
	return u.centered(gtx, 860, items)
}

// centered lists items in a column of limited width in the middle of the page.
func (u *ui) centered(gtx gc, width unit.Dp, items []layout.Widget) dims {
	items = append(items, layout.Spacer{Height: 48}.Layout)
	pad := gtx.Dp(30)
	if u.size.X < gtx.Dp(960) {
		pad = gtx.Dp(20)
	}
	left := pad
	if u.narrow() { // the sidebar button is above the page, not beside it
		pad = gtx.Dp(14)
		left, items = pad, append([]layout.Widget{layout.Spacer{Height: 22}.Layout}, items...)
	} else if u.prefs.SidebarHidden {
		left = gtx.Dp(54)
	}
	full := gtx.Constraints.Max.X - gtx.Dp(10)
	space := max(0, (full-gtx.Dp(width))/2)
	left, right := space+left, space+pad
	for i, w := range items {
		items[i] = func(gtx gc) dims {
			gtx.Constraints.Max.X = max(1, full-left-right)
			gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, 0)
			call, size := record(gtx, w)
			at(gtx, image.Pt(left, 0), func() { call.Add(gtx.Ops) })
			return dims{Size: image.Pt(full, size.Y)}
		}
	}
	return u.list(gtx, &u.pageList, items)
}

// listTitle is the name of a list, which can be typed over.
func (u *ui) listTitle(gtx gc, l model.List) dims {
	focused := gtx.Focused(&u.renameEd)
	if submitted(gtx, &u.renameEd) || u.renameFocused && !focused {
		u.todo = append(u.todo, func() {
			if strings.TrimSpace(u.renameEd.Text()) == "" {
				u.renameEd.SetText(l.Name)
			} else if saved, err := u.st.RenameList(l.ID, u.renameEd.Text()); err != nil {
				u.fail(err)
			} else {
				u.renameEd.SetText(saved.Name)
			}
		})
	}
	u.renameFocused = focused
	z := u.zone("rename")
	u.zoneEvents(gtx, z, nil)
	f := frame{padX: 6, padY: 2, radius: 6}
	if focused {
		f.bg, f.border = pal.surface, pal.accent
	} else if z.hover {
		f.border = pal.strong
	}
	call, size := record(gtx, func(gtx gc) dims {
		return box(gtx, f, func(gtx gc) dims { return u.edit(gtx, &u.renameEd, "List name", 22, pal.text) })
	})
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	z.add(gtx.Ops, false)
	call.Add(gtx.Ops)
	return dims{Size: size}
}

func (u *ui) listActions(gtx gc, l model.List, sub string) dims {
	items := []layout.FlexChild{gapX(6), rigid(u.label(13, pal.muted, sub+" · "))}
	if !u.confirmDelete {
		return row(gtx, append(items, rigid(func(gtx gc) dims {
			return u.textButton(gtx, "delete-list", "Delete list", 13, func() { u.confirmDelete = true })
		}))...)
	}
	return row(gtx, append(items,
		rigid(u.label(13, pal.text, "Delete this list? Its tasks are kept.")), gapX(10),
		rigid(func(gtx gc) dims {
			return u.button(gtx, "delete-list-yes", "", "Yes, delete", danger, true, func() {
				if err := u.st.DeleteList(l.ID); err != nil {
					u.fail(err)
					return
				}
				if u.filter == l.ID {
					u.filter = ""
				}
				u.goTo(viewTasks, "")
			})
		}),
		rigid(func(gtx gc) dims {
			return u.button(gtx, "delete-list-no", "", "Keep", ghost, true, func() { u.confirmDelete = false })
		}))...)
}

func (u *ui) statsBar(gtx gc, s model.Stats) dims {
	count := func(n int, name string, ink, num color.NRGBA) layout.FlexChild {
		return rigid(func(gtx gc) dims {
			return row(gtx, rigid(u.bold(12.5, num, fmt.Sprint(n))), gapX(4), rigid(u.label(12.5, ink, name)))
		})
	}
	items := []layout.FlexChild{count(s.Done, "done", pal.muted, pal.text), gapX(14), count(s.Left, "left", pal.muted, pal.text)}
	if s.Overdue > 0 {
		items = append(items, gapX(14), count(s.Overdue, "overdue", pal.pastInk, pal.pastInk))
	}
	return column(gtx, rigid(func(gtx gc) dims { return row(gtx, items...) }), gapY(7), rigid(func(gtx gc) dims {
		size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(5))
		fill(gtx, pal.elev, image.Rectangle{Max: size}, 3)
		outline(gtx, pal.border, image.Rectangle{Max: size}, 3, 1)
		if total := max(s.Total, s.Done+s.Left); total > 0 {
			fill(gtx, pal.accent, image.Rect(0, 0, size.X*s.Done/total, size.Y), 3)
		}
		return dims{Size: size}
	}))
}

// quickAdd is the add box of a page, with more fields under Details.
func (u *ui) quickAdd(gtx gc) dims {
	b, f := &u.pageAdd, u.details
	add := func() {
		in, err := f.input(model.Task{})
		if err != nil {
			u.fail(err)
			return
		}
		if !u.add(b, in) {
			u.focus = &b.ed
			return
		}
		listID := f.listID
		view, id := u.view, u.listID
		u.goTo(view, id)
		// The details close, so the new task is not hidden under them
		u.details.listID, u.focus = listID, &b.ed
	}
	if submitted(gtx, &b.ed) || f.open && submitted(gtx, &f.title) {
		u.todo = append(u.todo, add)
	}
	// Tab goes on to the details
	for {
		ev, ok := gtx.Event(key.Filter{Focus: &b.ed, Name: key.NameTab})
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			f.open = true
			u.todo = append(u.todo, func() { u.focus = u.btn("date:quick-when") })
		}
	}
	low := gtx.Constraints.Max.X < gtx.Dp(460) // the buttons get a line of their own
	buttons := func(gtx gc) dims {
		arrow := "chevronRight"
		if f.open {
			arrow = "chevronDown"
		}
		return row(gtx, gapX(8),
			rigid(func(gtx gc) dims {
				return u.button(gtx, "details", arrow, "Details", ghost, true, func() { f.open = !f.open })
			}), gapX(8),
			rigid(func(gtx gc) dims { return u.button(gtx, "page-add", "", "Add", primary, true, add) }))
	}
	items := []layout.FlexChild{rigid(func(gtx gc) dims {
		return row(gtx,
			rigid(func(gtx gc) dims { return icon(gtx, "plus", 16, pal.muted) }), gapX(8),
			layout.Flexed(1, func(gtx gc) dims {
				return u.edit(gtx, &b.ed, "Add a task, like Call Abel tomorrow 3pm", 14, pal.text)
			}), rigid(func(gtx gc) dims {
				if low {
					return dims{}
				}
				return buttons(gtx)
			}))
	})}
	if low {
		items = append(items, gapY(8), rigid(func(gtx gc) dims { return row(gtx, push(), rigid(buttons)) }))
	}
	if s := u.smart(b, f.start); s != nil {
		items = append(items, gapY(4), rigid(func(gtx gc) dims {
			return layout.Inset{Left: 24}.Layout(gtx, func(gtx gc) dims { return u.smartHint(gtx, "page-smart", b, s) })
		}))
	}
	if f.open {
		items = append(items, gapY(10), rigid(func(gtx gc) dims {
			line := max(1, gtx.Dp(1))
			fill(gtx, pal.border, image.Rect(0, 0, gtx.Constraints.Max.X, line), 0)
			return dims{Size: image.Pt(gtx.Constraints.Max.X, gtx.Dp(12))}
		}), rigid(func(gtx gc) dims { return u.quickDetails(gtx, f) }))
	}
	return box(gtx, frame{padX: 12, padY: 10, radius: 9, bg: pal.surface, border: pal.strong}, func(gtx gc) dims { return column(gtx, items...) })
}

func (u *ui) quickDetails(gtx gc, f *form) dims {
	n := max(1, (gtx.Constraints.Max.X+gtx.Dp(12))/gtx.Dp(200))
	cellW := (gtx.Constraints.Max.X - (n-1)*gtx.Dp(12)) / n
	var cells []layout.Widget
	add := func(name string, w layout.Widget) {
		cells = append(cells, func(gtx gc) dims {
			gtx.Constraints.Max.X = cellW
			gtx.Constraints.Min.X = cellW
			return u.named(gtx, name, w)
		})
	}
	add("When", func(gtx gc) dims { return u.dateField(gtx, "quick-when", f, false, "Pick a date") })
	add("Reminder", func(gtx gc) dims { return u.dateField(gtx, "quick-remind", f, true, "No reminder") })
	add("Priority", func(gtx gc) dims { return u.prioritySelect(gtx, "quick-priority", f) })
	add("Repeat", func(gtx gc) dims { return u.repeatSelect(gtx, "quick-repeat", f, "Never") })
	if len(u.lists) > 0 {
		add("List", func(gtx gc) dims { return u.listSelect(gtx, "quick-list", f) })
	}
	return column(gtx,
		rigid(func(gtx gc) dims { return flow(gtx, 12, cells...) }), gapY(12),
		rigid(func(gtx gc) dims {
			d := u.repeatPicker(gtx, "quick-repeat-on", f)
			if d.Size.Y > 0 {
				d.Size.Y += gtx.Dp(12)
			}
			return d
		}),
		rigid(func(gtx gc) dims {
			return u.noteField(gtx, "quick-note:", &f.note)
		}))
}
