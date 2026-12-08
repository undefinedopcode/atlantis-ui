package ui

// Drag and drop.
//
// A node with Drag can be picked up: pressed and moved a few pixels, it
// follows the pointer as a chip of its label, and the source dims. A
// node with OnDrop takes what's dropped on it, of the kinds it Accepts
// (none listed: any), and is told where among its children the pointer
// was: an insertion line shows it there. A container with OnReorder
// makes its children draggable among themselves. Esc puts it back.
//
// None of it lays out again while dragging: the chip, the target's ring
// and the line are painted over the tree, so a drag costs only their
// repaint.

import (
	"image"
	"image/color"
	"math"

	"github.com/undefinedopcode/atlantis-ui/internal/input"
	"github.com/undefinedopcode/atlantis-ui/internal/paint"
)

// DragSpec makes a node draggable.
type DragSpec struct {
	// Kind is what it is, for targets' Accepts ("": any target takes it).
	Kind string
	// Label is the chip's text ("": the node's text, or its first
	// label's).
	Label string
	// Data is given to the target's OnDrop, as it is.
	Data any
}

// DropFunc is given what was dropped, its kind, and where among the
// target's children: the index it goes before (0..len).
type DropFunc func(data any, kind string, index int)

// dragThreshold is how far the pointer moves before a press is a drag.
const dragThreshold = 5

type dndState struct {
	src    string // the source's key
	spec   DragSpec
	start  image.Point
	active bool
	at     image.Point
	target string // the target's key, if over one
	index  int
	label  string
	// What the last paint drew over the tree, to repaint when it moves.
	drawn []image.Rectangle
}

// dragSource is the draggable node at p: one with Drag, or a child of a
// container with OnReorder.
func (t *Tree) dragSource(p image.Point) (*box, DragSpec, bool) {
	for i := len(t.boxes) - 1; i >= t.layerFrom(); i-- {
		b := t.boxes[i]
		if !b.rect.Contains(p) || !b.clip.Contains(p) {
			continue
		}
		if b.n.Drag != nil {
			return b, *b.n.Drag, true
		}
		if pb := b.parent; pb != nil && pb.n.OnReorder != nil {
			return b, DragSpec{Kind: "\x00reorder:" + pb.key, Data: t.childIndex(pb, b)}, true
		}
	}
	return nil, DragSpec{}, false
}

// layoutChildren are a box's children, laid out, in order.
func (t *Tree) layoutChildren(pb *box) []*box {
	var out []*box
	for _, b := range t.boxes {
		if b.parent == pb && b.n.Type != "scrollbar" {
			out = append(out, b)
		}
	}
	return out
}

func (t *Tree) childIndex(pb, c *box) int {
	for i, b := range t.layoutChildren(pb) {
		if b == c {
			return i
		}
	}
	return -1
}

// dropTarget is the innermost node at p that takes kind.
func (t *Tree) dropTarget(p image.Point, kind string) *box {
	for i := len(t.boxes) - 1; i >= t.layerFrom(); i-- {
		b := t.boxes[i]
		if !b.rect.Contains(p) || !b.clip.Contains(p) {
			continue
		}
		if b.n.OnReorder != nil && kind == "\x00reorder:"+b.key {
			return b
		}
		if b.n.OnDrop != nil && accepts(b.n.Accepts, kind) {
			return b
		}
	}
	return nil
}

func accepts(list []string, kind string) bool {
	if len(kind) > 0 && kind[0] == 0 { // a reorder: only its own container
		return false
	}
	if len(list) == 0 {
		return true
	}
	for _, k := range list {
		if k == kind {
			return true
		}
	}
	return false
}

// horizontal is whether a box lays its children out in a row.
func horizontal(b *box) bool {
	return b.n.Type == "row" || b.n.Type == "menubar" || b.n.Type == "tabs"
}

// dropIndex is where among target's children p falls: before the first
// whose middle it's before.
func (t *Tree) dropIndex(target *box, p image.Point) int {
	kids := t.layoutChildren(target)
	for i, c := range kids {
		if horizontal(target) {
			if float32(p.X) < (c.rect.X0+c.rect.X1)/2 {
				return i
			}
		} else if float32(p.Y) < (c.rect.Y0+c.rect.Y1)/2 {
			return i
		}
	}
	return len(kids)
}

