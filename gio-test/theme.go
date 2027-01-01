package main

import (
	"image/color"

	"todo-calendar/internal/model"
)

func rgb(v uint32) color.NRGBA {
	return color.NRGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 255}
}

// palette holds the colors: dark blue or light gray, no pure white, and green for today, plans and actions.
// The dark ones must stay visible on a screen turned down to about 15%: lines and boxes need far more contrast there.
// Text and green stay below full brightness, because brighter ones hurt the eyes.
// Earlier colors are in theme_old_colors.txt and theme_gray_colors.txt.
type palette struct {
	bg          color.NRGBA
	rail        color.NRGBA
	surface     color.NRGBA
	outside     color.NRGBA
	elev        color.NRGBA
	hover       color.NRGBA
	border      color.NRGBA
	strong      color.NRGBA
	text        color.NRGBA
	muted       color.NRGBA
	faint       color.NRGBA
	accent      color.NRGBA
	accentHover color.NRGBA
	soft        color.NRGBA
	softHover   color.NRGBA
	accentInk   color.NRGBA
	rng         color.NRGBA
	rngHover    color.NRGBA
	rngBorder   color.NRGBA
	rngInk      color.NRGBA
	late        color.NRGBA
	lateSoft    color.NRGBA
	past        color.NRGBA // days gone by: a quiet red, for reading, unlike late, which warns
	pastBorder  color.NRGBA
	pastInk     color.NRGBA
}

var (
	light = palette{
		bg:          rgb(0xd6d6d6),
		rail:        rgb(0xdcdcdc),
		surface:     rgb(0xe6e6e6),
		outside:     rgb(0xcfcfcf),
		elev:        rgb(0xdcdcdc),
		hover:       rgb(0xcecece),
		border:      rgb(0xbcbcbc),
		strong:      rgb(0x8a8a8a),
		text:        rgb(0x1c1c1c),
		muted:       rgb(0x454545),
		faint:       rgb(0x585858),
		accent:      rgb(0x2f5d4b),
		accentHover: rgb(0x264d3e),
		soft:        rgb(0xd4d4d4),
		softHover:   rgb(0xc9c9c9),
		accentInk:   rgb(0xececec),
		rng:         rgb(0xd4d4d4),
		rngHover:    rgb(0xc9c9c9),
		rngBorder:   rgb(0x6f8f81),
		rngInk:      rgb(0x1f2f28),
		late:        rgb(0x98372a),
		lateSoft:    rgb(0xddd0cd),
		past:        rgb(0xdedada),
		pastBorder:  rgb(0xc2b6b6),
		pastInk:     rgb(0x664848),
	}
	dark = palette{
		bg:          rgb(0x0d1119),
		rail:        rgb(0x141a25),
		surface:     rgb(0x1c2332),
		outside:     rgb(0x11161f),
		elev:        rgb(0x273044),
		hover:       rgb(0x323d55),
		border:      rgb(0x434f68),
		strong:      rgb(0x65738f),
		text:        rgb(0xc8cfdb),
		muted:       rgb(0xa6b0c2),
		faint:       rgb(0x919cb0),
		accent:      rgb(0x599b80),
		accentHover: rgb(0x66aa8e),
		soft:        rgb(0x1b4138),
		softHover:   rgb(0x22503f),
		accentInk:   rgb(0x08100c),
		rng:         rgb(0x214e41),
		rngHover:    rgb(0x295b4c),
		rngBorder:   rgb(0x4f8c73),
		rngInk:      rgb(0xcdd8d2),
		late:        rgb(0xd98d7d),
		lateSoft:    rgb(0x3d2529),
		past:        rgb(0x3d2832),
		pastBorder:  rgb(0x7c5667),
		pastInk:     rgb(0xd0b3bb),
	}
	pal = light // the theme in use; only the window goroutine touches it
)

// Gio mixes see-through colors differently from a browser, which makes them too strong on dark backgrounds.
// So they are mixed here, once, the way a browser does it.
func init() {
	for _, p := range []*palette{&light, &dark} {
		for _, c := range []*color.NRGBA{&p.soft, &p.softHover, &p.lateSoft} {
			mix := func(top, under uint8) uint8 { return uint8((int(top)*int(c.A) + int(under)*(255-int(c.A))) / 255) }
			*c = color.NRGBA{R: mix(c.R, p.surface.R), G: mix(c.G, p.surface.G), B: mix(c.B, p.surface.B), A: 255}
		}
	}
	pal = light
}

// priorityColor is brighter for what matters more. It has no hue of its own: green means planned, red means past or danger.
func priorityColor(p string) color.NRGBA {
	switch p {
	case model.PriorityHigh:
		return pal.text
	case model.PriorityLow:
		return pal.faint
	}
	return pal.muted
}
