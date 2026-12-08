package ui

import (
	"image"
	"image/color"
	"strconv"
	"strings"

	"github.com/undefinedopcode/atlantis-graphics/internal/input"
	"github.com/undefinedopcode/atlantis-graphics/internal/layout"
	"github.com/undefinedopcode/atlantis-graphics/internal/paint"
)

// Split panes and dialogs.
//
// A split holds two children with a divider between that the pointer
// drags; where it was left is kept by the split's key. A dialog, wherever
// it is in the tree, shows over everything, centred over a dimmed
// screen, and while it does only it takes the pointer, keys and focus;
// Esc or a press on the dimmed screen gives its OnClose.

const dividerW = 7 // the divider's width, grabbed

// splitState is where a split's divider was left: its first child's
// share.
type splitState struct {
	ratio float32
	set   bool // by a drag: it wins over the node's
}

type splitDrag struct {
	key string
}

func (t *Tree) buildSplit(b *box, n *Node, s *layout.Style, children []*Node) []*Node {
	if t.splits == nil {
		t.splits = map[string]*splitState{}
	}
	st := t.splits[b.key]
	if st == nil {
		st = &splitState{ratio: 0.5}
		t.splits[b.key] = st
	}
	if !st.set && n.Props.Ratio != nil {
		st.ratio = *n.Props.Ratio
	}
	st.ratio = min(max(st.ratio, 0), 1)
	stacked := isStacked(n)
	s.Direction = layout.Row
	if stacked {
		s.Direction = layout.Column
	}
	s.Grow = 1
	if len(children) == 0 {
		return nil
	}
	zero, one := float32(0), float32(1)
	a := children[0]
	a.Props.Basis = layout.Percent(st.ratio)
	a.Props.Grow, a.Props.Shrink = &zero, &one
	out := []*Node{a}
	if len(children) > 1 {
		c := children[1]
		c.Props.Basis = layout.Length(0)
		c.Props.Grow, c.Props.Shrink = &one, &one
		div := &Node{Type: "divider", Props: Props{Direction: n.Props.Direction}}
		if stacked {
			a.Props.MinHeight, c.Props.MinHeight = layout.Length(0), layout.Length(0)
			div.Props.Height = layout.Length(dividerW)
		} else {
			a.Props.MinWidth, c.Props.MinWidth = layout.Length(0), layout.Length(0)
			div.Props.Width = layout.Length(dividerW)
		}
		out = append(out, div, c)
	}
	return out
}

func isStacked(n *Node) bool {
	return n.Props.Direction == "column" || n.Props.Direction == "vertical"
}

// dividerAt is the split whose divider is at p.
func (t *Tree) dividerAt(p image.Point) *box {
	from := t.layerFrom()
	for i := len(t.boxes) - 1; i >= from; i-- {
		b := t.boxes[i]
		if b.n.Type == "divider" && b.rect.Contains(p) && b.clip.Contains(p) {
			return b.parent
		}
	}
	return nil
}

// dragSplit moves split b's divider to p, keeping each side at least
// its min (the split's min, 60 by default).
func (t *Tree) dragSplit(b *box, p image.Point) []image.Rectangle {
	st := t.splits[b.key]
	if st == nil {
		return nil
	}
	pad := b.ln.Style.Padding
	at, lo, hi := float32(p.X), b.rect.X0+pad.Left, b.rect.X1-pad.Right
	if isStacked(b.n) {
		at, lo, hi = float32(p.Y), b.rect.Y0+pad.Top, b.rect.Y1-pad.Bottom
	}
	room := hi - lo - dividerW
	if room <= 0 {
		return nil
	}
	least := float32(60)
	if b.n.Props.MinSide != nil {
		least = *b.n.Props.MinSide
	}
	least = min(least, room/2)
	first := min(max(at-lo-dividerW/2, least), room-least)
	r := first / (hi - lo) // the share of the whole, as Basis is
	if r == st.ratio {
		return nil
	}
	st.ratio, st.set = r, true
	if f := b.n.OnResize; f != nil {
		f(r)
	}
	return t.Set(t.root)
}

