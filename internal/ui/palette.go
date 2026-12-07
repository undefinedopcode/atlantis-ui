package ui

// Themes from the terminal's colours: its foreground and background
// (OSC 10 and 11) and its 16 ANSI colours (OSC 4), as it answers queries
// for them.

import (
	"image/color"
	"math"
	"strconv"
	"strings"
)

// Palette is what's known of the terminal's colours; nil is unknown.
type Palette struct {
	FG, BG *color.RGBA
	ANSI   [16]*color.RGBA
}

// Set records a colour from the body of an OSC reply ("11;rgb:1e1e/1e1e/
// 2e2e", "4;4;rgb:81/a2/be"), reporting whether it was one it didn't
// know (asked again, the terminal mostly says what it said before).
func (p *Palette) Set(body string) bool {
	num, rest, _ := strings.Cut(body, ";")
	var dst **color.RGBA
	switch num {
	case "10":
		dst = &p.FG
	case "11":
		dst = &p.BG
	case "4":
		var idx string
		idx, rest, _ = strings.Cut(rest, ";")
		i, err := strconv.Atoi(idx)
		if err != nil || i < 0 || i >= len(p.ANSI) {
			return false
		}
		dst = &p.ANSI[i]
	default:
		return false
	}
	c, ok := ParseColor(rest)
	if !ok || *dst != nil && **dst == c {
		return false
	}
	*dst = &c
	return true
}

// Known reports whether anything is.
func (p Palette) Known() bool {
	if p.FG != nil || p.BG != nil {
		return true
	}
	for _, c := range p.ANSI {
		if c != nil {
			return true
		}
	}
	return false
}

// ParseColor reads an X11 colour spec as terminals send them,
// "rgb:r/g/b" with 1 to 4 hex digits each, or "#rrggbb".
func ParseColor(s string) (color.RGBA, bool) {
	if h, ok := strings.CutPrefix(s, "#"); ok && len(h) == 6 {
		v, err := strconv.ParseUint(h, 16, 32)
		return rgb(uint32(v)), err == nil
	}
	spec, ok := strings.CutPrefix(s, "rgb:")
	if !ok {
		return color.RGBA{}, false
	}
	parts := strings.Split(spec, "/")
	if len(parts) != 3 {
		return color.RGBA{}, false
	}
	var ch [3]uint8
	for i, p := range parts {
		if len(p) < 1 || len(p) > 4 {
			return color.RGBA{}, false
		}
		v, err := strconv.ParseUint(p, 16, 16)
		if err != nil {
			return color.RGBA{}, false
		}
		max := uint64(1)<<(4*len(p)) - 1
		ch[i] = uint8((v*255 + max/2) / max)
	}
	return color.RGBA{ch[0], ch[1], ch[2], 0xff}, true
}

// luminance is c's relative luminance (WCAG), 0 to 1.
func luminance(c color.RGBA) float64 {
	lin := func(v uint8) float64 {
		f := float64(v) / 255
		if f <= 0.04045 {
			return f / 12.92
		}
		return math.Pow((f+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(c.R) + 0.7152*lin(c.G) + 0.0722*lin(c.B)
}

// contrast is the WCAG contrast ratio of a and b, 1 to 21.
func contrast(a, b color.RGBA) float64 {
	la, lb := luminance(a), luminance(b)
	return (max(la, lb) + 0.05) / (min(la, lb) + 0.05)
}

// ThemeFrom is base with the terminal's colours: with its background
// known, the neutrals (panels, lines, dim text, buttons) are mixed from
// its background and foreground; the accent and warning are its blue and
// yellow, normal or bright, whichever stands out more on the background.
func ThemeFrom(base Theme, p Palette) Theme {
	th := base
	if p.FG != nil {
		th.FG = *p.FG
	}
	if p.BG != nil {
		th.BG = *p.BG
		bg, fg := th.BG, th.FG
		th.Panel = mix(bg, fg, 0.06)
		th.Line = mix(bg, fg, 0.16)
		th.Dim = mix(bg, fg, 0.58)
		th.Button = mix(bg, fg, 0.12)
		th.ButtonHover = mix(bg, fg, 0.18)
		th.ButtonPress = mix(bg, fg, 0.08)
	}
	pick := func(i int, def color.RGBA) color.RGBA {
		best, ok := def, false
		for _, c := range []*color.RGBA{p.ANSI[i], p.ANSI[i+8]} {
			if c != nil && (!ok || contrast(*c, th.BG) > contrast(best, th.BG)) {
				best, ok = *c, true
			}
		}
		return best
	}
	th.Accent = pick(4, th.Accent)
	th.Focus = th.Accent
	th.Warning = pick(3, th.Warning)
	return th
}

// ANSIDefaults are the ANSI colours used where the terminal doesn't say.
var ANSIDefaults = [16]color.RGBA{
	{0x1d, 0x1f, 0x21, 0xff}, {0xe0, 0x6c, 0x75, 0xff}, {0x98, 0xc3, 0x79, 0xff}, {0xe5, 0xc0, 0x7b, 0xff},
	{0x61, 0xaf, 0xef, 0xff}, {0xc6, 0x78, 0xdd, 0xff}, {0x56, 0xb6, 0xc2, 0xff}, {0xdc, 0xdf, 0xe4, 0xff},
	{0x5c, 0x63, 0x70, 0xff}, {0xff, 0x7b, 0x86, 0xff}, {0xb1, 0xe0, 0x8f, 0xff}, {0xff, 0xd8, 0x8f, 0xff},
	{0x7c, 0xc6, 0xff, 0xff}, {0xde, 0x91, 0xf4, 0xff}, {0x6e, 0xd0, 0xdc, 0xff}, {0xff, 0xff, 0xff, 0xff},
}
