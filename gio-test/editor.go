package main

import (
	"fmt"
	"image"
	"image/color"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/widget"

	"todo-calendar/internal/model"
)

// form holds the fields of a task: in the open task editor, or under the add box of a page.
// Nothing but subtasks is saved until Save or Add is pressed.
type form struct {
	id   string
	open bool // the details under the add box are shown

	title, note, clock   widget.Editor
	dateType, start, end string
	priority, recurrence string
	listID               string
	remindOn             string // date of the reminder; "" = none

	err  string
	list widget.List
}

func newForm(t model.Task) *form {
	f := &form{
		id: t.ID, title: wrapped(), clock: line(5), dateType: t.DateType, start: t.StartDate, end: t.EndDate,
		priority: t.Priority, recurrence: t.Recurrence, listID: t.ListID,
	}
	f.title.SetText(t.Title)
	f.note.SetText(t.Note)
	date, clock := reminderParts(t.ReminderAt)
	f.remindOn = date
	f.clock.SetText(clock)
	return f
}

// open shows the editor for a task. Changes in an editor that is still open are saved first.
func (u *ui) open(id string) {
	u.save()
	if t := u.task(id); t != nil {
		u.form, u.quickDay, u.menu = newForm(*t), "", ""
	}
}

// reminderParts splits a stored reminder into its local date and HH:MM time.
func reminderParts(raw string) (date, clock string) {
	if raw == "" {
		return "", ""
	}
	t, err := model.ParseReminderTime(raw, time.Local)
	if err != nil {
		return "", ""
	}
	t = t.Local()
	return t.Format(isoDate), t.Format("15:04")
}

// reminderAt is the opposite of reminderParts.
func reminderAt(date, clock string) (string, error) {
	t, err := time.ParseInLocation(isoDate+" 15:04", date+" "+strings.TrimSpace(clock), time.Local)
	if err != nil {
		return "", fmt.Errorf("write the reminder time like 15:30")
	}
	return t.UTC().Format(time.RFC3339), nil
}

// input turns the form into what the database expects. It leaves the title to the caller.
func (f *form) input(old model.Task) (model.TaskInput, error) {
	in := model.TaskInput{
		Note: f.note.Text(), DateType: f.dateType, StartDate: f.start,
		Priority: f.priority, Recurrence: f.recurrence, ListID: f.listID,
	}
	if f.dateType == model.DateTypeRange {
		in.EndDate = max(f.start, f.end)
	}
	if f.remindOn == "" {
		return in, nil
	}
	if date, clock := reminderParts(old.ReminderAt); date == f.remindOn && clock == strings.TrimSpace(f.clock.Text()) {
		in.ReminderAt = old.ReminderAt // unchanged, so one that was already shown is not shown again
		return in, nil
	}
	var err error
	in.ReminderAt, err = reminderAt(f.remindOn, f.clock.Text())
	return in, err
}

func (u *ui) save() {
	f := u.form
	if f == nil {
		return
	}
	t := u.task(f.id)
	if t == nil {
		u.form = nil
		return
	}
	in, err := f.input(*t)
	in.Title = oneLine(&f.title)
	if strings.TrimSpace(in.Title) == "" {
		err = fmt.Errorf("the task needs a title")
	}
	if err == nil {
		_, err = u.st.UpdateTask(f.id, in)
	}
	if err != nil {
		f.err = err.Error()
		return
	}
	u.form = nil
}

