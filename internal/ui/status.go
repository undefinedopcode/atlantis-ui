package ui

import (
	"image"
	"image/color"
	"math"
	"strings"

	"github.com/undefinedopcode/atlantis-graphics/internal/layout"
	"github.com/undefinedopcode/atlantis-graphics/internal/paint"
)

// Badges, stat tiles and toasts: status at a glance.

// Stat is a stat tile's figures: its value, and a change, coloured by
// whether up is good ("up"), down is ("down"), or neither ("").
type Stat struct {
	Value, Delta, Good string
}

// Toast is a passing message, shown in the corner over everything; a
// press on it gives OnClose.
type Toast struct {
	Title, Text, Kind string
	OnClose           func()
}

// kindColor is the colour of a kind of status: info, success, warning,
// error, or neutral (anything else).
func (t *Tree) kindColor(kind string, fallback *color.RGBA) color.RGBA {
	if fallback != nil {
		return *fallback
	}
	switch kind {
	case "info", "accent":
		return t.Theme.Accent
	case "success", "ok", "good":
		return t.ANSI(2)
	case "warning", "warn":
		return t.Theme.Warning
	case "error", "danger", "bad":
		return t.ANSI(1)
	}
	return t.Theme.Dim
}

func (t *Tree) buildStatus(b *box, n *Node, s *layout.Style, size float32) (children []*Node, ok bool) {
	switch n.Type {
	case "badge":
		b.face = t.face(n, size*0.85)
		f := b.face
		dot := float32(0)
		if n.Props.Dot {
			dot = f.LineHeight*0.45 + size*0.4
		}
		s.Padding = layout.Edges{Left: size * 0.6, Right: size * 0.6, Top: size * 0.15, Bottom: size * 0.15}
		b.ln.Measure = func(known [2]float32, _ [2]layout.AvailableSpace) [2]float32 {
			w, _ := f.Measure(n.Text, 0)
			return [2]float32{dot + float32(math.Ceil(float64(w))) + 1, f.LineHeight}
		}
		if b.parent == nil || b.parent.ln.Style.Direction == layout.Column {
			s.AlignSelf = layout.AlignStart // its own width, not the column's
		}
		s.Shrink = 0
		return nil, true
	case "stat":
		s.Padding = layout.Edges{Left: size, Right: size, Top: size * 0.8, Bottom: size * 0.8}
		s.Gap = [2]float32{size * 0.25, size * 0.25}
		st := n.Stat
		if st == nil {
			st = &Stat{}
		}
		children = append(children, &Node{Type: "label", Text: n.Text, Props: Props{Style: "dim", NoWrap: true}})
		row := &Node{Type: "row", Props: Props{Align: "end", Gap: &[2]float32{size * 0.6, 0}}}
		row.Children = append(row.Children, &Node{Type: "label", Text: st.Value, Props: Props{Style: "bold", Size: size * 1.9, NoWrap: true}})
		if st.Delta != "" {
			c := t.deltaColor(st)
			row.Children = append(row.Children, &Node{Type: "label", Text: st.Delta,
				Props: Props{Color: &c, Size: size * 0.9, NoWrap: true, Padding: &layout.Edges{Bottom: size * 0.3}}})
		}
		children = append(children, row)
		if len(n.Values) > 1 {
			c := t.kindColor(n.Props.Kind, n.Props.Color)
			if n.Props.Kind == "" && n.Props.Color == nil {
				c = t.Theme.Accent
			}
			children = append(children, &Node{Type: "sparkline", Values: n.Values,
				Props: Props{Color: &c, Height: layout.Length(size * 2), Margin: &layout.Edges{Top: size * 0.3}}})
		}
		return children, true
	}
	return nil, false
}

