package main

import (
	"image"
	"image/color"
	"math"
	"slices"
	"time"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/gesture"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

type (
	gc   = layout.Context
	dims = layout.Dimensions
)

// Every curved shape costs a texture as large as its bounds. So big boxes are drawn as plain rectangles, which cost
// nothing, and only their corners as curves. For small boxes one curve is best: it is one drawing step instead of eight.

// shapeKey names a curve by its kind and its size in pixels.
type shapeKey struct {
	name       string
	a, b, c, d int
}

// Curves are built once and kept, like Gio does for letters. A curve built during a frame would be sent to the
// graphics card again on every frame, which made drawing four times slower.
var (
	curveOps op.Ops
	curves   = map[shapeKey]clip.PathSpec{}
)

// dropCurves starts over when sizes kept changing, for instance while the sidebar was dragged. Call it between frames.
func dropCurves() {
	if len(curves) > 4000 {
		curveOps.Reset()
		clear(curves)
	}
}

func curve(key shapeKey, build func(p *clip.Path)) clip.PathSpec {
	c, ok := curves[key]
	if !ok {
		var p clip.Path
		p.Begin(&curveOps)
		build(&p)
		c = p.End()
		curves[key] = c
	}
	return c
}

// circle fills a circle that touches the top left of at.
func circle(gtx gc, col color.NRGBA, at image.Point, size int) {
	defer op.Offset(at).Push(gtx.Ops).Pop()
	c := curve(shapeKey{name: "circle", a: size}, func(p *clip.Path) {
		r := float32(size) / 2
		p.MoveTo(f32.Pt(float32(size), r))
		p.ArcTo(f32.Pt(r, r), f32.Pt(r, r), 2*math.Pi)
		p.Close()
	})
	paint.FillShape(gtx.Ops, col, clip.Outline{Path: c}.Op())
}

func fill(gtx gc, col color.NRGBA, r image.Rectangle, radius unit.Dp) {
	if col.A == 0 || r.Empty() {
		return
	}
	rad := min(gtx.Dp(radius), r.Dx()/2, r.Dy()/2)
	if rad <= 0 {
		paint.FillShape(gtx.Ops, col, clip.Rect(r).Op())
		return
	}
	if small(gtx, r) {
		roundBox(gtx, col, r, rad, 0)
		return
	}
	for _, part := range []image.Rectangle{
		{Min: image.Pt(r.Min.X, r.Min.Y+rad), Max: image.Pt(r.Max.X, r.Max.Y-rad)},
		{Min: image.Pt(r.Min.X+rad, r.Min.Y), Max: image.Pt(r.Max.X-rad, r.Min.Y+rad)},
		{Min: image.Pt(r.Min.X+rad, r.Max.Y-rad), Max: image.Pt(r.Max.X-rad, r.Max.Y)},
	} {
		paint.FillShape(gtx.Ops, col, clip.Rect(part).Op())
	}
	corners(gtx, col, r, rad, 0)
}

func small(gtx gc, r image.Rectangle) bool { return r.Dx() <= gtx.Dp(300) && r.Dy() <= gtx.Dp(48) }

// roundBox fills a box with round corners, or with a width only its edge.
func roundBox(gtx gc, col color.NRGBA, r image.Rectangle, radius, width int) {
	path := curve(shapeKey{"box", r.Dx(), r.Dy(), radius, width}, func(p *clip.Path) {
		// turn draws the box in one direction; the hole goes the other way round
		turn := func(in, rad float32, back bool) {
			const k = 1 - 0.5523 // places the handles of a curve that looks like a quarter circle
			x0, y0, x1, y1 := in, in, float32(r.Dx())-in, float32(r.Dy())-in
			pts := []f32.Point{
				{X: x0 + rad, Y: y0}, {X: x1 - rad, Y: y0}, {X: x1 - rad*k, Y: y0}, {X: x1, Y: y0 + rad*k},
				{X: x1, Y: y0 + rad}, {X: x1, Y: y1 - rad}, {X: x1, Y: y1 - rad*k}, {X: x1 - rad*k, Y: y1},
				{X: x1 - rad, Y: y1}, {X: x0 + rad, Y: y1}, {X: x0 + rad*k, Y: y1}, {X: x0, Y: y1 - rad*k},
				{X: x0, Y: y1 - rad}, {X: x0, Y: y0 + rad}, {X: x0, Y: y0 + rad*k}, {X: x0 + rad*k, Y: y0},
				{X: x0 + rad, Y: y0},
			}
			if back {
				slices.Reverse(pts)
				p.MoveTo(pts[0])
				for i := 1; i < len(pts); i += 4 {
					p.CubeTo(pts[i], pts[i+1], pts[i+2])
					p.LineTo(pts[i+3])
				}
				return
			}
			p.MoveTo(pts[0])
			for i := 1; i < len(pts); i += 4 {
				p.LineTo(pts[i])
				p.CubeTo(pts[i+1], pts[i+2], pts[i+3])
			}
		}
		turn(0, float32(radius), false)
		if width > 0 {
			turn(float32(width), float32(radius-width), true)
		}
	})
	at(gtx, r.Min, func() { paint.FillShape(gtx.Ops, col, clip.Outline{Path: path}.Op()) })
}

// outline draws a border just inside r.
func outline(gtx gc, col color.NRGBA, r image.Rectangle, radius, width unit.Dp) {
	if col.A == 0 || r.Empty() {
		return
	}
	w, rad := max(1, gtx.Dp(width)), min(gtx.Dp(radius), r.Dx()/2, r.Dy()/2)
	if radius > 0 && small(gtx, r) {
		roundBox(gtx, col, r, max(rad, w), w)
		return
	}
	rad = max(rad, w)
	for _, part := range []image.Rectangle{
		{Min: image.Pt(r.Min.X+rad, r.Min.Y), Max: image.Pt(r.Max.X-rad, r.Min.Y+w)},
		{Min: image.Pt(r.Min.X+rad, r.Max.Y-w), Max: image.Pt(r.Max.X-rad, r.Max.Y)},
		{Min: image.Pt(r.Min.X, r.Min.Y+rad), Max: image.Pt(r.Min.X+w, r.Max.Y-rad)},
		{Min: image.Pt(r.Max.X-w, r.Min.Y+rad), Max: image.Pt(r.Max.X, r.Max.Y-rad)},
	} {
		paint.FillShape(gtx.Ops, col, clip.Rect(part).Op())
	}
	if rad == w && radius == 0 { // square corners
		for _, c := range []image.Point{r.Min, {X: r.Max.X - w, Y: r.Min.Y}, {X: r.Min.X, Y: r.Max.Y - w}, r.Max.Sub(image.Pt(w, w))} {
			paint.FillShape(gtx.Ops, col, clip.Rect{Min: c, Max: c.Add(image.Pt(w, w))}.Op())
		}
		return
	}
	corners(gtx, col, r, rad, w)
}

// corners fills the four rounded corners of r, or with a width only their edges.
// A negative width fills what lies outside the curves instead, which hides the corners of what is below.
func corners(gtx gc, col color.NRGBA, r image.Rectangle, radius, width int) {
	const k = 0.5523 // places the handles of a curve that looks like a quarter circle
	rad := float32(radius)
	for _, c := range [4]struct {
		name   string
		center image.Point // of the circle
		dx, dy float32
	}{
		{"top left", r.Min.Add(image.Pt(radius, radius)), -1, -1},
		{"top right", image.Pt(r.Max.X-radius, r.Min.Y+radius), 1, -1},
		{"bottom left", image.Pt(r.Min.X+radius, r.Max.Y-radius), -1, 1},
		{"bottom right", r.Max.Sub(image.Pt(radius, radius)), 1, 1},
	} {
		pt := func(x, y float32) f32.Point { return f32.Pt(x*c.dx, y*c.dy) }
		path := curve(shapeKey{name: c.name, a: radius, b: width}, func(p *clip.Path) {
			p.MoveTo(pt(rad, 0))
			p.CubeTo(pt(rad, rad*k), pt(rad*k, rad), pt(0, rad))
			switch {
			case width < 0:
				p.LineTo(pt(rad, rad))
			case width == 0:
				p.LineTo(pt(0, 0))
			default:
				in := rad - float32(width)
				p.LineTo(pt(0, in))
				p.CubeTo(pt(in*k, in), pt(in, in*k), pt(in, 0))
			}
			p.Close()
		})
		at(gtx, c.center, func() { paint.FillShape(gtx.Ops, col, clip.Outline{Path: path}.Op()) })
	}
}

// dashed draws a dashed border just inside r.
func dashed(gtx gc, col color.NRGBA, r image.Rectangle) {
	w, on := max(1, gtx.Dp(1)), max(2, gtx.Dp(4))
	for x := r.Min.X + w; x < r.Max.X-w; x += on * 2 {
		to := min(x+on, r.Max.X-w)
		fill(gtx, col, image.Rect(x, r.Min.Y, to, r.Min.Y+w), 0)
		fill(gtx, col, image.Rect(x, r.Max.Y-w, to, r.Max.Y), 0)
	}
	for y := r.Min.Y + w; y < r.Max.Y-w; y += on * 2 {
		to := min(y+on, r.Max.Y-w)
		fill(gtx, col, image.Rect(r.Min.X, y, r.Min.X+w, to), 0)
		fill(gtx, col, image.Rect(r.Max.X-w, y, r.Max.X, to), 0)
	}
}

func at(gtx gc, p image.Point, w func()) {
	defer op.Offset(p).Push(gtx.Ops).Pop()
	w()
}

// place lays w out in exactly r.
func place(gtx gc, r image.Rectangle, w layout.Widget) {
	defer op.Offset(r.Min).Push(gtx.Ops).Pop()
	defer clip.Rect{Max: r.Size()}.Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(r.Size())
	w(gtx)
}

// record lays w out now and returns it to be drawn later, once its size is known.
func record(gtx gc, w layout.Widget) (op.CallOp, image.Point) {
	m := op.Record(gtx.Ops)
	d := w(gtx)
	return m.Stop(), d.Size
}

// frame is the look of a box: a button, a field, a badge.
type frame struct {
	h, padX, padY, radius unit.Dp
	bg, border            color.NRGBA
	dash                  bool
}

// box draws w, vertically centered, in a box at least h high.
func box(gtx gc, f frame, w layout.Widget) dims {
	px, py := gtx.Dp(f.padX), gtx.Dp(f.padY)
	inner := gtx
	inner.Constraints.Min = image.Pt(max(0, gtx.Constraints.Min.X-2*px), 0)
	inner.Constraints.Max.X = max(0, gtx.Constraints.Max.X-2*px)
	inner.Constraints.Max.Y = max(0, gtx.Constraints.Max.Y-2*py)
	call, d := record(inner, w)
	size := image.Pt(max(gtx.Constraints.Min.X, d.X+2*px), max(gtx.Dp(f.h), gtx.Constraints.Min.Y, d.Y+2*py))
	r := image.Rectangle{Max: size}
	if u := pressing.u; u != nil {
		pressing.n += 2
		f.bg = u.tint(gtx, tintKey{pressing.name, pressing.n}, f.bg)
		f.border = u.tint(gtx, tintKey{pressing.name, pressing.n + 1}, f.border)
	}
	fill(gtx, f.bg, r, f.radius)
	if f.dash {
		dashed(gtx, f.border, r)
	} else {
		outline(gtx, f.border, r, f.radius, 1)
	}
	at(gtx, image.Pt(px, (size.Y-d.Y)/2), func() { call.Add(gtx.Ops) })
	return dims{Size: size}
}

func rigid(w layout.Widget) layout.FlexChild { return layout.Rigid(w) }
func gapX(d unit.Dp) layout.FlexChild        { return layout.Rigid(layout.Spacer{Width: d}.Layout) }
func gapY(d unit.Dp) layout.FlexChild        { return layout.Rigid(layout.Spacer{Height: d}.Layout) }
func push() layout.FlexChild {
	return layout.Flexed(1, func(gtx gc) dims { return dims{Size: gtx.Constraints.Min} })
}

func row(gtx gc, c ...layout.FlexChild) dims {
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, c...)
}

