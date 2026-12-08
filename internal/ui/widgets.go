package ui

import (
	"image"
	"math"
	"strconv"

	"github.com/undefinedopcode/atlantis-graphics/internal/input"
	"github.com/undefinedopcode/atlantis-graphics/internal/layout"
	"github.com/undefinedopcode/atlantis-graphics/internal/paint"
)

// The smaller widgets: checkbox, switch, progress, sparkline, tabs and
// select (with its popup).

// buildWidget sets up the widget types; it reports whether n was one.
func (t *Tree) buildWidget(b *box, n *Node, s *layout.Style, size float32) (children []*Node, ok bool) {
	switch n.Type {
	case "checkbox", "switch":
		b.face = t.face(n, size)
		f := b.face
		mark := markSize(n.Type, f.LineHeight)
		gap := float32(0)
		if n.Text != "" {
			gap = size * 0.5
		}
		b.ln.Measure = func(known [2]float32, _ [2]layout.AvailableSpace) [2]float32 {
			w, _ := f.Measure(n.Text, 0)
			return [2]float32{mark[0] + gap + float32(math.Ceil(float64(w))) + 1, max(f.LineHeight, mark[1])}
		}
		s.AlignSelf = layout.AlignStart
	case "progress":
		s.Size[1] = layout.Length(8)
		s.MinSize[0] = layout.Length(40)
	case "sparkline":
		s.Size[1] = layout.Length(40)
		s.MinSize[0] = layout.Length(40)
	case "tabs":
		s.Direction = layout.Row
		s.Gap = [2]float32{2, 2}
		for i, item := range n.Items {
			tab := &Node{Type: "tab", Text: item, Props: Props{Size: n.Props.Size, Checked: n.Props.Selected != nil && *n.Props.Selected == i}}
			if n.ID != "" {
				tab.ID = n.ID + ".tab" + strconv.Itoa(i)
			}
			if f := n.OnSelect; f != nil {
				tab.OnClick = func() { f(i) }
			}
			children = append(children, tab)
		}
	case "tab":
		b.face = t.face(n, size)
		b.ln.Measure = measureText(b.face, n.Text, true)
		s.Padding = layout.Edges{Left: size * 0.9, Right: size * 0.9, Top: size * 0.5, Bottom: size*0.5 + 2}
	case "select":
		b.face = t.face(n, size)
		f := b.face
		b.ln.Measure = func(known [2]float32, _ [2]layout.AvailableSpace) [2]float32 {
			w, _ := f.Measure(n.Props.Placeholder, 0)
			for _, it := range n.Items {
				iw, _ := f.Measure(it, 0)
				w = max(w, iw)
			}
			w += f.Advance("▾") + size
			if known[0] == known[0] {
				w = known[0]
			}
			return [2]float32{float32(math.Ceil(float64(w))), f.LineHeight}
		}
		s.Padding = layout.Edges{Left: size * 0.7, Right: size * 0.7, Top: size * 0.45, Bottom: size * 0.45}
		s.AlignSelf = layout.AlignStart
	case "popup":
		s.Direction = layout.Column
		s.Padding = layout.Edges{Left: 4, Right: 4, Top: 4, Bottom: 4}
	case "option":
		b.face = t.face(n, size)
		b.ln.Measure = measureText(b.face, n.Text+"  ✓", true)
		s.Padding = layout.Edges{Left: size * 0.6, Right: size * 0.6, Top: size * 0.35, Bottom: size * 0.35}
	default:
		return nil, false
	}
	return children, true
}

// markSize is a checkbox's box or a switch's track, for a line height.
func markSize(typ string, lh float32) [2]float32 {
	h := float32(math.Round(float64(lh * 0.9)))
	if typ == "switch" {
		return [2]float32{float32(math.Round(float64(h * 1.75))), h}
	}
	return [2]float32{h, h}
}

// selectClick is a select's own click: its popup opens, or closes.
func (t *Tree) selectClick(key string) func() {
	return func() {
		if t.open == key {
			t.open = ""
		} else {
			t.open = key
		}
		t.refresh()
	}
}

