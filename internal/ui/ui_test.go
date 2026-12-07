package ui

import (
	"image"
	"testing"

	"github.com/undefinedopcode/atlantis-graphics/internal/input"
	"github.com/undefinedopcode/atlantis-graphics/internal/layout"
)

func tree() *Tree {
	t := New()
	t.Resize(800, 600, 18)
	return t
}

func page(clicks *int, primary bool) *Node {
	return &Node{Type: "column", Props: Props{Padding: &layout.Edges{Left: 20, Top: 20}}, Children: []*Node{
		{Type: "label", Text: "Hello there"},
		{Type: "row", Children: []*Node{
			{Type: "button", ID: "a", Text: "One", OnClick: func() { *clicks++ }},
			{Type: "button", ID: "b", Text: "Two", Props: Props{Primary: primary}, OnClick: func() { *clicks += 10 }},
		}},
	}}
}

func center(t *Tree, key string) image.Point {
	r := t.byKey[key].rect
	return image.Pt(int(r.X0+r.X1)/2, int(r.Y0+r.Y1)/2)
}

func TestLayoutDefaults(t *testing.T) {
	tr, n := tree(), 0
	tr.Set(page(&n, false))
	root := tr.boxes[0].rect
	if root.X1 != 800 || root.Y1 != 600 {
		t.Fatalf("the root is %v, want the whole surface", root)
	}
	a := tr.byKey["#a"].rect
	if a.X0 != 20 || a.X1-a.X0 >= 200 || a.Y1-a.Y0 >= 60 {
		t.Fatalf("button a is %v: want its natural size, at the padding", a)
	}
	if b := tr.byKey["#b"].rect; b.X0 != a.X1 {
		t.Fatalf("button b at %v, after a's %v", b, a)
	}
	lbl := tr.boxes[1].rect
	if lbl.Y1 > a.Y0 || lbl.Y1-lbl.Y0 < tr.FontSize() {
		t.Fatalf("label %v, buttons below at %v", lbl, a.Y0)
	}
}

func TestSetGivesOnlyWhatChanged(t *testing.T) {
	tr, n := tree(), 0
	if d := tr.Set(page(&n, false)); len(d) == 0 {
		t.Fatal("the first tree gave nothing to paint")
	}
	if d := tr.Set(page(&n, false)); len(d) != 0 {
		t.Fatalf("the same tree again gave %v", d)
	}
	d := tr.Set(page(&n, true))
	b := tr.byKey["#b"].rect.Inset(-focusRing).Bounds()
	if len(d) == 0 {
		t.Fatal("a change gave nothing")
	}
	for _, r := range d {
		if r != b {
			t.Fatalf("dirty %v; want only button b's %v", d, b)
		}
	}
}

func TestClicksAndHover(t *testing.T) {
	tr, n := tree(), 0
	tr.Set(page(&n, false))
	p := center(tr, "#a")
	if d, _ := tr.Pointer(input.MouseMoved, 0, p); len(d) == 0 || tr.hover != "#a" {
		t.Fatalf("hover: %v %q", d, tr.hover)
	}
	if _, c := tr.Pointer(input.MouseDown, input.ButtonLeft, p); c != nil {
		t.Fatal("clicked on the press")
	}
	_, c := tr.Pointer(input.MouseUp, input.ButtonLeft, p)
	if c == nil {
		t.Fatal("no click on the release")
	}
	c()
	if n != 1 || tr.Focused() != "a" {
		t.Fatalf("clicks %d, focus %q", n, tr.Focused())
	}
	// Pressed on a, released on b: no click.
	tr.Pointer(input.MouseDown, input.ButtonLeft, p)
	if _, c := tr.Pointer(input.MouseUp, input.ButtonLeft, center(tr, "#b")); c != nil {
		t.Fatal("a click that left the button")
	}
	// Hover survives a new tree.
	tr.Pointer(input.MouseMoved, 0, p)
	tr.Set(page(&n, true))
	if tr.hover != "#a" {
		t.Fatalf("hover %q after a render", tr.hover)
	}
}

func TestKeyboardFocus(t *testing.T) {
	tr, n := tree(), 0
	tr.Set(page(&n, false))
	tab := input.Key{Code: input.KeyTab}
	tr.Key(tab)
	tr.Key(tab)
	if tr.Focused() != "b" {
		t.Fatalf("focus %q after two tabs", tr.Focused())
	}
	tr.Key(tab)
	if tr.Focused() != "a" {
		t.Fatalf("focus %q: tab doesn't wrap", tr.Focused())
	}
	tr.Key(input.Key{Code: input.KeyBackTab})
	_, c, ok := tr.Key(input.Key{Code: input.KeyEnter})
	if !ok || c == nil {
		t.Fatal("Enter didn't click")
	}
	c()
	if n != 10 {
		t.Fatalf("clicked %d, want b", n)
	}
	if _, _, ok := tr.Key(input.Char('x')); ok {
		t.Fatal("the tree took a key it has no use for")
	}
}

func TestCardTitleAndPaint(t *testing.T) {
	tr := tree()
	tr.Set(&Node{Type: "column", Props: Props{Padding: &layout.Edges{Left: 10, Top: 10, Right: 10, Bottom: 10}}, Children: []*Node{
		{Type: "card", Text: "Title", Children: []*Node{{Type: "label", Text: "body", Props: Props{Style: "dim"}}}},
	}})
	if len(tr.boxes) != 4 || tr.boxes[2].n.Text != "Title" {
		t.Fatalf("%d boxes; want the card's title as its first label", len(tr.boxes))
	}
	img := image.NewRGBA(image.Rect(0, 0, 800, 600))
	tr.Paint(img)
	card := tr.boxes[1].rect
	if img.RGBAAt(int(card.X0)+5, int(card.Y0)+40) != tr.Theme.Panel {
		t.Fatalf("card inside is %v", img.RGBAAt(int(card.X0)+5, int(card.Y0)+40))
	}
	title := tr.boxes[2].rect.Bounds()
	lit := 0
	for y := title.Min.Y; y < title.Max.Y; y++ {
		for x := title.Min.X; x < title.Max.X; x++ {
			if img.RGBAAt(x, y).R > 0xc0 {
				lit++
			}
		}
	}
	if lit < 20 {
		t.Fatalf("the title drew %d bright pixels", lit)
	}
}
