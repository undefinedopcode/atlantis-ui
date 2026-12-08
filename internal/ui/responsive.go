package ui

import (
	"github.com/undefinedopcode/atlantis-graphics/internal/layout"
)

// Responsive layout, by the room a node gets rather than the pane's:
//
//	Stack:     a row lays out as a column while it's narrower than this
//	HideBelow: a node is left out while its parent's content is narrower
//	MinColumn: a grid has as many equal columns as fit at this width
//	           (and it has children)
//	ColumnHideBelow: a table leaves out each column while it's narrower
//	           than that column's width
//
// Each is decided from the last layout. Set lays out again (at most
// twice more) when a decision changes, and the decisions are kept, so a
// steady size lays out once.

type respState struct {
	stacked, hidden bool
	cols            int
	cols64          uint64 // a table's columns hidden
}

func (p *Props) responsive() bool {
	return p.Stack > 0 || p.HideBelow > 0 || p.MinColumn > 0 || len(p.ColumnHideBelow) > 0
}

// applyResponsive changes s as b's last decisions say.
func (t *Tree) applyResponsive(b *box, s *layout.Style) {
	p := &b.n.Props
	if !p.responsive() {
		return
	}
	r := t.resp[b.key]
	if r.stacked {
		s.Direction = layout.Column
		if p.Align == "" || p.Align == "center" { // a row's centred items fill a column
			s.AlignItems = layout.AlignStretch
		}
	}
	if r.hidden {
		s.Display = layout.None
	}
	if p.MinColumn > 0 && b.n.Type == "grid" {
		n := max(r.cols, 1)
		s.Columns = nil
		for range n {
			s.Columns = append(s.Columns, layout.Track{Kind: layout.TrackLength, HasMax: true, MaxKind: layout.TrackFr, MaxValue: 1})
		}
	}
}

// decide looks at the laid-out boxes and whether any decision changed.
func (t *Tree) decide() bool {
	changed := false
	for _, b := range t.boxes {
		p := &b.n.Props
		if !p.responsive() {
			continue
		}
		old := t.resp[b.key]
		r := old
		w := b.ln.Layout.W
		if p.Stack > 0 && !r.hidden {
			r.stacked = w < p.Stack
		}
		if p.HideBelow > 0 && b.parent != nil {
			pl := b.parent.ln
			inner := pl.Layout.W - pl.Style.Padding.Left - pl.Style.Padding.Right
			r.hidden = inner < p.HideBelow
		}
		if p.MinColumn > 0 && !r.hidden {
			inner := w - b.ln.Style.Padding.Left - b.ln.Style.Padding.Right
			gap := b.ln.Style.Gap[0]
			// No more columns than children: the rest would stand empty.
			r.cols = max(1, min(int((inner+gap)/(p.MinColumn+gap)), len(b.ln.Children)))
		}
		if len(p.ColumnHideBelow) > 0 {
			r.cols64 = 0
			for i, below := range p.ColumnHideBelow {
				if i >= 0 && i < 64 && w < below {
					r.cols64 |= 1 << i
				}
			}
		}
		if r != old {
			if t.resp == nil {
				t.resp = map[string]respState{}
			}
			t.resp[b.key] = r
			changed = true
		}
	}
	return changed
}