func column(gtx gc, c ...layout.FlexChild) dims {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, c...)
}

// flow places items next to each other and starts a new line when one does not fit.
func flow(gtx gc, gap unit.Dp, items ...layout.Widget) dims {
	limit, space := gtx.Constraints.Max.X, gtx.Dp(gap)
	gtx.Constraints.Min = image.Point{}
	var p image.Point
	line, width := 0, 0
	for _, w := range items {
		call, d := record(gtx, w)
		if p.X > 0 && p.X+d.X > limit {
			p, line = image.Pt(0, p.Y+line+space), 0
		}
		at(gtx, p, func() { call.Add(gtx.Ops) })
		p.X += d.X + space
		line, width = max(line, d.Y), max(width, p.X-space)
	}
	return dims{Size: image.Pt(width, p.Y+line)}
}

// centered puts w in the middle of the available width.
func centered(w layout.Widget) layout.Widget {
	return func(gtx gc) dims {
		width := gtx.Constraints.Min.X
		gtx.Constraints.Min.X = 0
		call, d := record(gtx, w)
		width = max(width, d.X)
		at(gtx, image.Pt((width-d.X)/2, 0), func() { call.Add(gtx.Ops) })
		return dims{Size: image.Pt(width, d.Y)}
	}
}

func (u *ui) label(size unit.Sp, col color.NRGBA, s string) layout.Widget {
	l := material.Label(u.th, size, s)
	l.Color, l.MaxLines = col, 1
	return l.Layout
}