// dragLabel is what a node's chip says: its Label, or the longest text
// in it (a row's name over its icons).
func dragLabel(b *box, spec DragSpec) string {
	if spec.Label != "" {
		return spec.Label
	}
	best := ""
	var walk func(n *Node)
	walk = func(n *Node) {
		if len([]rune(n.Text)) > len([]rune(best)) {
			best = n.Text
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(b.n)
	if best == "" {
		return "…"
	}
	return best
}

// dndPress notes a press that may become a drag.
func (t *Tree) dndPress(p image.Point) {
	t.dnd = nil
	if hb := t.hit(p); hb != nil && (hb.input != nil || hb.n.Type == "slider" || hb.logLines != nil || hb.codeLines != nil) {
		return // the press selects or slides
	}
	if t.inMenu(p) || t.inPopup(p) {
		return
	}
	if b, spec, ok := t.dragSource(p); ok {
		t.dnd = &dndState{src: b.key, spec: spec, start: p, label: dragLabel(b, spec)}
	}
}

// dndMove follows the pointer; it reports whether a drag has it.
func (t *Tree) dndMove(p image.Point) ([]image.Rectangle, bool) {
	d := t.dnd
	if d == nil {
		return nil, false
	}
	if !d.active {
		if math.Hypot(float64(p.X-d.start.X), float64(p.Y-d.start.Y)) < dragThreshold {
			return nil, false
		}
		d.active = true
		dirty := t.restate(t.press)
		t.press = "" // no click when it's let go
		t.hideTip()
		if sb := t.byKey[d.src]; sb != nil {
			dirty = append(dirty, sb.visible())
		}
		d.at = p
		return append(dirty, t.dndUpdate(p)...), true
	}
	return t.dndUpdate(p), true
}

func (t *Tree) dndUpdate(p image.Point) []image.Rectangle {
	d := t.dnd
	d.at = p
	d.target, d.index = "", 0
	if tb := t.dropTarget(p, d.spec.Kind); tb != nil {
		d.target, d.index = tb.key, t.dropIndex(tb, p)
	}
	dirty := d.drawn
	d.drawn = t.dndRects()
	return append(dirty, d.drawn...)
}

// dndRelease drops on the target, if over one.
func (t *Tree) dndRelease() (dirty []image.Rectangle, call func(), was bool) {
	d := t.dnd
	t.dnd = nil
	if d == nil || !d.active {
		return nil, nil, false
	}
	dirty = append(d.drawn, t.dndSourceRect(d)...)
	tb := t.byKey[d.target]
	if tb == nil {
		return dirty, nil, true
	}
	if tb.n.OnReorder != nil && d.spec.Kind == "\x00reorder:"+tb.key {
		from, to := d.spec.Data.(int), d.index
		if to > from {
			to--
		}
		if from != to && from >= 0 {
			f := tb.n.OnReorder
			return dirty, func() { f(from, to) }, true
		}
		return dirty, nil, true
	}
	f, spec, at := tb.n.OnDrop, d.spec, d.index
	return dirty, func() { f(spec.Data, spec.Kind, at) }, true
}

// CancelDrag puts a drag back (Esc).
func (t *Tree) CancelDrag() ([]image.Rectangle, bool) {
	d := t.dnd
	if d == nil || !d.active {
		return nil, false
	}
	t.dnd = nil
	return append(d.drawn, t.dndSourceRect(d)...), true
}

func (t *Tree) dndSourceRect(d *dndState) []image.Rectangle {
	if sb := t.byKey[d.src]; sb != nil {
		return []image.Rectangle{sb.visible()}
	}
	return nil
}

// Dragging is whether something is being dragged.
func (t *Tree) Dragging() bool { return t.dnd != nil && t.dnd.active }

// The overlay: where it draws, and drawing it.

func (t *Tree) chipRect(d *dndState) paint.Rect {
	f := t.Regular.Face(t.FontSize() * 0.95)
	w := min(f.Advance(d.label), 280) + 20
	h := f.LineHeight + 10
	x, y := float32(d.at.X)+12, float32(d.at.Y)+10
	if x+w > t.w {
		x = float32(d.at.X) - 12 - w
	}
	if y+h > t.h {
		y = float32(d.at.Y) - 10 - h
	}
	return paint.Rect{X0: x, Y0: y, X1: x + w, Y1: y + h}
}

// lineRect is where the insertion line goes in target, before child i.
func (t *Tree) lineRect(tb *box, i int) (paint.Rect, bool) {
	kids := t.layoutChildren(tb)
	if len(kids) == 0 {
		return paint.Rect{}, false
	}
	if horizontal(tb) {
		var x float32
		switch {
		case i < len(kids) && i > 0:
			x = (kids[i-1].rect.X1 + kids[i].rect.X0) / 2
		case i < len(kids):
			x = kids[i].rect.X0 - 2
		default:
			x = kids[len(kids)-1].rect.X1 + 2
		}
		y0, y1 := kids[0].rect.Y0, kids[0].rect.Y1
		return paint.Rect{X0: x - 1.5, Y0: y0, X1: x + 1.5, Y1: y1}, true
	}
	var y float32
	switch {
	case i < len(kids) && i > 0:
		y = (kids[i-1].rect.Y1 + kids[i].rect.Y0) / 2
	case i < len(kids):
		y = kids[i].rect.Y0 - 2
	default:
		y = kids[len(kids)-1].rect.Y1 + 2
	}
	x0, x1 := kids[0].rect.X0, kids[0].rect.X1
	for _, k := range kids {
		x0, x1 = min(x0, k.rect.X0), max(x1, k.rect.X1)
	}
	return paint.Rect{X0: x0, Y0: y - 1.5, X1: x1, Y1: y + 1.5}, true
}

func grow(r paint.Rect, by float32) image.Rectangle {
	return paint.Rect{X0: r.X0 - by, Y0: r.Y0 - by, X1: r.X1 + by, Y1: r.Y1 + by}.Bounds()
}

// dndRects are what the overlay covers now.
func (t *Tree) dndRects() []image.Rectangle {
	d := t.dnd
	if d == nil || !d.active {
		return nil
	}
	out := []image.Rectangle{grow(t.chipRect(d), 4)}
	if tb := t.byKey[d.target]; tb != nil {
		out = append(out, grow(intersect(tb.rect, tb.clip), 3))
		if r, ok := t.lineRect(tb, d.index); ok {
			out = append(out, grow(r, 4))
		}
	}
	return out
}

// paintDnd draws the overlay: the source dimmed, the target's ring, the
// insertion line and the chip.
func (t *Tree) paintDnd(dst *image.RGBA) {
	d := t.dnd
	if d == nil || !d.active {
		return
	}
	th := t.Theme
	if sb := t.byKey[d.src]; sb != nil {
		r := intersect(sb.rect, sb.clip)
		paint.FillRect(dst, r, color.RGBA{th.BG.R, th.BG.G, th.BG.B, 150})
	}
	if tb := t.byKey[d.target]; tb != nil {
		reorder := tb.n.OnReorder != nil && d.spec.Kind == "\x00reorder:"+tb.key
		if !reorder {
			r := intersect(tb.rect, tb.clip)
			paint.Box{Radius: 8, Border: th.Accent, BorderW: 2}.Draw(dst, r)
		}
		if r, ok := t.lineRect(tb, d.index); ok {
			paint.Box{Radius: 1.5, Fill: th.Accent}.Draw(dst, intersect(r, tb.clip))
		}
	}
	r := t.chipRect(d)
	paint.Box{Radius: 7, Fill: mix(th.Panel, th.Accent, 0.25), Border: th.Accent, BorderW: 1}.Draw(dst, r)
	f := t.Regular.Face(t.FontSize() * 0.95)
	s := fitText(f, d.label, r.X1-r.X0-20)
	f.Draw(clipTo(dst, r), r.X0+10, r.Y0+5+f.Ascent, s, th.FG)
}

// dndKey: Esc puts a drag back.
func (t *Tree) dndKey(k input.Key) ([]image.Rectangle, bool) {
	if k.Code != input.KeyEsc {
		return nil, false
	}
	return t.CancelDrag()
}

// FilesAt is the OnFiles of the innermost node under the pointer that
// has one.
func (t *Tree) FilesAt() func([]string) {
	p := t.pointer
	for i := len(t.boxes) - 1; i >= t.layerFrom(); i-- {
		b := t.boxes[i]
		if b.n.OnFiles != nil && b.rect.Contains(p) && b.clip.Contains(p) {
			return b.n.OnFiles
		}
	}
	return nil
}
