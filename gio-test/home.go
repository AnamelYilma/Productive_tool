package main

import (
	"fmt"
	"image"
	"image/color"
	"strings"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"todo-calendar/internal/model"
)

type cellRect struct {
	iso string
	r   image.Rectangle // in the window
}

type calendarState struct {
	cells, next []cellRect // drawn last frame, being drawn in this one
	grid        image.Rectangle
	off         image.Point // scroll position
	bars        [2]widget.Scrollbar
	layout      string // what the places of the tasks depend on, besides the tasks
	frame       int
	calm        bool // that is the same as in the last frame, so tasks that move may glide
	tasks       []model.Task
}

// dragState is a task being dragged, or the edge of one.
type dragState struct {
	id, title string
	side      string // "" moves the task; "start" and "end" change that edge
	anchor    string // the day at the other edge
	grab      string // the day at which a range was picked up
	day       string // the day under the mouse, or ""
	from, to  string // the days the task would get
	list      string // the list it is dragged inside, with the place it would go to
	slot      int
	win       image.Point
}

func (u *ui) dayAt(p image.Point) string {
	if !p.In(u.cal.grid) {
		return ""
	}
	for _, c := range u.cal.cells {
		if p.In(c.r) {
			return c.iso
		}
	}
	return ""
}

// aim works out what a drag would do at the place of the mouse.
func (u *ui) aim(d *dragState) {
	day := u.dayAt(d.win)
	if d.side != "" {
		if day != "" { // outside the calendar the last day stays
			d.day = day
		}
		d.from, d.to = min(d.anchor, d.day), max(d.anchor, d.day)
		return
	}
	d.day, d.from, d.to = day, day, day
	if t := u.task(d.id); t != nil && day != "" && isRange(*t) {
		if d.grab != "" { // the task moves as far as the mouse did
			d.from = addDays(t.StartDate, daysBetween(d.grab, day))
		}
		d.to = addDays(d.from, daysBetween(t.StartDate, t.EndDate))
	}
}

func (u *ui) openDay(iso string) {
	if u.quickDay != iso {
		u.dayAdd.ed.SetText("")
		u.dayAdd.plain = false
	}
	u.quickDay, u.focus = iso, &u.dayAdd.ed
}

// moveTask puts a task on another day. A range keeps its length.
func (u *ui) moveTask(id, day string) {
	t := u.task(id)
	if t == nil || day == "" {
		return
	}
	end, kind := "", model.DateTypeSpecific
	if t.DateType == model.DateTypeDeadline {
		kind = model.DateTypeDeadline
	}
	if isRange(*t) {
		end, kind = addDays(day, daysBetween(t.StartDate, t.EndDate)), model.DateTypeRange
	}
	if t.StartDate == day && t.DateType == kind {
		return
	}
	_, err := u.st.MoveTaskDate(id, day, end, kind)
	u.fail(err)
}

// stretchTask makes a task last from one day to another; the same day twice makes it a one-day task.
func (u *ui) stretchTask(id, a, b string) {
	t := u.task(id)
	if t == nil || a == "" || b == "" {
		return
	}
	from, to := min(a, b), max(a, b)
	if from == t.StartDate && to == lastDay(*t) {
		return
	}
	end, kind := to, model.DateTypeRange
	if from == to {
		end, kind = "", model.DateTypeSpecific
	}
	_, err := u.st.MoveTaskDate(id, from, end, kind)
	u.fail(err)
}

// onCalendar corrects a place for how far the calendar, and with it the dragged task, has scrolled since the drag began.
func (u *ui) onCalendar(z *zone, win image.Point) image.Point { return win.Sub(u.cal.off.Sub(z.off)) }

func (u *ui) dragTask(gtx gc, z *zone, t model.Task) {
	u.drags(gtx, z, func(s dragStep) {
		u.drag = nil
		d := &dragState{id: t.ID, title: t.Title, win: u.onCalendar(z, s.win)}
		if isRange(t) {
			d.grab = max(t.StartDate, min(t.EndDate, u.dayAt(u.pressAt.Sub(u.cal.off.Sub(z.off)))))
		}
		u.aim(d)
		switch s.kind {
		case pointer.Drag:
			u.drag = d
		case pointer.Release:
			u.todo = append(u.todo, func() { u.moveTask(t.ID, d.from) })
		}
	})
}

// dayHandle is the edge of a task that is dragged across days.
func (u *ui) dayHandle(gtx gc, t model.Task, side, piece string, r image.Rectangle, show bool) {
	z := u.zone("handle:" + piece + side + t.ID)
	u.zoneEvents(gtx, z, nil)
	anchor, day := t.StartDate, lastDay(t)
	if side == "start" {
		anchor, day = day, anchor
	}
	u.drags(gtx, z, func(s dragStep) {
		d := &dragState{id: t.ID, side: side, anchor: anchor, day: day, win: u.onCalendar(z, s.win)}
		if u.drag != nil {
			d.day = u.drag.day
		}
		u.drag = nil
		u.aim(d)
		switch s.kind {
		case pointer.Drag:
			u.drag = d
		case pointer.Release:
			u.todo = append(u.todo, func() { u.stretchTask(t.ID, d.from, d.to) })
		}
	})
	defer op.Offset(r.Min).Push(gtx.Ops).Pop()
	defer clip.Rect{Max: r.Size()}.Push(gtx.Ops).Pop()
	pointer.CursorColResize.Add(gtx.Ops)
	z.add(gtx.Ops, true)
	if show || z.hover || z.moved {
		w := max(2, gtx.Dp(3))
		fill(gtx, pal.accent, image.Rect((r.Dx()-w)/2, gtx.Dp(5), (r.Dx()+w)/2, r.Dy()-gtx.Dp(5)), 1)
	}
}

// dragGhost follows the mouse with the title of the task, or with the days it would get.
func (u *ui) dragGhost(gtx gc) {
	d := u.drag
	if d == nil {
		return
	}
	text, cursor := d.title, pointer.CursorGrabbing
	if d.side != "" {
		text, cursor = shortDate(d.from, u.settings.CalendarSystem), pointer.CursorColResize
		if d.to > d.from {
			text = fmt.Sprintf("%s – %s · %d days", text, shortDate(d.to, u.settings.CalendarSystem), daysBetween(d.from, d.to)+1)
		}
	}
	gtx.Constraints = layout.Constraints{Max: image.Pt(gtx.Dp(220), u.size.Y)}
	call, size := record(gtx, func(gtx gc) dims {
		return box(gtx, frame{h: 27, padX: 9, radius: 5, bg: pal.surface, border: pal.accent}, u.bold(12, pal.text, text))
	})
	p := d.win.Add(image.Pt(gtx.Dp(12), gtx.Dp(14)))
	p.X, p.Y = min(p.X, u.size.X-size.X), min(p.Y, u.size.Y-size.Y)
	at(gtx, p, func() { call.Add(gtx.Ops) })

	defer pointer.PassOp{}.Push(gtx.Ops).Pop()
	defer clip.Rect{Max: u.size}.Push(gtx.Ops).Pop()
	cursor.Add(gtx.Ops)
}

