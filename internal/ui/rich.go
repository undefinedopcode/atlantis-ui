package ui

import (
	"image"
	"image/color"
	"strings"

	"github.com/undefinedopcode/atlantis-graphics/internal/layout"
	"github.com/undefinedopcode/atlantis-graphics/internal/paint"
	"github.com/undefinedopcode/atlantis-graphics/internal/text"
)

// Rich text: a paragraph of runs, each bold, italic, code or a link, or
// coloured, wrapped as one. A press on a link gives its target.

// Run is a stretch of rich text.
type Run struct {
	Text               string
	Bold, Italic, Code bool
	Strike             bool
	Link               string
	Color              *color.RGBA
}

// richPiece is a run's word (or space) placed on a line.
type richPiece struct {
	text string
	run  *Run
	x, y float32 // y: the line's top
	w    float32
}

func (t *Tree) runFace(r *Run, size float32) *text.Face {
	switch {
	case r.Code:
		return t.Mono.Face(size * 0.92)
	case r.Bold && r.Italic:
		return t.BoldItalic.Face(size)
	case r.Bold:
		return t.Bold.Face(size)
	case r.Italic:
		return t.Italic.Face(size)
	}
	return t.Regular.Face(size)
}

// richSize is a rich text node's font size; its line height comes with.
func (t *Tree) richSize(n *Node) float32 {
	if n.Props.Size > 0 {
		return n.Props.Size
	}
	return t.FontSize()
}

func (t *Tree) richLineHeight(size float32) float32 {
	return t.Regular.Face(size).LineHeight * 1.18
}

// layoutRich places n's runs in lines width wide (0: one line).
func (t *Tree) layoutRich(n *Node, width float32) (pieces []richPiece, w, h float32) {
	size := t.richSize(n)
	lh := t.richLineHeight(size)
	var x, y float32
	lineStart := 0
	newline := func() {
		// Spaces at a line's end take no room.
		for len(pieces) > lineStart && strings.TrimSpace(pieces[len(pieces)-1].text) == "" {
			pieces = pieces[:len(pieces)-1]
		}
		if len(pieces) > lineStart {
			last := pieces[len(pieces)-1]
			w = max(w, last.x+last.w)
		}
		x, y = 0, y+lh
		lineStart = len(pieces)
	}
	for i := range n.Runs {
		r := &n.Runs[i]
		f := t.runFace(r, size)
		for _, para := range splitKeep(r.Text, '\n') {
			if para == "\n" {
				newline()
				continue
			}
			for _, tok := range tokens(para) {
				space := strings.TrimSpace(tok) == ""
				if space && x == 0 {
					continue // no space starts a line
				}
				tw := f.Advance(tok)
				if !space && width > 0 && x > 0 && x+tw > width {
					newline()
				}
				pieces = append(pieces, richPiece{text: tok, run: r, x: x, y: y, w: tw})
				x += tw
			}
		}
	}
	newline()
	if len(n.Runs) == 0 {
		y = lh
	}
	return pieces, w, y
}

// tokens splits s into words and the spaces between them.
func tokens(s string) []string {
	var out []string
	start := 0
	inSpace := false
	for i, r := range s {
		sp := r == ' '
		if i > 0 && sp != inSpace {
			out = append(out, s[start:i])
			start = i
		}
		inSpace = sp
	}
	if start < len(s) {
		out = append(out, s[start:])
	}
	return out
}

func splitKeep(s string, sep byte) []string {
	var out []string
	for {
		i := strings.IndexByte(s, sep)
		if i < 0 {
			if s != "" {
				out = append(out, s)
			}
			return out
		}
		if i > 0 {
			out = append(out, s[:i])
		}
		out = append(out, s[i:i+1])
		s = s[i+1:]
	}
}

func (t *Tree) richBox(b *box, n *Node) {
	b.ln.Measure = func(known [2]float32, avail [2]layout.AvailableSpace) [2]float32 {
		width := known[0]
		if width != width {
			switch {
			case avail[0].IsDefinite():
				width = avail[0].Value()
			case avail[0].IsMinContent():
				width = 1 // the widest word
			default:
				width = 0
			}
		}
		_, w, h := t.layoutRich(n, width)
		if known[0] == known[0] {
			w = known[0]
		} else {
			w = float32(int(w)) + 1
		}
		if known[1] == known[1] {
			h = known[1]
		}
		return [2]float32{w, h}
	}
}

