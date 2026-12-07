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
		Props:  Props{Selected: &sel, Columns: []layout.Track{{Kind: layout.TrackFr, Value: 2}, {Kind: layout.TrackLength, Value: 80}}},
	}}})
	if tr.Selected("t") != 1 {
		t.Fatalf("%d", tr.Selected("t"))
	}
	var head, size, cell *box
	for _, b := range tr.boxes {
		switch b.n.Text {
		case "Size":
			head = b
		case "20 KB":
			size = b
		case "only one":
			cell = b
		}
	}
	if head == nil || size == nil || cell == nil {
		t.Fatal("cells missing")
	}
	if head.rect.X0 != size.rect.X0 {
		t.Fatalf("the header's column starts at %v, the rows' at %v", head.rect.X0, size.rect.X0)
	}
	if size.rect.X1-size.rect.X0 > 80 {
		t.Fatalf("an 80px column is %v", size.rect)
	}
	if len(cell.parent.n.Children) != 2 {
		t.Fatal("a short row isn't padded to the columns")
	}
}
