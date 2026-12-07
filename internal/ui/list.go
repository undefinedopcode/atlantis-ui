package ui

// Lists and tables.
//
// A list is a scroll container whose children are items, one of which
// may be selected: a click, Up/Down, PageUp/PageDown or Home/End (while
// the list has focus) selects, Enter or a double click activates.
// Selected is controlled like an input's Value: the app's value is
// applied when it changes it, and the list keeps its own otherwise.
//
// A table is a header row over a list of grid rows, all with the same
// column tracks (Props.Columns; equal ones by default).

import (
	"image"
	"time"

	"github.com/undefinedopcode/atlantis-graphics/internal/input"
	"github.com/undefinedopcode/atlantis-graphics/internal/layout"
	"github.com/undefinedopcode/atlantis-graphics/internal/paint"
)

// doubleClick is how close two clicks on an item must be to activate it.
const doubleClick = 400 * time.Millisecond

type listState struct {
	sel       int  // -1: none
	value     *int // the Selected last applied
	lastClick time.Time
	lastItem  int
}

// listBox sets b up as a list; its items are marked once built.
func (t *Tree) listBox(b *box, n *Node, s *layout.Style) {
	st := t.lists[b.key]
	if st == nil {
		st = &listState{sel: -1, lastItem: -1}
		t.lists[b.key] = st
	}
	if v := n.Props.Selected; v != nil && (st.value == nil || *st.value != *v) {
		st.sel = *v
	}
	st.value = n.Props.Selected
	b.list, b.focusable = st, true
	b.scroll = t.scrollFor(b.key)
	s.Direction = layout.Column
	s.Overflow = [2]layout.Overflow{layout.Hidden, layout.Scroll}
	s.ScrolledMinContent = true
	s.ScrollbarWidth = scrollbarW
	s.Grow = 1
}

func (t *Tree) scrollFor(key string) *scrollState {
	st := t.scrolls[key]
	if st == nil {
		st = &scrollState{}
		t.scrolls[key] = st
	}
	return st
}

// tableNodes is what a table is made of: a header grid and a list of
// grid rows.
func tableNodes(n *Node) []*Node {
	cols := 0
	for _, r := range append([][]string{n.Header}, n.Rows...) {
		cols = max(cols, len(r))
	}
	tracks := n.Props.Columns
	if len(tracks) == 0 {
		for range cols {
			tracks = append(tracks, layout.Track{Kind: layout.TrackFr, Value: 1})
		}
	}
	gap := &[2]float32{12, 0}
	pad := &layout.Edges{Left: 10, Right: 10 + scrollbarW, Top: 6, Bottom: 6}
	row := func(cells []string, style string) *Node {
		g := &Node{Type: "grid", Props: Props{Columns: tracks, Gap: gap, Padding: pad}}
		for i := range cols {
			s := ""
			if i < len(cells) {
				s = cells[i]
			}
			g.Children = append(g.Children, &Node{Type: "label", Text: s, Props: Props{NoWrap: true, Style: style}})
		}
		return g
	}
	var out []*Node
	if len(n.Header) > 0 {
		h := row(n.Header, "bold")
		h.Props.BG = nil
		out = append(out, h)
	}
	list := &Node{Type: "list", Props: Props{Selected: n.Props.Selected, Grow: n.Props.Grow},
		OnSelect: n.OnSelect, OnActivate: n.OnActivate}
	if n.ID != "" {
		list.ID = n.ID + ".rows"
	}
	for _, r := range n.Rows {
		g := row(r, "")
		g.Props.Padding = &layout.Edges{Left: 10, Right: 10, Top: 6, Bottom: 6}
		list.Children = append(list.Children, g)
	}
	out = append(out, list)
	return out
}

// markItems records a list's items, after they're built.
func (t *Tree) markItems(b *box, first int) {
	for _, c := range t.boxes[first:] {
		if c.parent == b {
			c.item, c.owner = len(b.items), b
			b.items = append(b.items, c)
		}
	}
	b.list.sel = min(b.list.sel, len(b.items)-1)
}