func (t *Tree) paintRich(dst *image.RGBA, b *box, in paint.Rect) {
	n, th := b.n, t.Theme
	size := t.richSize(n)
	lh := t.richLineHeight(size)
	pieces, _, _ := t.layoutRich(n, in.X1-in.X0+0.5)
	base := t.Regular.Face(size)
	for _, p := range pieces {
		r := p.run
		f := t.runFace(r, size)
		x, top := in.X0+p.x, in.Y0+p.y
		if top > in.Y1 {
			break
		}
		baseline := top + (lh-base.LineHeight)/2 + base.Ascent
		fg := or(r.Color, or(n.Props.Color, th.FG))
		if n.Props.Style == "dim" && r.Color == nil {
			fg = th.Dim
		}
		if r.Code && strings.TrimSpace(p.text) != "" {
			paint.Box{Radius: 3, Fill: mix(th.BG, th.Line, 0.6)}.Draw(dst,
				paint.Rect{X0: x - 2, Y0: top + 1, X1: x + p.w + 2, Y1: top + lh - 1})
		}
		if r.Link != "" {
			fg = or(r.Color, th.Accent)
			if t.hoverLink == r && t.hoverRich == b.key {
				fg = mix(fg, th.FG, 0.35)
			}
			paint.Fill(dst, paint.Rect{X0: x, Y0: baseline + 2, X1: x + p.w, Y1: baseline + 3}.Bounds(), mix(th.BG, fg, 0.6))
		}
		f.Draw(dst, x, baseline, p.text, fg)
		if r.Strike {
			mid := baseline - base.Ascent*0.35
			paint.Fill(dst, paint.Rect{X0: x, Y0: mid, X1: x + p.w, Y1: mid + 1}.Bounds(), fg)
		}
	}
}

// linkAt is the link run under p in rich text box b, if any.
func (t *Tree) linkAt(b *box, p image.Point) *Run {
	pad := b.ln.Style.Padding
	in := paint.Rect{X0: b.rect.X0 + pad.Left, Y0: b.rect.Y0 + pad.Top, X1: b.rect.X1 - pad.Right, Y1: b.rect.Y1 - pad.Bottom}
	lh := t.richLineHeight(t.richSize(b.n))
	pieces, _, _ := t.layoutRich(b.n, in.X1-in.X0+0.5)
	for _, pc := range pieces {
		if pc.run.Link == "" {
			continue
		}
		r := paint.Rect{X0: in.X0 + pc.x, Y0: in.Y0 + pc.y, X1: in.X0 + pc.x + pc.w, Y1: in.Y0 + pc.y + lh}
		if r.Contains(p) {
			return pc.run
		}
	}
	return nil
}

// richAt is the rich text box with a link under p.
func (t *Tree) richAt(p image.Point) (*box, *Run) {
	for i := len(t.boxes) - 1; i >= 0; i-- {
		b := t.boxes[i]
		if b.n.Type == "text" && b.n.OnLink != nil && b.rect.Contains(p) && b.clip.Contains(p) {
			if r := t.linkAt(b, p); r != nil {
				return b, r
			}
			return nil, nil
		}
	}
	return nil, nil
}

// richHover lights the link under the pointer.
func (t *Tree) richHover(p image.Point) []image.Rectangle {
	b, r := t.richAt(p)
	key := ""
	if b != nil {
		key = b.key
	}
	if key == t.hoverRich && r == t.hoverLink {
		return nil
	}
	old := t.hoverRich
	t.hoverRich, t.hoverLink = key, r
	return t.restate(old, key)
}

// runsText is rich text's plain text (for its signature).
func runsText(rs []Run) string {
	var s strings.Builder
	for _, r := range rs {
		s.WriteString(r.Text)
		s.WriteByte(0)
		if r.Bold {
			s.WriteByte('b')
		}
		if r.Italic {
			s.WriteByte('i')
		}
		if r.Code {
			s.WriteByte('c')
		}
		if r.Strike {
			s.WriteByte('s')
		}
		s.WriteString(r.Link)
		if r.Color != nil {
			s.Write([]byte{r.Color.R, r.Color.G, r.Color.B})
		}
	}
	return s.String()
}