func (t *Tree) paintDivider(dst *image.RGBA, b *box) {
	th := t.Theme
	c := th.Line
	grip := mix(th.Line, th.Dim, 0.5)
	if t.splitHover == b.parent.key || t.sdrag != nil && t.sdrag.key == b.parent.key {
		c, grip = th.Accent, th.Accent
	}
	r := b.rect
	if isStacked(b.parent.n) {
		y := (r.Y0+r.Y1)/2 - 0.5
		paint.Fill(dst, paint.Rect{X0: r.X0, Y0: y, X1: r.X1, Y1: y + 1}.Bounds(), c)
		if c == th.Accent {
			paint.Fill(dst, paint.Rect{X0: r.X0, Y0: y - 1, X1: r.X1, Y1: y + 2}.Bounds(), c)
		}
		// A grip in the middle.
		mx := (r.X0 + r.X1) / 2
		paint.Box{Radius: 2, Fill: grip}.Draw(dst, paint.Rect{X0: mx - 14, Y0: y - 1.5, X1: mx + 14, Y1: y + 2.5})
		return
	}
	x := (r.X0+r.X1)/2 - 0.5
	paint.Fill(dst, paint.Rect{X0: x, Y0: r.Y0, X1: x + 1, Y1: r.Y1}.Bounds(), c)
	if c == th.Accent {
		paint.Fill(dst, paint.Rect{X0: x - 1, Y0: r.Y0, X1: x + 2, Y1: r.Y1}.Bounds(), c)
	}
	my := (r.Y0 + r.Y1) / 2
	paint.Box{Radius: 2, Fill: grip}.Draw(dst, paint.Rect{X0: x - 1.5, Y0: my - 14, X1: x + 2.5, Y1: my + 14})
}

// splitHoverAt lights the divider under p.
func (t *Tree) splitHoverAt(p image.Point) []image.Rectangle {
	key := ""
	if sb := t.dividerAt(p); sb != nil {
		key = sb.key
	}
	if key == t.splitHover {
		return nil
	}
	var dirty []image.Rectangle
	for _, c := range t.boxes {
		if c.n.Type == "divider" && (c.parent.key == key || c.parent.key == t.splitHover) {
			dirty = append(dirty, t.restate(c.key)...)
		}
	}
	t.splitHover = key
	return dirty
}

// Dialogs.

// buildDialogs lays out the dialogs found in the tree, then the tree's
// own (Dialogs), each over a dimmed screen, the last on top.
func (t *Tree) buildDialogs() {
	t.dialogFrom = 0
	all := append(t.found, t.Dialogs...)
	t.found = nil
	t.inLayer = true
	defer func() { t.inLayer = false }()
	for i, d := range all {
		scrim := &Node{Type: "scrim", OnClick: d.OnClose, Props: Props{
			Width: layout.Length(t.w), Height: layout.Length(t.h), Align: "center", Justify: "center",
			Padding: &layout.Edges{Left: 20, Right: 20, Top: 20, Bottom: 20}}}
		scrim.Children = []*Node{d}
		if d.Props.Placement == "top" {
			scrim.Props.Justify = "start"
			scrim.Props.Padding.Top = t.h * 0.12
		}
		from := len(t.boxes)
		key := "dialog" + strconv.Itoa(i)
		if d.ID != "" {
			key = "dialog#" + d.ID
		}
		ln := t.build(scrim, nil, key)
		layout.Compute(ln, t.w, t.h)
		ln.Layout.X, ln.Layout.Y = 0, 0
		t.place()
		t.dialogFrom = from
	}
	if t.dialogFrom == 0 {
		return
	}
	// Focus goes into the top dialog: its first focusable, unless it's
	// there already.
	if fb := t.byKey[t.focus]; fb == nil || t.indexOf(fb) < t.dialogFrom {
		if t.focus != "" && t.byKey[t.focus] != nil {
			t.returnFocus = t.focus
		}
		t.focus = ""
		for _, b := range t.boxes[t.dialogFrom:] {
			if b.focusable && b.n.Type != "scrim" {
				t.focus = b.key
				break
			}
		}
	}
}

