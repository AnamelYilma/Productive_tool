package main

import (
	"image"
	"strconv"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"todo-calendar/internal/model"
)

// popped is the open menu or date picker, drawn last and above everything else.
type popped struct {
	call          op.CallOp
	control, size image.Point
}

// openMenu opens or closes the popup of the button with the same key. The keyboard then works inside the popup.
func (u *ui) openMenu(key string) {
	if u.menu == key {
		u.closeMenu()
		return
	}
	// The mouse tells where the button is: its place in the window minus its place in the button
	if h := u.btn(key).History(); len(h) > 0 && h[len(h)-1].Start.Equal(u.pressTime) {
		u.origins[key] = u.pressAt.Sub(h[len(h)-1].Position)
	}
	u.menu, u.menuIndex, u.menuHover, u.focus = key, -1, -1, &u.menuKeys
}

// closeMenu closes the popup and gives the keyboard back to its button.
func (u *ui) closeMenu() {
	if u.menu != "" {
		u.focus = u.btn(u.menu)
		u.menu = ""
	}
}

// popup shows w next to a control of the given size, inside the window. A click outside closes it.
func (u *ui) popup(gtx gc, control image.Point, w layout.Widget) {
	u.typing = true // letters are not shortcuts now
	gtx.Metric = u.metric
	gtx.Constraints = layout.Constraints{Max: image.Pt(gtx.Dp(320), u.size.Y-2*gtx.Dp(8))}
	outer := pressing
	pressing.u = nil
	call, size := record(gtx, func(gtx gc) dims {
		return box(gtx, frame{padX: 5, padY: 5, radius: 8, bg: pal.surface, border: pal.strong}, w)
	})
	pressing = outer
	u.popped = &popped{call: call, control: control, size: size}
}

func (u *ui) drawPopup(gtx gc) {
	p := u.popped
	if p == nil {
		return
	}
	u.popped = nil
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &u.menu, Kinds: pointer.Press | pointer.Scroll, ScrollY: pointer.ScrollRange{Min: -1e6, Max: 1e6}})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok && e.Kind == pointer.Press {
			u.todo = append(u.todo, func() { u.menu = "" })
		}
	}
	all := clip.Rect{Max: u.size}.Push(gtx.Ops)
	event.Op(gtx.Ops, &u.menu)
	all.Pop()

	m, gap := gtx.Dp(8), gtx.Dp(4)
	at := u.size.Sub(p.size).Div(2)
	if o, ok := u.origins[u.menu]; ok {
		at = image.Pt(o.X, o.Y+p.control.Y+gap)
		if at.Y+p.size.Y+m > u.size.Y && o.Y-gap-p.size.Y >= m {
			at.Y = o.Y - gap - p.size.Y
		}
	}
	at.X, at.Y = max(m, min(at.X, u.size.X-p.size.X-m)), max(m, min(at.Y, u.size.Y-p.size.Y-m))
	defer op.Offset(at).Push(gtx.Ops).Pop()
	u.enter(gtx, "popup:"+u.menu, 0, -4, pal.surface, func(gtx gc) dims {
		defer clip.Rect{Max: p.size}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, &u.popped) // clicks between the options must not reach the closing area
		event.Op(gtx.Ops, &u.menuKeys)
		for {
			if _, ok := gtx.Event(pointer.Filter{Target: &u.popped, Kinds: pointer.Press}); !ok {
				break
			}
		}
		p.call.Add(gtx.Ops)
		return dims{Size: p.size}
	})
}

// menuKey returns the next of the given keys pressed while the popup has the keyboard.
func (u *ui) menuKey(gtx gc, names ...key.Name) (key.Name, bool) {
	filters := []event.Filter{key.FocusFilter{Target: &u.menuKeys}}
	for _, n := range names {
		filters = append(filters, key.Filter{Focus: &u.menuKeys, Name: n})
	}
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			return "", false
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			return e.Name, true
		}
	}
}

