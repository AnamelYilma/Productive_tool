package main

import (
	"fmt"
	"sort"
	"time"

	"todo-calendar/internal/ethcal"
	"todo-calendar/internal/model"
)

// Dates are Gregorian YYYY-MM-DD strings, as in the database. They compare correctly as text.
const isoDate = "2006-01-02"

func parseISO(iso string) time.Time {
	t, _ := time.Parse(isoDate, iso)
	return t
}

func addDays(iso string, n int) string { return parseISO(iso).AddDate(0, 0, n).Format(isoDate) }

func ethOf(iso string) ethcal.EthDate {
	e, err := ethcal.FromISODate(iso)
	if err != nil {
		return ethcal.EthDate{Month: 1, MonthName: ethcal.MonthNames[0]}
	}
	return e
}

func ethShort(e ethcal.EthDate) string { return fmt.Sprintf("%s %d", e.MonthName[:3], e.Day) }

// monthStart returns the first day of the month, in the given calendar, that is delta months from iso.
func monthStart(iso, system string, delta int) string {
	if system == model.CalendarEthiopian {
		e := ethOf(iso)
		total := e.Year*13 + e.Month - 1 + delta
		if first, err := ethcal.ToISODate(total/13, total%13+1, 1); err == nil {
			return first
		}
		return iso
	}
	t := parseISO(iso)
	return time.Date(t.Year(), t.Month()+time.Month(delta), 1, 0, 0, 0, 0, time.UTC).Format(isoDate)
}

type cell struct {
	iso     string
	inMonth bool
	day     int    // number in the main calendar
	second  string // the Gregorian day, in the Ethiopian calendar
}

type monthGrid struct {
	heading, sub string // sub is the other calendar's months; the Gregorian calendar shows no Ethiopian dates
	cells        []cell // whole weeks
}

func newMonthGrid(anchor, system string, weekStart int) monthGrid {
	eth := system == model.CalendarEthiopian
	first := monthStart(anchor, system, 0)
	next := monthStart(anchor, system, 1)
	last := addDays(next, -1)

	g1, g2, e1 := parseISO(first), parseISO(last), ethOf(first)
	var g monthGrid
	if eth {
		g.heading = fmt.Sprintf("%s %d", e1.MonthName, e1.Year)
		switch {
		case g1.Month() == g2.Month():
			g.sub = g1.Format("January 2006")
		case g1.Year() == g2.Year():
			g.sub = g1.Format("Jan") + " – " + g2.Format("Jan 2006")
		default:
			g.sub = g1.Format("Jan 2006") + " – " + g2.Format("Jan 2006")
		}
	} else {
		g.heading = g1.Format("January 2006")
	}

	day := addDays(first, -((int(g1.Weekday()) - weekStart + 7) % 7))
	for day < next || len(g.cells)%7 != 0 {
		t, e := parseISO(day), ethOf(day)
		c := cell{iso: day, inMonth: first <= day && day < next, day: t.Day()}
		if eth {
			c.day, c.second = e.Day, t.Format("Jan 2")
		}
		g.cells = append(g.cells, c)
		day = addDays(day, 1)
	}
	return g
}

func shortDate(iso, system string) string {
	if system == model.CalendarEthiopian {
		return ethShort(ethOf(iso))
	}
	return parseISO(iso).Format("Jan 2")
}

// longDate names a day in the main calendar. The Ethiopian one adds the Gregorian date when wanted.
func longDate(iso string, s model.Settings) (main, other string) {
	t, e := parseISO(iso), ethOf(iso)
	if s.CalendarSystem == model.CalendarEthiopian {
		main, other = fmt.Sprintf("%s, %s %d", t.Weekday(), e.MonthName, e.Day), fmt.Sprintf("%d E.C.", e.Year)
		if s.ShowSecondaryCalendar {
			other += " · " + t.Format("January 2, 2006")
		}
		return main, other
	}
	return t.Format("Monday, January 2"), t.Format("2006")
}