func (t *Tree) indexOf(b *box) int {
	for i, x := range t.boxes {
		if x == b {
			return i
		}
	}
	return -1
}

// layerFrom is where the boxes that take the pointer and keys start: the
// top dialog's, or all of them.
func (t *Tree) layerFrom() int {
	return t.dialogFrom
}

// topDialog is the top dialog's node, if one shows.
func (t *Tree) topDialog() *Node {
	if t.dialogFrom == 0 {
		return nil
	}
	return t.boxes[t.dialogFrom].n.Children[0]
}

// dialogKey: Esc closes the top dialog.
func (t *Tree) dialogKey(k input.Key) (func(), bool) {
	d := t.topDialog()
	if d == nil || k.Code != input.KeyEsc {
		return nil, false
	}
	return d.OnClose, true
}

func (t *Tree) dialogBox(b *box, n *Node, s *layout.Style, size float32) []*Node {
	s.Direction = layout.Column
	s.Padding = layout.Edges{Left: 22, Right: 22, Top: 18, Bottom: 20}
	s.Gap = [2]float32{12, 12}
	s.Size[0] = layout.Length(min(480, t.w-40))
	s.MaxSize[1] = layout.Length(t.h - 40)
	s.MaxSize[0] = layout.Length(t.w - 40)
	s.Shrink = 1
	children := n.Children
	if n.Text != "" {
		title := &Node{Type: "label", Text: n.Text, Props: Props{Style: "bold", Size: size * 1.2}}
		children = append([]*Node{title}, children...)
	}
	return children
}

func (t *Tree) paintLayers(dst *image.RGBA, b *box) bool {
	th := t.Theme
	switch b.n.Type {
	case "scrim":
		paint.Box{Fill: color.RGBA{0, 0, 0, 120}}.Draw(dst, b.rect)
	case "dialog":
		p := b.n.Props
		for i := float32(1); i <= 4; i++ { // a soft shadow
			paint.Box{Radius: 14 + i*2, Fill: color.RGBA{0, 0, 0, 22}}.Draw(dst, b.rect.Inset(-i*2))
		}
		paint.Box{Radius: or(p.Radius, 14), Fill: or(p.BG, th.Panel), Border: or(p.Border, th.Line), BorderW: 1}.Draw(dst, b.rect)
	case "divider":
		t.paintDivider(dst, b)
	default:
		return false
	}
	return true
}

// RevealID scrolls the node with id into view.
func (t *Tree) RevealID(id string) []image.Rectangle {
	if b := t.byKey["#"+id]; b != nil {
		return t.reveal(b)
	}
	return nil
}

// Typing is whether the focus is in a text input.
func (t *Tree) Typing() bool {
	b := t.byKey[t.focus]
	return b != nil && b.input != nil
}

// DialogOpen is whether a dialog shows.
func (t *Tree) DialogOpen() bool { return t.dialogFrom > 0 }

// Width is the tree's width in pixels.
func (t *Tree) Width() float32 { return t.w }

// HasText is whether a node showing text with s in it (a label's, a
// table cell's or code's) is in the tree.
func (t *Tree) HasText(s string) bool {
	for _, b := range t.boxes {
		if strings.Contains(b.n.Text, s) {
			return true
		}
		if c := b.n.Code; c != nil && strings.Contains(c.Text, s) {
			return true
		}
		for _, c := range b.n.Cells {
			if strings.Contains(c, s) {
				return true
			}
		}
	}
	return false
}