// dropdown shows the current option and opens a menu with the others. Give it a minimum width to stretch it.
func (u *ui) dropdown(gtx gc, name, title, current string, f frame, size unit.Sp, opts []choice, pick func(string)) dims {
	chosen := 0
	for i, o := range opts {
		if o.value == current {
			chosen = i
		}
	}
	text := opts[chosen].text
	for { // the arrows open it too
		ev, ok := gtx.Event(key.Filter{Focus: u.btn(name), Name: key.NameDownArrow}, key.Filter{Focus: u.btn(name), Name: key.NameUpArrow})
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press && u.menu != name {
			u.todo = append(u.todo, func() { u.openMenu(name) })
		}
	}
	d := u.press(gtx, name, title+": "+text, func() { u.openMenu(name) }, func(gtx gc, hover bool) dims {
		if hover {
			f.bg = pal.hover
		}
		if u.menu == name {
			f.bg, f.border = pal.surface, pal.accent
		}
		return box(gtx, f, func(gtx gc) dims {
			label := rigid(u.label(size, pal.text, text))
			if gtx.Constraints.Min.X > 0 {
				label = layout.Flexed(1, u.label(size, pal.text, text))
			}
			return row(gtx, label, gapX(5), rigid(func(gtx gc) dims { return icon(gtx, "chevronDown", 12, pal.muted) }))
		})
	})
	if u.menu != name {
		return d
	}
	if u.menuIndex < 0 {
		u.menuIndex = chosen
		u.menuList.Position = layout.Position{First: max(0, chosen-3)}
	}
	choose := func(i int) func() { return func() { u.closeMenu(); pick(opts[i].value) } }
	for {
		k, ok := u.menuKey(gtx, key.NameUpArrow, key.NameDownArrow, key.NameHome, key.NameEnd, key.NameReturn, key.NameEnter, key.NameSpace, key.NameTab)
		if !ok {
			break
		}
		switch k {
		case key.NameUpArrow:
			u.menuIndex = (u.menuIndex + len(opts) - 1) % len(opts)
		case key.NameDownArrow:
			u.menuIndex = (u.menuIndex + 1) % len(opts)
		case key.NameHome:
			u.menuIndex = 0
		case key.NameEnd:
			u.menuIndex = len(opts) - 1
		case key.NameTab:
			u.todo = append(u.todo, u.closeMenu)
		default:
			u.todo = append(u.todo, choose(u.menuIndex))
		}
		if p := u.menuList.Position; u.menuIndex < p.First {
			u.menuList.ScrollTo(u.menuIndex)
		} else if u.menuIndex >= p.First+p.Count-1 {
			u.menuList.ScrollTo(max(0, u.menuIndex-p.Count+2))
		}
	}
	u.popup(gtx, d.Size, func(gtx gc) dims {
		var items []layout.Widget
		gtx.Constraints.Min = image.Pt(max(d.Size.X-gtx.Dp(10), gtx.Dp(130)), 0)
		gtx.Constraints.Max.X = gtx.Constraints.Min.X
		gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, gtx.Dp(300))
		for i, o := range opts {
			items = append(items, func(gtx gc) dims {
				return u.press(gtx, "option:"+o.value, o.text, choose(i), func(gtx gc, hover bool) dims {
					if hover && u.menuHover != i { // the mouse and the arrows move the same mark
						u.menuHover, u.menuIndex = i, i
						gtx.Execute(op.InvalidateCmd{})
					}
					f, ink, name := frame{h: 30, padX: 9, radius: 5}, pal.text, u.label
					if o.value == current {
						f.bg, name = pal.soft, u.bold
					}
					if u.menuIndex == i {
						f.bg = pal.hover
						if o.value == current {
							f.bg = pal.softHover
						}
					}
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return box(gtx, f, func(gtx gc) dims {
						return row(gtx, layout.Flexed(1, name(12.5, ink, o.text)), rigid(func(gtx gc) dims {
							if o.value != current {
								return dims{}
							}
							return icon(gtx, "check", 13, pal.accent)
						}))
					})
				})
			})
		}
		if len(items) <= 9 { // a list always takes the full height, so it is only used when needed
			var all []layout.FlexChild
			for _, w := range items {
				all = append(all, rigid(w))
			}
			return column(gtx, all...)
		}
		return u.list(gtx, &u.menuList, items)
	})
	return d
}

