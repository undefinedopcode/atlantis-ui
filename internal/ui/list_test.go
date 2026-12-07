package ui

import (
	"fmt"
	"image"
	"testing"
	"time"

	"github.com/undefinedopcode/atlantis-graphics/internal/input"
	"github.com/undefinedopcode/atlantis-graphics/internal/layout"
)

type picker struct {
	sel       *int
	selects   []int
	activated int
}

func (p *picker) node(n int) *Node {
	var items []*Node
	for i := range n {
		items = append(items, &Node{Type: "label", Text: fmt.Sprint("item ", i), Props: Props{Padding: &layout.Edges{Top: 8, Bottom: 8}}})
	}
	return &Node{Type: "column", Children: []*Node{
		{Type: "button", ID: "b", Text: "B", OnClick: func() {}},
		{Type: "list", ID: "l", Props: Props{Selected: p.sel, Height: layout.Length(300)}, Children: items,
			OnSelect:   func(i int) { p.selects = append(p.selects, i); v := i; p.sel = &v },
			OnActivate: func(i int) { p.activated = i }},
	}}
}

func press(t *testing.T, tr *Tree, p *picker, n int, ks ...input.Key) {
	t.Helper()
	for _, k := range ks {
		_, call, ok := tr.Key(k)
		if !ok {
			t.Fatalf("%v not taken", k)
		}
		if call != nil {
			call()
			tr.Set(p.node(n))
		}
	}
}

func TestListKeys(t *testing.T) {
	p := &picker{activated: -1}
	tr := tree()
	tr.Set(p.node(40))
	if tr.Selected("l") != -1 {
		t.Fatal("selected from the start")
	}
	tab := input.Key{Code: input.KeyTab}
	press(t, tr, p, 40, tab, tab)
	if tr.Focused() != "l" {
		t.Fatalf("focus %q", tr.Focused())
	}
	down := input.Key{Code: input.KeyDown}
	press(t, tr, p, 40, down, down, down)
	if tr.Selected("l") != 2 || *p.sel != 2 {
		t.Fatalf("selected %d", tr.Selected("l"))
	}
	press(t, tr, p, 40, input.Key{Code: input.KeyEnd})
	l := tr.byKey["#l"]
	last := l.items[39]
	if tr.Selected("l") != 39 || last.rect.Y1 > l.scroll.view.Y1+0.5 {
		t.Fatalf("End: %d, last item %v outside %v", tr.Selected("l"), last.rect, l.scroll.view)
	}
	press(t, tr, p, 40, input.Key{Code: input.KeyPageUp})
	if s := tr.Selected("l"); s >= 39 || s < 25 {
		t.Fatalf("PageUp went to %d", s)
	}
	press(t, tr, p, 40, input.Key{Code: input.KeyHome}, input.Key{Code: input.KeyUp}, input.Key{Code: input.KeyEnter})
	if tr.Selected("l") != 0 || p.activated != 0 {
		t.Fatalf("selected %d, activated %d", tr.Selected("l"), p.activated)
	}
	// The app sets the selection.
	v := 5
	p.sel = &v
	tr.Set(p.node(40))
	if tr.Selected("l") != 5 {
		t.Fatalf("%d", tr.Selected("l"))
	}
	// The list shrinks under its selection.
	tr.Set(p.node(3))
	if tr.Selected("l") != 2 {
		t.Fatalf("%d after shrinking", tr.Selected("l"))
	}
}

func TestListClicks(t *testing.T) {
	p := &picker{activated: -1}
	tr := tree()
	tr.Set(p.node(10))
	it := tr.byKey["#l"].items[3].rect
	pt := image.Pt(int(it.X0)+10, int(it.Y0+it.Y1)/2)
	click := func() {
		_, c := tr.Pointer(input.MouseDown, input.ButtonLeft, pt)
		if c != nil {
			c()
			tr.Set(p.node(10))
		}
		tr.Pointer(input.MouseUp, input.ButtonLeft, pt)
	}
	click()
	if tr.Selected("l") != 3 || tr.Focused() != "l" || p.activated != -1 {
		t.Fatalf("selected %d, focus %q", tr.Selected("l"), tr.Focused())
	}
	click()
	if p.activated != 3 {
		t.Fatal("a double click didn't activate")
	}
	tr.byKey["#l"].list.lastClick = time.Now().Add(-time.Second)
	p.activated = -1
	click()
	if p.activated != -1 {
		t.Fatal("two slow clicks activated")
	}
	img := image.NewRGBA(image.Rect(0, 0, 800, 600))
	tr.Paint(img)
	if c := img.RGBAAt(int(it.X1)-20, int(it.Y0)+2); c == tr.Theme.BG {
		t.Fatal("the selection isn't drawn")
	}
}