func (u *ui) bold(size unit.Sp, col color.NRGBA, s string) layout.Widget {
	l := material.Label(u.th, size, s)
	l.Color, l.MaxLines, l.Font.Weight = col, 1, font.SemiBold
	return l.Layout
}

// taskTitle shows the whole title on as many lines as needed, struck through when done.
func (u *ui) taskTitle(size unit.Sp, col color.NRGBA, s string, done bool, lines int) layout.Widget {
	return func(gtx gc) (d dims) {
		l := material.Label(u.th, size, s)
		l.Color, l.MaxLines = col, lines
		width := gtx.Constraints.Min.X
		gtx.Constraints.Min.X = 0
		d = l.Layout(gtx)
		defer func() { d.Size.X = max(d.Size.X, width) }()
		if done {
			n := max(1, round(float32(d.Size.Y)/(float32(gtx.Sp(size))*1.33)))
			for i := range n {
				y := d.Size.Y * (2*i + 1) / (2 * n)
				fill(gtx, col, image.Rect(0, y, d.Size.X, y+max(1, gtx.Dp(1))), 0)
			}
		}
		return d
	}
}

func (u *ui) btn(key string) *widget.Clickable {
	b := u.btns[key]
	if b == nil {
		b = new(widget.Clickable)
		u.btns[key] = b
	}
	return b
}

