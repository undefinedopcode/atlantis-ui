package ui

import (
	"hash/fnv"
	"image"
	"image/color"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/undefinedopcode/atlantis-graphics/internal/input"
	"github.com/undefinedopcode/atlantis-graphics/internal/layout"
	"github.com/undefinedopcode/atlantis-graphics/internal/paint"
	"github.com/undefinedopcode/atlantis-graphics/internal/text"
)

// A code view: text in a monospace font, coloured by its language, or
// a unified diff (its lines tinted, the code in it coloured by its
// files' languages). Only the lines in view are drawn; its gutters stay
// as it scrolls sideways. A press or drag selects lines, which ctrl+c
// copies.

// Code is a code node's text and how to show it.
type Code struct {
	Text     string
	Language string // "diff" for a unified diff
	Numbers  bool
	First    int // the first line's number (1 if 0)
}

type codeCache struct {
	sum     uint64
	lines   []string
	spans   [][]Span
	diff    []byte // a diff's line kinds: ' ', '+', '-', '@', 'h' (header)
	old     []int  // a diff's line numbers on each side (0: none)
	new     []int
	widest  int // runes
	selA    int // selected lines, from anchor to end (-1: none)
	selB    int
	pressed bool
}

func (t *Tree) codeBox(b *box, n *Node, s *layout.Style, size float32) {
	b.face = t.face(&Node{Type: "loglines"}, size)
	key := b.parent.key
	c := t.codes[key]
	if c == nil {
		c = &codeCache{selA: -1, selB: -1}
		t.codes[key] = c
	}
	code := n.Code
	if code == nil {
		code = &Code{}
	}
	c.update(code)
	b.code = c
	cw := b.face.Advance("0")
	lh := b.face.LineHeight
	gutter := t.codeGutter(b)
	s.Padding = layout.Edges{Left: gutter + 10, Right: 12, Top: 8, Bottom: 8}
	s.MinSize[1] = layout.Percent(1) // the gutter down the whole view
	s.MinSize[0] = layout.Percent(1)
	b.ln.Measure = func(known [2]float32, _ [2]layout.AvailableSpace) [2]float32 {
		w := float32(c.widest) * cw
		if known[0] == known[0] {
			w = max(w, known[0])
		}
		return [2]float32{w, float32(len(c.lines)) * lh}
	}
}

func (c *codeCache) update(code *Code) {
	h := fnv.New64a()
	h.Write([]byte(code.Language))
	h.Write([]byte{0})
	h.Write([]byte(code.Text))
	sum := h.Sum64()
	if sum == c.sum && c.lines != nil {
		return
	}
	c.sum = sum
	text := strings.ReplaceAll(strings.TrimSuffix(code.Text, "\n"), "\t", "    ")
	c.lines = strings.Split(text, "\n")
	c.spans = make([][]Span, len(c.lines))
	c.diff, c.old, c.new = nil, nil, nil
	c.widest = 0
	for _, l := range c.lines {
		c.widest = max(c.widest, utf8.RuneCountInString(l))
	}
	c.selA, c.selB = min(c.selA, len(c.lines)-1), min(c.selB, len(c.lines)-1)
	if code.Language != "diff" {
		hl := newHighlighter(code.Language)
		for i, l := range c.lines {
			c.spans[i] = hl.line(l)
		}
		return
	}
	// A diff: each line's kind and numbers, and its code coloured as
	// its file's language says.
	c.diff = make([]byte, len(c.lines))
	c.old, c.new = make([]int, len(c.lines)), make([]int, len(c.lines))
	var hl *highlighter
	on, nn := 0, 0
	for i, l := range c.lines {
		switch {
		case strings.HasPrefix(l, "diff "), strings.HasPrefix(l, "index "), strings.HasPrefix(l, "--- "),
			strings.HasPrefix(l, "+++ "), strings.HasPrefix(l, "new file"), strings.HasPrefix(l, "deleted file"),
			strings.HasPrefix(l, "similarity"), strings.HasPrefix(l, "rename "):
			c.diff[i] = 'h'
			if name, ok := strings.CutPrefix(l, "+++ "); ok {
				name = strings.TrimPrefix(name, "b/")
				hl = newHighlighter(LanguageOf(name))
			} else if f := strings.Fields(l); len(f) >= 4 && f[0] == "diff" {
				hl = newHighlighter(LanguageOf(f[len(f)-1]))
			}
		case strings.HasPrefix(l, "@@"):
			c.diff[i] = '@'
			on, nn = hunkStart(l)
		case strings.HasPrefix(l, "+"):
			c.diff[i], c.new[i] = '+', nn
			nn++
		case strings.HasPrefix(l, "-"):
			c.diff[i], c.old[i] = '-', on
			on++
		default:
			c.diff[i], c.old[i], c.new[i] = ' ', on, nn
			on++
			nn++
		}
		if hl != nil && (c.diff[i] == '+' || c.diff[i] == '-' || c.diff[i] == ' ') && len(l) > 0 {
			for _, s := range hl.line(l[1:]) {
				c.spans[i] = append(c.spans[i], Span{s.Start + 1, s.End + 1, s.Kind})
			}
		}
	}
}

