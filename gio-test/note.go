package main

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"
)

const (
	bullet = "• "
	indent = "    " // one level of a sub-note
)

// editKeys makes Ctrl+Backspace and Ctrl+Delete remove a word, which Gio's editor ignores on Windows.
// Call it before the editor sees its keys.
func editKeys(gtx gc, ed *widget.Editor) {
	for {
		ev, ok := gtx.Event(
			key.Filter{Focus: ed, Name: key.NameDeleteBackward, Required: key.ModCtrl, Optional: key.ModShift},
			key.Filter{Focus: ed, Name: key.NameDeleteForward, Required: key.ModCtrl, Optional: key.ModShift})
		if !ok {
			return
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press && !ed.ReadOnly {
			deleteWord(ed, e.Name == key.NameDeleteBackward)
		}
	}
}

// deleteWord removes the selection, or the word next to the cursor with the spaces in between.
// At the edge of a line it removes only the line break.
func deleteWord(ed *widget.Editor, back bool) {
	if ed.SelectionLen() == 0 {
		text := []rune(ed.Text())
		at, _ := ed.Selection()
		step, look := 1, 0
		if back {
			step, look = -1, -1
		}
		end := at
		skip := func(want func(rune) bool) {
			for i := end + look; i >= 0 && i < len(text) && want(text[i]); i += step {
				end += step
			}
		}
		if i := at + look; i >= 0 && i < len(text) && text[i] == '\n' {
			end += step
		} else {
			skip(func(r rune) bool { return r != '\n' && unicode.IsSpace(r) })
			skip(func(r rune) bool { return !unicode.IsSpace(r) })
		}
		if end == at {
			return
		}
		ed.SetCaret(at, end)
	}
	ed.Delete(1)
}

// oneLine is the text of a title, which may wrap on the screen but has no line breaks of its own.
func oneLine(ed *widget.Editor) string {
	return strings.TrimSpace(strings.NewReplacer("\r\n", " ", "\n", " ").Replace(ed.Text()))
}

// marker splits a line into its list mark, "• " or "3. ", and the rest. n is the number, 0 for a bullet.
func marker(line string) (mark, rest string, n int) {
	if rest, ok := strings.CutPrefix(line, bullet); ok {
		return bullet, rest, 0
	}
	digits, rest, ok := strings.Cut(line, ". ")
	if n, err := strconv.Atoi(digits); ok && err == nil && n > 0 && len(digits) < 5 {
		return digits + ". ", rest, n
	}
	return "", line, 0
}

// level splits a line into the spaces at its start and the rest. depth is how many levels deep it is.
func level(line string) (spaces, rest string, depth int) {
	rest = strings.TrimLeft(line, " ")
	spaces = line[:len(line)-len(rest)]
	return spaces, rest, len(spaces) / len(indent)
}

func blank(line string) bool { return strings.TrimSpace(line) == "" }

// counter has the last number used on each level of a list.
type counter []int

// set stores the number of an item and forgets the levels below it.
func (c *counter) set(depth, n int) {
	for len(*c) <= depth {
		*c = append(*c, 0)
	}
	*c = (*c)[:depth+1]
	(*c)[depth] = n
}

func (c *counter) next(depth int) int {
	n := 1
	if depth < len(*c) {
		n = (*c)[depth] + 1
	}
	c.set(depth, n)
	return n
}

// renumber corrects the numbers from line first to the end of its list, but at least to line last.
func renumber(lines []string, first, last int) {
	var c counter
	for i, l := range lines {
		spaces, rest, depth := level(l)
		mark, rest, n := marker(rest)
		switch {
		case mark == "" && i > last:
			return
		case mark == "":
			c = nil
		case n > 0 && i >= first:
			lines[i] = fmt.Sprintf("%s%d. %s", spaces, c.next(depth), rest)
		default:
			c.set(depth, n)
		}
	}
}

// change replaces the text between two places, as one step for undo, and puts the cursor at caret.
// It leaves out the end that stays the same, because undo selects all that was replaced.
func change(ed *widget.Editor, from, to int, text string, caret int) {
	old, now := []rune(ed.Text()), []rune(text)
	for to > from && len(now) > 0 && old[to-1] == now[len(now)-1] {
		to--
		now = now[:len(now)-1]
	}
	ed.SetCaret(from, to)
	ed.Insert(string(now))
	ed.SetCaret(caret, caret)
}

func runes(s string) int { return len([]rune(s)) }

// selectedLines are all lines of the text, and the first and last one the selection touches.
func selectedLines(ed *widget.Editor) (lines []string, first, last int) {
	a, b := ed.Selection()
	text := []rune(ed.Text())
	first = strings.Count(string(text[:min(a, b)]), "\n")
	last = strings.Count(string(text[:max(a, b)]), "\n")
	return strings.Split(string(text), "\n"), first, last
}

// shiftLines makes the selected lines sub-notes of the line above, or moves them back out.
// The sub-notes they already have move along.
func shiftLines(ed *widget.Editor, out bool) {
	lines, first, last := selectedLines(ed)
	_, _, depth := level(lines[first])
	if !out {
		if first == 0 {
			return // nothing above it to belong to
		}
		if _, _, above := level(lines[first-1]); depth > above {
			return
		}
	}
	a, b := ed.Selection()
	at := 0 // where the first line starts
	for _, l := range lines[:first] {
		at += runes(l) + 1
	}
	old := strings.Join(lines[first:], "\n")
	fromEnd := at + runes(lines[first]) - a // the cursor keeps its distance to the end of the line
	selected := last
	for last+1 < len(lines) && !blank(lines[last+1]) {
		if _, _, d := level(lines[last+1]); d <= depth {
			break
		}
		last++
	}
	for i := first; i <= last; i++ {
		switch spaces, rest, _ := level(lines[i]); {
		case out:
			lines[i] = spaces[min(len(spaces), len(indent)):] + rest
		case first == last || !blank(lines[i]):
			lines[i] = indent + lines[i]
		}
	}
	renumber(lines, first, last)
	text := strings.Join(lines[first:], "\n")
	if text == old {
		return
	}
	caret := at + max(0, runes(lines[first])-fromEnd)
	change(ed, at, at+runes(old), text, caret)
	if a != b {
		ed.SetCaret(at, at+runes(strings.Join(lines[first:selected+1], "\n")))
	}
}

// tabKeys makes Tab turn a line into a sub-note and Shift+Tab move it back out.
// In an empty note, and for Shift+Tab on a line that is not a sub-note, the keys still go to another field.
func tabKeys(gtx gc, ed *widget.Editor) {
	if !gtx.Focused(ed) {
		return
	}
	for ed.Len() > 0 {
		filters := []event.Filter{key.Filter{Focus: ed, Name: key.NameTab}}
		lines, first, last := selectedLines(ed)
		for _, l := range lines[first : last+1] {
			if strings.HasPrefix(l, " ") {
				filters = append(filters, key.Filter{Focus: ed, Name: key.NameTab, Required: key.ModShift})
				break
			}
		}
		ev, ok := gtx.Event(filters...)
		if !ok {
			return
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			shiftLines(ed, e.Modifiers.Contain(key.ModShift))
		}
	}
}

// newLine continues a list or sub-note on the next line. On an empty item it goes one level out, or ends the list.
func newLine(ed *widget.Editor) {
	a, b := ed.Selection()
	text := []rune(ed.Text())
	from, to := min(a, b), max(a, b)
	before, after := string(text[:from]), string(text[to:])
	start := strings.LastIndex(before, "\n") + 1
	spaces, rest, depth := level(before[start:])
	mark, rest, n := marker(rest)
	item, _, _ := strings.Cut(after, "\n")
	switch empty := blank(rest + item); {
	case empty && depth > 0:
		shiftLines(ed, true)
	case mark == "":
		ed.Insert("\n" + spaces)
	case empty:
		at := runes(before[:start])
		change(ed, at, from, "", at)
	case n == 0:
		ed.Insert("\n" + spaces + bullet)
	default:
		next := fmt.Sprintf("\n%s%d. ", spaces, n+1)
		lines := strings.Split(before+next+after, "\n")
		i := strings.Count(before, "\n") + 1
		renumber(lines, i, i)
		change(ed, from, len(text), "\n"+strings.Join(lines[i:], "\n"), from+runes(next))
	}
}

// makeList turns the selected lines into a list, or back into plain lines when they are one already.
func makeList(ed *widget.Editor, numbered bool) {
	a, b := ed.Selection()
	text := []rune(ed.Text())
	from, to := min(a, b), max(a, b)
	for from > 0 && text[from-1] != '\n' {
		from--
	}
	for to < len(text) && text[to] != '\n' {
		to++
	}
	lines := strings.Split(string(text[from:to]), "\n")
	is := func(l string) bool {
		_, l, _ = level(l)
		mark, _, n := marker(l)
		return mark != "" && (n > 0) == numbered
	}
	all := true
	for _, l := range lines {
		all = all && (is(l) || len(lines) > 1 && strings.TrimSpace(l) == "")
	}
	var c counter
	for i, l := range lines {
		spaces, rest, depth := level(l)
		_, rest, _ = marker(rest)
		switch {
		case all:
			lines[i] = spaces + rest
		case len(lines) > 1 && strings.TrimSpace(l) == "": // an empty line between items stays empty
		case numbered:
			lines[i] = fmt.Sprintf("%s%d. %s", spaces, c.next(depth), rest)
		default:
			lines[i] = spaces + bullet + rest
		}
	}
	out := strings.Join(lines, "\n")
	change(ed, from, to, out, from+runes(out))
}

// startBullet turns a "- " or "* " typed on an empty line, or an empty sub-note, into a bullet.
// It does not look at the cursor, which moves only after the editor reported the change.
func startBullet(ed *widget.Editor) {
	at := 0
	for _, l := range strings.Split(ed.Text(), "\n") {
		if spaces, rest, _ := level(l); rest == "- " || rest == "* " {
			a, b := ed.Selection()
			ed.SetCaret(at+len(spaces), at+len(spaces)+2)
			ed.Insert(bullet)
			ed.SetCaret(a, b)
		}
		at += runes(l) + 1
	}
}

// noteField is the text box for a note, with buttons for lists above it. Its text starts at the top.
func (u *ui) noteField(gtx gc, id string, ed *widget.Editor) dims {
	for {
		ev, ok := gtx.Event(key.Filter{Focus: ed, Name: key.NameReturn}, key.Filter{Focus: ed, Name: key.NameEnter})
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			newLine(ed)
		}
	}
	tabKeys(gtx, ed)
	editKeys(gtx, ed)
	before := ed.Len()
	for {
		ev, ok := ed.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.ChangeEvent); ok && ed.Len() > before { // not while deleting or undoing
			startBullet(ed)
		}
	}
	list := func(name, ic string, numbered bool) layout.FlexChild {
		return rigid(func(gtx gc) dims {
			return u.button(gtx, id+ic, ic, name, ghost, true, func() { makeList(ed, numbered); u.focus = ed })
		})
	}
	f := inputFrame()
	f.h, f.padY = 120, 8
	if gtx.Focused(ed) {
		f.bg, f.border = pal.surface, pal.accent
	}
	return column(gtx,
		rigid(func(gtx gc) dims {
			return row(gtx, rigid(u.bold(12, pal.muted, "Note")), push(), list("Bullets", "list", false), list("Numbers", "numbers", true))
		}), gapY(3),
		rigid(func(gtx gc) dims {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			gtx.Constraints.Max.Y = gtx.Dp(280)
			return box(gtx, f, func(gtx gc) dims {
				gtx.Constraints.Min.Y = gtx.Dp(f.h - 2*f.padY)
				return u.edit(gtx, ed, "Add a short note…", 13, pal.text)
			})
		}))
}
