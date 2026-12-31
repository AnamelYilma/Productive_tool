package main

import (
	"image"
	"image/color"
	"math"
	"slices"
	"time"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
)

// Movement on the screen. Nothing here needs a second picture of a large area in memory: big parts slide while a
// layer in the color of their background clears away, and only single tasks are really see-through for a moment.

const (
	motionTime = 200 * time.Millisecond
	tintTime   = 120 * time.Millisecond

	// Gio 0.10.3 crashes when a fully opaque color fills the whole window on top of a see-through layer
	maxCover = 254
)

// easeOut starts fast and ends slowly. t goes from 0 to 1.
func easeOut(t float32) float32 {
	left := 1 - min(1, max(0, t))
	return 1 - left*left*left
}

type tween struct {
	from, to float32
	start    time.Time
	frame    int // when it was last asked for
}

// tween moves the value named key to goal. The first time it starts from first.
func (u *ui) tween(gtx gc, key string, goal, first float32, d time.Duration) float32 {
	if !u.motion {
		return goal
	}
	t := u.tweens[key]
	if t == nil {
		t = &tween{from: first, to: first}
		u.tweens[key] = t
	}
	if t.frame < u.frameNo-1 { // it was not on the screen
		t.from, t.to = first, first
	}
	t.frame = u.frameNo
	now := func() float32 { return t.from + (t.to-t.from)*easeOut(float32(gtx.Now.Sub(t.start))/float32(d)) }
	if t.to != goal {
		t.from, t.to, t.start = now(), goal, gtx.Now
	}
	if t.from == goal || gtx.Now.Sub(t.start) >= d {
		t.from = goal
		return goal
	}
	gtx.Execute(op.InvalidateCmd{})
	return now()
}

type tintKey struct {
	name string
	n    int
}

type tint struct {
	from, to color.NRGBA
	start    time.Time
	frame    int
}

func mix(a, b color.NRGBA, t float32) color.NRGBA {
	if a.A == 0 {
		a.R, a.G, a.B = b.R, b.G, b.B
	} else if b.A == 0 {
		b.R, b.G, b.B = a.R, a.G, a.B
	}
	m := func(x, y uint8) uint8 { return uint8(float32(x) + (float32(y)-float32(x))*t + 0.5) }
	return color.NRGBA{R: m(a.R, b.R), G: m(a.G, b.G), B: m(a.B, b.B), A: m(a.A, b.A)}
}

// tint changes the color named key gradually whenever col differs from the last frame.
func (u *ui) tint(gtx gc, key tintKey, col color.NRGBA) color.NRGBA {
	if !u.motion {
		return col
	}
	t := u.tints[key]
	if t == nil {
		t = &tint{from: col, to: col}
		u.tints[key] = t
	}
	if t.frame < u.frameNo-1 {
		t.from, t.to = col, col
	}
	t.frame = u.frameNo
	if t.to == col && t.from == col {
		return col
	}
	part := func() float32 { return float32(gtx.Now.Sub(t.start)) / float32(tintTime) }
	if t.to != col {
		t.from, t.to, t.start = mix(t.from, t.to, easeOut(part())), col, gtx.Now
	}
	p := part()
	if p >= 1 {
		t.from = col
		return col
	}
	gtx.Execute(op.InvalidateCmd{})
	return mix(t.from, col, easeOut(p))
}

// pressing is the button being drawn. The boxes inside it change their colors gradually.
var pressing struct {
	u    *ui
	name string
	n    int
}

// enter slides w into place when key first appears on the screen, while a layer of the given color clears away.
func (u *ui) enter(gtx gc, key string, dx, dy unit.Dp, cover color.NRGBA, w layout.Widget) dims {
	left := 1 - u.tween(gtx, "enter:"+key, 1, 0, motionTime)
	if left <= 0 {
		return w(gtx)
	}
	move := op.Offset(image.Pt(round(float32(gtx.Dp(dx))*left), round(float32(gtx.Dp(dy))*left))).Push(gtx.Ops)
	d := w(gtx)
	move.Pop()
	cover.A = min(maxCover, uint8(float32(cover.A)*left))
	fill(gtx, cover, image.Rectangle{Max: d.Size}, 0)
	return d
}

type glide struct {
	from, to image.Point
	start    time.Time
	isNew    bool
	frame    int
}

// glide moves a calendar task from its last place to p; a new one rises and fades in. Both only happen while the
// rest of the calendar stays as it is. It returns the place to draw at and how visible the task is.
func (u *ui) glide(gtx gc, key string, p image.Point) (image.Point, float32) {
	if !u.motion {
		return p, 1
	}
	g := u.glides[key]
	if g == nil || g.frame < u.frameNo-1 {
		g = &glide{from: p, to: p}
		if u.cal.calm {
			g.from.Y += gtx.Dp(6)
			g.start, g.isNew = gtx.Now, true
		}
		u.glides[key] = g
	}
	g.frame = u.frameNo
	part := func() float32 { return easeOut(float32(gtx.Now.Sub(g.start)) / float32(motionTime)) }
	now := func() image.Point {
		t := part()
		return g.from.Add(image.Pt(round(float32(g.to.X-g.from.X)*t), round(float32(g.to.Y-g.from.Y)*t)))
	}
	if g.to != p {
		g.from, g.to, g.start = now(), p, gtx.Now
		if !u.cal.calm {
			g.from = p
		}
	}
	t := part()
	if t >= 1 {
		g.isNew = false
		return p, 1
	}
	gtx.Execute(op.InvalidateCmd{})
	if g.isNew {
		return now(), t
	}
	return now(), 1
}

