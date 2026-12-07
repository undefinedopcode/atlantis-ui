// Package ui is a retained widget tree drawn on a surface. An app
// describes the whole UI as a tree of Nodes each time something changes
// (Set); the tree lays it out, works out which parts look different from
// last time, and keeps per-widget state (hover, press, focus) by key
// across those renders.
//
// Node types and their fields follow puddle's protocol: column, row,
// grid, card, label, button, spacer and box. Sizes are pixels.
package ui

import (
	"fmt"
	"hash/fnv"
	"image"
	"image/color"
	"math"
	"strconv"

	"github.com/undefinedopcode/atlantis-graphics/internal/input"
	"github.com/undefinedopcode/atlantis-graphics/internal/layout"
	"github.com/undefinedopcode/atlantis-graphics/internal/paint"
	"github.com/undefinedopcode/atlantis-graphics/internal/text"
)

// Node is one element of a UI description.
type Node struct {
	Type string
	// ID keeps the node's state (focus, hover) across renders, and names
	// it to the app. Without one, a node is known by its place.
	ID string
	// Text is a label's text, a button's label or a card's title.
	Text     string
	Props    Props
	Children []*Node
	// OnClick makes a node clickable and focusable.
	OnClick func()
}

// Props are a node's layout and look. Zero values mean the type's
// default.
type Props struct {
	Width, Height, MinWidth, MinHeight, MaxWidth, MaxHeight, Basis layout.Dimension
	Grow, Shrink                                                   *float32
	Padding, Margin                                                *layout.Edges
	Gap                                                            *[2]float32
	// Align is align-items (start, center, end, stretch), Justify
	// justify-content (also space_between, space_around, space_evenly),
	// AlignSelf the node's own alignment.
	Align, Justify, AlignSelf string
	Columns, Rows             []layout.Track
	// Column and Row are grid lines to start at (from 1), and the spans
	// how many tracks to cover.
	Column, Row, ColumnSpan, RowSpan int

	BG, Border, Color   *color.RGBA
	BorderWidth, Radius *float32
	// Size is the font size in pixels (0: the theme's).
	Size float32
	// Style is a label's: normal, dim, bold, accent or warning.
	Style   string
	NoWrap  bool
	Primary bool
}

// Theme is the UI's colours, and its font size relative to the
// terminal's cells.
type Theme struct {
	BG, Panel, Line, FG, Dim, Accent, Warning color.RGBA
	Button, ButtonHover, ButtonPress, Focus   color.RGBA
	// FontScale is the base font size as a fraction of a cell's height.
	FontScale float32
}

// DefaultTheme is a dark theme.
func DefaultTheme() Theme {
	return Theme{
		BG: rgb(0x1b1d26), Panel: rgb(0x262936), Line: rgb(0x3a3e52),
		FG: rgb(0xdcdfe8), Dim: rgb(0x8a90a6), Accent: rgb(0x7aa2f7), Warning: rgb(0xe0af68),
		Button: rgb(0x32364a), ButtonHover: rgb(0x3d4259), ButtonPress: rgb(0x2a2d3d),
		Focus: rgb(0x7aa2f7), FontScale: 0.78,
	}
}

func rgb(v uint32) color.RGBA { return color.RGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), 0xff} }

// focusRing is how far outside its box a focused node's ring is drawn.
const focusRing = 4

// box is a node laid out.
type box struct {
	n         *Node
	key       string
	parent    *box
	ln        *layout.Node
	rect      paint.Rect
	clickable bool
	face      *text.Face
	sig       uint64
}

// Tree is a laid-out UI. It isn't safe for concurrent use.
type Tree struct {
	Theme         Theme
	Regular, Bold *text.Font

	w, h  float32
	cellH int
	root  *Node
	boxes []*box
	byKey map[string]*box

	hover, press, focus string // keys
}

// New makes an empty tree with the default theme and the Go fonts.
func New() *Tree {
	return &Tree{Theme: DefaultTheme(), Regular: text.GoRegular(), Bold: text.GoBold(), byKey: map[string]*box{}}
}