func (t *Tree) refresh() {
	if t.Refresh != nil {
		t.Refresh()
		return
	}
	t.Set(t.root)
}

// buildPopup lays out the open select's popup over everything, below
// the select (above, if there's more room there).
func (t *Tree) buildPopup() {
	t.popupFrom = 0
	sb := t.byKey[t.open]
	if sb != nil && sb.n.Type == "date" {
		t.placePopup(sb, &Node{Type: "popup", Children: []*Node{t.buildCalendar(sb)}})
		return
	}
	if sb == nil || sb.n.Type != "select" || len(sb.n.Items) == 0 {
		t.open = ""
		return
	}
	n := sb.n
	sel := -1
	if n.Props.Selected != nil {
		sel = *n.Props.Selected
	}
	list := &Node{Type: "scroll"}
	for i, it := range n.Items {
		o := &Node{Type: "option", Text: it, Props: Props{Size: n.Props.Size, Checked: i == sel}}
		key := sb.key
		o.OnClick = func() {
			t.open, t.focus = "", key
			if f := n.OnSelect; f != nil && i != sel {
				f(i) // renders again
				return
			}
			t.refresh()
		}
		list.Children = append(list.Children, o)
	}
	below, above := t.h-sb.rect.Y1-8, sb.rect.Y0-8
	room := max(below, above)
	popup := &Node{Type: "popup", Children: []*Node{list}, Props: Props{
		MinWidth: layout.Length(sb.rect.X1 - sb.rect.X0), MaxHeight: layout.Length(min(room, 320))}}
	t.popupFrom = len(t.boxes)
	ln := t.build(popup, nil, sb.key+"/popup")
	layout.Compute(ln, t.w, t.h)
	w, h := ln.Layout.W, ln.Layout.H
	ln.Layout.X = min(sb.rect.X0, t.w-w)
	if h <= below || below >= above {
		ln.Layout.Y = sb.rect.Y1 + 4
	} else {
		ln.Layout.Y = sb.rect.Y0 - 4 - h
	}
	t.place()
	// The selected option in view, and focused if the select was.
	if sel >= 0 {
		opts := t.popupOptions()
		if sel < len(opts) {
			if t.focus == sb.key {
				t.focus = opts[sel].key
			}
			t.reveal(opts[sel])
		}
	}
}

// popupOptions are the open popup's options, in order.
func (t *Tree) popupOptions() []*box {
	if t.popupFrom == 0 {
		return nil
	}
	var out []*box
	for _, b := range t.boxes[t.popupFrom:] {
		if b.n.Type == "option" {
			out = append(out, b)
		}
	}
	return out
}

// inPopup is whether p is on the open popup.
func (t *Tree) inPopup(p image.Point) bool {
	return t.popupFrom > 0 && t.boxes[t.popupFrom].rect.Contains(p)
}

// widgetKey handles keys for the focused widget: arrows move through
// tabs, a select's choices (closed) or its popup's options (open); Esc
// closes a popup.
func (t *Tree) widgetKey(b *box, k input.Key) (dirty []image.Rectangle, call func(), handled bool) {
	step := 0
	switch k.Code {
	case input.KeyUp, input.KeyLeft:
		step = -1
	case input.KeyDown, input.KeyRight:
		step = 1
	}
	if d, ok := t.logKey(b, k); ok {
		return d, nil, true
	}
	if d, ok := t.codeKey(b, k); ok {
		return d, nil, true
	}
	if d, c, ok := t.formKey(b, k); ok {
		return d, c, true
	}
	switch b.n.Type {
	case "tab":
		if step == 0 || k.Code == input.KeyUp || k.Code == input.KeyDown {
			return nil, nil, false
		}
		tabs := b.parent.ln.Children
		for i, c := range tabs {
			if c == b.ln {
				j := i + step
				if j < 0 || j >= len(tabs) {
					return nil, nil, true
				}
				for _, o := range t.boxes {
					if o.ln == tabs[j] {
						old := t.focus
						t.focus = o.key
						return t.restate(old, o.key), o.n.OnClick, true
					}
				}
			}
		}
	case "select":
		if k.Code == input.KeyEsc && t.open == b.key {
			return nil, t.selectClick(b.key), true
		}
		if step == 0 || k.Code == input.KeyLeft || k.Code == input.KeyRight {
			return nil, nil, false
		}
		sel := -1
		if b.n.Props.Selected != nil {
			sel = *b.n.Props.Selected
		}
		j := min(max(sel+step, 0), len(b.n.Items)-1)
		if j != sel && j >= 0 && b.n.OnSelect != nil {
			f := b.n.OnSelect
			return nil, func() { f(j) }, true
		}
		return nil, nil, true
	case "option":
		opts := t.popupOptions()
		if k.Code == input.KeyEsc {
			key := t.open
			t.focus = key
			return nil, t.selectClick(key), true
		}
		if step == 0 || k.Code == input.KeyLeft || k.Code == input.KeyRight {
			return nil, nil, false
		}
		for i, o := range opts {
			if o == b {
				j := min(max(i+step, 0), len(opts)-1)
				old := t.focus
				t.focus = opts[j].key
				return append(t.restate(old, t.focus), t.reveal(opts[j])...), nil, true
			}
		}
	}
	return nil, nil, false
}