func isRange(t model.Task) bool {
	return t.DateType == model.DateTypeRange && t.EndDate > t.StartDate && t.StartDate != ""
}

func lastDay(t model.Task) string {
	if isRange(t) {
		return t.EndDate
	}
	return t.StartDate
}

func overdue(t model.Task, today string) bool {
	return !t.Done && t.StartDate != "" && lastDay(t) < today
}

func onDay(t model.Task, day string) bool {
	return t.StartDate != "" && t.StartDate <= day && day <= lastDay(t)
}

// bar is the part of a date range that falls in one week.
type bar struct {
	task             model.Task
	from, to, lane   int // columns 0..6
	startsHere, ends bool
}

// weekBars places the ranges that touch a week in lanes, so they never overlap.
func weekBars(week []cell, tasks []model.Task) (bars []bar, lanes int) {
	first, last := week[0].iso, week[6].iso
	var in []model.Task
	for _, t := range tasks {
		if isRange(t) && t.StartDate <= last && t.EndDate >= first {
			in = append(in, t)
		}
	}
	sort.SliceStable(in, func(i, j int) bool {
		a, b := in[i], in[j]
		if a.StartDate != b.StartDate {
			return a.StartDate < b.StartDate
		}
		if a.EndDate != b.EndDate {
			return a.EndDate > b.EndDate
		}
		return a.SortOrder < b.SortOrder
	})
	var laneEnds []int
	for _, t := range in {
		b := bar{task: t, to: 6, startsHere: t.StartDate >= first, ends: t.EndDate <= last}
		for i, c := range week {
			if c.iso == t.StartDate {
				b.from = i
			}
			if c.iso == t.EndDate {
				b.to = i
			}
		}
		for b.lane < len(laneEnds) && laneEnds[b.lane] >= b.from {
			b.lane++
		}
		if b.lane == len(laneEnds) {
			laneEnds = append(laneEnds, 0)
		}
		laneEnds[b.lane] = b.to
		bars = append(bars, b)
	}
	return bars, len(laneEnds)
}

var priorityRank = map[string]int{model.PriorityHigh: 0, model.PriorityMedium: 1, model.PriorityLow: 2}

// sortTasks puts open tasks first, then follows the chosen order. Undated tasks go last when sorting by date.
func sortTasks(tasks []model.Task, by string) []model.Task {
	out := append([]model.Task(nil), tasks...)
	date := func(t model.Task) string {
		if t.StartDate == "" {
			return "9999"
		}
		return t.StartDate
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Done != b.Done {
			return b.Done
		}
		switch {
		case by == sortDate && date(a) != date(b):
			return date(a) < date(b)
		case by == sortPriority && a.Priority != b.Priority:
			return priorityRank[a.Priority] < priorityRank[b.Priority]
		case by == sortName && a.Title != b.Title:
			return a.Title < b.Title
		}
		if a.SortOrder != b.SortOrder {
			return a.SortOrder < b.SortOrder
		}
		return a.CreatedAt < b.CreatedAt
	})
	return out
}

// displayDate names a day in full in the main calendar. The Ethiopian one adds the short Gregorian date when wanted.
func displayDate(iso string, s model.Settings, weekday bool) string {
	t, e := parseISO(iso), ethOf(iso)
	out, second := t.Format("January 2, 2006"), ""
	if s.CalendarSystem == model.CalendarEthiopian {
		out, second = fmt.Sprintf("%s %d, %d", e.MonthName, e.Day, e.Year), t.Format("Jan 2")
	}
	if weekday {
		out = t.Weekday().String() + ", " + out
	}
	if s.ShowSecondaryCalendar && second != "" {
		out += " · " + second
	}
	return out
}

func daysBetween(from, to string) int {
	return int(parseISO(to).Sub(parseISO(from)).Hours() / 24)
}