// Resize sets the surface's size in pixels and the terminal's cell
// height, and lays the tree out again. Everything must be repainted.
func (t *Tree) Resize(w, h, cellH int) {
	t.w, t.h, t.cellH = float32(w), float32(h), cellH
	if t.root != nil {
		t.Set(t.root)
	}
}

// FontSize is the base font size in pixels.
func (t *Tree) FontSize() float32 {
	return float32(math.Round(float64(float32(max(t.cellH, 8)) * t.Theme.FontScale)))
}

// Set replaces the UI with root and gives the rectangles that look
// different from before.
func (t *Tree) Set(root *Node) []image.Rectangle {
	old := t.byKey
	t.root = root
	t.boxes = t.boxes[:0]
	t.byKey = map[string]*box{}
	if root == nil {
		return t.diff(old)
	}
	lroot := t.build(root, nil, "0")
	if root.Props.Width.Kind == layout.DimAuto {
		lroot.Style.Size[0] = layout.Percent(1)
	}
	if root.Props.Height.Kind == layout.DimAuto {
		lroot.Style.Size[1] = layout.Percent(1)
	}
	layout.Compute(lroot, t.w, t.h)
	for _, b := range t.boxes {
		x, y := b.ln.Layout.X, b.ln.Layout.Y
		if b.parent != nil {
			x, y = x+b.parent.rect.X0, y+b.parent.rect.Y0
		}
		b.rect = paint.RectXYWH(x, y, b.ln.Layout.W, b.ln.Layout.H)
	}
	for _, k := range []*string{&t.hover, &t.press, &t.focus} {
		if t.byKey[*k] == nil || !t.byKey[*k].clickable {
			*k = ""
		}
	}
	for _, b := range t.boxes {
		b.sig = t.signature(b)
	}
	return t.diff(old)
}

// diff gives the rectangles of boxes that came, went, or changed since
// old.
func (t *Tree) diff(old map[string]*box) []image.Rectangle {
	var rs []image.Rectangle
	add := func(b *box) { rs = append(rs, b.rect.Inset(-focusRing).Bounds()) }
	for k, b := range t.byKey {
		o := old[k]
		if o == nil || o.sig != b.sig {
			add(b)
			if o != nil {
				add(o)
			}
		}
	}
	for k, o := range old {
		if t.byKey[k] == nil {
			add(o)
		}
	}
	return rs
}

// signature sums up everything that decides how b looks.
func (t *Tree) signature(b *box) uint64 {
	h := fnv.New64a()
	p := b.n.Props
	none := color.RGBA{1, 2, 3, 4} // stands for unset
	f := float32(-1)
	fmt.Fprint(h, b.n.Type, "\x00", b.n.Text, "\x00", b.rect,
		or(p.BG, none), or(p.Border, none), or(p.Color, none), or(p.BorderWidth, f), or(p.Radius, f),
		p.Size, p.Style, p.NoWrap, p.Primary, b.key == t.hover, b.key == t.press, b.key == t.focus)
	return h.Sum64()
}