// paintWidget draws the widget types; it reports whether b was one.
func (t *Tree) paintWidget(dst *image.RGBA, b *box, in paint.Rect) bool {
	n, p, th := b.n, b.n.Props, t.Theme
	hover := b.key == t.hover
	switch n.Type {
	case "checkbox", "switch":
		f := b.face
		m := markSize(n.Type, f.LineHeight)
		y := (in.Y0 + in.Y1 - m[1]) / 2
		r := paint.RectXYWH(in.X0, y, m[0], m[1])
		on := or(p.Color, th.Accent)
		if n.Type == "checkbox" {
			if p.Checked {
				paint.Box{Radius: 4, Fill: on}.Draw(dst, r)
				s := m[1]
				paint.Polyline(dst, []paint.Point{{X: r.X0 + s*0.26, Y: r.Y0 + s*0.52}, {X: r.X0 + s*0.43, Y: r.Y0 + s*0.7},
					{X: r.X0 + s*0.76, Y: r.Y0 + s*0.32}}, max(2, s*0.12), th.BG)
			} else {
				border := th.Line
				if hover {
					border = th.Dim
				}
				paint.Box{Radius: 4, Fill: th.BG, Border: border, BorderW: 1.5}.Draw(dst, r)
			}
		} else {
			track := th.Line
			if hover && !p.Checked {
				track = mix(th.Line, th.Dim, 0.4)
			}
			if p.Checked {
				track = on
			}
			paint.Box{Radius: m[1] / 2, Fill: track}.Draw(dst, r)
			k := m[1] - 6
			x := r.X0 + 3
			if p.Checked {
				x = r.X1 - 3 - k
			}
			paint.Box{Radius: k / 2, Fill: th.FG}.Draw(dst, paint.RectXYWH(x, r.Y0+3, k, k))
		}
		if n.Text != "" {
			x := r.X1 + f.Size()*0.5
			f.Draw(clipTo(dst, b.rect), x, (in.Y0+in.Y1-f.LineHeight)/2+f.Ascent, n.Text, or(p.Color, th.FG))
		}
	case "progress":
		h := b.rect.Y1 - b.rect.Y0
		paint.Box{Radius: or(p.Radius, h/2), Fill: or(p.BG, th.Line)}.Draw(dst, b.rect)
		if v := min(max(p.Progress, 0), 1); v > 0 {
			r := b.rect
			r.X1 = r.X0 + max((r.X1-r.X0)*v, h)
			paint.Box{Radius: or(p.Radius, h/2), Fill: or(p.Color, th.Accent)}.Draw(dst, r)
		}
	case "sparkline":
		paintSparkline(dst, b, th)
	case "tabs":
		paint.Fill(dst, paint.Rect{X0: b.rect.X0, Y0: b.rect.Y1 - 1, X1: b.rect.X1, Y1: b.rect.Y1}.Bounds(), th.Line)
	case "tab":
		fg := th.Dim
		if hover || p.Checked {
			fg = th.FG
		}
		if p.Checked {
			paint.Fill(dst, paint.Rect{X0: b.rect.X0, Y0: b.rect.Y1 - 2, X1: b.rect.X1, Y1: b.rect.Y1}.Bounds(), th.Accent)
		}
		b.face.Draw(dst, in.X0, in.Y0+b.face.Ascent, n.Text, fg)
	case "select":
		fill := th.Button
		if hover || t.open == b.key {
			fill = th.ButtonHover
		}
		paint.Box{Radius: or(p.Radius, 8), Fill: fill}.Draw(dst, b.rect)
		f := b.face
		chev := f.Advance("▾")
		label, fg := p.Placeholder, th.Dim
		if s := p.Selected; s != nil && *s >= 0 && *s < len(n.Items) {
			label, fg = n.Items[*s], th.FG
		}
		label = fitText(f, label, in.X1-in.X0-chev-f.Size()*0.5)
		f.Draw(clipTo(dst, in), in.X0, in.Y0+f.Ascent, label, fg)
		f.Draw(dst, in.X1-chev, in.Y0+f.Ascent, "▾", th.Dim)
	case "code":
		paint.Box{Radius: or(p.Radius, 8), Fill: or(p.BG, th.BG), Border: th.Line, BorderW: 1}.Draw(dst, b.rect)
	case "popup":
		paint.Box{Radius: 8, Fill: th.Panel, Border: th.Line, BorderW: 1}.Draw(dst, b.rect)
	case "option":
		if hover || b.key == t.focus {
			paint.Box{Radius: 6, Fill: th.ButtonHover}.Draw(dst, b.rect)
		}
		fg := th.FG
		if p.Checked {
			fg = th.Accent
			b.face.Draw(dst, in.X1-b.face.Advance("✓"), in.Y0+b.face.Ascent, "✓", th.Accent)
		}
		b.face.Draw(clipTo(dst, in), in.X0, in.Y0+b.face.Ascent, n.Text, fg)
	default:
		return false
	}
	return true
}

