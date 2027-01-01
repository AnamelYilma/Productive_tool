package main

import (
	"image"
	"image/color"
	"math"
	"regexp"
	"strconv"

	"gioui.org/f32"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
)

// svgs holds the drawings of frontend/src/icons.ts, on a 16 by 16 grid.
var svgs = map[string]string{
	"home":         `<path d="M2.5 7.25 8 2.75l5.5 4.5v6a.75.75 0 0 1-.75.75h-9.5a.75.75 0 0 1-.75-.75ZM6.25 14V9.75h3.5V14"/>`,
	"panel":        `<rect x="2" y="3" width="12" height="10.5" rx="2"/><path d="M6 3v10.5"/>`,
	"minus":        `<path d="M3.25 8h9.5"/>`,
	"folder":       `<path d="M2.25 12V4.25a1 1 0 0 1 1-1h3l1.5 1.75h5a1 1 0 0 1 1 1V12a1 1 0 0 1-1 1h-9.5a1 1 0 0 1-1-1Z"/>`,
	"today":        `<rect x="2.25" y="3" width="11.5" height="10.75" rx="2"/><path d="M2.25 6.25h11.5M5.5 1.75v2.25M10.5 1.75v2.25"/><circle cx="8" cy="9.9" r="1.15" fill="currentColor" stroke="none"/>`,
	"calendar":     `<rect x="2.25" y="3" width="11.5" height="10.75" rx="2"/><path d="M2.25 6.25h11.5M5.5 1.75v2.25M10.5 1.75v2.25M5.25 9.25h1M9.75 9.25h1M5.25 11.5h1M9.75 11.5h1"/>`,
	"overdue":      `<circle cx="8" cy="8" r="5.75"/><path d="M8 5v3.5M8 10.9h.01"/>`,
	"search":       `<circle cx="7.25" cy="7.25" r="4.5"/><path d="M10.6 10.6 13.75 13.75"/>`,
	"settings":     `<circle cx="8" cy="8" r="2.1"/><path d="M8 2v1.4M8 12.6V14M2 8h1.4M12.6 8H14M3.76 3.76l1 1M11.24 11.24l1 1M12.24 3.76l-1 1M4.76 11.24l-1 1"/>`,
	"plus":         `<path d="M8 3.25v9.5M3.25 8h9.5"/>`,
	"check":        `<path d="M3.5 8.2 6.6 11.3 12.5 4.8"/>`,
	"close":        `<path d="M4 4l8 8M12 4l-8 8"/>`,
	"trash":        `<path d="M3 4.25h10M6.25 4.25V3a.75.75 0 0 1 .75-.75h2a.75.75 0 0 1 .75.75v1.25M4.5 4.25l.55 8.3a1 1 0 0 0 1 .95h3.9a1 1 0 0 0 1-.95l.55-8.3"/>`,
	"repeat":       `<path d="M12.25 5.25A4.25 4.25 0 0 0 4.5 4.5L3 6M3 3.25V6h2.75M3.75 10.75a4.25 4.25 0 0 0 7.75.75L13 10M13 12.75V10h-2.75"/>`,
	"bell":         `<path d="M8 2.25a3.5 3.5 0 0 0-3.5 3.5v2.1L3.25 10v.75h9.5V10L11.5 7.85v-2.1A3.5 3.5 0 0 0 8 2.25Z"/><path d="M6.6 12.2a1.5 1.5 0 0 0 2.8 0"/>`,
	"flag":         `<path d="M3.5 13.5V2.75m0 .75h7.25L9.2 6.25 10.75 9H3.5"/>`,
	"range":        `<path d="M2.5 8h11M10.5 5.5 13 8l-2.5 2.5"/>`,
	"note":         `<path d="M3.25 3.75h9.5v8.5h-9.5zM5.5 6.5h5M5.5 9.25h3.25"/>`,
	"chevronDown":  `<path d="M3.5 6.25 8 10.75l4.5-4.5"/>`,
	"chevronLeft":  `<path d="M9.75 3.5 5.25 8l4.5 4.5"/>`,
	"chevronRight": `<path d="M6.25 3.5 10.75 8l-4.5 4.5"/>`,
	"sun":          `<circle cx="8" cy="8" r="2.6"/><path d="M8 2v1.25M8 12.75V14M2 8h1.25M12.75 8H14M3.76 3.76l.9.9M11.34 11.34l.9.9M12.24 3.76l-.9.9M4.66 11.34l-.9.9"/>`,
	"moon":         `<path d="M12.75 9.7A5.25 5.25 0 0 1 6.3 3.25a5.5 5.5 0 1 0 6.45 6.45Z"/>`,
	"globe":        `<circle cx="8" cy="8" r="5.5"/><ellipse cx="8" cy="8" rx="2.4" ry="5.5"/><path d="M2.6 8h10.8"/>`,
	"download":     `<path d="M8 2.75v7.25M5.25 7.5 8 10.25 10.75 7.5M3 12.5h10"/>`,
	"sync":         `<path d="M12.75 6.5A4.75 4.75 0 0 0 4 4.8L3 6.2M3 3.25v2.95h2.95M3.25 9.5a4.75 4.75 0 0 0 8.75 1.7l1-1.4M13 12.75V9.8h-2.95"/>`,
	"grip":         `<circle cx="5.75" cy="4.25" r="0.85" fill="currentColor" stroke="none"/><circle cx="10.25" cy="4.25" r="0.85" fill="currentColor" stroke="none"/><circle cx="5.75" cy="8" r="0.85" fill="currentColor" stroke="none"/><circle cx="10.25" cy="8" r="0.85" fill="currentColor" stroke="none"/><circle cx="5.75" cy="11.75" r="0.85" fill="currentColor" stroke="none"/><circle cx="10.25" cy="11.75" r="0.85" fill="currentColor" stroke="none"/>`,
	"subtask":      `<path d="M2.5 4.25h7.5M2.5 8h5M2.5 11.75h5M10.25 10.5l1.5 1.5 2.5-3"/>`,
	"eye":          `<path d="M1.75 8C3.2 5.3 5.4 3.9 8 3.9C10.6 3.9 12.8 5.3 14.25 8C12.8 10.7 10.6 12.1 8 12.1C5.4 12.1 3.2 10.7 1.75 8Z"/><circle cx="8" cy="8" r="1.9"/>`,
	"eyeOff":       `<path d="M1.75 8C3.2 5.3 5.4 3.9 8 3.9C10.6 3.9 12.8 5.3 14.25 8C12.8 10.7 10.6 12.1 8 12.1C5.4 12.1 3.2 10.7 1.75 8Z"/><circle cx="8" cy="8" r="1.9"/><path d="M3 13.25 13 2.75"/>`,
	"numbers":      `<path d="M6.5 4h7M6.5 8h7M6.5 12h7M2.25 3.1 3.4 2.4V5.8M2.1 10.4h1.7L2.1 13.4h1.8"/>`,
	"list":         `<path d="M5.25 4h8M5.25 8h8M5.25 12h8M2.5 4h.01M2.5 8h.01M2.5 12h.01"/>`,
}