// drawer slides the task editor in from the right, and out again after it was closed.
func (u *ui) drawer(gtx gc) {
	goal, moving := float32(0), gtx
	if u.form != nil {
		goal, u.leaving = 1, u.form
	} else {
		gtx = gtx.Disabled()
	}
	if u.leaving == nil {
		return
	}
	shown := u.tween(moving, "drawer", goal, 0, motionTime)
	f := u.leaving
	t := u.task(f.id)
	if t == nil || shown <= 0 && goal == 0 {
		u.form, u.leaving = nil, nil
		return
	}
	size := gtx.Constraints.Max
	u.press(gtx, "backdrop", "Close editor", u.save, func(gtx gc, _ bool) dims {
		fill(gtx, color.NRGBA{R: 10, G: 14, B: 22, A: uint8(92 * shown)}, image.Rectangle{Max: size}, 0)
		return dims{Size: size}
	})
	w := min(size.X*92/100, gtx.Dp(420))
	x := size.X - round(float32(w)*shown)
	place(gtx, image.Rect(x, 0, x+w, size.Y), func(gtx gc) dims {
		// Takes the clicks on empty parts of the editor, which would otherwise reach the backdrop and close it
		u.press(gtx, "drawer", "Edit task", func() {}, func(gtx gc, _ bool) dims {
			size := gtx.Constraints.Max
			fill(gtx, pal.surface, image.Rectangle{Max: size}, 0)
			fill(gtx, pal.strong, image.Rect(0, 0, max(1, gtx.Dp(1)), size.Y), 0)
			return dims{Size: size}
		})
		return layout.Inset{Top: 18, Bottom: 18, Left: 20, Right: 12}.Layout(gtx, func(gtx gc) dims { return u.drawerContent(gtx, f, *t) })
	})
}

func (u *ui) named(gtx gc, name string, w layout.Widget) dims {
	return column(gtx, rigid(u.bold(12, pal.muted, name)), gapY(5), rigid(func(gtx gc) dims {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return w(gtx)
	}))
}

func (u *ui) prioritySelect(gtx gc, key string, f *form) dims {
	return u.dropdown(gtx, key, "Priority", f.priority, inputFrame(), 13,
		[]choice{{model.PriorityLow, "Low"}, {model.PriorityMedium, "Medium"}, {model.PriorityHigh, "High"}}, func(v string) { f.priority = v })
}

func (u *ui) repeatSelect(gtx gc, key string, f *form, none string) dims {
	kind, _ := f.repeatDays()
	return u.dropdown(gtx, key, "Repeat", kind, inputFrame(), 13, []choice{
		{model.RecurrenceNone, none}, {model.RecurrenceDaily, "Daily"}, {model.RecurrenceWeekly, "Weekly"},
		{model.RecurrenceMonthly, "Monthly"}, {model.RecurrenceYearly, "Yearly"},
	}, func(v string) { f.repeat(v, u.today) })
}

func (u *ui) listSelect(gtx gc, key string, f *form) dims {
	return u.dropdown(gtx, key, "List", f.listID, inputFrame(), 13, u.listChoices("No list"), func(v string) { f.listID = v })
}