// deltaColor is green for a change the right way, red for the wrong,
// dim when neither is better.
func (t *Tree) deltaColor(st *Stat) color.RGBA {
	d := strings.TrimSpace(st.Delta)
	up := strings.HasPrefix(d, "+") || strings.HasPrefix(d, "▲") || strings.HasPrefix(d, "↑")
	down := strings.HasPrefix(d, "-") || strings.HasPrefix(d, "−") || strings.HasPrefix(d, "▼") || strings.HasPrefix(d, "↓")
	switch {
	case st.Good == "up" && up, st.Good == "down" && down:
		return t.ANSI(2)
	case st.Good == "up" && down, st.Good == "down" && up:
		return t.ANSI(1)
	}
	return t.Theme.Dim
}

func (t *Tree) paintStatus(dst *image.RGBA, b *box, in paint.Rect) bool {
	n, p, th := b.n, b.n.Props, t.Theme
	switch n.Type {
	case "badge":
		c := t.kindColor(p.Kind, p.Color)
		h := b.rect.Y1 - b.rect.Y0
		paint.Box{Radius: or(p.Radius, h/2), Fill: or(p.BG, mix(th.Panel, c, 0.2)), Border: mix(th.Panel, c, 0.45), BorderW: 1}.Draw(dst, b.rect)
		f := b.face
		x := in.X0
		if p.Dot {
			d := f.LineHeight * 0.45
			paint.Box{Radius: d / 2, Fill: c}.Draw(dst, paint.RectXYWH(x, (in.Y0+in.Y1-d)/2, d, d))
			x += d + f.Size()*0.45
		}
		f.Draw(dst, x, in.Y0+f.Ascent, n.Text, mix(c, th.FG, 0.35))
	case "stat":
		paint.Box{Radius: or(p.Radius, 12), Fill: or(p.BG, th.Panel), Border: or(p.Border, th.Line), BorderW: or(p.BorderWidth, 1)}.Draw(dst, b.rect)
	case "toast":
		c := t.kindColor(p.Kind, p.Color)
		fill := mix(th.BG, th.Panel, 0.6)
		if b.key == t.hover {
			fill = th.Panel
		}
		r := b.rect
		paint.Box{Radius: 10, Fill: mix(th.BG, color.RGBA{A: 255}, 0.4)}.Draw(dst, r.Inset(-3)) // a shadow
		paint.Box{Radius: 10, Fill: fill, Border: mix(th.Line, c, 0.4), BorderW: 1}.Draw(dst, r)
		paint.Box{Radius: 2, Fill: c}.Draw(dst, paint.Rect{X0: r.X0 + 6, Y0: r.Y0 + 8, X1: r.X0 + 9, Y1: r.Y1 - 8})
	default:
		return false
	}
	return true
}

// buildToasts lays out the toasts in the bottom-right corner, newest at
// the bottom, over everything else.
func (t *Tree) buildToasts() {
	if len(t.Toasts) == 0 {
		return
	}
	size := t.FontSize()
	col := &Node{Type: "column", Props: Props{Gap: &[2]float32{8, 8}, Align: "end",
		MaxWidth: layout.Length(min(380, t.w-32))}}
	for _, ts := range t.Toasts {
		box := &Node{Type: "toast", OnClick: ts.OnClose, Props: Props{Kind: ts.Kind,
			Padding: &layout.Edges{Left: 20, Right: 14, Top: 10, Bottom: 10}, Gap: &[2]float32{2, 2},
			MinWidth: layout.Length(min(220, t.w-32))}}
		if ts.Title != "" {
			box.Children = append(box.Children, &Node{Type: "label", Text: ts.Title, Props: Props{Style: "bold"}})
		}
		if ts.Text != "" {
			style := ""
			if ts.Title != "" {
				style = "dim"
			}
			box.Children = append(box.Children, &Node{Type: "label", Text: ts.Text, Props: Props{Style: style, Size: size * 0.95}})
		}
		col.Children = append(col.Children, box)
	}
	ln := t.build(col, nil, "toasts")
	layout.Compute(ln, t.w, t.h)
	ln.Layout.X = t.w - ln.Layout.W - 16
	ln.Layout.Y = t.h - ln.Layout.H - 16
	t.place()
}