func (t *Tree) build(n *Node, parent *box, path string) *layout.Node {
	key := path
	if n.ID != "" {
		key = "#" + n.ID
	}
	b := &box{n: n, key: key, parent: parent, clickable: n.OnClick != nil}
	if t.byKey[key] != nil {
		key += "@" + path // a repeated id: known by its place too
		b.key = key
	}
	t.byKey[key] = b
	t.boxes = append(t.boxes, b)

	s := layout.NewStyle()
	ln := &layout.Node{}
	b.ln = ln
	children := n.Children
	size := t.FontSize()
	if n.Props.Size > 0 {
		size = n.Props.Size
	}
	switch n.Type {
	case "row":
		s.Direction = layout.Row
	case "grid":
		s.Display = layout.Grid
		s.AlignContent = layout.ContentStart
	case "card":
		s.Direction = layout.Column
		s.Padding = layout.Edges{Left: 16, Right: 16, Top: 14, Bottom: 16}
		s.Gap = [2]float32{8, 8}
		if n.Text != "" {
			title := &Node{Type: "label", Text: n.Text, Props: Props{Style: "bold", Size: n.Props.Size * 1.15}}
			if title.Props.Size == 0 {
				title.Props.Size = size * 1.15
			}
			children = append([]*Node{title}, children...)
		}
	case "label":
		b.face = t.face(n, size)
		ln.Measure = measureText(b.face, n.Text, n.Props.NoWrap)
	case "button":
		b.face = t.face(n, size)
		ln.Measure = measureText(b.face, n.Text, true)
		s.Padding = layout.Edges{Left: size, Right: size, Top: size * 0.45, Bottom: size * 0.45}
		s.AlignSelf = layout.AlignStart
	case "spacer":
		s.Grow = 1
	default: // column, box
		s.Direction = layout.Column
	}
	applyProps(&s, n.Props)
	ln.Style = s
	for i, c := range children {
		ln.Children = append(ln.Children, t.build(c, b, path+"/"+strconv.Itoa(i)))
	}
	return ln
}

func (t *Tree) face(n *Node, size float32) *text.Face {
	if n.Props.Style == "bold" || n.Type == "button" {
		return t.Bold.Face(size)
	}
	return t.Regular.Face(size)
}

var aligns = map[string]layout.Align{
	"start": layout.AlignStart, "center": layout.AlignCenter, "end": layout.AlignEnd, "stretch": layout.AlignStretch,
}

var justifies = map[string]layout.Content{
	"start": layout.ContentStart, "center": layout.ContentCenter, "end": layout.ContentEnd,
	"space_between": layout.ContentSpaceBetween, "space_around": layout.ContentSpaceAround,
	"space_evenly": layout.ContentSpaceEvenly,
}

func applyProps(s *layout.Style, p Props) {
	dims := []struct {
		d   layout.Dimension
		dst *layout.Dimension
	}{
		{p.Width, &s.Size[0]}, {p.Height, &s.Size[1]}, {p.MinWidth, &s.MinSize[0]}, {p.MinHeight, &s.MinSize[1]},
		{p.MaxWidth, &s.MaxSize[0]}, {p.MaxHeight, &s.MaxSize[1]}, {p.Basis, &s.Basis},
	}
	for _, d := range dims {
		if d.d.Kind != layout.DimAuto {
			*d.dst = d.d
		}
	}
	if p.Grow != nil {
		s.Grow = *p.Grow
	}
	if p.Shrink != nil {
		s.Shrink = *p.Shrink
	}
	if p.Padding != nil {
		s.Padding = *p.Padding
	}
	if p.Margin != nil {
		s.Margin = *p.Margin
	}
	if p.Gap != nil {
		s.Gap = *p.Gap
	}
	if a, ok := aligns[p.Align]; ok {
		s.AlignItems = a
	}
	if a, ok := aligns[p.AlignSelf]; ok {
		s.AlignSelf = a
	}
	if j, ok := justifies[p.Justify]; ok {
		s.JustifyContent = j
	}
	if p.Columns != nil {
		s.Columns = p.Columns
	}
	if p.Rows != nil {
		s.Rows = p.Rows
	}
	s.Column = layout.Placement{Start: p.Column, Span: p.ColumnSpan}
	s.Row = layout.Placement{Start: p.Row, Span: p.RowSpan}
}

// measureText sizes text for layout: wrapped to the width there is, or
// on one line.
func measureText(f *text.Face, s string, nowrap bool) layout.MeasureFunc {
	return func(known [2]float32, avail [2]layout.AvailableSpace) [2]float32 {
		w := known[0]
		if w != w { // NaN: not decided
			switch {
			case nowrap:
				w, _ = f.Measure(s, 0)
			case avail[0].IsDefinite():
				w, _ = f.Measure(s, avail[0].Value())
			case avail[0].IsMinContent():
				w, _ = f.Measure(s, 1)
			default:
				w, _ = f.Measure(s, 0)
			}
			w = float32(math.Ceil(float64(w))) + 1 // rounding mustn't make it wrap
		}
		wrap := w
		if nowrap {
			wrap = 0
		}
		_, h := f.Measure(s, wrap)
		if known[1] == known[1] {
			h = known[1]
		}
		return [2]float32{w, h}
	}
}