// shift is a list row on its way to its place.
type shift struct {
	from  float32
	isNew bool
	start time.Time
}

func (s shift) now(gtx gc) (y, t float32) {
	t = easeOut(float32(gtx.Now.Sub(s.start)) / float32(motionTime))
	return s.from * (1 - t), t
}

// noteOrder compares the rows of a list with those of the last frame, and lets the ones that moved slide.
func (u *ui) noteOrder(gtx gc, list string, order []string) {
	old, seen := u.orders[list], u.ordersAt[list]
	u.orders[list], u.ordersAt[list] = order, u.frameNo
	if !u.motion || seen < u.frameNo-1 || slices.Equal(old, order) {
		return
	}
	known, sum := 0, 0
	for _, id := range old {
		if h := u.rowH[list+id]; h > 0 {
			known, sum = known+1, sum+h
		}
	}
	tops := func(ids []string) map[string]int {
		out, y := map[string]int{}, 0
		for _, id := range ids {
			out[id] = y
			if h := u.rowH[list+id]; h > 0 {
				y += h
			} else if known > 0 {
				y += sum / known
			}
		}
		return out
	}
	before, after := tops(old), tops(order)
	for _, id := range order {
		from, ok := before[id]
		if !ok {
			u.shifts[list+id] = shift{from: float32(gtx.Dp(6)), isNew: true, start: gtx.Now}
			continue
		}
		y := float32(from - after[id])
		if s, moving := u.shifts[list+id]; moving {
			left, _ := s.now(gtx)
			y += left
		}
		if y != 0 {
			u.shifts[list+id] = shift{from: y, start: gtx.Now}
		}
	}
}

// shifted draws a list row at the place it has reached.
func (u *ui) shifted(gtx gc, key string, w layout.Widget) dims {
	s, ok := u.shifts[key]
	if !ok {
		return w(gtx)
	}
	y, t := s.now(gtx)
	if t >= 1 {
		delete(u.shifts, key)
		return w(gtx)
	}
	gtx.Execute(op.InvalidateCmd{})
	defer op.Offset(image.Pt(0, round(y))).Push(gtx.Ops).Pop()
	if s.isNew {
		defer paint.PushOpacity(gtx.Ops, t).Pop()
	}
	return w(gtx)
}

// pop makes a done mark spring up a little when it is set.
func (u *ui) pop(gtx gc, key string, done bool, px int) func() {
	goal := float32(0)
	if done {
		goal = 1
	}
	t := u.tween(gtx, "pop:"+key, goal, goal, 260*time.Millisecond)
	if !done || t >= 1 {
		return func() {}
	}
	size := 0.7 + 0.42*t/0.6
	if t > 0.6 {
		size = 1.12 - 0.12*(t-0.6)/0.4
	}
	mid := f32.Pt(float32(px)/2, float32(px)/2)
	return op.Affine(f32.AffineId().Scale(mid, f32.Pt(size, size))).Push(gtx.Ops).Pop
}

type wheel struct {
	left f32.Point // how far still to scroll
	last time.Time
}

// scrolled returns how far to scroll in this frame. A turn of the wheel is spread over a few frames.
func (u *ui) scrolled(gtx gc, tag event.Tag) image.Point {
	w := u.wheels[tag]
	if w == nil {
		w = new(wheel)
		u.wheels[tag] = w
	}
	all := pointer.ScrollRange{Min: -1e6, Max: 1e6}
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: w, Kinds: pointer.Scroll, ScrollX: all, ScrollY: all})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok {
			if w.left == (f32.Point{}) {
				w.last = gtx.Now.Add(-16 * time.Millisecond)
			}
			w.left = w.left.Add(e.Scroll)
		}
	}
	if w.left == (f32.Point{}) {
		return image.Point{}
	}
	part := float32(1)
	if u.motion {
		part = 1 - float32(math.Exp(-float64(gtx.Now.Sub(w.last))/float64(45*time.Millisecond)))
	}
	w.last = gtx.Now
	step := w.left.Mul(part).Round()
	w.left = w.left.Sub(f32.Pt(float32(step.X), float32(step.Y)))
	if max(w.left.X, -w.left.X, w.left.Y, -w.left.Y) < 2 {
		step, w.left = step.Add(w.left.Round()), f32.Point{}
	} else {
		gtx.Execute(op.InvalidateCmd{})
	}
	return step
}

// catchWheel takes turns of the wheel over an area. It lies on top but lets clicks through.
func (u *ui) catchWheel(gtx gc, tag event.Tag, size image.Point) {
	w := u.wheels[tag]
	if w == nil {
		return
	}
	defer pointer.PassOp{}.Push(gtx.Ops).Pop()
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, w)
}

// forget drops what has not been drawn for a while.
func (u *ui) forget() {
	if u.frameNo%512 != 0 {
		return
	}
	old := u.frameNo - 256
	for k, t := range u.tweens {
		if t.frame < old {
			delete(u.tweens, k)
		}
	}
	for k, t := range u.tints {
		if t.frame < old {
			delete(u.tints, k)
		}
	}
	for k, g := range u.glides {
		if g.frame < old {
			delete(u.glides, k)
		}
	}
}
