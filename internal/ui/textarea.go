package ui

import (
	"image"

	"github.com/undefinedopcode/atlantis-graphics/internal/input"
	"github.com/undefinedopcode/atlantis-graphics/internal/paint"
	"github.com/undefinedopcode/atlantis-graphics/internal/text"
)

// A textarea is an input over several lines: its text wraps at words to
// its width, Enter starts a line (ctrl+Enter submits), Up and Down move
// between the lines shown, and it scrolls to keep the cursor in view.

// vline is a line as shown: text[start:end], wrapped or ended by a
// newline (not in it).
type vline struct{ start, end int }

// wrapRunes breaks text into the lines shown in width w.
func wrapRunes(f *text.Face, text []rune, w float32) []vline {
	var out []vline
	start := 0
	x := float32(0)
	lastSpace := -1
	for i := 0; i < len(text); i++ {
		r := text[i]
		if r == '\n' {
			out = append(out, vline{start, i})
			start, x, lastSpace = i+1, 0, -1
			continue
		}
		cw := f.Advance(string(r))
		if x+cw > w && i > start {
			if lastSpace >= start && r != ' ' { // break after the last space
				out = append(out, vline{start, lastSpace + 1})
				start = lastSpace + 1
			} else if r != ' ' { // a word longer than the line: break in it
				out = append(out, vline{start, i})
				start = i
			} else { // a space past the edge stays on its line
				x += cw
				lastSpace = i
				continue
			}
			x = f.Advance(string(text[start:i]))
			lastSpace = -1
		}
		if r == ' ' {
			lastSpace = i
		}
		x += cw
	}
	return append(out, vline{start, len(text)})
}

// lineOf is the line shown that the cursor at i is on.
func lineOf(lines []vline, i int) int {
	l := 0
	for j, ln := range lines {
		if ln.start <= i {
			l = j
		}
	}
	return l
}

func (t *Tree) areaLines(b *box) []vline {
	in := inputInner(b)
	return wrapRunes(b.face, b.input.text, in.X1-in.X0-4)
}

// areaIndex is the place nearest x on line l.
func areaIndex(f *text.Face, text []rune, ln vline, x float32) int {
	best, bestD := ln.start, float32(1e9)
	end := ln.end
	if end > ln.start && end <= len(text) && end < len(text) && text[end-1] == ' ' && text[end] != '\n' {
		end-- // a wrapped line's last space: the cursor goes before it
	}
	for i := ln.start; i <= end; i++ {
		d := f.Advance(string(text[ln.start:i])) - x
		if d < 0 {
			d = -d
		}
		if d < bestD {
			best, bestD = i, d
		}
	}
	return best
}

// areaMove is where Up, Down, Home or End take a textarea's cursor, or
// -1 for other keys.
func (t *Tree) areaMove(b *box, k input.Key) int {
	st := b.input
	lines := t.areaLines(b)
	l := lineOf(lines, st.cursor)
	x := b.face.Advance(string(st.text[lines[l].start:st.cursor]))
	if st.goalX >= 0 {
		x = st.goalX
	}
	switch k.Code {
	case input.KeyUp:
		st.goalX = x
		if l == 0 {
			return 0
		}
		return areaIndex(b.face, st.text, lines[l-1], x)
	case input.KeyDown:
		st.goalX = x
		if l == len(lines)-1 {
			return len(st.text)
		}
		return areaIndex(b.face, st.text, lines[l+1], x)
	case input.KeyHome:
		return lines[l].start
	case input.KeyEnd:
		e := lines[l].end
		if l < len(lines)-1 && e > lines[l].start && st.text[e-1] == ' ' && lines[l+1].start == e {
			e--
		}
		return e
	case input.KeyPageUp, input.KeyPageDown:
		in := inputInner(b)
		n := max(int((in.Y1-in.Y0)/b.face.LineHeight)-1, 1)
		if k.Code == input.KeyPageUp {
			return areaIndex(b.face, st.text, lines[max(l-n, 0)], x)
		}
		return areaIndex(b.face, st.text, lines[min(l+n, len(lines)-1)], x)
	}
	return -1
}