// dragScroll scrolls the calendar while a task is held near its top or bottom edge.
func (u *ui) dragScroll(gtx gc, most int) {
	d := u.drag
	if d == nil || most == 0 || d.win.X < u.cal.grid.Min.X || d.win.X > u.cal.grid.Max.X {
		return
	}
	edge, step := gtx.Dp(36), 0
	if near := u.cal.grid.Min.Y + gtx.Dp(32) + edge - d.win.Y; near > 0 && u.cal.off.Y > 0 {
		step = -min(near, edge)
	} else if near := d.win.Y - (u.cal.grid.Max.Y - edge); near > 0 && u.cal.off.Y < most {
		step = min(near, edge)
	}
	if step != 0 {
		u.cal.off.Y += step / 3
		gtx.Execute(op.InvalidateCmd{})
	}
	u.aim(d)
}

func (u *ui) home(gtx gc, left int) dims {
	size := gtx.Constraints.Max
	bar, barSize := record(gtx, u.toolbar)
	panel := 0
	if u.view == viewHome && u.panel != "" {
		panel = gtx.Dp(296)
		if u.size.X < gtx.Dp(1120) {
			panel = gtx.Dp(264)
		}
	}
	m := gtx.Dp(12)
	grid := image.Rect(m, barSize.Y+m, size.X-panel-m, size.Y-m)
	beside := image.Rect(size.X-panel, barSize.Y, size.X, size.Y)
	if panel > 0 && u.narrow() && (size.Y >= gtx.Dp(560) || size.X < gtx.Dp(560)) { // the panel goes under the calendar
		m = gtx.Dp(8)
		half := barSize.Y + (size.Y-barSize.Y)/2
		grid, beside = image.Rect(m, barSize.Y+m, size.X-m, half-m), image.Rect(0, half, size.X, size.Y)
	}
	u.cal.grid = grid.Add(image.Pt(left, 0))
	u.cal.tasks = u.tasks
	if u.prefs.HideDone {
		u.cal.tasks = u.pick(func(t model.Task) bool { return !t.Done })
	}
	month := monthStart(u.anchor, u.settings.CalendarSystem, 0)
	now := fmt.Sprint(u.view, month, u.settings, u.prefs, grid)
	u.cal.calm, u.cal.layout = now == u.cal.layout && u.cal.frame == u.frameNo-1, now
	u.cal.frame = u.frameNo
	place(gtx, grid, func(gtx gc) dims {
		return u.enter(gtx, "month:"+u.settings.CalendarSystem+month, unit.Dp(u.monthDir*14), 0, pal.bg, u.monthView)
	})
	corners(gtx, pal.bg, grid, gtx.Dp(12), -1)
	outline(gtx, pal.border, grid, 12, 1)
	bar.Add(gtx.Ops)
	if panel > 0 {
		place(gtx, beside, func(gtx gc) dims { return u.enter(gtx, "panel:"+u.panel, 24, 0, pal.rail, u.sidePanel) })
	}
	return dims{Size: size}
}

func (u *ui) toolbar(gtx gc) dims {
	g := newMonthGrid(u.anchor, u.settings.CalendarSystem, u.settings.WeekStartsOn)
	shift := func(n int) func() {
		return func() {
			u.anchor, u.quickDay, u.monthDir = monthStart(u.anchor, u.settings.CalendarSystem, n), "", n
		}
	}
	zoom := func(step float32) func() {
		return func() {
			u.prefs.Zoom = min(2, max(0.7, float32(round((u.prefs.Zoom+step)*10))/10))
			u.savePrefs()
		}
	}
	inner := gtx
	inner.Constraints.Min = image.Point{}
	leftHalf := func(gtx gc, sub bool) dims {
		items := []layout.FlexChild{
			rigid(func(gtx gc) dims { return u.iconButton(gtx, "prev", "Previous month", "chevronLeft", shift(-1)) }), gapX(4),
			rigid(func(gtx gc) dims {
				return u.button(gtx, "go-today", "", "Today", secondary, true, func() {
					u.monthDir = 0
					if start := monthStart(u.anchor, u.settings.CalendarSystem, 0); start < monthStart(u.today, u.settings.CalendarSystem, 0) {
						u.monthDir = 1
					} else if start > u.today {
						u.monthDir = -1
					}
					u.anchor, u.quickDay = u.today, ""
				})
			}), gapX(4),
			rigid(func(gtx gc) dims { return u.iconButton(gtx, "next", "Next month", "chevronRight", shift(1)) }), gapX(12),
			rigid(u.bold(19, pal.text, g.heading)),
		}
		if sub {
			items = append(items, gapX(9), rigid(u.label(12.5, pal.muted, g.sub)))
		}
		return row(gtx, items...)
	}
	padX, padY, gap := gtx.Dp(16), gtx.Dp(11), gtx.Dp(12)
	narrowed := inner
	narrowed.Constraints.Max.X -= 2 * padX
	right, rs := record(narrowed, func(gtx gc) dims {
		items := []layout.FlexChild{
			rigid(func(gtx gc) dims { return u.iconButton(gtx, "smaller", "Smaller calendar", "minus", zoom(-0.1)) }), gapX(4),
			rigid(func(gtx gc) dims {
				return u.button(gtx, "fit", "", "Fit", secondary, true, func() {
					u.prefs.Zoom, u.prefs.ColWidths, u.cal.off = 1, [7]float32{}, image.Point{}
					u.savePrefs()
				})
			}), gapX(4),
			rigid(func(gtx gc) dims { return u.iconButton(gtx, "bigger", "Bigger calendar", "plus", zoom(0.1)) }),
		}
		groups := []layout.Widget{
			func(gtx gc) dims { return row(gtx, items...) }, u.hideDone,
		}
		if !u.narrow() { // it is in the sidebar too
			groups = append(groups, func(gtx gc) dims { return u.systemChoice(gtx, "system") })
		}
		if u.view == viewHome {
			open := countOpen(u.pick(func(t model.Task) bool { return onDay(t, u.today) }))
			groups = append(groups,
				func(gtx gc) dims { return u.panelToggle(gtx, panelToday, "today", "Today", open) },
				func(gtx gc) dims {
					return u.panelToggle(gtx, panelAll, "list", "All Tasks", countOpen(u.pick(u.inLists)))
				})
		}
		return flow(gtx, 8, groups...)
	})

	x := padX
	if u.noSidebar() {
		x = gtx.Dp(54)
	}
	w := gtx.Constraints.Max.X
	// The other calendar's month is the first thing to go when there is little room
	measure := op.Record(gtx.Ops)
	full := leftHalf(inner.Disabled(), true).Size.X
	measure.Stop()
	left, ls := record(inner, func(gtx gc) dims { return leftHalf(gtx, x+full+gap+rs.X+padX <= w) })
	h := max(ls.Y, rs.Y)
	rightAt := image.Pt(w-padX-rs.X, padY+(h-rs.Y)/2)
	total := h + 2*padY
	if x+ls.X+gap+rs.X+padX > w { // no room for both: the right half gets a line of its own
		rightAt = image.Pt(padX, padY+ls.Y+gtx.Dp(8))
		h = ls.Y
		total = rightAt.Y + rs.Y + padY
	}
	line := max(1, gtx.Dp(1))
	fill(gtx, pal.rail, image.Rect(0, 0, w, total), 0)
	fill(gtx, pal.border, image.Rect(0, total-line, w, total), 0)
	at(gtx, image.Pt(x, padY+(h-ls.Y)/2), func() { left.Add(gtx.Ops) })
	at(gtx, rightAt, func() { right.Add(gtx.Ops) })
	return dims{Size: image.Pt(w, total)}
}

