package ui

import (
	"image"
	"image/color"
	"strconv"
	"strings"

	"github.com/undefinedopcode/atlantis-ui/internal/input"
	"github.com/undefinedopcode/atlantis-ui/internal/layout"
	"github.com/undefinedopcode/atlantis-ui/internal/paint"
	"github.com/undefinedopcode/atlantis-ui/internal/text"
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
	// ANSI shows the lines' SGR escapes as colours and styles (ansi.go);
	// filters, highlights, marks and copies see the text without them.
	ANSI bool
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
	// raw are the lines with their escapes, for an ANSI log (lines are
	// then without them); nil otherwise.
	raw  []string
	ansi bool
	// The selected lines, by number (as First counts), from selA to selB,
	// so a selection stays on its lines as more come, old ones go, or
	// the filter changes.
	selA, selB uint64
	hasSel     bool
	pressed    bool
}

func (c *logCache) selection() (lo, hi uint64, ok bool) {
	return min(c.selA, c.selB), max(c.selA, c.selB), c.hasSel
}

// logLineAt is the number of the line shown at p, if any.
func (t *Tree) logLineAt(b *box, p image.Point) (uint64, bool) {
	c := b.log
	if c.count() == 0 {
		return 0, false
	}
	top := b.rect.Y0 + b.ln.Style.Padding.Top
	i := min(max(int((float32(p.Y)-top)/b.face.LineHeight), 0), c.count()-1)
	_, n := c.line(i)
	return n, true
}

// logPress selects the line at p, or, dragging, to it.
func (t *Tree) logPress(lb *box, p image.Point, extend bool) []image.Rectangle {
	b := lb.logLines
	if b == nil || b.log == nil {
		return nil
	}
	c := b.log
	n, ok := t.logLineAt(b, p)
	if !ok {
		return nil
	}
	switch {
	case extend && c.hasSel:
		if c.selB == n {
			return nil
		}
		c.selB = n
	case extend: // a terminal's: selecting once the drag leaves the line
		if n == c.selA {
			return nil
		}
		c.selB, c.hasSel = n, true
	case lb.n.OnInput != nil:
		// A click on a terminal that takes keys focuses it: a selection
		// would have ctrl+c copy rather than go to it.
		c.selA, c.hasSel = n, false
	default:
		c.selA, c.selB, c.hasSel = n, n, true
	}
	c.pressed = true
	return t.restate(b.key)
}

// logText is a log's selected lines, as shown (filtered).
func (t *Tree) logText(lb *box) string {
	b := lb.logLines
	if b == nil || b.log == nil {
		return ""
	}
	c := b.log
	lo, hi, ok := c.selection()
	if !ok {
		return ""
	}
	var sb strings.Builder
	for i := range c.count() {
		s, n := c.line(i)
		if n >= lo && n <= hi {
			sb.WriteString(s)
			sb.WriteByte('\n')
		}
	}
	return sb.String()
}

// scrollShow scrolls sb (a scroll box) to show y0..y1.
func (t *Tree) scrollShow(sb *box, y0, y1 float32) []image.Rectangle {
	st := sb.scroll
	if st == nil {
		return nil
	}
	v := st.view
	switch {
	case y0 < v.Y0:
		st.y -= v.Y0 - y0
	case y1 > v.Y1:
		st.y += y1 - v.Y1
	default:
		return nil
	}
	st.y = min(max(st.y, 0), st.maxY)
	st.atEnd = st.y >= st.maxY-0.5
	t.place()
	return t.reposition()
}