// Paint draws what of the tree falls in dst.
func (t *Tree) Paint(dst *image.RGBA) {
	paint.Fill(dst, dst.Bounds(), t.Theme.BG)
	clip := dst.Bounds()
	var focused *box
	for _, b := range t.boxes {
		if !b.rect.Inset(-focusRing).Bounds().Overlaps(clip) {
			continue
		}
		t.paintBox(dst, b)
		if b.key == t.focus {
			focused = b
		}
	}
	if focused != nil {
		r := float32(8)
		if focused.n.Props.Radius != nil {
			r = *focused.n.Props.Radius
		}
		paint.Box{Radius: r + 3, Border: t.Theme.Focus, BorderW: 2}.Draw(dst, focused.rect.Inset(-focusRing))
	}
}

func or[T any](p *T, def T) T {
	if p != nil {
		return *p
	}
	return def
}

func (t *Tree) paintBox(dst *image.RGBA, b *box) {
	n, p, th := b.n, b.n.Props, t.Theme
	pad := b.ln.Style.Padding
	in := paint.Rect{X0: b.rect.X0 + pad.Left, Y0: b.rect.Y0 + pad.Top, X1: b.rect.X1 - pad.Right, Y1: b.rect.Y1 - pad.Bottom}
	hover, press := b.key == t.hover, b.key == t.press
	switch n.Type {
	case "card":
		fill := or(p.BG, th.Panel)
		if b.clickable && hover {
			fill = th.ButtonHover
		}
		paint.Box{Radius: or(p.Radius, 12), Fill: fill, Border: or(p.Border, th.Line), BorderW: or(p.BorderWidth, 1)}.Draw(dst, b.rect)
	case "button":
		fill, fg := or(p.BG, th.Button), or(p.Color, th.FG)
		if p.Primary {
			fill, fg = or(p.BG, th.Accent), or(p.Color, th.BG)
		}
		switch {
		case press:
			fill = mix(fill, color.RGBA{A: 255}, 0.2)
		case hover:
			fill = mix(fill, color.RGBA{255, 255, 255, 255}, 0.1)
		}
		paint.Box{Radius: or(p.Radius, 8), Fill: fill, Border: or(p.Border, th.Line), BorderW: or(p.BorderWidth, 1)}.Draw(dst, b.rect)
		tw := b.face.Advance(n.Text)
		mid := (in.Y0 + in.Y1) / 2
		b.face.Draw(dst, (in.X0+in.X1-tw)/2, mid+(b.face.Ascent-b.face.Descent)/2, n.Text, fg)
	case "label":
		fg := th.FG
		switch p.Style {
		case "dim":
			fg = th.Dim
		case "accent":
			fg = th.Accent
		case "warning":
			fg = th.Warning
		}
		fg = or(p.Color, fg)
		t.paintPlain(dst, b)
		if p.NoWrap {
			b.face.Draw(clipTo(dst, b.rect), in.X0, in.Y0+b.face.Ascent, n.Text, fg)
		} else {
			b.face.DrawBox(dst, in.X0, in.Y0, in.X1, b.rect.Y1, n.Text, fg)
		}
	default:
		t.paintPlain(dst, b)
	}
}

// paintPlain draws a container's background and border, if it has any.
func (t *Tree) paintPlain(dst *image.RGBA, b *box) {
	p := b.n.Props
	if p.BG == nil && p.Border == nil {
		return
	}
	bw := or(p.BorderWidth, 0)
	if p.Border != nil && p.BorderWidth == nil {
		bw = 1
	}
	paint.Box{Radius: or(p.Radius, 0), Fill: or(p.BG, color.RGBA{}), Border: or(p.Border, color.RGBA{}), BorderW: bw}.Draw(dst, b.rect)
}