// keepAreaCursorShown scrolls a textarea until its cursor's line shows.
func (t *Tree) keepAreaCursorShown(b *box) {
	st := b.input
	in := inputInner(b)
	lines := t.areaLines(b)
	lh := b.face.LineHeight
	y := float32(lineOf(lines, st.cursor)) * lh
	h := in.Y1 - in.Y0
	switch {
	case y < st.scrollY:
		st.scrollY = y
	case y+lh > st.scrollY+h:
		st.scrollY = y + lh - h
	}
	st.scrollY = max(0, min(st.scrollY, float32(len(lines))*lh-h))
}

// scrollArea scrolls a textarea by dy.
func (t *Tree) scrollArea(b *box, dy float32) []image.Rectangle {
	st := b.input
	in := inputInner(b)
	lines := t.areaLines(b)
	most := max(0, float32(len(lines))*b.face.LineHeight-(in.Y1-in.Y0))
	y := max(0, min(st.scrollY+dy, most))
	if y == st.scrollY {
		return nil
	}
	st.scrollY = y
	return t.restate(b.key)
}

// placeAreaCursor puts a textarea's cursor nearest p.
func (t *Tree) placeAreaCursor(b *box, p image.Point, extend bool) {
	st := b.input
	in := inputInner(b)
	lines := t.areaLines(b)
	l := int((float32(p.Y) - in.Y0 + st.scrollY) / b.face.LineHeight)
	l = max(0, min(l, len(lines)-1))
	st.cursor = areaIndex(b.face, st.text, lines[l], float32(p.X)-in.X0)
	if !extend {
		st.anchor = st.cursor
	}
	st.goalX = -1
	t.keepAreaCursorShown(b)
}

func (t *Tree) paintArea(dst *image.RGBA, b *box, in paint.Rect) {
	st, th, p, f := b.input, t.Theme, b.n.Props, b.face
	focused := b.key == t.focus
	border := or(p.Border, th.Line)
	if p.Invalid {
		border = t.ANSI(1)
	} else if focused {
		border = th.Accent
	}
	paint.Box{Radius: or(p.Radius, 6), Fill: or(p.BG, th.BG), Border: border, BorderW: or(p.BorderWidth, 1)}.Draw(dst, b.rect)
	area := clipTo(dst, in)
	if len(st.text) == 0 && p.Placeholder != "" {
		f.Draw(area, in.X0, in.Y0+f.Ascent, p.Placeholder, th.Dim)
	}
	lines := t.areaLines(b)
	lo, hi := st.selection()
	sel := mix(th.BG, th.Accent, 0.4)
	if !focused {
		sel = mix(th.BG, th.Dim, 0.35)
	}
	cl := lineOf(lines, st.cursor)
	first := int(st.scrollY / f.LineHeight)
	for l := first; l < len(lines); l++ {
		y := in.Y0 + float32(l)*f.LineHeight - st.scrollY
		if y > in.Y1 {
			break
		}
		ln := lines[l]
		if lo != hi && lo <= ln.end && hi >= ln.start {
			a, z := max(lo, ln.start), min(hi, ln.end)
			x0 := in.X0 + f.Advance(string(st.text[ln.start:a]))
			x1 := in.X0 + f.Advance(string(st.text[ln.start:z]))
			if hi > ln.end && ln.end < len(st.text) && st.text[ln.end] == '\n' {
				x1 += f.Size() * 0.4 // the newline, selected
			}
			paint.Fill(area, paint.Rect{X0: x0, Y0: y, X1: x1, Y1: y + f.LineHeight}.Bounds(), sel)
		}
		f.Draw(area, in.X0, y+f.Ascent, string(st.text[ln.start:ln.end]), or(p.Color, th.FG))
		if focused && l == cl {
			x := in.X0 + f.Advance(string(st.text[ln.start:st.cursor]))
			paint.Fill(area, paint.Rect{X0: x, Y0: y, X1: x + 2, Y1: y + f.LineHeight}.Bounds(), th.Accent)
		}
	}
	// A scroll bar's thumb, when there's more than shows.
	total := float32(len(lines)) * f.LineHeight
	if h := in.Y1 - in.Y0; total > h {
		th0 := max(h*h/total, 16)
		y := b.rect.Y0 + 3 + (h-th0)*st.scrollY/(total-h)
		paint.Box{Radius: 2, Fill: mix(th.BG, th.Dim, 0.5)}.Draw(dst, paint.Rect{X0: b.rect.X1 - 6, Y0: y, X1: b.rect.X1 - 3, Y1: y + th0})
	}
}
