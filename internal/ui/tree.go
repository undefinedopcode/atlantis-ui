package ui

import (
	"image"
	"image/color"

	"github.com/undefinedopcode/atlantis-graphics/internal/input"
	"github.com/undefinedopcode/atlantis-graphics/internal/layout"
	"github.com/undefinedopcode/atlantis-graphics/internal/paint"
)

// A tree is a list of the items showing: those at the top, and the
// children of each open one. It keeps which are open and which is
// selected by item id, so both hold as items come and go.

// TreeItem is an item in a tree.
type TreeItem struct {
	ID, Text string
	// Detail is shown at the row's end, dimmed; Icon before the text.
	Detail, Icon string
	Color        *color.RGBA
	Children     []*TreeItem
	// More marks an item with children not given yet: it opens, and
	// on_expand can fetch them.
	More bool
	// Open is applied when it changes (nil: the tree keeps its own).
	Open *bool
}

func (it *TreeItem) branch() bool { return len(it.Children) > 0 || it.More }

// TreeHandlers are a tree's callbacks, by item id.
type TreeHandlers struct {
	OnSelect, OnActivate func(id string)
	OnExpand             func(id string, open bool)
}

type treeState struct {
	open     map[string]bool
	applied  map[string]bool // each item's Open last applied
	sel      string
	selValue *string // the SelectedID last applied
	rows     []treeRow
}

type treeRow struct {
	item   *TreeItem
	depth  int
	parent int // the parent's row, or -1
}

// treeBox sets b up as a tree: a list of rows.
func (t *Tree) treeBox(b *box, n *Node, s *layout.Style) []*Node {
	st := t.trees[b.key]
	if st == nil {
		st = &treeState{open: map[string]bool{}, applied: map[string]bool{}}
		t.trees[b.key] = st
	}
	if v := n.Props.SelectedID; v != nil && (st.selValue == nil || *st.selValue != *v) {
		st.sel = *v
	}
	st.selValue = n.Props.SelectedID
	st.rows = st.rows[:0]
	var walk func(items []*TreeItem, depth, parent int)
	walk = func(items []*TreeItem, depth, parent int) {
		for _, it := range items {
			if it.Open != nil {
				if last, ok := st.applied[it.ID]; !ok || last != *it.Open {
					st.open[it.ID] = *it.Open
				}
				st.applied[it.ID] = *it.Open
			}
			st.rows = append(st.rows, treeRow{it, depth, parent})
			if st.open[it.ID] && it.branch() {
				walk(it.Children, depth+1, len(st.rows)-1)
			}
		}
	}
	walk(n.TreeItems, 0, -1)

	sel := -1
	for i, r := range st.rows {
		if r.item.ID == st.sel {
			sel = i
		}
	}
	// The list's selection is the selected id's row, wherever it is now.
	n.Props.Selected = &sel
	t.listBox(b, n, s)
	b.list.sel, b.list.value = sel, &sel
	b.tree = st

	h := n.Tree
	n.OnSelect = func(i int) {
		if i < 0 || i >= len(st.rows) {
			return
		}
		st.sel = st.rows[i].item.ID
		if h.OnSelect != nil {
			h.OnSelect(st.sel)
		}
	}
	n.OnActivate = func(i int) {
		if i < 0 || i >= len(st.rows) {
			return
		}
		it := st.rows[i].item
		if h.OnActivate != nil {
			h.OnActivate(it.ID)
		} else if it.branch() {
			t.toggle(n, st, it.ID)()
		}
	}
	rows := make([]*Node, len(st.rows))
	for i := range st.rows {
		rows[i] = &Node{Type: "treerow", Props: Props{Size: n.Props.Size, Padding: &layout.Edges{Top: 4, Bottom: 4}}}
	}
	return rows
}

// toggle opens or closes item id, and tells the app.
func (t *Tree) toggle(n *Node, st *treeState, id string) func() {
	return func() {
		open := !st.open[id]
		st.open[id] = open
		if !open && st.within(st.sel, id) { // a selection inside moves to it
			st.sel = id
			if f := n.Tree.OnSelect; f != nil {
				f(id)
			}
		}
		if f := n.Tree.OnExpand; f != nil {
			f(id, open) // renders again
			return
		}
		t.refresh()
	}
}

// treeRowBox sets a row up: one line, its item's.
func (t *Tree) treeRowBox(b *box, n *Node, size float32) {
	b.face = t.face(n, size)
	h := b.face.LineHeight
	b.ln.Measure = func(known [2]float32, _ [2]layout.AvailableSpace) [2]float32 {
		w := known[0]
		if w != w {
			w = 0
		}
		return [2]float32{w, h}
	}
}

