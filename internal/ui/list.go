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
// column tracks (Props.Columns; equal ones by default). Aligns place each
// column's text; with OnSort, a click on a header gives its column, and
// Sort and Descending mark the header the rows are sorted by.

import (
	"image"
	"math"
	"strconv"
	"time"

	"github.com/undefinedopcode/atlantis-graphics/internal/text"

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
// grid rows. Rows are drawn in the header's columns, so a column sized
// by its content (auto, min-content, max-content) has its header cell
// as wide as its widest cell, measured in face (up to 5000 rows).
func tableNodes(n *Node, face *text.Face, hidden uint64) []*Node {
	if hidden != 0 {
		n = withoutColumns(n, hidden)
	}
	cols := 0
	for _, r := range append([][]string{n.Header}, n.Rows...) {
		cols = max(cols, len(r))
	}
	tracks := append([]layout.Track(nil), n.Props.Columns...)
	if len(tracks) == 0 {
		for range cols {
			tracks = append(tracks, layout.Track{Kind: layout.TrackFr, Value: 1})
		}
	}
	// Each row is its own grid: an fr column's least is 0 (minmax(0, fr)),
	// not its widest text, so every row's columns line up, and a long
	// cell is cut short.
	for i, tr := range tracks {
		if tr.Kind == layout.TrackFr && !tr.HasMax {
			tracks[i] = layout.Track{Kind: layout.TrackLength, HasMax: true, MaxKind: layout.TrackFr, MaxValue: tr.Value}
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
			align := ""
			if i < len(n.Props.Aligns) {
				align = n.Props.Aligns[i]
			}
			g.Children = append(g.Children, &Node{Type: "label", Text: s, Props: Props{NoWrap: true, Style: style, TextAlign: align}})
		}
		return g
	}
	var out []*Node
	// The header, which also gives the rows their columns; without one,
	// a grid of no height does.
	h := row(n.Header, "bold")
	if len(n.Header) == 0 {
		h.Props.Height, h.Props.Padding = layout.Length(0), &layout.Edges{Left: pad.Left, Right: pad.Right}
		for _, c := range h.Children {
			c.Props.Height = layout.Length(0)
		}
	}
	for i, c := range h.Children {
		if i >= len(tracks) {
			break
		}
		switch tracks[i].Kind {
		case layout.TrackAuto, layout.TrackMinContent, layout.TrackMaxContent:
			w := float32(0)
			for j, r := range n.Rows {
				if j == 5000 {
					break
				}
				if i < len(r) {
					w = max(w, face.Advance(r[i]))
				}
			}
			c.Props.MinWidth = layout.Length(float32(math.Ceil(float64(w))))
		}
	}
	for i, c := range h.Children {
		if len(n.Header) == 0 {
			break
		}
		if s := n.Props.Sort; s != nil && *s == i {
			arrow := "▲"
			if n.Props.Descending {
				arrow = "▼"
			}
			if c.Props.TextAlign == "end" {
				c.Text = arrow + " " + c.Text
			} else {
				c.Text += " " + arrow
			}
		}
		if f := n.OnSort; f != nil {
			c.OnClick = func() { f(i) }
			if n.ID != "" {
				c.ID = n.ID + ".sort" + strconv.Itoa(i)
			}
		}
	}
	out = append(out, h)
	list := &Node{Type: "list", Props: Props{Selected: n.Props.Selected, Grow: n.Props.Grow},
		OnSelect: n.OnSelect, OnActivate: n.OnActivate}
	if n.ID != "" {
		list.ID = n.ID + ".rows"
	}
	for _, r := range n.Rows {
		list.Children = append(list.Children, &Node{Type: "tablerow", Cells: r,
			Props: Props{Aligns: n.Props.Aligns, Padding: &layout.Edges{Top: 6, Bottom: 6}}})
	}
	out = append(out, list)
	return out
}

// withoutColumns is table n without the columns hidden marks (bit i for
// column i): its header, rows, tracks and aligns, its sort's column
// counted among those left, and on_sort given the column's own number.
func withoutColumns(n *Node, hidden uint64) *Node {
	keep := func(i int) bool { return i >= 64 || hidden&(1<<i) == 0 }
	cut := func(cells []string) []string {
		out := make([]string, 0, len(cells))
		for i, c := range cells {
			if keep(i) {
				out = append(out, c)
			}
		}
		return out
	}
	c := *n
	c.Header = cut(n.Header)
	c.Rows = make([][]string, len(n.Rows))
	for i, r := range n.Rows {
		c.Rows[i] = cut(r)
	}
	var orig []int // a column left: its own number
	width := max(len(n.Header), len(n.Props.Columns), len(n.Props.Aligns))
	for _, r := range n.Rows {
		width = max(width, len(r))
	}
	for i := range width {
		if keep(i) {
			orig = append(orig, i)
		}
	}
	c.Props.Columns, c.Props.Aligns = nil, nil
	for _, i := range orig {
		if i < len(n.Props.Columns) {
			c.Props.Columns = append(c.Props.Columns, n.Props.Columns[i])
		}
		if i < len(n.Props.Aligns) {
			c.Props.Aligns = append(c.Props.Aligns, n.Props.Aligns[i])
		} else if len(n.Props.Aligns) > 0 {
			c.Props.Aligns = append(c.Props.Aligns, "")
		}
	}
	if s := n.Props.Sort; s != nil {
		c.Props.Sort = nil
		for j, i := range orig {
			if i == *s {
				j := j
				c.Props.Sort = &j
			}
		}
	}
	if f := n.OnSort; f != nil {
		c.OnSort = func(j int) {
			if j < len(orig) {
				f(orig[j])
			}
		}
	}
	return &c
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

// columns are where a table row's cells go: its header's cells' left
// and right edges.
func (b *box) columns() [][2]float32 {
	h := b.header
	if h == nil {
		return nil
	}
	cols := make([][2]float32, len(h.ln.Children))
	for i, c := range h.ln.Children {
		x := h.rect.X0 + c.Layout.X
		cols[i] = [2]float32{x, x + c.Layout.W}
	}
	return cols
}

// paintRow draws a table row's cells in its columns, each cut short to
// fit and placed as its column's alignment says.
func (t *Tree) paintRow(dst *image.RGBA, b *box, in paint.Rect) {
	cols := b.columns()
	for i, s := range b.n.Cells {
		if i >= len(cols) || s == "" {
			continue
		}
		x0, x1 := cols[i][0], cols[i][1]
		s = fitText(b.face, s, x1-x0)
		x := x0
		if i < len(b.n.Props.Aligns) {
			switch b.n.Props.Aligns[i] {
			case "end":
				x = x1 - b.face.Advance(s)
			case "center":
				x = (x0 + x1 - b.face.Advance(s)) / 2
			}
		}
		cell := paint.Rect{X0: x0, Y0: b.rect.Y0, X1: x1, Y1: b.rect.Y1}
		b.face.Draw(clipTo(dst, cell), x, in.Y0+b.face.Ascent, s, t.Theme.FG)
	}
}
