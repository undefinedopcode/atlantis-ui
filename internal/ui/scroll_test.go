package ui

import (
	"fmt"
	"image"
	"testing"

	"github.com/undefinedopcode/atlantis-graphics/internal/input"
	"github.com/undefinedopcode/atlantis-graphics/internal/layout"
)

// list is a 200px scroll of n 40px rows, the last a button.
func list(n int, follow bool) *Node {
	var rows []*Node
	for i := range n {
		rows = append(rows, &Node{Type: "box", ID: fmt.Sprint("r", i), Props: Props{Height: layout.Length(40), Shrink: new(float32)}})
	}
	rows = append(rows, &Node{Type: "button", ID: "end", Text: "End", OnClick: func() {}})
	return &Node{Type: "column", Children: []*Node{
		{Type: "button", ID: "top", Text: "Top", OnClick: func() {}},
		{Type: "scroll", ID: "s", Props: Props{Height: layout.Length(200), Grow: new(float32), Follow: follow}, Children: rows},
	}}
}

func TestScrollRangeAndWheel(t *testing.T) {
	tr := tree()
	tr.Set(list(10, false))
	st := tr.scrolls["#s"]
	end, _ := tr.Rect("end")
	content := 10*40 + (end.Y1 - end.Y0)
	if st.maxY != content-200 {
		t.Fatalf("maxY %v, want %v", st.maxY, content-200)
	}
	s, _ := tr.Rect("s")
	in := image.Pt(int(s.X0)+20, int(s.Y0)+50)
	r0, _ := tr.Rect("r0")
	d, _ := tr.Pointer(input.ScrollDown, 0, in)
	r0b, _ := tr.Rect("r0")
	if st.y == 0 || r0b.Y0 != r0.Y0-st.y {
		t.Fatalf("scrolled to %v; r0 from %v to %v", st.y, r0.Y0, r0b.Y0)
	}
	view := s.Inset(-focusRing).Bounds()
	for _, r := range d {
		if !r.In(view) {
			t.Fatalf("dirty %v outside the scroll %v", r, view)
		}
	}
	for range 50 {
		tr.Pointer(input.ScrollDown, 0, in)
	}
	if st.y != st.maxY {
		t.Fatalf("at %v, want the end %v", st.y, st.maxY)
	}
	if d, _ := tr.Pointer(input.ScrollDown, 0, in); len(d) != 0 {
		t.Fatal("scrolling past the end changed something")
	}
	// The position survives a new tree.
	tr.Set(list(10, false))
	if tr.scrolls["#s"].y != st.maxY {
		t.Fatal("lost the position")
	}
	// Outside the scroll, the wheel does nothing.
	if d, _ := tr.Pointer(input.ScrollUp, 0, image.Pt(5, 5)); len(d) != 0 {
		t.Fatal("the wheel scrolled from outside")
	}
}

func TestScrollClips(t *testing.T) {
	tr := tree()
	n := list(10, false)
	n.Children[1].Children[9].Props.BG = &tr.Theme.Warning // the last box, below the view
	tr.Set(n)
	img := image.NewRGBA(image.Rect(0, 0, 800, 600))
	tr.Paint(img)
	r9, _ := tr.Rect("r9")
	if img.RGBAAt(int(r9.X0)+5, int(r9.Y0)+5) == tr.Theme.Warning {
		t.Fatal("a row below the view was painted")
	}
	if p := image.Pt(int(r9.X0)+5, int(r9.Y0)+5); tr.hit(p) != nil {
		t.Fatal("a hidden row could be hit")
	}
	tr.Pointer(input.MouseMoved, 0, image.Pt(5, 300))
	tr.Key(input.Key{Code: input.KeyEnd})
	img = image.NewRGBA(image.Rect(0, 0, 800, 600))
	tr.Paint(img)
	r9, _ = tr.Rect("r9")
	if img.RGBAAt(int(r9.X0)+5, int(r9.Y0)+5) != tr.Theme.Warning {
		t.Fatal("End didn't bring the last rows into view")
	}
}

func TestFollowAndReveal(t *testing.T) {
	tr := tree()
	tr.Set(list(10, true))
	st := tr.scrolls["#s"]
	if st.y != st.maxY {
		t.Fatal("follow doesn't start at the end")
	}
	tr.Set(list(15, true))
	if st.y != st.maxY {
		t.Fatal("follow didn't keep up")
	}
	// Scrolled up, it stays put.
	s, _ := tr.Rect("s")
	tr.Pointer(input.ScrollUp, 0, image.Pt(int(s.X0)+10, int(s.Y0)+10))
	y := st.y
	tr.Set(list(20, true))
	if st.y != y {
		t.Fatalf("moved from %v to %v while scrolled up", y, st.y)
	}

	// Tab to the button at the end scrolls it into view.
	tr = tree()
	tr.Set(list(10, false))
	tr.Key(input.Key{Code: input.KeyTab})
	tr.Key(input.Key{Code: input.KeyTab})
	if tr.Focused() != "end" {
		t.Fatalf("focus %q", tr.Focused())
	}
	end, _ := tr.Rect("end")
	v := tr.scrolls["#s"].view
	if end.Y0 < v.Y0 || end.Y1 > v.Y1 {
		t.Fatalf("focused %v isn't in the view %v", end, v)
	}
}