func paintSparkline(dst *image.RGBA, b *box, th Theme) {
	vs := b.n.Values
	if len(vs) == 0 {
		return
	}
	lo, hi := vs[0], vs[0]
	for _, v := range vs {
		lo, hi = math.Min(lo, v), math.Max(hi, v)
	}
	if r := b.n.Props.Range; r != nil {
		lo, hi = float64(r[0]), float64(r[1])
	}
	if hi <= lo {
		hi = lo + 1
	}
	c := or(b.n.Props.Color, th.Accent)
	r := b.rect.Inset(2)
	pts := make([]paint.Point, len(vs))
	for i, v := range vs {
		x := r.X0
		if len(vs) > 1 {
			x += (r.X1 - r.X0) * float32(i) / float32(len(vs)-1)
		}
		f := float32((math.Min(math.Max(v, lo), hi) - lo) / (hi - lo))
		pts[i] = paint.Point{X: x, Y: r.Y1 - f*(r.Y1-r.Y0)}
	}
	fill := c
	fill.A = 56
	paint.Area(dst, pts, r.Y1, fill)
	paint.Polyline(dst, pts, 2, c)
}

// PopupOptions are where the open select's options are (none if it's
// closed).
func (t *Tree) PopupOptions() []paint.Rect {
	var out []paint.Rect
	for _, b := range t.popupOptions() {
		out = append(out, intersect(b.rect, b.clip))
	}
	return out
}

// placePopup lays popup out over everything by sb: below it, or above if
// there's more room there.
func (t *Tree) placePopup(sb *box, popup *Node) {
	below, above := t.h-sb.rect.Y1-8, sb.rect.Y0-8
	t.popupFrom = len(t.boxes)
	ln := t.build(popup, nil, sb.key+"/popup")
	layout.Compute(ln, t.w, t.h)
	w, h := ln.Layout.W, ln.Layout.H
	ln.Layout.X = max(0, min(sb.rect.X0, t.w-w))
	if h <= below || below >= above {
		ln.Layout.Y = sb.rect.Y1 + 4
	} else {
		ln.Layout.Y = sb.rect.Y0 - 4 - h
	}
	t.place()
}
