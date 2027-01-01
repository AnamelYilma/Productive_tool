package main

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// smartDate is a date and time read out of a task title: "Call Abel tomorrow 3pm".
// The rules are those of frontend/src/utils/smart-date.ts.
type smartDate struct {
	title string // the title without the date and time words
	date  string
	clock string // HH:MM, or "" when only a date was found
}

const (
	rxMonth = `(jan(?:uary)?|feb(?:ruary)?|mar(?:ch)?|apr(?:il)?|may|june?|july?|aug(?:ust)?|sept?(?:ember)?|oct(?:ober)?|nov(?:ember)?|dec(?:ember)?)`
	rxPrep  = `(?:\b(?:on|by)\s+)?`
)

type smartRule struct {
	pattern *regexp.Regexp // group 1 is the whole match
	read    func(m []string, today string) string
}

// rule adds an end check: "Friday's report" is a name, not a date.
func rule(source string, read func(m []string, today string) string) smartRule {
	return smartRule{regexp.MustCompile(`(?i)(` + source + `)(?:[^\w'’]|$)`), read}
}

func realDate(year, month, day int) string {
	t := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
	if int(t.Month()) != month || t.Day() != day {
		return ""
	}
	return t.Format(isoDate)
}

func atoi(s string) int { n, _ := strconv.Atoi(s); return n }

func monthDay(today, month, day, year string) string {
	m := strings.Index("janfebmaraprmayjunjulaugsepoctnovdec", strings.ToLower(month[:3]))/3 + 1
	if year != "" {
		return realDate(atoi(year), m, atoi(day))
	}
	this := parseISO(today).Year()
	if d := realDate(this, m, atoi(day)); d >= today {
		return d
	}
	return realDate(this+1, m, atoi(day))
}

func inDays(n int) func([]string, string) string {
	return func(_ []string, today string) string { return addDays(today, n) }
}

var dateRules = []smartRule{
	rule(rxPrep+`\b(\d{4})-(\d{2})-(\d{2})`, func(m []string, _ string) string { return realDate(atoi(m[2]), atoi(m[3]), atoi(m[4])) }),
	rule(`\b(?:the\s+)?day after tomorrow`, inDays(2)),
	rule(rxPrep+`\b(?:tomorrow|tmrw?)`, inDays(1)),
	rule(rxPrep+`\btoday`, inDays(0)),
	rule(`\bin\s+(\d{1,3})\s+(day|week)s?`, func(m []string, today string) string {
		if strings.EqualFold(m[3], "week") {
			return addDays(today, 7*atoi(m[2]))
		}
		return addDays(today, atoi(m[2]))
	}),
	rule(`\bnext week`, inDays(7)),
	rule(rxPrep+`\b`+rxMonth+`\.?\s+(\d{1,2})(?:st|nd|rd|th)?(?:,?\s+(20\d{2}))?`, func(m []string, today string) string { return monthDay(today, m[2], m[3], m[4]) }),
	rule(rxPrep+`\b(\d{1,2})(?:st|nd|rd|th)?\s+`+rxMonth+`(?:,?\s+(20\d{2}))?`, func(m []string, today string) string { return monthDay(today, m[3], m[2], m[4]) }),
	// Short names need a word before them, so "Buy sun cream" stays as it is
	rule(`(?:`+rxPrep+`(?:\b(?:this|next)\s+)?\b(sunday|monday|tuesday|wednesday|thursday|friday|saturday)|\b(?:on|by|this|next)\s+(sun|mon|tues?|wed|thur?s?|fri|sat))`,
		func(m []string, today string) string {
			wanted := strings.Index("sunmontuewedthufrisat", strings.ToLower((m[2] + m[3])[:3])) / 3
			n := (wanted - int(parseISO(today).Weekday()) + 7) % 7
			if n == 0 {
				n = 7
			}
			return addDays(today, n)
		}),
}

func hhmm(hour int, minute string) string {
	if minute == "" {
		minute = "00"
	}
	return fmt.Sprintf("%02d:%s", hour, minute)
}

var timeRules = []smartRule{
	rule(`(?:\bat\s+)?\b(1[0-2]|0?[1-9])(?::([0-5]\d))?\s*([ap])\.?m\.?`, func(m []string, _ string) string {
		hour := atoi(m[2]) % 12
		if strings.EqualFold(m[4], "p") {
			hour += 12
		}
		return hhmm(hour, m[3])
	}),
	// "3:16" alone may be a verse or a score, so a 24-hour time needs "at" or two digits
	rule(`(?:\bat\s+([01]?\d|2[0-3])|\b([01]\d|2[0-3])):([0-5]\d)`, func(m []string, _ string) string { return hhmm(atoi(m[2]+m[3]), m[4]) }),
}

func takeRule(text string, rules []smartRule, today string) (value, rest string) {
	for _, r := range rules {
		at := r.pattern.FindStringSubmatchIndex(text)
		if at == nil {
			continue
		}
		if value := r.read(r.pattern.FindStringSubmatch(text), today); value != "" {
			return value, text[:at[2]] + " " + text[at[3]:]
		}
	}
	return "", text
}

var spaceBeforeMark = regexp.MustCompile(`\s+([,.;:!?])`)

// parseSmart returns nil when the title holds no date or time.
// base is the date already chosen for the task ("" for none); now is the local time as HH:MM.
func parseSmart(text, today, base, now string) *smartDate {
	date, rest := takeRule(text, dateRules, today)
	clock, rest := takeRule(rest, timeRules, today)
	if date == "" && clock == "" {
		return nil
	}
	title := strings.Trim(spaceBeforeMark.ReplaceAllString(strings.Join(strings.Fields(rest), " "), "$1"), " ,;:-")
	if title == "" {
		return nil
	}
	day := date
	if day == "" {
		day = base
	}
	if day == "" {
		day = today
	}
	// "3pm" typed at 5pm means tomorrow
	if date == "" && day == today && clock <= now {
		day = addDays(day, 1)
	}
	return &smartDate{title, day, clock}
}
