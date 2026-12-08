package ui

// ANSI: lines with SGR escapes (colours and styles), as programs write
// them and as a terminal's screen is given back (format = vt). Other
// escapes are left out.

import (
	"image/color"
	"strconv"
	"strings"
)

// ansiColor is a colour as SGR names it: the default, one of the 256, or
// RGB.
type ansiColor struct {
	kind uint8 // 0 the default, 1 indexed, 2 RGB
	idx  uint8
	rgb  color.RGBA
}

type ansiStyle struct {
	fg, bg                                         ansiColor
	bold, dim, italic, under, reverse, strike, hid bool
}

type ansiRun struct {
	text string
	st   ansiStyle
}

// HasANSI is whether s has an escape in it.
func HasANSI(s string) bool { return strings.IndexByte(s, 0x1b) >= 0 }

// StripANSI is s without its escapes.
func StripANSI(s string) string {
	if !HasANSI(s) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); {
		if s[i] != 0x1b {
			j := strings.IndexByte(s[i:], 0x1b)
			if j < 0 {
				b.WriteString(s[i:])
				break
			}
			b.WriteString(s[i : i+j])
			i += j
			continue
		}
		i = skipEscape(s, i)
	}
	return b.String()
}

// skipEscape is where the escape at s[i] ends.
func skipEscape(s string, i int) int {
	if i+1 >= len(s) {
		return len(s)
	}
	switch s[i+1] {
	case '[': // CSI: parameters, then a final byte @ to ~
		j := i + 2
		for j < len(s) && (s[j] < 0x40 || s[j] > 0x7e) {
			j++
		}
		return min(j+1, len(s))
	case ']', 'P', '_', '^': // OSC and strings: to BEL or ST
		for j := i + 2; j < len(s); j++ {
			if s[j] == 0x07 {
				return j + 1
			}
			if s[j] == 0x1b && j+1 < len(s) && s[j+1] == '\\' {
				return j + 2
			}
		}
		return len(s)
	case '(', ')', '*', '+': // a character set: one more byte
		return min(i+3, len(s))
	}
	return i + 2
}

// parseANSI splits s into runs of one style, from st.
func parseANSI(s string, st ansiStyle) []ansiRun {
	var runs []ansiRun
	start := 0
	flush := func(end int) {
		if end <= start {
			return
		}
		if n := len(runs); n > 0 && runs[n-1].st == st { // split by another escape
			runs[n-1].text += s[start:end]
			return
		}
		runs = append(runs, ansiRun{s[start:end], st})
	}
	for i := 0; i < len(s); {
		if s[i] != 0x1b {
			i++
			continue
		}
		flush(i)
		end := skipEscape(s, i)
		if i+1 < len(s) && s[i+1] == '[' && end-1 > i+1 && s[end-1] == 'm' {
			st = applySGR(st, s[i+2:end-1])
		}
		i, start = end, end
	}
	flush(len(s))
	return runs
}

// applySGR applies an SGR sequence's parameters ("1;38;5;208").
func applySGR(st ansiStyle, params string) ansiStyle {
	if params == "" {
		return ansiStyle{}
	}
	ps := strings.FieldsFunc(params, func(r rune) bool { return r == ';' || r == ':' })
	n := func(i int) int {
		if i >= len(ps) {
			return 0
		}
		v, _ := strconv.Atoi(ps[i])
		return v
	}
	for i := 0; i < len(ps); i++ {
		switch p := n(i); {
		case p == 0:
			st = ansiStyle{}
		case p == 1:
			st.bold = true
		case p == 2:
			st.dim = true
		case p == 3:
			st.italic = true
		case p == 4:
			st.under = true
		case p == 7:
			st.reverse = true
		case p == 8:
			st.hid = true
		case p == 9:
			st.strike = true
		case p == 22:
			st.bold, st.dim = false, false
		case p == 23:
			st.italic = false
		case p == 24:
			st.under = false
		case p == 27:
			st.reverse = false
		case p == 28:
			st.hid = false
		case p == 29:
			st.strike = false
		case p >= 30 && p <= 37:
			st.fg = ansiColor{kind: 1, idx: uint8(p - 30)}
		case p == 39:
			st.fg = ansiColor{}
		case p >= 40 && p <= 47:
			st.bg = ansiColor{kind: 1, idx: uint8(p - 40)}
		case p == 49:
			st.bg = ansiColor{}
		case p >= 90 && p <= 97:
			st.fg = ansiColor{kind: 1, idx: uint8(p - 90 + 8)}
		case p >= 100 && p <= 107:
			st.bg = ansiColor{kind: 1, idx: uint8(p - 100 + 8)}
		case p == 38 || p == 48:
			var c ansiColor
			switch n(i + 1) {
			case 5:
				c = ansiColor{kind: 1, idx: uint8(n(i + 2))}
				i += 2
			case 2:
				c = ansiColor{kind: 2, rgb: color.RGBA{uint8(n(i + 2)), uint8(n(i + 3)), uint8(n(i + 4)), 255}}
				i += 4
			default:
				continue
			}
			if p == 38 {
				st.fg = c
			} else {
				st.bg = c
			}
		}
	}
	return st
}

// ansiRGB is c as a colour: the terminal's own 16, the 6×6×6 cube and
// the greys for the rest of the 256.
func (t *Tree) ansiRGB(c ansiColor) color.RGBA {
	switch {
	case c.kind == 2:
		return c.rgb
	case c.idx < 16:
		return t.ANSI(int(c.idx))
	case c.idx < 232:
		i := int(c.idx) - 16
		lv := func(v int) uint8 {
			if v == 0 {
				return 0
			}
			return uint8(55 + v*40)
		}
		return color.RGBA{lv(i / 36), lv(i / 6 % 6), lv(i % 6), 255}
	default:
		g := uint8(8 + (int(c.idx)-232)*10)
		return color.RGBA{g, g, g, 255}
	}
}

// runColors are a run's text and background colours (bg.A == 0: none),
// given the default text colour and background.
func (t *Tree) runColors(st ansiStyle, fg0, bg0 color.RGBA) (fg, bg color.RGBA) {
	fg, bg = fg0, color.RGBA{}
	if st.fg.kind != 0 {
		fg = t.ansiRGB(st.fg)
	}
	if st.bg.kind != 0 {
		bg = t.ansiRGB(st.bg)
	}
	if st.reverse {
		b := bg
		if b.A == 0 {
			b = bg0
		}
		fg, bg = b, fg
	}
	if st.dim {
		fg = mix(bg0, fg, 0.55)
	}
	if st.hid {
		fg = color.RGBA{}
	}
	return fg, bg
}