// selected reports whether item box b is its list's selection.
func (b *box) selected() bool {
	return b.owner != nil && b.owner.list.sel == b.item
}

// paintItem draws an item's highlight, under the item.
func (t *Tree) paintItem(dst *image.RGBA, b *box) {
	if !b.selected() {
		return
	}
	c := mix(t.Theme.Panel, t.Theme.Dim, 0.35)
	if t.focus == b.owner.key {
		c = mix(t.Theme.Panel, t.Theme.Accent, 0.35)
	}
	paint.Box{Radius: 6, Fill: c}.Draw(dst, b.rect)
}

// selectItem makes item i of list b the selection, scrolled into view,
// and gives on_select.
func (t *Tree) selectItem(b *box, i int) (dirty []image.Rectangle, call func()) {
	st := b.list
	if len(b.items) == 0 {
		return nil, nil
	}
	i = min(max(i, 0), len(b.items)-1)
	if i == st.sel {
		return nil, nil
	}
	old := st.sel
	st.sel = i
	if old >= 0 && old < len(b.items) {
		dirty = t.restate(b.items[old].key)
	}
	dirty = append(dirty, t.restate(b.items[i].key)...)
	dirty = append(dirty, t.reveal(b.items[i])...)
	if f := b.n.OnSelect; f != nil {
		return dirty, func() { f(i) }
	}
	return dirty, nil
}

// listKey is the focused list's keys.
func (t *Tree) listKey(b *box, k input.Key) (dirty []image.Rectangle, call func(), handled bool) {
	st := b.list
	page := func(dir int) int { // the item a page away
		if st.sel < 0 {
			return 0
		}
		h := (b.scroll.view.Y1 - b.scroll.view.Y0) * 0.9
		from := b.items[st.sel].rect
		i := st.sel
		for i+dir >= 0 && i+dir < len(b.items) {
			r := b.items[i+dir].rect
			if dir > 0 && r.Y1-from.Y0 > h || dir < 0 && from.Y1-r.Y0 > h {
				break
			}
			i += dir
		}
		if i == st.sel {
			i += dir
		}
		return i
	}
	switch k.Code {
	case input.KeyUp:
		if st.sel < 0 {
			dirty, call = t.selectItem(b, len(b.items)-1)
		} else {
			dirty, call = t.selectItem(b, st.sel-1)
		}
	case input.KeyDown:
		dirty, call = t.selectItem(b, st.sel+1)
	case input.KeyHome:
		dirty, call = t.selectItem(b, 0)
	case input.KeyEnd:
		dirty, call = t.selectItem(b, len(b.items)-1)
	case input.KeyPageUp:
		dirty, call = t.selectItem(b, page(-1))
	case input.KeyPageDown:
		dirty, call = t.selectItem(b, page(1))
	case input.KeyEnter:
		if f, i := b.n.OnActivate, st.sel; f != nil && i >= 0 {
			return nil, func() { f(i) }, true
		}
	default:
		return nil, nil, false
	}
	return dirty, call, true
}

// listPress is a press on list b at p: it selects the item there, and a
// second press on it soon after activates it.
func (t *Tree) listPress(b *box, p image.Point) ([]image.Rectangle, func()) {
	for _, it := range b.items {
		if !it.rect.Contains(p) || !it.clip.Contains(p) {
			continue
		}
		st := b.list
		now := time.Now()
		double := st.lastItem == it.item && now.Sub(st.lastClick) < doubleClick
		st.lastItem, st.lastClick = it.item, now
		dirty, sel := t.selectItem(b, it.item)
		if double {
			st.lastItem = -1
			if f, i := b.n.OnActivate, it.item; f != nil {
				return dirty, func() { f(i) }
			}
		}
		return dirty, sel
	}
	return nil, nil
}

// Selected is list or table id's selection (-1: none).
func (t *Tree) Selected(id string) int {
	for _, k := range []string{"#" + id, "#" + id + ".rows"} {
		if b := t.byKey[k]; b != nil && b.list != nil {
			return b.list.sel
		}
	}
	return -1
}