// press makes w clickable. name is what a screen reader says.
func (u *ui) press(gtx gc, key, name string, do func(), w func(gtx gc, hover bool) dims) dims {
	b := u.btn(key)
	if b.Clicked(gtx) {
		u.todo = append(u.todo, do)
	}
	if b.Pressed() {
		u.clicked = b
	}
	return b.Layout(gtx, func(gtx gc) dims {
		semantic.LabelOp(name).Add(gtx.Ops)
		pointer.CursorPointer.Add(gtx.Ops)
		outer := pressing
		pressing.u, pressing.name, pressing.n = u, key, 0
		d := w(gtx, b.Hovered())
		pressing = outer
		if gtx.Focused(b) && u.clicked != b { // reached with the keyboard
			outline(gtx, pal.accent, image.Rectangle{Max: d.Size}, 5, 2)
		}
		return d
	})
}

type kind int

const (
	primary kind = iota
	secondary
	ghost
	danger
)

// button is a labelled button; small ones are used in toolbars. ic may be "".
func (u *ui) button(gtx gc, key, ic, text string, k kind, small bool, do func()) dims {
	return u.press(gtx, key, text, do, func(gtx gc, hover bool) dims {
		f, ink, size := frame{h: 34, padX: 13, radius: 6}, pal.text, unit.Sp(13)
		if small {
			f.h, f.padX, size = 29, 10, 12.5
		}
		switch k {
		case primary:
			f.bg, ink = pal.accent, pal.accentInk
			if hover {
				f.bg = pal.accentHover
			}
		case secondary:
			f.bg, f.border = pal.elev, pal.strong
			if hover {
				f.bg = pal.hover
			}
		case ghost:
			ink = pal.muted
			if hover {
				f.bg, f.border, ink = pal.hover, pal.border, pal.text
			}
		case danger:
			ink = pal.late
			if hover {
				f.bg, f.border = pal.lateSoft, pal.late
			}
		}
		name := u.label(size, ink, text)
		if k == primary {
			name = u.bold(size, ink, text)
		}
		return box(gtx, f, func(gtx gc) dims {
			if ic == "" {
				return name(gtx)
			}
			return row(gtx, rigid(func(gtx gc) dims { return icon(gtx, ic, 15, ink) }), gapX(6), rigid(name))
		})
	})
}