// logKey: Esc clears a log's selection; shift+Up and shift+Down move
// its end a line.
func (t *Tree) logKey(lb *box, k input.Key) ([]image.Rectangle, bool) {
	b := lb.logLines
	if b == nil || b.log == nil || !b.log.hasSel {
		return nil, false
	}
	c := b.log
	switch {
	case k.Code == input.KeyEsc:
		c.hasSel = false
	case k.Mods&input.Shift != 0 && (k.Code == input.KeyUp || k.Code == input.KeyDown):
		// The shown line next to selB's.
		at := -1
		for i := range c.count() {
			if _, n := c.line(i); n >= c.selB {
				at = i
				break
			}
		}
		if at < 0 {
			at = c.count() - 1
		}
		if k.Code == input.KeyUp {
			at = max(at-1, 0)
		} else {
			at = min(at+1, c.count()-1)
		}
		_, c.selB = c.line(at)
		y := b.rect.Y0 + b.ln.Style.Padding.Top + float32(at)*b.face.LineHeight
		return append(t.restate(b.key), t.scrollShow(lb, y, y+b.face.LineHeight)...), true
	default:
		return nil, false
	}
	return t.restate(b.key), true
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

// rawLine is the i-th line shown with its escapes, for an ANSI log.
func (c *logCache) rawLine(i int) string {
	if c.shown != nil {
		i = c.shown[i]
	}
	if c.raw == nil {
		return c.lines[i]
	}
	return c.raw[i]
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
	same := c.lines != nil && c.version == l.Version && c.filter == f && c.ansi == l.ANSI
	if same {
		return
	}
	lines := l.Lines
	c.raw, c.ansi = nil, l.ANSI
	if l.ANSI {
		c.raw = l.Lines
		lines = make([]string, len(l.Lines))
		for i, s := range l.Lines {
			lines[i] = StripANSI(s)
		}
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
	c.lines, c.first, c.version, c.filter, c.n = lines, l.First, l.Version, f, len(lines)
	if f == "" {
		c.shown = nil
		return
	}
	for i := max(from, 0); i < len(lines); i++ {
		if ContainsFold(lines[i], f) {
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
	lo, hi, hasSel := c.selection()
	selFill := mix(th.BG, th.Accent, 0.3)
	if t.focus != b.parent.key {
		selFill = mix(th.BG, th.Dim, 0.25)
	}
	clip := clipTo(dst, paint.Rect{X0: x, Y0: view.Y0, X1: b.rect.X1 - pad.Right, Y1: view.Y1})
	for i := first; i < last; i++ {
		s, n := c.line(i)
		y := top + float32(i)*h
		if hasSel && n >= lo && n <= hi {
			paint.Fill(dst, intersect(paint.Rect{X0: b.rect.X0, Y0: y, X1: b.rect.X1, Y1: y + h}, view).Bounds(), selFill)
		}
		if gutter > 0 {
			num := strconv.FormatUint(n+1, 10)
			f.Draw(clip, x+gutter-f.Size()-f.Advance(num), y+f.Ascent, num, th.Dim)
		}
		tx := x + gutter
		fg := th.FG
		for _, m := range l.Marks {
			if m.Match != "" && strings.Contains(s, m.Match) {
				fg = m.Color
				break
			}
		}
		if c.ansi && HasANSI(c.rawLine(i)) {
			t.paintANSILine(clip, f, c.rawLine(i), tx, y, hl, s, fg)
			continue
		}
		if hl != "" {
			highlight(clip, f, s, hl, tx, y, h, mix(th.BG, th.Warning, 0.45))
		}
		f.Draw(clip, tx, y+f.Ascent, s, fg)
	}
}

// paintANSILine draws a line's runs in their colours: backgrounds, then
// the highlights (found in plain, the line without escapes), then text.
func (t *Tree) paintANSILine(dst *image.RGBA, f *text.Face, raw string, x, y float32, hl, plain string, fg0 color.RGBA) {
	th := t.Theme
	h := f.LineHeight
	runs := parseANSI(raw, ansiStyle{})
	at := x
	for _, r := range runs {
		w := f.Advance(r.text)
		if _, bg := t.runColors(r.st, fg0, th.BG); bg.A > 0 {
			paint.FillRect(dst, paint.Rect{X0: at, Y0: y, X1: at + w, Y1: y + h}, bg)
		}
		at += w
	}
	if hl != "" {
		highlight(dst, f, plain, hl, x, y, h, mix(th.BG, th.Warning, 0.45))
	}
	at = x
	for _, r := range runs {
		w := f.Advance(r.text)
		c, _ := t.runColors(r.st, fg0, th.BG)
		if c.A > 0 {
			f.Draw(dst, at, y+f.Ascent, r.text, c)
			if r.st.bold { // no bold monospace face: drawn again, a little over
				f.Draw(dst, at+0.6, y+f.Ascent, r.text, c)
			}
			if r.st.under {
				paint.FillRect(dst, paint.Rect{X0: at, Y0: y + f.Ascent + 1, X1: at + w, Y1: y + f.Ascent + 2}, c)
			}
			if r.st.strike {
				paint.FillRect(dst, paint.Rect{X0: at, Y0: y + h/2, X1: at + w, Y1: y + h/2 + 1}, c)
			}
		}
		at += w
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