func TestTable(t *testing.T) {
	tr := tree()
	sel := 1
	tr.Set(&Node{Type: "column", Children: []*Node{{Type: "table", ID: "t",
		Header: []string{"Name", "Size"},
		Rows:   [][]string{{"a.txt", "1 KB"}, {"b.txt", "20 KB"}, {"only one"}},
		Props: Props{Selected: &sel, Aligns: []string{"start", "end"},
			Columns: []layout.Track{{Kind: layout.TrackFr, Value: 2}, {Kind: layout.TrackLength, Value: 80}}},
	}}})
	if tr.Selected("t") != 1 {
		t.Fatalf("%d", tr.Selected("t"))
	}
	var head *box
	var rows []*box
	for _, b := range tr.boxes {
		switch {
		case b.n.Text == "Size":
			head = b
		case b.n.Type == "tablerow":
			rows = append(rows, b)
		}
	}
	if head == nil || len(rows) != 3 {
		t.Fatalf("header %v, %d rows", head, len(rows))
	}
	cols := rows[1].columns()
	if len(cols) != 2 || cols[1][0] != head.rect.X0 || cols[1][1] != head.rect.X1 {
		t.Fatalf("the rows' columns %v, the header's second %v", cols, head.rect)
	}
	if cols[1][1]-cols[1][0] > 80 {
		t.Fatalf("an 80px column is %v", cols[1])
	}
	img := image.NewRGBA(image.Rect(0, 0, int(tr.w), int(tr.h)))
	tr.Paint(img)
	inked := func(r *box, x0, x1 float32) bool { // any text drawn in x0..x1 of row r
		for y := int(r.rect.Y0); y < int(r.rect.Y1); y++ {
			for x := int(x0); x < int(x1); x++ {
				if c := img.RGBAAt(x, y); c.R > 150 && c.G > 150 && c.B > 150 {
					return true
				}
			}
		}
		return false
	}
	// "1 KB" is at the end of its column, and the short row has its one cell.
	mid := (cols[1][0] + cols[1][1]) / 2
	if !inked(rows[0], mid, cols[1][1]) || inked(rows[0], cols[1][0], cols[1][0]+15) {
		t.Fatal("an end-aligned cell isn't at its column's end")
	}
	if !inked(rows[2], cols[0][0], cols[0][1]) || inked(rows[2], cols[1][0], cols[1][1]) {
		t.Fatal("the short row")
	}
}

func TestTableSort(t *testing.T) {
	tr := tree()
	sorted := -1
	col := 1
	tr.Set(&Node{Type: "column", Children: []*Node{{Type: "table", ID: "t",
		Header: []string{"Name", "Size"}, Rows: [][]string{{"a", "1"}},
		Props:  Props{Sort: &col, Descending: true, Aligns: []string{"start", "end"}},
		OnSort: func(c int) { sorted = c },
	}}})
	name, size := tr.Find("t.sort0"), tr.Find("t.sort1")
	if name == nil || size == nil || name.Text != "Name" || size.Text != "▼ Size" {
		t.Fatalf("headers %v %v", name, size)
	}
	b := tr.byKey["#t.sort0"]
	pt := image.Pt(int(b.rect.X0)+3, int(b.rect.Y0)+3)
	_, c := tr.Pointer(input.MouseDown, input.ButtonLeft, pt)
	if _, up := tr.Pointer(input.MouseUp, input.ButtonLeft, pt); c == nil {
		c = up
	}
	if c == nil {
		t.Fatal("a header isn't clickable")
	}
	c()
	if sorted != 0 {
		t.Fatalf("sorted by %d", sorted)
	}
}