func (u *ui) iconButton(gtx gc, key, name, ic string, do func()) dims {
	return u.press(gtx, key, name, do, func(gtx gc, hover bool) dims {
		f, ink := frame{h: 30, padX: 7, radius: 6, bg: pal.elev, border: pal.border}, pal.muted
		if hover {
			f.bg, f.border, ink = pal.hover, pal.strong, pal.text
		}
		return box(gtx, f, func(gtx gc) dims { return icon(gtx, ic, 16, ink) })
	})
}

// bareIcon is a small button without a box; its icon turns to hot under the mouse.
func (u *ui) bareIcon(gtx gc, key, name, ic string, box_, size unit.Dp, hot, hotBg color.NRGBA, do func()) dims {
	return u.press(gtx, key, name, do, func(gtx gc, hover bool) dims {
		f, ink := frame{h: box_, padX: (box_ - size) / 2, radius: 6}, pal.faint
		if hover {
			f.bg, ink = hotBg, hot
		}
		return box(gtx, f, func(gtx gc) dims { return icon(gtx, ic, size, ink) })
	})
}

type choice struct{ value, text string }

// segmented shows a few options side by side. With full it takes the whole width.
// segmented is a switch between a few choices. Only the whole has a border: one more around the chosen part
// would touch it. All names are bold, so the switch keeps its width.
func (u *ui) segmented(gtx gc, key, current string, full bool, opts []choice, pick func(string)) dims {
	chosen := pal.surface
	if u.dark() {
		chosen = pal.hover
	}
	var items []layout.FlexChild
	for i, o := range opts {
		if i > 0 {
			items = append(items, gapX(2))
		}
		w := func(gtx gc) dims {
			return u.press(gtx, key+":"+o.value, o.text, func() { pick(o.value) }, func(gtx gc, hover bool) dims {
				f, ink := frame{h: 24, padX: 10, radius: 4}, pal.muted
				if full {
					f.padX = 4
				}
				if o.value == current {
					f.bg, ink = chosen, pal.text
				} else if hover {
					f.bg, ink = pal.elev, pal.text
				}
				return box(gtx, f, centered(u.bold(12, ink, o.text)))
			})
		}
		if full {
			items = append(items, layout.Flexed(1, w))
		} else {
			items = append(items, rigid(w))
		}
	}
	if !full {
		gtx.Constraints.Min.X = 0
	}
	return box(gtx, frame{padX: 3, padY: 3, radius: 6, bg: pal.bg, border: pal.strong}, func(gtx gc) dims { return row(gtx, items...) })
}