// picking is what the open date picker needs to remember.
type picking struct {
	month   string // a day in the month it shows
	cursor  string // the day marked with the arrow keys; "" = none
	hover   string
	ranging bool // two clicks choose a start and an end
	waiting bool // the start is chosen, the end is not
}

// whenText names the date of a form: a day, a range or a deadline, and the reminder time when there is one.
func (u *ui) whenText(f *form, remind bool) string {
	system := u.settings.CalendarSystem
	full := func(iso string) string { return shortDate(iso, system) + ", " + yearOf(iso, system) }
	text := ""
	switch {
	case remind && f.remindOn == "" || !remind && f.start == "":
		return ""
	case remind:
		text = full(f.remindOn)
	case f.end > f.start:
		text = shortDate(f.start, system) + " – " + full(f.end)
	default:
		text = full(f.start)
		if f.dateType == model.DateTypeDeadline {
			text = "Due " + text
		}
	}
	if f.remindOn != "" && (remind || f.remindOn == f.start) {
		text += " · " + f.clock.Text()
	}
	return text
}

// dateButton is the one way to set a date. It opens a calendar for a day, a range, and a time.
// With remind it sets the reminder of the form instead of its date.
func (u *ui) dateButton(gtx gc, name string, f *form, remind bool, w func(gtx gc, open bool) dims) dims {
	name = "date:" + name
	title := "Date: "
	if remind {
		title = "Reminder: "
	}
	if text := u.whenText(f, remind); text != "" {
		title += text
	} else {
		title += "none"
	}
	d := u.press(gtx, name, title, func() {
		u.openMenu(name)
		month := f.start
		if remind && f.remindOn != "" {
			month = f.remindOn
		}
		if month == "" {
			month = u.today
		}
		u.picking = picking{month: month, ranging: !remind && f.end > f.start}
	}, func(gtx gc, hover bool) dims { return w(gtx, hover || u.menu == name) })
	if u.menu == name {
		u.popup(gtx, d.Size, func(gtx gc) dims { return u.calendarBox(gtx, f, remind) })
	}
	return d
}

// dateField is a date button that looks like the other fields, with a button to clear it.
func (u *ui) dateField(gtx gc, name string, f *form, remind bool, hint string) dims {
	text, ink := u.whenText(f, remind), pal.text
	if text == "" {
		text, ink = hint, pal.faint
	}
	items := []layout.FlexChild{layout.Flexed(1, func(gtx gc) dims {
		return u.dateButton(gtx, name, f, remind, func(gtx gc, open bool) dims {
			look := inputFrame()
			if u.menu == "date:"+name {
				look.bg, look.border = pal.surface, pal.accent
			} else if open {
				look.bg = pal.hover
			}
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return box(gtx, look, func(gtx gc) dims {
				return row(gtx, rigid(func(gtx gc) dims { return icon(gtx, "calendar", 14, pal.muted) }), gapX(8), layout.Flexed(1, u.label(13, ink, text)))
			})
		})
	})}
	if ink == pal.text {
		items = append(items, gapX(4), rigid(func(gtx gc) dims {
			return u.bareIcon(gtx, "clear:"+name, clearName(remind), "close", 28, 14, pal.text, pal.hover, func() { f.clearDate(remind) })
		}))
	}
	return row(gtx, items...)
}

func clearName(remind bool) string {
	if remind {
		return "Clear reminder"
	}
	return "Clear date"
}

func (f *form) clearDate(remind bool) {
	if !remind {
		if f.remindOn == f.start { // the reminder belonged to that day
			f.remindOn = ""
		}
		f.start, f.end, f.dateType = "", "", model.DateTypeSpecific
		return
	}
	f.remindOn = ""
}

func (f *form) setTime(day string) {
	f.remindOn = day
	if f.clock.Text() == "" {
		f.clock.SetText("09:00")
	}
}

// setDates changes the days of the form. A reminder on the first day moves along.
func (f *form) setDates(start, end string) {
	if f.remindOn != "" && f.remindOn == f.start {
		f.remindOn = start
	}
	f.start, f.end = start, ""
	if end > start {
		f.end, f.dateType = end, model.DateTypeRange
	} else if f.dateType == model.DateTypeRange {
		f.dateType = model.DateTypeSpecific
	}
}