// shape is an icon turned into plain lines and dots.
type shape struct {
	lines [][]f32.Point
	dots  []dot
}

type dot struct {
	at f32.Point
	r  float32
}

var (
	shapes    = map[string]*shape{}
	svgTag    = regexp.MustCompile(`<(\w+)([^>]*)/>`)
	svgAttr   = regexp.MustCompile(`([\w-]+)="([^"]*)"`)
	svgTokens = regexp.MustCompile(`[A-Za-z]|[-+]?(?:\d*\.\d+|\d+)`)
)

func shapeOf(name string) *shape {
	if s := shapes[name]; s != nil {
		return s
	}
	s := new(shape)
	for _, tag := range svgTag.FindAllStringSubmatch(svgs[name], -1) {
		attr, num := map[string]string{}, map[string]float32{}
		for _, a := range svgAttr.FindAllStringSubmatch(tag[2], -1) {
			v, _ := strconv.ParseFloat(a[2], 32)
			attr[a[1]], num[a[1]] = a[2], float32(v)
		}
		center := f32.Pt(num["cx"], num["cy"])
		switch {
		case tag[1] == "path":
			s.path(attr["d"])
		case tag[1] == "rect":
			x, y, w, h, r := num["x"], num["y"], num["width"], num["height"], num["rx"]
			var l []f32.Point
			for i, c := range []f32.Point{{X: x + w - r, Y: y + r}, {X: x + w - r, Y: y + h - r}, {X: x + r, Y: y + h - r}, {X: x + r, Y: y + r}} {
				l = append(l, ellipse(c, r, r, float64(i-1)*math.Pi/2, math.Pi/2)...)
			}
			s.lines = append(s.lines, append(l, l[0]))
		case attr["fill"] != "":
			s.dots = append(s.dots, dot{center, num["r"]})
		case tag[1] == "circle":
			s.lines = append(s.lines, ellipse(center, num["r"], num["r"], 0, 2*math.Pi))
		case tag[1] == "ellipse":
			s.lines = append(s.lines, ellipse(center, num["rx"], num["ry"], 0, 2*math.Pi))
		}
	}
	shapes[name] = s
	return s
}

func ellipse(c f32.Point, rx, ry float32, from, sweep float64) []f32.Point {
	n := max(2, int(math.Abs(sweep)/(math.Pi/12)))
	out := make([]f32.Point, n+1)
	for i := range out {
		sin, cos := math.Sincos(from + sweep*float64(i)/float64(n))
		out[i] = f32.Pt(c.X+rx*float32(cos), c.Y+ry*float32(sin))
	}
	return out
}