var inputFrame = func() frame { return frame{h: 34, padX: 10, padY: 5, radius: 6, bg: pal.elev, border: pal.strong} }

// check is a round done mark.
func (u *ui) check(gtx gc, key, name string, done bool, ring color.NRGBA, size unit.Dp, do func()) dims {
	return u.press(gtx, key, name, do, func(gtx gc, hover bool) dims {
		px := gtx.Dp(size)
		r := image.Rect(0, 0, px, px)
		defer u.pop(gtx, key, done, px)()
		if done {
			circle(gtx, pal.accent, image.Point{}, px)
			tick := size * 0.68
			at(gtx, image.Pt((px-gtx.Dp(tick))/2, (px-gtx.Dp(tick))/2), func() { icon(gtx, "check", tick, pal.accentInk) })
			return dims{Size: r.Max}
		}
		if hover {
			ring = pal.accent
		}
		roundBox(gtx, u.tint(gtx, tintKey{key, 0}, ring), r, px/2, max(1, round(1.5*gtx.Metric.PxPerDp)))
		return dims{Size: r.Max}
	})
}

func (u *ui) toggle(gtx gc, key, name string, on bool, do func()) dims {
	return u.press(gtx, key, name, do, func(gtx gc, _ bool) dims {
		size := image.Pt(gtx.Dp(38), gtx.Dp(22))
		bg, border, knob, goal := pal.elev, pal.strong, pal.muted, float32(0)
		if on {
			bg, border, knob, goal = pal.accent, pal.accent, pal.accentInk, 1
		}
		x := gtx.Dp(4) + round(float32(gtx.Dp(16))*u.tween(gtx, "toggle:"+key, goal, goal, tintTime))
		bg, border = u.tint(gtx, tintKey{key, 0}, bg), u.tint(gtx, tintKey{key, 1}, border)
		fill(gtx, bg, image.Rectangle{Max: size}, 11)
		outline(gtx, border, image.Rectangle{Max: size}, 11, 1)
		d := gtx.Dp(14)
		circle(gtx, knob, image.Pt(x, (size.Y-d)/2), d)
		return dims{Size: size}
	})
}

// edit draws just the text being typed. It also notes that someone is typing, so letter shortcuts stay off.
func (u *ui) edit(gtx gc, ed *widget.Editor, hint string, size unit.Sp, ink color.NRGBA) dims {
	if gtx.Focused(ed) {
		u.typing = true
	}
	editKeys(gtx, ed)
	e := material.Editor(u.th, ed, hint)
	e.TextSize, e.HintColor, e.Color, e.SelectionColor = size, pal.faint, ink, pal.softHover
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	call, d := record(gtx, e.Layout)
	defer clip.Rect{Max: d}.Push(gtx.Ops).Pop()
	semantic.LabelOp(hint).Add(gtx.Ops)
	call.Add(gtx.Ops)
	return dims{Size: d}
}

// field is a text box with a border.
func (u *ui) field(gtx gc, ed *widget.Editor, hint string, size unit.Sp, f frame) dims {
	if gtx.Focused(ed) {
		f.bg, f.border = pal.surface, pal.accent
	}
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return box(gtx, f, func(gtx gc) dims { return u.edit(gtx, ed, hint, size, pal.text) })
}

// submitted reports whether Enter was pressed. Call it before drawing the field.
func submitted(gtx gc, ed *widget.Editor) bool {
	enter := false
	editKeys(gtx, ed)
	for {
		ev, ok := ed.Update(gtx)
		if !ok {
			return enter
		}
		if _, ok := ev.(widget.SubmitEvent); ok {
			enter = true
		}
	}
}

