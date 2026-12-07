package ui

import (
	"image"
	"image/color"
	"strconv"
	"strings"

	"github.com/undefinedopcode/atlantis-graphics/internal/layout"
	"github.com/undefinedopcode/atlantis-graphics/internal/paint"
	"github.com/undefinedopcode/atlantis-graphics/internal/text"
)

// Log is a log node's lines, which may be many: only those in view are
// drawn, and a filter runs again only when the lines or it change.
type Log struct {
	Lines []string
	// First is the first line's number (from 0, since the log began) and
	// Version counts changes to the lines: the same Version, the same
	// lines.
	First, Version uint64
	// Filter shows only lines with it in them; Highlight marks it where
	// it is. Neither minds case.
	Filter, Highlight string
	// Marks colour lines with their text in them: the first that fits.
	Marks []LogMark
	// Numbers shows each line's number.
	Numbers bool
}

// LogMark colours lines with Match in them (minding case).
type LogMark struct {
	Match string
	Color color.RGBA
}

// logCache is a log's lines as filtered, kept until they or the filter
// change.
type logCache struct {
	version uint64
	first   uint64
	filter  string
	n       int   // how many lines were filtered
	shown   []int // the lines that pass, or nil for all
	lines   []string
}

// Shown is how many lines a log showed (after its filter) when last set,
// by id.
func (t *Tree) Shown(id string) int {
	c := t.logs["#"+id+"/lines"]
	if c == nil {
		return 0
	}
	return c.count()
}

func (c *logCache) count() int {
	if c.shown == nil {
		return len(c.lines)
	}
	return len(c.shown)
}

// line is the i-th line shown, and its number.
func (c *logCache) line(i int) (string, uint64) {
	if c.shown != nil {
		i = c.shown[i]
	}
	return c.lines[i], c.first + uint64(i)
}

// logLines sets b up as a log's lines: as tall as all of them, drawn
// as they come into view.
func (t *Tree) logLines(b *box, n *Node, s *layout.Style, size float32) {
	b.face = t.face(n, size)
	key := b.parent.key + "/lines"
	c := t.logs[key]
	if c == nil {
		c = &logCache{}
		t.logs[key] = c
	}
	l := n.Log
	if l == nil {
		l = &Log{}
		n.Log = l
	}
	c.update(l)
	b.log = c
	h := b.face.LineHeight
	pad := float32(6)
	b.ln.Measure = func(known [2]float32, _ [2]layout.AvailableSpace) [2]float32 {
		w := known[0]
		if w != w {
			w = 0
		}
		return [2]float32{w, float32(c.count())*h + 2*pad}
	}
	s.Padding = layout.Edges{Left: 10, Right: 10, Top: pad, Bottom: pad}
}

// update filters the lines again if they or the filter changed. Lines
// only added are filtered from where the last run stopped.
func (c *logCache) update(l *Log) {
	f := strings.ToLower(l.Filter)
	same := c.lines != nil && c.version == l.Version && c.filter == f
	if same {
		return
	}
	// The same lines as before with more after them: only the new ones
	// need filtering. (Lines gone from the front shift the indices.)
	from := 0
	if c.filter == f && c.shown != nil && l.First >= c.first && c.n > 0 {
		gone := int(l.First - c.first)
		if gone <= c.n {
			keep := c.shown[:0]
			for _, i := range c.shown {
				if i >= gone {
					keep = append(keep, i-gone)
				}
			}
			c.shown, from = keep, c.n-gone
		}
	} else {
		c.shown = nil
		if f != "" {
			c.shown = []int{}
		}
	}
	c.lines, c.first, c.version, c.filter, c.n = l.Lines, l.First, l.Version, f, len(l.Lines)
	if f == "" {
		c.shown = nil
		return
	}
	for i := max(from, 0); i < len(l.Lines); i++ {
		if ContainsFold(l.Lines[i], f) {
			c.shown = append(c.shown, i)
		}
	}
}

// ContainsFold is whether s has lower (lower case) in it, minding no
// case; ASCII lines, most logs', are checked without copying.
func ContainsFold(s, lower string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return strings.Contains(strings.ToLower(s), lower)
		}
	}
	n := len(lower)
	for i := 0; i+n <= len(s); i++ {
		j := 0
		for j < n {
			c := s[i+j]
			if 'A' <= c && c <= 'Z' {
				c += 'a' - 'A'
			}
			if c != lower[j] {
				break
			}
			j++
		}
		if j == n {
			return true
		}
	}
	return false
}

// paintLog draws the lines in view.
func (t *Tree) paintLog(dst *image.RGBA, b *box) {
	c, l, th := b.log, b.n.Log, t.Theme
	f := b.face
	h := f.LineHeight
	pad := b.ln.Style.Padding
	top := b.rect.Y0 + pad.Top
	view := intersect(b.rect, b.clip)
	first := max(int((view.Y0-top)/h), 0)
	last := min(int((view.Y1-top)/h)+1, c.count())
	x := b.rect.X0 + pad.Left
	gutter := float32(0)
	if l.Numbers && c.count() > 0 {
		_, n := c.line(c.count() - 1)
		gutter = f.Advance(strconv.FormatUint(n+1, 10)) + f.Size()
	}
	hl := strings.ToLower(l.Highlight)
	clip := clipTo(dst, paint.Rect{X0: x, Y0: view.Y0, X1: b.rect.X1 - pad.Right, Y1: view.Y1})
	for i := first; i < last; i++ {
		s, n := c.line(i)
		y := top + float32(i)*h
		if gutter > 0 {
			num := strconv.FormatUint(n+1, 10)
			f.Draw(clip, x+gutter-f.Size()-f.Advance(num), y+f.Ascent, num, th.Dim)
		}
		tx := x + gutter
		if hl != "" {
			highlight(clip, f, s, hl, tx, y, h, mix(th.BG, th.Warning, 0.45))
		}
		fg := th.FG
		for _, m := range l.Marks {
			if m.Match != "" && strings.Contains(s, m.Match) {
				fg = m.Color
				break
			}
		}
		f.Draw(clip, tx, y+f.Ascent, s, fg)
	}
}

// highlight fills behind each place lower is in s (minding no case).
func highlight(dst *image.RGBA, f *text.Face, s, lower string, x, y, h float32, fill color.RGBA) {
	ls := strings.ToLower(s)
	if len(ls) != len(s) { // lower-casing changed the bytes: no reliable offsets
		return
	}
	for at := 0; ; {
		i := strings.Index(ls[at:], lower)
		if i < 0 {
			return
		}
		i += at
		x0 := x + f.Advance(s[:i])
		x1 := x0 + f.Advance(s[i:i+len(lower)])
		paint.Fill(dst, paint.Rect{X0: x0, Y0: y, X1: x1, Y1: y + h}.Bounds(), fill)
		at = i + len(lower)
	}
}