// path reads the SVG path commands the icons use: M L H V C Z in both forms, and circular arcs.
func (s *shape) path(d string) {
	tokens := svgTokens.FindAllString(d, -1)
	var at, start f32.Point
	var cmd byte
	var line []f32.Point
	end := func() {
		if len(line) > 1 {
			s.lines = append(s.lines, line)
		}
		line = nil
	}
	i := 0
	next := func() float32 {
		v, _ := strconv.ParseFloat(tokens[i], 32)
		i++
		return float32(v)
	}
	for i < len(tokens) {
		if c := tokens[i][0]; c >= 'A' && c != '-' && c != '.' {
			cmd = c
			i++
		}
		base := f32.Point{}
		if cmd >= 'a' {
			base = at
		}
		point := func() f32.Point { x := next(); return base.Add(f32.Pt(x, next())) }
		switch cmd {
		case 'M', 'm':
			end()
			at = point()
			start, line = at, []f32.Point{at}
			cmd-- // more points after a move are lines
			continue
		case 'L', 'l':
			at = point()
		case 'H':
			at.X = next()
		case 'h':
			step := next()
			if step > 0 && step < 0.05 { // the icons draw a dot as a very short line
				s.dots = append(s.dots, dot{at, 0.8})
				continue
			}
			at.X += step
		case 'V':
			at.Y = next()
		case 'v':
			at.Y += next()
		case 'C', 'c':
			p0, p1, p2, p3 := at, point(), point(), point()
			for k := 1; k < 8; k++ {
				t := float32(k) / 8
				m := 1 - t
				line = append(line, p0.Mul(m*m*m).Add(p1.Mul(3*m*m*t)).Add(p2.Mul(3*m*t*t)).Add(p3.Mul(t*t*t)))
			}
			at = p3
		case 'A', 'a':
			r := next()
			next()
			next()
			large, sweep := next() != 0, next() != 0
			to := point()
			line = append(line, arc(at, to, r, large, sweep)...)
			at = to
		case 'Z', 'z':
			at = start
			line = append(line, at)
			end()
			line = []f32.Point{at}
			continue
		}
		line = append(line, at)
	}
	end()
}

// arc follows the conversion in the SVG specification, for circles only.
func arc(from, to f32.Point, r float32, large, sweep bool) []f32.Point {
	half := from.Sub(to).Mul(0.5)
	q := half.X*half.X + half.Y*half.Y
	r = max(r, float32(math.Sqrt(float64(q))))
	k := float32(math.Sqrt(float64((r*r - q) / q)))
	if large == sweep {
		k = -k
	}
	c := from.Add(to).Mul(0.5).Add(f32.Pt(k*half.Y, -k*half.X))
	angle := func(p f32.Point) float64 { return math.Atan2(float64(p.Y-c.Y), float64(p.X-c.X)) }
	a := angle(from)
	turn := angle(to) - a
	if sweep && turn < 0 {
		turn += 2 * math.Pi
	} else if !sweep && turn > 0 {
		turn -= 2 * math.Pi
	}
	return ellipse(c, r, r, a, turn)
}

// strokeLines draws lines with a pen of the given width; k is the size of one unit of the drawing in pixels.
func strokeLines(gtx gc, key shapeKey, lines [][]f32.Point, k, width float32, col color.NRGBA) {
	path := curve(key, func(p *clip.Path) {
		for _, l := range lines {
			p.MoveTo(l[0].Mul(k))
			for _, pt := range l[1:] {
				p.LineTo(pt.Mul(k))
			}
		}
	})
	paint.FillShape(gtx.Ops, col, clip.Stroke{Path: path, Width: width * k}.Op())
}

func round(v float32) int { return int(math.Round(float64(v))) }

func icon(gtx gc, name string, size unit.Dp, col color.NRGBA) dims {
	px := gtx.Dp(size)
	k, width := float32(px)/16, float32(1.5)
	if name == "check" {
		width = 2.4
	}
	s := shapeOf(name)
	if len(s.lines) > 0 {
		strokeLines(gtx, shapeKey{name: name, a: px}, s.lines, k, width, col)
	}
	for _, d := range s.dots {
		circle(gtx, col, image.Pt(round((d.at.X-d.r)*k), round((d.at.Y-d.r)*k)), max(2, round(2*d.r*k)))
	}
	return dims{Size: image.Pt(px, px)}
}

// logo is the app's mark, the letters P and A. It is the drawing proa.ico uses for small sizes.
func logo(gtx gc, size unit.Dp) dims {
	px := gtx.Dp(size)
	k := float32(px) / 64
	fill(gtx, rgb(0x2f5d4b), image.Rect(0, 0, px, px), unit.Dp(14*k/gtx.Metric.PxPerDp))
	p := append([]f32.Point{{X: 9.5, Y: 48}, {X: 9.5, Y: 16}}, ellipse(f32.Pt(16.5, 25), 9, 9, -math.Pi/2, math.Pi)...)
	p = append(p, f32.Pt(9.5, 34))
	a := []f32.Point{{X: 30, Y: 48}, {X: 42.5, Y: 16}, {X: 55, Y: 48}}
	strokeLines(gtx, shapeKey{name: "logo", a: px}, [][]f32.Point{p, a}, k, 7, rgb(0xe0e0e0))
	return dims{Size: image.Pt(px, px)}
}