// hideDone is the switch for finished tasks in the calendar. It only hides them.
func (u *ui) hideDone(gtx gc) dims {
	on, name := u.prefs.HideDone, "Hide done tasks"
	if on {
		name = "Show done tasks"
	}
	return u.press(gtx, "hide-done", name, func() { u.prefs.HideDone = !on; u.savePrefs() }, func(gtx gc, hover bool) dims {
		f, ink, text := frame{h: 30, padX: 9, radius: 6, bg: pal.elev, border: pal.strong}, pal.muted, "Hide done"
		if hover {
			f.bg = pal.hover
		}
		if on {
			f.bg, f.border, ink, text = pal.soft, pal.accent, pal.accent, "Done hidden"
		}
		return box(gtx, f, func(gtx gc) dims {
			return row(gtx, rigid(func(gtx gc) dims { return icon(gtx, "check", 13, ink) }), gapX(5), rigid(u.bold(12.5, pal.text, text)))
		})
	})
}

// laterButton hides or shows plans for much later in the lists of all tasks. Pointing at it says so,
// in a hint that grows to the right when the button is at the left edge of the window.
func (u *ui) laterButton(gtx gc, leftEdge bool) dims {
	n := countOpen(u.pick(u.farOff))
	on, ic, name := u.prefs.ShowLater, "eyeOff", fmt.Sprintf("Show tasks more than %d days away", laterDays)
	if on {
		ic, name = "eye", fmt.Sprintf("Hide tasks more than %d days away", laterDays)
	}
	hovered := false
	d := u.press(gtx, "later", name, func() { u.prefs.ShowLater = !on; u.savePrefs() }, func(gtx gc, hover bool) dims {
		hovered = hover
		f, ink := frame{h: 28, padX: 7, radius: 6, bg: pal.elev, border: pal.border}, pal.muted
		if hover {
			f.bg, ink = pal.hover, pal.text
		}
		return box(gtx, f, func(gtx gc) dims {
			items := []layout.FlexChild{rigid(func(gtx gc) dims { return icon(gtx, ic, 15, ink) })}
			if n > 0 {
				items = append(items, gapX(5), rigid(u.label(11.5, ink, fmt.Sprint(n))))
			}
			return row(gtx, items...)
		})
	})
	if hovered {
		m := op.Record(gtx.Ops)
		tip := gtx.Disabled()
		tip.Constraints = layout.Constraints{Max: image.Pt(gtx.Dp(260), gtx.Dp(100))}
		call, size := record(tip, func(gtx gc) dims {
			return box(gtx, frame{padX: 8, padY: 5, radius: 6, bg: pal.surface, border: pal.strong}, u.label(12, pal.text, name))
		})
		x := d.Size.X - size.X
		if leftEdge {
			x = 0
		}
		at(gtx, image.Pt(x, d.Size.Y+gtx.Dp(4)), func() { call.Add(gtx.Ops) })
		op.Defer(gtx.Ops, m.Stop())
	}
	return d
}

func (u *ui) systemChoice(gtx gc, key string) dims {
	return u.segmented(gtx, key, u.settings.CalendarSystem, false,
		[]choice{{model.CalendarGregorian, "Gregorian"}, {model.CalendarEthiopian, "Ethiopian"}},
		func(v string) { u.saveSettings(func(s *model.Settings) { s.CalendarSystem = v }) })
}

func (u *ui) panelToggle(gtx gc, panel, ic, text string, count int) dims {
	active := u.panel == panel
	return u.press(gtx, "panel:"+panel, "Show "+text, func() {
		if active {
			u.panel = ""
		} else {
			u.panel = panel
			u.resetPanelForm()
		}
	}, func(gtx gc, hover bool) dims {
		f, ink := frame{h: 30, padX: 10, radius: 6, bg: pal.elev, border: pal.strong}, pal.muted
		badge, countInk := frame{padX: 6, padY: 1, radius: 9, bg: pal.bg, border: pal.border}, pal.muted
		if hover {
			f.bg = pal.hover
		}
		if active {
			f.bg, f.border, ink = pal.soft, pal.accent, pal.accent
			badge.bg, badge.border, countInk = pal.accent, pal.accent, pal.accentInk
		}
		return box(gtx, f, func(gtx gc) dims {
			return row(gtx,
				rigid(func(gtx gc) dims { return icon(gtx, ic, 14, ink) }), gapX(6),
				rigid(u.bold(12.5, pal.text, text)), gapX(6),
				rigid(func(gtx gc) dims { return box(gtx, badge, u.bold(11, countInk, fmt.Sprint(count))) }))
		})
	})
}