func (u *ui) pickDay(f *form, remind bool, day string) {
	p := &u.picking
	p.cursor = ""
	switch {
	case remind:
		f.setTime(day)
	case p.ranging && p.waiting:
		f.setDates(min(f.start, day), max(f.start, day))
		p.waiting = false
	default:
		f.setDates(day, "")
		p.waiting = p.ranging
	}
}

func (u *ui) calendarBox(gtx gc, f *form, remind bool) dims {
	p, system := &u.picking, u.settings.CalendarSystem
	shift := func(n int) func() { return func() { p.month = monthStart(p.month, system, n) } }
	for {
		k, ok := u.menuKey(gtx, key.NameLeftArrow, key.NameRightArrow, key.NameUpArrow, key.NameDownArrow,
			key.NamePageUp, key.NamePageDown, key.NameReturn, key.NameEnter, key.NameSpace)
		if !ok {
			break
		}
		if p.cursor == "" {
			p.cursor = p.month
		}
		switch k {
		case key.NameLeftArrow:
			p.cursor = addDays(p.cursor, -1)
		case key.NameRightArrow:
			p.cursor = addDays(p.cursor, 1)
		case key.NameUpArrow:
			p.cursor = addDays(p.cursor, -7)
		case key.NameDownArrow:
			p.cursor = addDays(p.cursor, 7)
		case key.NamePageUp:
			p.cursor = monthStart(p.cursor, system, -1)
		case key.NamePageDown:
			p.cursor = monthStart(p.cursor, system, 1)
		default:
			day := p.cursor
			u.todo = append(u.todo, func() {
				u.pickDay(f, remind, day)
				if !p.waiting {
					u.closeMenu()
				}
			})
		}
		p.month = p.cursor
	}
	if submitted(gtx, &f.clock) {
		u.todo = append(u.todo, u.closeMenu)
	}

	g := newMonthGrid(p.month, system, u.settings.WeekStartsOn)
	from, to := f.start, max(f.start, f.end)
	if remind {
		from, to = f.remindOn, f.remindOn
	} else if p.waiting && p.hover != "" {
		from, to = min(f.start, p.hover), max(f.start, p.hover)
	}
	p.hover = ""
	w, h := gtx.Dp(34), gtx.Dp(29)
	gtx.Constraints.Min, gtx.Constraints.Max.X = image.Pt(7*w, 0), 7*w

	day := func(gtx gc, i int, c cell) dims {
		return u.press(gtx, "pick:"+c.iso, "Pick "+c.iso, func() { u.pickDay(f, remind, c.iso) }, func(gtx gc, hover bool) dims {
			size := gtx.Constraints.Max
			ink, name, r := pal.text, u.label, image.Rectangle{Max: size}.Inset(gtx.Dp(1))
			if !c.inMonth {
				ink = pal.faint
			}
			if hover {
				p.hover = c.iso
			}
			if from != "" && from < to && from <= c.iso && c.iso <= to { // one band from the start to the end
				band := image.Rect(0, r.Min.Y, size.X, r.Max.Y)
				if c.iso == from {
					band.Min.X = size.X / 2
				}
				if c.iso == to {
					band.Max.X = size.X / 2
				}
				fill(gtx, pal.rng, band, 0)
				ink = pal.rngInk
			}
			switch {
			case from != "" && (c.iso == from || c.iso == to):
				fill(gtx, pal.accent, r, 6)
				ink, name = pal.accentInk, u.bold
			case hover:
				fill(gtx, pal.hover, r, 6)
			}
			if c.iso == u.today && ink != pal.accentInk {
				outline(gtx, pal.accent, r, 6, 1)
			}
			if c.iso == p.cursor {
				outline(gtx, pal.text, r, 6, 2)
			}
			return layout.Center.Layout(gtx, name(12.5, ink, strconv.Itoa(c.day)))
		})
	}
	option := func(name, id string, on bool, do func()) layout.FlexChild {
		return rigid(func(gtx gc) dims {
			return box(gtx, frame{h: 32, padX: 4}, func(gtx gc) dims {
				return row(gtx, layout.Flexed(1, u.label(12.5, pal.text, name)), rigid(func(gtx gc) dims { return u.toggle(gtx, id, name, on, do) }))
			})
		})
	}

	items := []layout.FlexChild{
		rigid(func(gtx gc) dims {
			return row(gtx,
				rigid(func(gtx gc) dims {
					return u.iconButton(gtx, "pick-prev", "Previous month in date picker", "chevronLeft", shift(-1))
				}),
				layout.Flexed(1, centered(u.bold(13, pal.text, g.heading))),
				rigid(func(gtx gc) dims {
					return u.iconButton(gtx, "pick-next", "Next month in date picker", "chevronRight", shift(1))
				}))
		}),
		rigid(func(gtx gc) dims {
			for i := range 7 {
				place(gtx, image.Rect(i*w, 0, (i+1)*w, h), func(gtx gc) dims {
					return layout.Center.Layout(gtx, u.label(11, pal.faint, parseISO(g.cells[i].iso).Format("Mon")))
				})
			}
			for i, c := range g.cells {
				at := image.Pt(i%7*w, h+i/7*h)
				place(gtx, image.Rectangle{Min: at, Max: at.Add(image.Pt(w, h))}, func(gtx gc) dims { return day(gtx, i, c) })
			}
			return dims{Size: image.Pt(7*w, 7*h)} // always room for six weeks, so the box keeps its size
		}),
		gapY(4),
		rigid(func(gtx gc) dims {
			fill(gtx, pal.border, image.Rect(0, 0, 7*w, max(1, gtx.Dp(1))), 0)
			return dims{Size: image.Pt(7*w, gtx.Dp(4))}
		}),
	}
	if !remind {
		items = append(items, option("Date range", "pick-range", p.ranging, func() {
			p.ranging = !p.ranging
			p.waiting = p.ranging && f.start != ""
			if !p.ranging && f.end != "" {
				f.setDates(f.start, "")
			}
		}))
		if f.start != "" && f.end == "" && !p.ranging {
			items = append(items, option("Deadline", "pick-deadline", f.dateType == model.DateTypeDeadline, func() {
				if f.dateType == model.DateTypeDeadline {
					f.dateType = model.DateTypeSpecific
				} else {
					f.dateType = model.DateTypeDeadline
				}
			}))
		}
		if f.start != "" {
			items = append(items, option("All day", "pick-allday", f.remindOn == "", func() {
				if f.remindOn != "" {
					f.remindOn = ""
					return
				}
				f.setTime(f.start)
				u.focus = &f.clock
			}))
		}
	}
	if f.remindOn != "" {
		items = append(items, rigid(func(gtx gc) dims {
			return box(gtx, frame{h: 34, padX: 4}, func(gtx gc) dims {
				name := "Reminder time"
				if !remind && f.remindOn != f.start {
					name = "Reminder " + shortDate(f.remindOn, system)
				}
				return row(gtx, layout.Flexed(1, u.label(12.5, pal.text, name)), rigid(func(gtx gc) dims {
					gtx.Constraints.Max.X = gtx.Dp(62)
					look := inputFrame()
					look.h, look.padY = 28, 3
					if _, err := reminderAt(u.today, f.clock.Text()); err != nil {
						look.border = pal.late
					}
					return u.field(gtx, &f.clock, "15:30", 13, look)
				}))
			})
		}))
	}
	items = append(items, gapY(4), rigid(func(gtx gc) dims {
		return row(gtx,
			rigid(func(gtx gc) dims {
				return u.button(gtx, "pick-clear", "", "Clear", ghost, true, func() { f.clearDate(remind); p.waiting = false })
			}),
			rigid(func(gtx gc) dims {
				return u.button(gtx, "pick-today", "", "Pick today", ghost, true, func() { p.month = u.today; u.pickDay(f, remind, u.today) })
			}), push(),
			rigid(func(gtx gc) dims { return u.button(gtx, "pick-done", "", "Done", primary, true, u.closeMenu) }))
	}))
	return column(gtx, items...)
}