func line(max int) widget.Editor { return widget.Editor{SingleLine: true, Submit: true, MaxLen: max} }

// wrapped is a title field: Enter submits it, and a long title continues on the next line.
func wrapped() widget.Editor { return widget.Editor{Submit: true} }

func (u *ui) scrollbar(s *widget.Scrollbar) material.ScrollbarStyle {
	b := material.Scrollbar(u.th, s)
	b.Track.MajorPadding, b.Track.MinorPadding = 3, 3
	b.Indicator = material.ScrollIndicatorStyle{MajorMinLen: 40, MinorWidth: 4, CornerRadius: 2, Color: pal.strong, HoverColor: pal.faint}
	return b
}

func (u *ui) list(gtx gc, l *widget.List, items []layout.Widget) dims {
	l.Axis = layout.Vertical
	s := material.List(u.th, l)
	s.ScrollbarStyle = u.scrollbar(&l.Scrollbar)
	l.Position.Offset += u.scrolled(gtx, l).Y
	d := s.Layout(gtx, len(items), func(gtx gc, i int) dims { return items[i](gtx) })
	u.catchWheel(gtx, l, d.Size)
	return d
}

// zone follows the mouse over an area: hover, dragging, and the right button.
// Its area must contain the clickable parts, which keep working unless a drag begins.
type zone struct {
	drag  gesture.Drag
	hover bool
	from  f32.Point   // where the drag began, inside the area
	off   image.Point // how far the calendar was scrolled then
	moved bool

	pressed time.Duration // when it was last pressed
	double  bool          // pressed twice quickly; whoever acts on it resets it
}

type dragStep struct {
	kind pointer.Kind // Drag, Release, or Cancel
	at   f32.Point    // inside the area
	win  image.Point  // in the window
}

func (u *ui) zone(key string) *zone {
	z := u.zones[key]
	if z == nil {
		z = new(zone)
		u.zones[key] = z
	}
	return z
}

func (u *ui) zoneEvents(gtx gc, z *zone, onRight func()) {
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &z.hover, Kinds: pointer.Enter | pointer.Leave | pointer.Cancel | pointer.Press})
		if !ok {
			return
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		switch e.Kind {
		case pointer.Enter:
			z.hover = true
		case pointer.Leave, pointer.Cancel:
			z.hover = false
		case pointer.Press:
			if e.Buttons == pointer.ButtonSecondary && onRight != nil {
				u.todo = append(u.todo, onRight)
			}
			z.double = z.pressed > 0 && e.Time-z.pressed < 400*time.Millisecond
			z.pressed = e.Time
		}
	}
}

// drags reports the steps of a drag that has really started; a click causes none.
func (u *ui) drags(gtx gc, z *zone, step func(dragStep)) {
	for {
		e, ok := z.drag.Update(gtx.Metric, gtx.Source, gesture.Both)
		if !ok {
			return
		}
		switch e.Kind {
		case pointer.Press:
			z.from, z.moved, z.off, u.dropped = e.Position, false, u.cal.off, false
			continue
		case pointer.Drag:
			d := e.Position.Sub(z.from)
			if !z.moved && d.X*d.X+d.Y*d.Y < float32(gtx.Dp(4)*gtx.Dp(4)) {
				continue
			}
			z.moved = true
		default:
			if !z.moved {
				continue
			}
			z.moved = false
		}
		if u.dropped { // Escape was pressed
			continue
		}
		gtx.Execute(op.InvalidateCmd{}) // what was already drawn in this frame does not know the new place yet
		d := e.Position.Sub(z.from)
		step(dragStep{e.Kind, e.Position, u.pressAt.Add(image.Pt(round(d.X), round(d.Y)))})
	}
}

func (z *zone) add(ops *op.Ops, drag bool) {
	event.Op(ops, &z.hover)
	if drag {
		z.drag.Add(ops)
	}
}