// monthView draws the weekday names and the weeks. Both grow with the zoom and scroll when they no longer fit.
func (u *ui) monthView(gtx gc) dims {
	g := newMonthGrid(u.anchor, u.settings.CalendarSystem, u.settings.WeekStartsOn)
	view := gtx.Constraints.Max
	fill(gtx, pal.bg, image.Rectangle{Max: view}, 0)
	z := gtx
	z.Metric.PxPerDp *= u.prefs.Zoom
	z.Metric.PxPerSp *= u.prefs.Zoom
	grow := max(1, u.prefs.Zoom)
	gutter := gtx.Dp(10)

	var widths [7]float32
	total := float32(0)
	for i := range widths {
		if widths[i] = 80; u.narrow() {
			widths[i] = 44
		}
		if u.prefs.ColWidths[i] > 0 {
			widths[i] = u.prefs.ColWidths[i]
		}
		total += widths[i]
	}
	width := max(round(float32(view.X-gutter)*grow), round(total*z.Metric.PxPerDp))
	var cols [8]int
	sum := float32(0)
	for i, w := range widths {
		sum += w
		cols[i+1] = round(sum / total * float32(width))
	}

	head := z.Dp(32)
	weeks := len(g.cells) / 7
	least := max(min(max(z.Dp(104), round(0.13*float32(u.size.Y)*u.prefs.Zoom)), z.Dp(156)), (round(float32(view.Y)*grow)-head)/weeks)
	if u.narrow() { // more weeks fit
		least = max(z.Dp(72), (round(float32(view.Y)*grow)-head)/weeks)
	}
	calls, heights := make([]op.CallOp, weeks), make([]int, weeks)
	height := 0
	for i := range weeks {
		calls[i], heights[i] = u.week(z, g.cells[i*7:i*7+7], cols, least, i == weeks-1)
		height += heights[i]
	}

	// Scrolling
	body := view.Y - head
	most := image.Pt(max(0, width-(view.X-gutter)), max(0, height-body))
	if most.X > 0 {
		most.Y = max(0, height-body+gutter)
	}
	off := &u.cal.off
	*off = off.Add(u.scrolled(gtx, off))
	u.dragScroll(gtx, most.Y)
	off.X, off.Y = min(max(off.X, 0), most.X), min(max(off.Y, 0), most.Y)
	defer clip.Rect{Max: view}.Push(gtx.Ops).Pop()

	origin := u.cal.grid.Min
	place(gtx, image.Rect(0, head, view.X-gutter, view.Y), func(gtx gc) dims {
		y := -off.Y
		for i, call := range calls {
			at(gtx, image.Pt(-off.X, y), func() { call.Add(gtx.Ops) })
			for d := range 7 {
				r := image.Rect(cols[d], y, cols[d+1], y+heights[i]).Add(image.Pt(-off.X, head).Add(origin))
				u.cal.next = append(u.cal.next, cellRect{g.cells[i*7+d].iso, r})
			}
			y += heights[i]
		}
		return dims{}
	})
	place(gtx, image.Rect(0, 0, view.X, head), func(gtx gc) dims {
		z.Constraints = gtx.Constraints
		line := max(1, gtx.Dp(1))
		fill(gtx, pal.rail, image.Rect(0, 0, view.X, head), 0)
		fill(gtx, pal.border, image.Rect(0, head-line, view.X, head), 0)
		for i := range 7 {
			place(z, image.Rect(cols[i]-off.X, 0, cols[i+1]-off.X, head), func(gtx gc) dims {
				w := gtx.Constraints.Max.X
				fill(gtx, pal.border, image.Rect(w-line, 0, w, head), 0)
				box(gtx, frame{padX: 10}, u.bold(11, pal.muted, strings.ToUpper(parseISO(g.cells[i].iso).Format("Mon"))))
				fill(gtx, pal.strong, image.Rect(w-gtx.Dp(4), gtx.Dp(8), w-gtx.Dp(2), head-gtx.Dp(8)), 1)
				u.edgeHandle(gtx, fmt.Sprint("column:", i), image.Rect(w-gtx.Dp(9), 0, w, head), func(moved float32) {
					for k := range widths { // start from the widths on the screen
						widths[k] = float32(cols[k+1]-cols[k]) / z.Metric.PxPerDp
					}
					widths[i] = min(800, max(60, widths[i]+moved))
					u.prefs.ColWidths = widths
				}, func() { u.prefs.ColWidths = [7]float32{} })
				return dims{}
			})
		}
		return dims{}
	})

	bar := func(axis layout.Axis, r image.Rectangle, off *int, content, shown int) {
		b := &u.cal.bars[axis]
		place(gtx, r, func(gtx gc) dims {
			return u.scrollbar(b).Layout(gtx, axis, float32(*off)/float32(content), float32(*off+shown)/float32(content))
		})
		if d := b.ScrollDistance(); d != 0 {
			*off += round(d * float32(content))
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	if most.Y > 0 {
		bar(layout.Vertical, image.Rect(view.X-gutter, head, view.X, view.Y), &off.Y, most.Y+body, body)
	}
	if most.X > 0 {
		bar(layout.Horizontal, image.Rect(0, view.Y-gutter, view.X-gutter, view.Y), &off.X, width, view.X-gutter)
	}
	u.catchWheel(gtx, off, view)
	return dims{Size: view}
}

// week draws seven days. It is at least the given height and grows when a day holds more than fits.
func (u *ui) week(gtx gc, cells []cell, cols [8]int, least int, last bool) (op.CallOp, int) {
	bars, lanes := weekBars(cells, u.cal.tasks)
	pad, gap, barH := gtx.Dp(4), gtx.Dp(3), gtx.Dp(23)
	top := gtx.Dp(32) + lanes*(barH+gap)

	type item struct {
		call op.CallOp
		at   image.Point
		seen float32
	}
	var items []item
	height := least
	inlineY := 0
	for i, c := range cells {
		y := top
		inner := gtx
		inner.Constraints = layout.Constraints{Max: image.Pt(max(1, cols[i+1]-cols[i]-2*pad), 1e6)}
		inner.Constraints.Min.X = inner.Constraints.Max.X
		for _, t := range u.cal.tasks { // already ordered by done, then position
			if t.StartDate == c.iso && !isRange(t) {
				call, size := record(inner, func(gtx gc) dims { return u.pill(gtx, t) })
				p, seen := u.glide(gtx, "pill:"+t.ID+c.iso, image.Pt(cols[i]+pad, y))
				items = append(items, item{call, p, seen})
				y += size.Y + gap
			}
		}
		if c.iso == u.quickDay {
			inlineY = y
			y += gtx.Dp(25) + gap
		}
		height = max(height, y+gtx.Dp(8))
	}

	m := op.Record(gtx.Ops)
	line := max(1, gtx.Dp(1))
	for i, c := range cells {
		place(gtx, image.Rect(cols[i], 0, cols[i+1], height), func(gtx gc) dims { return u.day(gtx, c, i == 6, last) })
	}
	for _, b := range bars {
		r := image.Rect(cols[b.from], 0, cols[b.to+1]-line, barH).Add(image.Pt(0, gtx.Dp(32)+b.lane*(barH+gap)))
		if b.startsHere {
			r.Min.X += pad
		}
		if b.ends {
			r.Max.X -= pad
		}
		key := "bar:" + b.task.ID + cells[0].iso
		p, seen := u.glide(gtx, key, r.Min)
		if w := float32(r.Dx()); u.cal.calm {
			r.Max.X = r.Min.X + round(u.tween(gtx, key, w, w, motionTime))
		}
		show := func() {
			place(gtx, r.Add(p.Sub(r.Min)), func(gtx gc) dims { return u.rangeBar(gtx, b, cells[0].iso) })
		}
		u.seeThrough(gtx, seen, show)
	}
	for _, it := range items {
		u.seeThrough(gtx, it.seen, func() { at(gtx, it.at, func() { it.call.Add(gtx.Ops) }) })
	}
	for i, c := range cells {
		if c.iso == u.quickDay {
			at(gtx, image.Pt(cols[i]+pad, inlineY), func() { u.inlineAdd(gtx, c.iso, cols[i+1]-cols[i]-2*pad, last) })
		}
	}
	return m.Stop(), height
}

func (u *ui) seeThrough(gtx gc, opacity float32, w func()) {
	if opacity < 1 {
		defer paint.PushOpacity(gtx.Ops, opacity).Pop()
	}
	w()
}

func (u *ui) day(gtx gc, c cell, lastCol, lastRow bool) dims {
	size := gtx.Constraints.Max
	return u.press(gtx, "day:"+c.iso, "Add task on "+c.iso, func() { u.openDay(c.iso) }, func(gtx gc, hover bool) dims {
		pointer.CursorText.Add(gtx.Ops)
		r, line := image.Rectangle{Max: size}, max(1, gtx.Dp(1))
		bg := pal.surface
		switch {
		case c.iso == u.today && hover:
			bg = pal.softHover
		case c.iso == u.today:
			bg = pal.soft
		case hover:
			bg = pal.hover
		case !c.inMonth:
			bg = pal.outside
		}
		d := u.drag
		inRange := d != nil && d.day != "" && d.from <= c.iso && c.iso <= d.to
		target := inRange && d.from == d.to
		if target {
			bg = pal.softHover
		} else if inRange {
			bg = pal.rng
		}
		fill(gtx, u.tint(gtx, tintKey{"day:" + c.iso, 0}, bg), r, 0)
		if !lastCol {
			fill(gtx, pal.border, image.Rect(size.X-line, 0, size.X, size.Y), 0)
		}
		if !lastRow {
			fill(gtx, pal.border, image.Rect(0, size.Y-line, size.X, size.Y), 0)
		}
		if target || c.iso == u.quickDay {
			outline(gtx, pal.accent, r, 0, 2)
		} else if inRange {
			w := gtx.Dp(2)
			fill(gtx, pal.accent, image.Rect(0, 0, size.X, w), 0)
			fill(gtx, pal.accent, image.Rect(0, size.Y-w, size.X, size.Y), 0)
			if c.iso == d.from {
				fill(gtx, pal.accent, image.Rect(0, 0, w, size.Y), 0)
			}
			if c.iso == d.to {
				fill(gtx, pal.accent, image.Rect(size.X-w, 0, size.X, size.Y), 0)
			}
		}

		second := u.settings.ShowSecondaryCalendar && c.second != ""
		date, room := shortDate(c.iso, u.settings.CalendarSystem), gtx.Dp(68)
		if second {
			room = gtx.Dp(108)
		}
		if size.X < room { // a narrow column keeps the number only
			date = fmt.Sprint(c.day)
		}
		gtx.Constraints.Min.Y = 0
		layout.Inset{Top: 6, Left: 7, Right: 7}.Layout(gtx, func(gtx gc) dims {
			num := func(gtx gc) dims {
				f, text := frame{h: 22, padX: 5, radius: 11}, u.bold(12.5, pal.text, date)
				if c.iso == u.today {
					f.bg, text = pal.accent, u.bold(12.5, pal.accentInk, date)
				} else if !c.inMonth {
					text = u.label(12.5, pal.faint, date)
				}
				gtx.Constraints.Min = image.Pt(gtx.Dp(22), 0)
				return box(gtx, f, centered(text))
			}
			if !second {
				return row(gtx, rigid(num))
			}
			return row(gtx, rigid(num), push(), rigid(func(gtx gc) dims {
				if _, d := record(gtx, func(gtx gc) dims { gtx.Constraints.Max.X = 1e6; return u.label(10.5, pal.faint, c.second)(gtx) }); d.X > gtx.Constraints.Max.X {
					return dims{} // no room for the other calendar's day
				}
				return u.label(10.5, pal.faint, c.second)(gtx)
			}))
		})
		if hover {
			at(gtx, size.Sub(image.Pt(gtx.Dp(20), gtx.Dp(20))), func() { icon(gtx, "plus", 13, pal.faint) })
		}
		return dims{Size: size}
	})
}

// markedTitle marks a high priority without a color.
func markedTitle(t model.Task) string {
	if t.Priority == model.PriorityHigh {
		return "! " + t.Title
	}
	return t.Title
}

// natural is the size of w with all the room it wants.
func natural(gtx gc, w layout.Widget) image.Point {
	gtx.Constraints = layout.Constraints{Max: image.Pt(1e6, 1e6)}
	_, d := record(gtx, w)
	return d
}

// pillText is a small title that can take several lines. It gets a bit smaller before a long word would break in two.
func (u *ui) pillText(gtx gc, t model.Task, ink color.NRGBA) layout.Widget {
	long := ""
	for _, w := range strings.Fields(t.Title) {
		if len(w) > len(long) {
			long = w
		}
	}
	size := unit.Sp(11.5)
	for natural(gtx, u.label(size, ink, long)).X > gtx.Constraints.Max.X {
		if size -= 0.5; size < 9.5 {
			size = 11.5 // it breaks anyway, so keep it easy to read
			break
		}
	}
	return u.taskTitle(size, ink, markedTitle(t), t.Done, 0)
}

// pillCount is how many subtasks are done, as plain text, or nil without subtasks.
func (u *ui) pillCount(t model.Task, ink color.NRGBA) layout.Widget {
	done, total := subtaskCount(t)
	if total == 0 {
		return nil
	}
	return u.bold(10.5, ink, fmt.Sprintf("%d/%d", done, total))
}

func (u *ui) faded(gtx gc, t model.Task) func() {
	opacity := float32(1)
	if u.drag != nil && u.drag.id == t.ID && u.drag.side == "" {
		opacity = 0.45
	} else if t.Done {
		opacity = 0.58
	}
	if opacity == 1 {
		return func() {}
	}
	return paint.PushOpacity(gtx.Ops, opacity).Pop
}

// pill is a one-day task in the calendar.
func (u *ui) pill(gtx gc, t model.Task) dims {
	z := u.zone("pill:" + t.ID)
	u.zoneEvents(gtx, z, func() { u.open(t.ID) })
	u.dragTask(gtx, z, t)

	left, right, padY := gtx.Dp(8), gtx.Dp(5), gtx.Dp(3) // on the left the handle needs room beside the check mark
	tight := gtx.Constraints.Max.X < gtx.Dp(70)          // a narrow window: only the title fits
	if tight {
		left, right = gtx.Dp(4), gtx.Dp(2)
	}
	inner := gtx
	inner.Constraints = layout.Constraints{Max: image.Pt(max(1, gtx.Constraints.Max.X-left-right), 1e6)}
	inner.Constraints.Min.X = inner.Constraints.Max.X
	ink, ring, quiet := pal.text, priorityColor(t.Priority), pal.muted
	if overdue(t, u.today) {
		ink, ring, quiet = pal.pastInk, pal.pastInk, pal.pastInk
	}
	call, d := record(inner, func(gtx gc) dims {
		if tight {
			return u.pillText(gtx, t, ink)(gtx)
		}
		items := []layout.FlexChild{
			rigid(func(gtx gc) dims {
				return u.check(gtx, "check-pill:"+t.ID, checkName(t), t.Done, ring, 13, func() { u.toggleDone(t.ID) })
			}), gapX(4),
		}
		if t.DateType == model.DateTypeDeadline {
			items = append(items, rigid(func(gtx gc) dims { return icon(gtx, "flag", 11, quiet) }), gapX(3))
		}
		return row(gtx, append(items, layout.Flexed(1, func(gtx gc) dims {
			title, count := u.pillText(gtx, t, ink), u.pillCount(t, quiet)
			if count == nil {
				return title(gtx)
			}
			// Beside a title of one line, else below it, so the title keeps the full width
			if natural(gtx, title).X+natural(gtx, count).X+gtx.Dp(12) <= gtx.Constraints.Max.X {
				return row(gtx, layout.Flexed(1, title), rigid(count), gapX(6)) // clear of the handle
			}
			return column(gtx, rigid(title), rigid(count))
		}))...)
	})
	size := image.Pt(gtx.Constraints.Max.X, max(gtx.Dp(23), d.Y+2*padY))
	defer u.faded(gtx, t)()
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	z.add(gtx.Ops, true)
	u.press(gtx, "pill:"+t.ID, "Open "+t.Title, func() { u.open(t.ID) }, func(gtx gc, _ bool) dims {
		r := image.Rectangle{Max: size}
		bg, border := pal.elev, pal.strong
		if overdue(t, u.today) {
			bg, border = pal.past, pal.pastBorder
		}
		if z.hover {
			bg, border = pal.hover, pal.accent
		}
		bg, border = u.tint(gtx, tintKey{"pill:" + t.ID, 0}, bg), u.tint(gtx, tintKey{"pill:" + t.ID, 1}, border)
		fill(gtx, bg, r, 4)
		if t.DateType == model.DateTypeDeadline {
			dashed(gtx, border, r)
		} else {
			outline(gtx, border, r, 4, 1)
		}
		return dims{Size: size}
	})
	u.noteFocus(gtx, t.ID, "pill:"+t.ID, "check-pill:"+t.ID)
	at(gtx, image.Pt(left, (size.Y-d.Y)/2), func() { call.Add(gtx.Ops) })
	area.Pop() // the handles lie beside the drag area: inside it, both would react
	u.dayHandle(gtx, t, "start", "pill:", image.Rect(0, 0, left, size.Y), z.hover)
	u.dayHandle(gtx, t, "end", "pill:", image.Rect(size.X-gtx.Dp(10), 0, size.X, size.Y), z.hover)
	return dims{Size: size}
}

// rangeBar is the part of a range that falls in one week.
func (u *ui) rangeBar(gtx gc, b bar, week string) dims {
	t, size, id := b.task, gtx.Constraints.Max, week+b.task.ID
	z := u.zone("bar:" + id)
	u.zoneEvents(gtx, z, func() { u.open(t.ID) })
	u.dragTask(gtx, z, t)
	defer u.faded(gtx, t)()
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	z.add(gtx.Ops, true)
	u.press(gtx, "bar:"+id, "Open "+t.Title, func() { u.open(t.ID) }, func(gtx gc, _ bool) dims {
		// A bar that goes on in another week has no border and no round corners there
		r, more := image.Rectangle{Max: size}, gtx.Dp(6)
		if !b.startsHere {
			r.Min.X -= more
		}
		if !b.ends {
			r.Max.X += more
		}
		bg := pal.rng
		if z.hover {
			bg = pal.rngHover
		}
		fill(gtx, u.tint(gtx, tintKey{"bar:" + id, 0}, bg), r, 4)
		outline(gtx, pal.rngBorder, r, 4, 1)
		return dims{Size: size}
	})
	u.noteFocus(gtx, t.ID, "bar:"+id, "check-bar:"+id)
	layout.Inset{Left: 8, Right: 8}.Layout(gtx, func(gtx gc) dims {
		gtx.Constraints.Min = gtx.Constraints.Max
		items := []layout.FlexChild{
			rigid(func(gtx gc) dims {
				return u.check(gtx, "check-bar:"+id, checkName(t), t.Done, pal.rngInk, 13, func() { u.toggleDone(t.ID) })
			}), gapX(5),
		}
		items = append(items,
			layout.Flexed(1, func(gtx gc) dims {
				gtx.Constraints.Min = image.Point{}
				l := material.Label(u.th, 11.5, markedTitle(t))
				l.Color, l.MaxLines, l.Font.Weight = pal.rngInk, 1, font.SemiBold
				d := l.Layout(gtx)
				if t.Done {
					fill(gtx, pal.rngInk, image.Rect(0, d.Size.Y/2, d.Size.X, d.Size.Y/2+max(1, gtx.Dp(1))), 0)
				}
				return dims{Size: image.Pt(gtx.Constraints.Max.X, d.Size.Y)}
			}))
		if count := u.pillCount(t, pal.rngInk); count != nil {
			items = append(items, gapX(4), rigid(func(gtx gc) dims {
				gtx.Constraints.Min = image.Point{} // the row centers it
				return count(gtx)
			}), gapX(6))
		}
		return row(gtx, items...)
	})
	area.Pop()
	w := gtx.Dp(10)
	if b.startsHere {
		u.dayHandle(gtx, t, "start", week, image.Rect(0, 0, w, size.Y), z.hover)
	}
	if b.ends {
		u.dayHandle(gtx, t, "end", week, image.Rect(size.X-w, 0, size.X, size.Y), z.hover)
	}
	return dims{Size: size}
}

// noteFocus remembers the task reached with the keyboard, for the Delete key.
func (u *ui) noteFocus(gtx gc, id string, keys ...string) {
	for _, k := range keys {
		if gtx.Focused(u.btn(k)) {
			u.focusTask = id
		}
	}
}

// inlineAdd is the field for a new task inside a day. Its list and date hint float, so typing does not move the days.
func (u *ui) inlineAdd(gtx gc, day string, width int, above bool) {
	b := &u.dayAdd
	inside := false
	for {
		if _, ok := gtx.Event(pointer.Filter{Target: &u.quickDay, Kinds: pointer.Press}); !ok {
			break
		}
		inside = true
	}
	if u.pressed && !inside && b.ed.Len() == 0 && u.menu == "" { // a click elsewhere closes an empty field
		u.todo = append([]func(){func() {
			if u.quickDay == day {
				u.quickDay = ""
			}
		}}, u.todo...)
	}
	if submitted(gtx, &b.ed) {
		u.todo = append(u.todo, func() {
			if strings.TrimSpace(b.ed.Text()) == "" {
				u.quickDay = ""
				return
			}
			u.add(b, model.TaskInput{StartDate: day, ListID: u.fastList})
		})
	}
	h := gtx.Dp(25)
	gtx.Constraints = layout.Exact(image.Pt(width, h))
	u.dayBox(gtx, gtx.Constraints.Max, func() {
		u.field(gtx, &b.ed, "Task title…", 12, frame{h: 25, padX: 6, padY: 2, radius: 4, bg: pal.surface, border: pal.accent})
	})

	var extra []layout.FlexChild
	if len(u.lists) > 0 {
		extra = append(extra, rigid(func(gtx gc) dims {
			return u.fastListChoice(gtx, "day-list", frame{h: 25, padX: 6, radius: 4, bg: pal.elev, border: pal.strong}, &b.ed)
		}))
	}
	if s := u.smart(b, day); s != nil {
		extra = append(extra, gapY(3), rigid(func(gtx gc) dims {
			return box(gtx, frame{padX: 6, padY: 3, radius: 4, bg: pal.elev, border: pal.strong}, func(gtx gc) dims { return u.smartHint(gtx, "day-smart", b, s) })
		}))
	}
	if len(extra) == 0 {
		return
	}
	m := op.Record(gtx.Ops)
	inner := gtx
	inner.Constraints = layout.Constraints{Min: image.Pt(max(width, gtx.Dp(120)), 0), Max: image.Pt(max(width, gtx.Dp(120)), 1e6)}
	call, size := record(inner, func(gtx gc) dims { return column(gtx, extra...) })
	y := h + gtx.Dp(3)
	if above {
		y = -size.Y - gtx.Dp(3)
	}
	at(gtx, image.Pt(0, y), func() { u.dayBox(gtx, size, func() { call.Add(gtx.Ops) }) })
	op.Defer(gtx.Ops, m.Stop())
}

// dayBox draws a part of the add field of a day and notes clicks in it.
func (u *ui) dayBox(gtx gc, size image.Point, w func()) {
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &u.quickDay)
	w()
}

func (u *ui) fastListChoice(gtx gc, key string, f frame, back *widget.Editor) dims {
	return u.dropdown(gtx, key, "Add to list", u.fastList, f, 12, u.listChoices("No list"), func(id string) { u.fastList, u.focus = id, back })
}

// smartHint shows the date read from a title; pressing it keeps the title as plain text.
func (u *ui) smartHint(gtx gc, key string, b *addBox, s *smartDate) dims {
	text := displayDate(s.date, u.settings, false)
	if s.clock != "" {
		text += ", reminder " + s.clock
	}
	return u.press(gtx, key, "Keep as plain text: "+text, func() { b.plain, u.focus = true, &b.ed }, func(gtx gc, hover bool) dims {
		ink := pal.muted
		if hover {
			ink = pal.text
		}
		gtx.Constraints.Min.X = 0
		return row(gtx, layout.Flexed(1, u.label(12, ink, text)), gapX(5), rigid(func(gtx gc) dims { return icon(gtx, "close", 12, ink) }))
	})
}

func (u *ui) sidePanel(gtx gc) dims {
	size, line := gtx.Constraints.Max, max(1, gtx.Dp(1))
	fill(gtx, pal.rail, image.Rectangle{Max: size}, 0)
	fill(gtx, pal.border, image.Rect(0, 0, line, size.Y), 0)
	if size.X == u.size.X { // under the calendar
		fill(gtx, pal.border, image.Rect(0, 0, size.X, line), 0)
	}
	rule := rigid(func(gtx gc) dims {
		fill(gtx, pal.border, image.Rect(0, 0, size.X, line), 0)
		return dims{Size: image.Pt(size.X, line)}
	})

	today := u.panel == panelToday
	title, sub, hint := "All Tasks", "", "Add a task…"
	f := u.panelForm
	opts := rowOptions{list: "side-all", compact: true, dates: true, toCalendar: true, reorder: u.prefs.Sort == sortManual, empty: "No tasks yet", emptySub: "Add one above. A date is optional."}
	order := u.prefs.Sort
	tasks := u.pick(func(t model.Task) bool { return (u.filter == "" || t.ListID == u.filter) && u.inLists(t) })
	if len(u.tasks) > 0 && len(tasks) == 0 && !u.prefs.ShowLater && !today {
		opts.empty, opts.emptySub = "Nothing soon", "Later plans are hidden. The eye button shows them."
	}
	if today {
		title, sub, order = "Today", shortDate(u.today, u.settings.CalendarSystem), sortManual
		if u.settings.ShowSecondaryCalendar && u.settings.CalendarSystem == model.CalendarEthiopian {
			sub += " (" + shortDate(u.today, model.CalendarGregorian) + ")"
		}
		opts = rowOptions{list: "side-today", compact: true, toCalendar: true, reorder: true, empty: "Clear day ahead", emptySub: "Add a task above, or drag one onto a calendar day."}
		tasks = u.pick(func(t model.Task) bool { return onDay(t, u.today) })
	}
	if f.start != "" {
		if f.start == u.today && f.end == "" {
			hint = "Add task for today…"
		}
	}
	b := &u.panelAdd
	add := func() {
		u.focus = &b.ed
		in, err := f.input(model.Task{})
		if err != nil {
			u.fail(err)
			return
		}
		in.ListID = u.fastList
		if u.add(b, in) {
			u.resetPanelForm()
			u.panelForm.open = f.open
		}
	}
	if submitted(gtx, &b.ed) {
		u.todo = append(u.todo, add)
	}

	addRow := []layout.FlexChild{rigid(func(gtx gc) dims {
		return row(gtx,
			layout.Flexed(1, func(gtx gc) dims {
				return u.field(gtx, &b.ed, hint, 12.5, frame{h: 30, padX: 9, padY: 4, radius: 6, bg: pal.elev, border: pal.strong})
			}), gapX(6),
			rigid(func(gtx gc) dims {
				return u.dateButton(gtx, "panel", f, false, func(gtx gc, open bool) dims {
					look, ink := frame{h: 30, padX: 7, radius: 6, bg: pal.elev, border: pal.strong}, pal.muted
					if open {
						look.bg, ink = pal.hover, pal.text
					}
					if f.start != "" {
						look.border, ink = pal.accent, pal.accent
					}
					return box(gtx, look, func(gtx gc) dims { return icon(gtx, "calendar", 16, ink) })
				})
			}), gapX(6),
			rigid(func(gtx gc) dims {
				arrow := "chevronRight"
				if f.open {
					arrow = "chevronDown"
				}
				return u.iconButton(gtx, "panel-details", "Details", arrow, func() {
					f.open, u.panelList.Position = !f.open, layout.Position{}
				})
			}), gapX(6),
			rigid(func(gtx gc) dims { return u.button(gtx, "panel-add", "", "Add", primary, true, add) }))
	})}
	var extra []layout.Widget
	usual := today && f.start == u.today && f.end == "" && f.remindOn == "" && f.dateType == model.DateTypeSpecific
	if text := u.whenText(f, false); text != "" && !usual { // the title and the hint already say today
		extra = append(extra, func(gtx gc) dims {
			return box(gtx, frame{h: 26, padX: 8, radius: 6, bg: pal.soft, border: pal.accent}, func(gtx gc) dims {
				gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(200))
				return row(gtx, layout.Rigid(u.label(11.5, pal.text, text)), gapX(4), rigid(func(gtx gc) dims {
					return u.bareIcon(gtx, "panel-clear", "Clear date", "close", 18, 12, pal.text, pal.hover, func() { f.clearDate(false); u.focus = &b.ed })
				}))
			})
		})
	}
	if u.fastList != u.filter && !f.open { // not to be missed while the details are closed
		extra = append(extra, func(gtx gc) dims {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(110))
			return u.fastListChoice(gtx, "panel-list", frame{h: 26, padX: 7, radius: 6, bg: pal.elev, border: pal.strong}, &b.ed)
		})
	}
	if len(extra) > 0 {
		addRow = append(addRow, gapY(7), rigid(func(gtx gc) dims { return flow(gtx, 6, extra...) }))
	}
	if s := u.smart(b, f.start); s != nil {
		addRow = append(addRow, gapY(7), rigid(func(gtx gc) dims { return u.smartHint(gtx, "panel-smart", b, s) }))
	}

	items := []layout.FlexChild{
		rigid(func(gtx gc) dims {
			return layout.Inset{Top: 8, Bottom: 8, Left: 14, Right: 12}.Layout(gtx, func(gtx gc) dims {
				return row(gtx,
					rigid(u.bold(15, pal.text, title)), gapX(8), layout.Flexed(1, u.label(11.5, pal.muted, sub)),
					rigid(func(gtx gc) dims {
						if today {
							return dims{}
						}
						return u.laterButton(gtx, false)
					}), gapX(6),
					rigid(func(gtx gc) dims {
						return u.iconButton(gtx, "close-panel", "Close side panel", "close", func() { u.panel = "" })
					}))
			})
		}), rule,
		rigid(func(gtx gc) dims {
			return layout.Inset{Top: 8, Bottom: 8, Left: 12, Right: 12}.Layout(gtx, func(gtx gc) dims { return column(gtx, addRow...) })
		}),
	}
	filters := func(gtx gc) dims {
		if today {
			return dims{}
		}
		look := frame{h: 28, padX: 8, radius: 6, bg: pal.elev, border: pal.border}
		half := func(w layout.Widget) layout.FlexChild {
			return layout.Flexed(1, func(gtx gc) dims { gtx.Constraints.Min.X = gtx.Constraints.Max.X; return w(gtx) })
		}
		var cells []layout.FlexChild
		if len(u.lists) > 0 {
			cells = append(cells, half(func(gtx gc) dims {
				return u.dropdown(gtx, "filter", "Show", u.filter, look, 12, u.listChoices("All tasks"), func(id string) { u.filter, u.fastList = id, id })
			}), gapX(6))
		}
		return row(gtx, append(cells, half(func(gtx gc) dims {
			return u.dropdown(gtx, "sort", "Sort", u.prefs.Sort, look, 12, sortChoices, u.setSort)
		}))...)
	}
	var content []layout.Widget
	if f.open { // scrolls with the tasks, so it can be reached in a low window too
		content = append(content, func(gtx gc) dims { return u.panelDetails(gtx, f) }, func(gtx gc) dims {
			return layout.Inset{Bottom: 10}.Layout(gtx, filters)
		})
	} else {
		items = append(items, rule, rigid(func(gtx gc) dims {
			if today {
				return dims{}
			}
			return layout.Inset{Top: 8, Left: 12, Right: 12}.Layout(gtx, filters)
		}))
	}
	content = append(content, u.rows(gtx, sortTasks(tasks, order), opts)...)
	items = append(items, layout.Flexed(1, func(gtx gc) dims {
		return layout.Inset{Top: 8, Left: 10}.Layout(gtx, func(gtx gc) dims { return u.list(gtx, &u.panelList, content) })
	}))
	return column(gtx, items...)
}

