package ui

import (
	"testing"

	"github.com/undefinedopcode/atlantis-graphics/internal/layout"
)

func TestResponsive(t *testing.T) {
	tile := func(id string) *Node {
		return &Node{Type: "card", ID: id, Text: id, Props: Props{Height: layout.Length(60)}}
	}
	ui := func() *Node {
		return &Node{Type: "column", Children: []*Node{
			{Type: "row", ID: "bar", Props: Props{Stack: 500, Gap: &[2]float32{10, 10}}, Children: []*Node{
				{Type: "label", ID: "title", Text: "Title"},
				{Type: "label", ID: "extra", Text: "Only when wide", Props: Props{HideBelow: 700}},
			}},
			{Type: "grid", ID: "tiles", Props: Props{MinColumn: 200, Gap: &[2]float32{10, 10}},
				Children: []*Node{tile("a"), tile("b"), tile("c"), tile("d"), tile("e")}},
		}}
	}
	tr := tree()
	check := func(w int, stacked, hidden bool, cols int) {
		t.Helper()
		tr.Resize(w, 600, 18)
		tr.Set(ui())
		a, _ := tr.Rect("title")
		e, eok := tr.Rect("extra")
		if !hidden && (!eok || e.X1 <= e.X0) {
			t.Errorf("%d: extra hidden", w)
		}
		if hidden && eok && e.X1 > e.X0 {
			t.Errorf("%d: extra shown", w)
		}
		if !hidden && stacked != (e.Y0 > a.Y0) {
			t.Errorf("%d: stacked %v, want %v", w, e.Y0 > a.Y0, stacked)
		}
		// Columns: how many tiles share the first's row.
		ra, _ := tr.Rect("a")
		n := 0
		for _, id := range []string{"a", "b", "c", "d", "e"} {
			if r, _ := tr.Rect(id); r.Y0 == ra.Y0 {
				n++
			}
		}
		if n != cols {
			t.Errorf("%d: %d columns, want %d", w, n, cols)
		}
	}
	check(1000, false, false, 4)
	check(650, false, true, 3)
	check(420, true, true, 2)
	check(150, true, true, 1)
	check(1000, false, false, 4) // and back
}