func clipTo(dst *image.RGBA, r paint.Rect) *image.RGBA {
	return dst.SubImage(r.Bounds().Intersect(dst.Bounds())).(*image.RGBA)
}

func mix(a, b color.RGBA, t float32) color.RGBA {
	l := func(x, y uint8) uint8 { return uint8(float32(x) + (float32(y)-float32(x))*t + 0.5) }
	return color.RGBA{l(a.R, b.R), l(a.G, b.G), l(a.B, b.B), a.A}
}

// restate gives the rectangles of the boxes with keys ks, after a change
// of hover, press or focus, and updates their signatures.
func (t *Tree) restate(ks ...string) []image.Rectangle {
	var rs []image.Rectangle
	for _, k := range ks {
		if b := t.byKey[k]; b != nil {
			b.sig = t.signature(b)
			rs = append(rs, b.rect.Inset(-focusRing).Bounds())
		}
	}
	return rs
}

// hit is the topmost clickable box at p.
func (t *Tree) hit(p image.Point) *box {
	for i := len(t.boxes) - 1; i >= 0; i-- {
		if b := t.boxes[i]; b.clickable && b.rect.Contains(p) {
			return b
		}
	}
	return nil
}

// Pointer handles a mouse event at p (in pixels). It gives what to paint
// again, and the handler to call, if the event was a click.
func (t *Tree) Pointer(kind input.MouseKind, button input.Button, p image.Point) (dirty []image.Rectangle, click func()) {
	b := t.hit(p)
	key := ""
	if b != nil {
		key = b.key
	}
	if key != t.hover {
		dirty = t.restate(t.hover, key)
		t.hover = key
	}
	switch {
	case kind == input.MouseDown && button == input.ButtonLeft:
		if b != nil {
			dirty = append(dirty, t.restate(t.press, t.focus, key)...)
			t.press, t.focus = key, key
			dirty = append(dirty, t.restate(key)...)
		}
	case kind == input.MouseUp:
		if t.press != "" {
			pressed := t.press
			t.press = ""
			dirty = append(dirty, t.restate(pressed)...)
			if pressed == key && b != nil {
				click = b.n.OnClick
			}
		}
	}
	return dirty, click
}

// Key handles a key: Tab and Shift+Tab move focus, Enter and space
// click the focused node. handled says whether it was the tree's.
func (t *Tree) Key(k input.Key) (dirty []image.Rectangle, click func(), handled bool) {
	if k.Release {
		return nil, nil, false
	}
	switch {
	case k.Code == input.KeyTab || k.Code == input.KeyBackTab:
		var order []string
		at := -1
		for _, b := range t.boxes {
			if b.clickable {
				if b.key == t.focus {
					at = len(order)
				}
				order = append(order, b.key)
			}
		}
		if len(order) == 0 {
			return nil, nil, true
		}
		next := 0
		switch {
		case k.Code == input.KeyTab:
			next = (at + 1) % len(order)
		case at <= 0:
			next = len(order) - 1
		default:
			next = at - 1
		}
		old := t.focus
		t.focus = order[next]
		return t.restate(old, t.focus), nil, true
	case k.Code == input.KeyEnter || k.Code == input.KeyChar && k.Rune == ' ' && k.Mods == 0:
		if b := t.byKey[t.focus]; b != nil && b.n.OnClick != nil {
			return nil, b.n.OnClick, true
		}
	}
	return nil, nil, false
}

// Focused is the id of the focused node, if it has one.
func (t *Tree) Focused() string {
	if b := t.byKey[t.focus]; b != nil {
		return b.n.ID
	}
	return ""
}

// Find is the node with id, from the tree last Set.
func (t *Tree) Find(id string) *Node {
	if b := t.byKey["#"+id]; b != nil {
		return b.n
	}
	return nil
}

// Rect is where the node with id was laid out.
func (t *Tree) Rect(id string) (paint.Rect, bool) {
	if b := t.byKey["#"+id]; b != nil {
		return b.rect, true
	}
	return paint.Rect{}, false
}