// panelDetails has the fields of quickDetails for the side panel; the date has its own button there.
func (u *ui) panelDetails(gtx gc, f *form) dims {
	half := func(name string, w layout.Widget) layout.FlexChild {
		return layout.Flexed(1, func(gtx gc) dims { return u.named(gtx, name, w) })
	}
	items := []layout.FlexChild{
		rigid(func(gtx gc) dims {
			return u.named(gtx, "Reminder", func(gtx gc) dims { return u.dateField(gtx, "panel-remind", f, true, "No reminder") })
		}), gapY(8),
		rigid(func(gtx gc) dims {
			return layout.Flex{}.Layout(gtx,
				half("Priority", func(gtx gc) dims { return u.prioritySelect(gtx, "panel-priority", f) }), gapX(8),
				half("Repeat", func(gtx gc) dims { return u.repeatSelect(gtx, "panel-repeat", f, "Never") }))
		}), gapY(8),
	}
	if kind, _ := f.repeatDays(); kind == model.RecurrenceWeekly || kind == model.RecurrenceMonthly {
		items = append(items, rigid(func(gtx gc) dims { return u.repeatPicker(gtx, "panel-repeat-on", f) }), gapY(8))
	}
	if len(u.lists) > 0 {
		items = append(items, rigid(func(gtx gc) dims {
			return u.named(gtx, "List", func(gtx gc) dims { return u.fastListChoice(gtx, "panel-list", inputFrame(), &u.panelAdd.ed) })
		}), gapY(8))
	}
	items = append(items, rigid(func(gtx gc) dims { return u.noteField(gtx, "panel-note:", &f.note) }), gapY(12))
	return column(gtx, items...)
}

// chipSelect is a small dropdown with its name in front.
func (u *ui) chipSelect(gtx gc, key, name, current string, opts []choice, pick func(string)) dims {
	return box(gtx, frame{h: 28, padX: 7, radius: 6, bg: pal.elev, border: pal.border}, func(gtx gc) dims {
		return row(gtx, rigid(u.label(11.5, pal.faint, name)), rigid(func(gtx gc) dims {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(120))
			return u.dropdown(gtx, key, name, current, frame{h: 24, padX: 5, radius: 4}, 12, opts, pick)
		}))
	})
}

func (u *ui) sortSelect(gtx gc) dims {
	return u.chipSelect(gtx, "sort", "Sort", u.prefs.Sort, sortChoices, u.setSort)
}

func (u *ui) setSort(by string) { u.prefs.Sort = by; u.savePrefs() }

var sortChoices = []choice{{sortManual, "My order"}, {sortDate, "Date"}, {sortPriority, "Priority"}, {sortName, "Name"}}

func (u *ui) listChoices(none string) []choice {
	out := []choice{{"", none}}
	for _, l := range u.lists {
		out = append(out, choice{l.ID, l.Name})
	}
	return out
}