// row is the tree row a row box shows.
func (b *box) row() (treeRow, *treeState, bool) {
	if b.owner == nil || b.owner.tree == nil || b.item >= len(b.owner.tree.rows) {
		return treeRow{}, nil, false
	}
	return b.owner.tree.rows[b.item], b.owner.tree, true
}

// treeIndent is how far each level is indented.
func treeIndent(f float32) float32 { return f * 1.25 }

// arrowAt is the place of a row's open/close arrow.
func (t *Tree) arrowAt(b *box, r treeRow) paint.Rect {
	ind := treeIndent(b.face.Size())
	x := b.rect.X0 + 6 + float32(r.depth)*ind
	return paint.Rect{X0: x, Y0: b.rect.Y0, X1: x + ind, Y1: b.rect.Y1}
}

func (t *Tree) paintTreeRow(dst *image.RGBA, b *box, in paint.Rect) {
	r, st, ok := b.row()
	if !ok {
		return
	}
	th, f := t.Theme, b.face
	it := r.item
	a := t.arrowAt(b, r)
	if it.branch() {
		cx, cy := (a.X0+a.X1)/2-2, (in.Y0+in.Y1)/2
		s := f.Size() * 0.22
		pts := []paint.Point{{X: cx - s/2, Y: cy - s}, {X: cx + s/2, Y: cy}, {X: cx - s/2, Y: cy + s}}
		if st.open[it.ID] {
			pts = []paint.Point{{X: cx - s, Y: cy - s/2}, {X: cx, Y: cy + s/2}, {X: cx + s, Y: cy - s/2}}
		}
		paint.Polyline(dst, pts, 1.6, th.Dim)
	}
	x := a.X1
	end := b.rect.X1 - 8
	if it.Detail != "" {
		d := fitText(f, it.Detail, (end-x)/2)
		w := f.Advance(d)
		f.Draw(dst, end-w, in.Y0+f.Ascent, d, th.Dim)
		end -= w + f.Size()
	}
	if it.Icon != "" {
		f.Draw(dst, x, in.Y0+f.Ascent, it.Icon, or(it.Color, th.Dim))
		x += f.Advance(it.Icon) + f.Size()*0.4
	}
	text := fitText(f, it.Text, end-x)
	f.Draw(dst, x, in.Y0+f.Ascent, text, or(it.Color, th.FG))
}

// treePress handles a press on a tree's row arrow: it opens or closes.
func (t *Tree) treePress(b *box, p image.Point) func() {
	for _, row := range b.items {
		if !row.rect.Contains(p) || !row.clip.Contains(p) {
			continue
		}
		r, st, ok := row.row()
		if ok && r.item.branch() && t.arrowAt(row, r).Contains(p) {
			return t.toggle(b.n, st, r.item.ID)
		}
	}
	return nil
}

// treeKey: Right opens the selected item, or goes to its first child;
// Left closes it, or goes to its parent.
func (t *Tree) treeKey(b *box, k input.Key) (dirty []image.Rectangle, call func(), handled bool) {
	st := b.tree
	if k.Code != input.KeyLeft && k.Code != input.KeyRight {
		return nil, nil, false
	}
	i := b.list.sel
	if i < 0 || i >= len(st.rows) {
		return nil, nil, true
	}
	r := st.rows[i]
	open := st.open[r.item.ID] && r.item.branch()
	switch {
	case k.Code == input.KeyRight && r.item.branch() && !open:
		return nil, t.toggle(b.n, st, r.item.ID), true
	case k.Code == input.KeyRight && open && i+1 < len(st.rows) && st.rows[i+1].parent == i:
		dirty, call = t.selectItem(b, i+1)
	case k.Code == input.KeyLeft && open:
		return nil, t.toggle(b.n, st, r.item.ID), true
	case k.Code == input.KeyLeft && r.parent >= 0:
		dirty, call = t.selectItem(b, r.parent)
	}
	return dirty, call, true
}

// within is whether item id is shown under item anc.
func (st *treeState) within(id, anc string) bool {
	for _, r := range st.rows {
		if r.item.ID != id {
			continue
		}
		for p := r.parent; p >= 0; p = st.rows[p].parent {
			if st.rows[p].item.ID == anc {
				return true
			}
		}
	}
	return false
}
