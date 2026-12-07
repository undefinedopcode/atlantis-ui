package ui

import (
	"image"
	"testing"

	"github.com/undefinedopcode/atlantis-graphics/internal/input"
)

type treeApp struct {
	sel      string
	expanded []string
}

func (a *treeApp) node() *Node {
	yes := true
	return &Node{Type: "column", Children: []*Node{{Type: "tree", ID: "t",
		TreeItems: []*TreeItem{
			{ID: "src", Text: "src", Open: &yes, Children: []*TreeItem{
				{ID: "src/ui", Text: "ui", Children: []*TreeItem{{ID: "src/ui/tree.go", Text: "tree.go"}}},
				{ID: "src/main.go", Text: "main.go", Detail: "2 KB"},
			}},
			{ID: "lazy", Text: "lazy", More: true},
			{ID: "README", Text: "README"},
		},
		Tree: TreeHandlers{
			OnSelect: func(id string) { a.sel = id },
			OnExpand: func(id string, open bool) {
				if open {
					a.expanded = append(a.expanded, id)
				}
			},
		},
	}}}
}

func rowIDs(tr *Tree) []string {
	var out []string
	for _, r := range tr.trees["#t"].rows {
		out = append(out, r.item.ID)
	}
	return out
}

func TestTree(t *testing.T) {
	a := &treeApp{}
	tr := tree()
	tr.Refresh = func() { tr.Set(a.node()) }
	tr.Set(a.node())
	if got := rowIDs(tr); len(got) != 5 || got[1] != "src/ui" || got[3] != "lazy" {
		t.Fatalf("rows %v", got)
	}
	press := func(code input.KeyCode) {
		_, c, _ := tr.Key(input.Key{Code: code})
		if c != nil {
			c()
		}
		tr.Set(a.node()) // the app renders again
	}
	tr.focus = "#t"
	press(input.KeyDown) // src
	press(input.KeyDown) // src/ui
	press(input.KeyRight)
	if got := rowIDs(tr); len(got) != 6 || got[2] != "src/ui/tree.go" || a.expanded[0] != "src/ui" {
		t.Fatalf("after Right: rows %v, expanded %v", got, a.expanded)
	}
	press(input.KeyRight) // into it
	if a.sel != "src/ui/tree.go" {
		t.Fatalf("selected %q", a.sel)
	}
	press(input.KeyLeft) // to its parent
	press(input.KeyLeft) // closes it
	press(input.KeyLeft) // to src
	if a.sel != "src" || len(rowIDs(tr)) != 5 {
		t.Fatalf("selected %q, rows %v", a.sel, rowIDs(tr))
	}
	// Closing src with a child selected moves the selection to it; the
	// selection holds by id as rows above it come and go.
	press(input.KeyDown)
	press(input.KeyLeft)
	press(input.KeyLeft)
	if a.sel != "src" || len(rowIDs(tr)) != 3 {
		t.Fatalf("selected %q, rows %v", a.sel, rowIDs(tr))
	}
	// A click on an arrow opens; a lazy item opens though it has no
	// children yet.
	row := tr.byKey["#t"].items[1] // lazy
	ar := tr.arrowAt(row, tr.trees["#t"].rows[1])
	pt := image.Pt(int((ar.X0+ar.X1)/2), int((ar.Y0+ar.Y1)/2))
	_, c := tr.Pointer(input.MouseDown, input.ButtonLeft, pt)
	tr.Pointer(input.MouseUp, input.ButtonLeft, pt)
	if c == nil {
		t.Fatal("no click")
	}
	c()
	if a.sel != "lazy" || a.expanded[len(a.expanded)-1] != "lazy" {
		t.Fatalf("selected %q, expanded %v", a.sel, a.expanded)
	}
	img := image.NewRGBA(image.Rect(0, 0, int(tr.w), int(tr.h)))
	tr.Paint(img)
}
