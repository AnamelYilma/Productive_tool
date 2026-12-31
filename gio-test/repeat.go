package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/layout"

	"todo-calendar/internal/model"
)

// repeatDays returns how the task repeats and on which days. Without chosen days it is the day of its date.
func (f *form) repeatDays() (kind string, days []int) {
	kind, days, _ = model.RepeatDays(f.recurrence)
	if len(days) == 0 && f.start != "" {
		date := parseISO(f.start)
		days = []int{date.Day()}
		if kind == model.RecurrenceWeekly {
			days[0] = int(date.Weekday())
		}
	}
	return kind, days
}

// repeat starts a repetition. One needs a date to count from, so a task without one starts today.
func (f *form) repeat(kind, today string) {
	f.recurrence = kind
	if kind != model.RecurrenceNone && f.start == "" {
		f.start = today
	}
}

// repeatOn adds or removes a day. At least one stays.
func (f *form) repeatOn(day int, today string) {
	if f.start == "" {
		f.start = today
	}
	kind, days := f.repeatDays()
	if i := slices.Index(days, day); i < 0 {
		days = append(days, day)
	} else if len(days) > 1 {
		days = slices.Delete(days, i, i+1)
	}
	slices.Sort(days)
	var text []string
	for _, d := range days {
		text = append(text, strconv.Itoa(d))
	}
	f.recurrence = kind + ":" + strings.Join(text, ",")
	if f.dateType == model.DateTypeRange {
		return
	}
	for !model.RepeatsOn(kind, days, parseISO(f.start)) { // the first time is on a chosen day too
		f.start = addDays(f.start, 1)
	}
}

// repeatText says when a task repeats, like "Mon, Wed" or "monthly on 1, 15".
func repeatText(recurrence string, weekStart int) string {
	kind, days, _ := model.RepeatDays(recurrence)
	if len(days) == 0 {
		return kind
	}
	var names []string
	if kind == model.RecurrenceWeekly {
		for i := range 7 {
			if d := (weekStart + i) % 7; slices.Contains(days, d) {
				names = append(names, time.Weekday(d).String()[:3])
			}
		}
		return strings.Join(names, ", ")
	}
	for _, d := range days {
		names = append(names, strconv.Itoa(d))
	}
	return "monthly on " + strings.Join(names, ", ")
}

// repeatPicker lets the days of a weekly or monthly repetition be chosen; for the others it is empty.
func (u *ui) repeatPicker(gtx gc, key string, f *form) dims {
	kind, chosen := f.repeatDays()
	var days []int
	title, per := "Repeat on", "week"
	switch kind {
	case model.RecurrenceWeekly:
		for i := range 7 {
			days = append(days, (u.settings.WeekStartsOn+i)%7)
		}
	case model.RecurrenceMonthly:
		per = "month"
		for d := range 31 {
			days = append(days, d+1)
		}
		if title = "Repeat on days of the month"; u.settings.CalendarSystem == model.CalendarEthiopian {
			title = "Repeat on days of the Gregorian month"
		}
	default:
		return dims{}
	}
	times := fmt.Sprintf("%d times a %s", len(chosen), per)
	if len(chosen) == 1 {
		times = "Once a " + per
	}
	day := func(d int) layout.FlexChild {
		text, name := strconv.Itoa(d), fmt.Sprint("Repeat on day ", d)
		if kind == model.RecurrenceWeekly {
			text = time.Weekday(d).String()[:3]
			name = "Repeat on " + time.Weekday(d).String()
		}
		return layout.Flexed(1, func(gtx gc) dims {
			return u.press(gtx, fmt.Sprint(key, ":", d), name, func() { f.repeatOn(d, u.today) }, func(gtx gc, hover bool) dims {
				look, ink, label := frame{h: 28, radius: 6, bg: pal.elev, border: pal.border}, pal.muted, u.label
				if hover {
					look.bg = pal.hover
				}
				if slices.Contains(chosen, d) {
					look.bg, look.border, ink, label = pal.accent, pal.accent, pal.accentInk, u.bold
				}
				return box(gtx, look, centered(label(12, ink, text)))
			})
		})
	}
	return u.named(gtx, title, func(gtx gc) dims {
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(380))
		var rows []layout.FlexChild
		for week := range slices.Chunk(days, 7) {
			rows = append(rows, rigid(func(gtx gc) dims {
				var cells []layout.FlexChild
				for i := range 7 {
					if i > 0 {
						cells = append(cells, gapX(4))
					}
					if i < len(week) {
						cells = append(cells, day(week[i]))
					} else {
						cells = append(cells, push())
					}
				}
				return row(gtx, cells...)
			}), gapY(4))
		}
		return column(gtx, append(rows, rigid(u.label(11.5, pal.faint, times)))...)
	})
}