// hunkStart reads "@@ -a,b +c,d @@" for a and c.
func hunkStart(l string) (int, int) {
	f := strings.Fields(l)
	num := func(s string) int {
		s = strings.TrimLeft(s, "+-")
		s, _, _ = strings.Cut(s, ",")
		n, _ := strconv.Atoi(s)
		return n
	}
	if len(f) >= 3 {
		return num(f[1]), num(f[2])
	}
	return 0, 0
}

// codeGutter is the width of a code view's line numbers.
func (t *Tree) codeGutter(b *box) float32 {
	code, c := b.n.Code, b.code
	if code == nil || !code.Numbers && c.diff == nil {
		return 0
	}
	cw := b.face.Advance("0")
	if c.diff != nil {
		hi := 0
		for i := range c.old {
			hi = max(hi, c.old[i], c.new[i])
		}
		return 2*float32(len(strconv.Itoa(hi)))*cw + 3*cw
	}
	return float32(len(strconv.Itoa(code.firstLine()+len(c.lines))))*cw + cw
}

func (c *Code) firstLine() int {
	if c.First == 0 {
		return 1
	}
	return c.First
}

func (t *Tree) spanColor(k SpanKind) color.RGBA {
	th := t.Theme
	a := t.ANSI
	switch k {
	case SpanKeyword:
		return a(5)
	case SpanString:
		return a(2)
	case SpanComment:
		return th.Dim
	case SpanNumber:
		return a(3)
	case SpanCall:
		return a(4)
	case SpanType:
		return a(6)
	case SpanHeading:
		return th.Accent
	}
	return th.FG
}