func (u *ui) drawerContent(gtx gc, f *form, t model.Task) dims {
	if submitted(gtx, &f.title) {
		u.todo = append(u.todo, u.save)
	}
	var items []layout.Widget
	add := func(w layout.Widget) {
		items = append(items, func(gtx gc) dims {
			return layout.Inset{Bottom: 14, Right: 4}.Layout(gtx, func(gtx gc) dims {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return w(gtx)
			})
		})
	}
	pair := func(a, b layout.Widget) layout.Widget {
		return func(gtx gc) dims {
			return layout.Flex{}.Layout(gtx, layout.Flexed(1, a), gapX(10), layout.Flexed(1, b))
		}
	}
	field := func(name string, w layout.Widget) layout.Widget {
		return func(gtx gc) dims { return u.named(gtx, name, w) }
	}

	add(field("Title", func(gtx gc) dims { return u.field(gtx, &f.title, "Task title", 15, inputFrame()) }))
	add(func(gtx gc) dims { return u.noteField(gtx, "form-note:", &f.note) })
	add(func(gtx gc) dims {
		done, total := subtaskCount(t)
		return column(gtx, rigid(func(gtx gc) dims {
			cells := []layout.FlexChild{rigid(u.bold(12, pal.muted, "Subtasks")), push()}
			if total > 0 {
				cells = append(cells, rigid(func(gtx gc) dims {
					return box(gtx, frame{padX: 7, padY: 1, radius: 9, bg: pal.elev, border: pal.border}, u.bold(11, pal.muted, fmt.Sprintf("%d/%d", done, total)))
				}))
			}
			return row(gtx, cells...)
		}), gapY(5), rigid(func(gtx gc) dims { return u.subtasks(gtx, "form", t, "Add a subtask and press Enter…", true) }))
	})
	if len(u.lists) > 0 {
		add(field("List", func(gtx gc) dims { return u.listSelect(gtx, "form-list", f) }))
	}
	add(field("When", func(gtx gc) dims {
		hint := "Optional. You can also drag the task onto a calendar day."
		switch {
		case f.end > f.start:
			hint = displayDate(f.start, u.settings, true) + " – " + displayDate(f.end, u.settings, true)
		case f.start != "":
			hint = displayDate(f.start, u.settings, true)
		}
		return column(gtx,
			rigid(func(gtx gc) dims { return u.dateField(gtx, "form-when", f, false, "Pick a date") }), gapY(5),
			rigid(u.taskTitle(11.5, pal.faint, hint, false, 2)))
	}))
	add(pair(
		field("Priority", func(gtx gc) dims { return u.prioritySelect(gtx, "form-priority", f) }),
		field("Repeat", func(gtx gc) dims { return u.repeatSelect(gtx, "form-repeat", f, "None") })))
	if kind, _ := f.repeatDays(); kind == model.RecurrenceWeekly || kind == model.RecurrenceMonthly {
		add(func(gtx gc) dims { return u.repeatPicker(gtx, "form-repeat-on", f) })
	}
	add(field("Reminder", func(gtx gc) dims { return u.dateField(gtx, "form-remind", f, true, "No reminder") }))

	rule := func(top, bottom int) layout.FlexChild {
		return rigid(func(gtx gc) dims {
			w := gtx.Constraints.Max.X - gtx.Dp(8)
			y := gtx.Metric.Dp(1) * top
			fill(gtx, pal.border, image.Rect(0, y, w, y+max(1, gtx.Dp(1))), 0)
			return dims{Size: image.Pt(w, y+gtx.Metric.Dp(1)*bottom)}
		})
	}
	return column(gtx,
		rigid(func(gtx gc) dims {
			return layout.Inset{Right: 8}.Layout(gtx, func(gtx gc) dims {
				text := "Mark done"
				if t.Done {
					text = "Completed"
				}
				return row(gtx,
					rigid(func(gtx gc) dims {
						return u.press(gtx, "form-check", checkName(t), func() { u.toggleDone(t.ID) }, func(gtx gc, hover bool) dims {
							look := frame{h: 29, padX: 10, radius: 6, bg: pal.elev, border: pal.strong}
							if hover {
								look.bg = pal.hover
							}
							return box(gtx, look, func(gtx gc) dims {
								return row(gtx, rigid(func(gtx gc) dims {
									return u.check(gtx.Disabled(), "form-mark", "", t.Done, pal.strong, 16, func() {})
								}), gapX(8), rigid(u.label(12.5, pal.text, text)))
							})
						})
					}), push(),
					rigid(func(gtx gc) dims { return u.iconButton(gtx, "form-close", "Close", "close", u.save) }))
			})
		}),
		rule(14, 16),
		layout.Flexed(1, func(gtx gc) dims { return u.list(gtx, &f.list, items) }),
		rigid(func(gtx gc) dims {
			if f.err == "" {
				return dims{}
			}
			return layout.Inset{Top: 6}.Layout(gtx, u.taskTitle(13, pal.late, "Not saved: "+f.err, false, 0))
		}),
		rule(4, 16),
		rigid(func(gtx gc) dims {
			return layout.Inset{Right: 8}.Layout(gtx, func(gtx gc) dims {
				return row(gtx,
					rigid(func(gtx gc) dims {
						return u.button(gtx, "form-delete", "trash", "Delete", ghost, false, func() { u.remove(t.ID) })
					}),
					push(),
					rigid(func(gtx gc) dims {
						return u.button(gtx, "form-cancel", "", "Cancel", secondary, false, func() { u.form = nil })
					}),
					gapX(6),
					rigid(func(gtx gc) dims { return u.button(gtx, "form-save", "", "Save", primary, false, u.save) }))
			})
		}))
}

func yearOf(iso, system string) string {
	if system == model.CalendarEthiopian {
		return fmt.Sprint(ethOf(iso).Year)
	}
	return iso[:4]
}