func (t *Tree) paintCode(dst *image.RGBA, b *box) {
	c, th, f := b.code, t.Theme, b.face
	if c == nil {
		return
	}
	pad := b.ln.Style.Padding
	lh := f.LineHeight
	top := b.rect.Y0 + pad.Top
	view := intersect(b.rect, b.clip)
	first := max(int((view.Y0-top)/lh), 0)
	last := min(int((view.Y1-top)/lh)+1, len(c.lines))
	gutter := t.codeGutter(b)
	textX := b.rect.X0 + pad.Left
	textClip := clipTo(dst, paint.Rect{X0: view.X0 + gutter + 4, Y0: view.Y0, X1: view.X1, Y1: view.Y1})
	lo, hi := c.selection()
	red, green := t.ANSI(1), t.ANSI(2)
	for i := first; i < last; i++ {
		y := top + float32(i)*lh
		row := paint.Rect{X0: view.X0, Y0: y, X1: view.X1, Y1: y + lh}
		if c.diff != nil {
			switch c.diff[i] {
			case '+':
				paint.Fill(dst, row.Bounds(), mix(th.BG, green, 0.14))
			case '-':
				paint.Fill(dst, row.Bounds(), mix(th.BG, red, 0.14))
			case '@':
				paint.Fill(dst, row.Bounds(), mix(th.BG, th.Accent, 0.08))
			}
		}
		if i >= lo && i <= hi {
			sel := mix(th.BG, th.Accent, 0.3)
			if t.focus != b.parent.key {
				sel = mix(th.BG, th.Dim, 0.25)
			}
			paint.Fill(dst, row.Bounds(), sel)
		}
		line := c.lines[i]
		base := y + f.Ascent
		fg := th.FG
		if c.diff != nil {
			switch c.diff[i] {
			case 'h':
				fg = th.Dim
			case '@':
				fg = th.Accent
			}
		}
		// The plain text, then each span over it in its colour.
		x := textX
		at := 0
		for _, s := range c.spans[i] {
			if s.Start > at {
				x = drawRun(textClip, f, x, base, line[at:s.Start], fg)
			}
			x = drawRun(textClip, f, x, base, line[s.Start:min(s.End, len(line))], t.spanColor(s.Kind))
			at = min(s.End, len(line))
		}
		if at < len(line) {
			drawRun(textClip, f, x, base, line[at:], fg)
		}
	}
	// The gutter, over anything scrolled under it.
	if gutter > 0 {
		g := paint.Rect{X0: view.X0, Y0: view.Y0, X1: view.X0 + gutter + 4, Y1: view.Y1}
		paint.Fill(dst, g.Bounds(), th.BG)
		cw := f.Advance("0")
		for i := first; i < last; i++ {
			y := top + float32(i)*lh + f.Ascent
			if c.diff != nil {
				half := (gutter - cw) / 2
				if n := c.old[i]; n > 0 {
					s := strconv.Itoa(n)
					f.Draw(dst, view.X0+half-f.Advance(s), y, s, th.Dim)
				}
				if n := c.new[i]; n > 0 {
					s := strconv.Itoa(n)
					f.Draw(dst, view.X0+2*half+cw-f.Advance(s), y, s, th.Dim)
				}
				continue
			}
			s := strconv.Itoa(b.n.Code.firstLine() + i)
			f.Draw(dst, view.X0+gutter-cw/2-f.Advance(s), y, s, th.Dim)
		}
		paint.Fill(dst, paint.Rect{X0: g.X1 - 1, Y0: g.Y0, X1: g.X1, Y1: g.Y1}.Bounds(), th.Line)
	}
}

func drawRun(dst *image.RGBA, f *text.Face, x, y float32, s string, c color.RGBA) float32 {
	f.Draw(dst, x, y, s, c)
	return x + f.Advance(s)
}

func (c *codeCache) selection() (int, int) {
	if c.selA < 0 || c.selB < 0 {
		return -1, -2
	}
	return min(c.selA, c.selB), max(c.selA, c.selB)
}

// codeLineAt is the line of code view b (its lines box) at p.
func (t *Tree) codeLineAt(b *box, p image.Point) int {
	top := b.rect.Y0 + b.ln.Style.Padding.Top
	i := int((float32(p.Y) - top) / b.face.LineHeight)
	return min(max(i, 0), len(b.code.lines)-1)
}

// codePress selects the line at p (or, dragging, to it).
func (t *Tree) codePress(cb *box, p image.Point, drag bool) []image.Rectangle {
	lines := cb.codeLines
	if lines == nil || lines.code == nil {
		return nil
	}
	c := lines.code
	i := t.codeLineAt(lines, p)
	if drag {
		if !c.pressed || c.selB == i {
			return nil
		}
		c.selB = i
	} else {
		c.selA, c.selB, c.pressed = i, i, true
	}
	return t.restate(lines.key)
}

// codeText is the selected lines of the code view keyed key.
func (t *Tree) codeText(cb *box) string {
	if cb.codeLines == nil || cb.codeLines.code == nil {
		return ""
	}
	c := cb.codeLines.code
	lo, hi := c.selection()
	if lo < 0 {
		return ""
	}
	return strings.Join(c.lines[lo:hi+1], "\n") + "\n"
}

// ANSI is the terminal's ANSI colour i (0-15), or the default.
func (t *Tree) ANSI(i int) color.RGBA {
	if t.Palette != nil && t.Palette.ANSI[i] != nil {
		return *t.Palette.ANSI[i]
	}
	return ANSIDefaults[i]
}

// codeKey: Esc clears a code view's selection.
func (t *Tree) codeKey(b *box, k input.Key) ([]image.Rectangle, bool) {
	if k.Code != input.KeyEsc || b.codeLines == nil || b.codeLines.code.selA < 0 {
		return nil, false
	}
	b.codeLines.code.selA, b.codeLines.code.selB = -1, -1
	return t.restate(b.codeLines.key), true
}
