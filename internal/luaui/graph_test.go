package luaui

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/undefinedopcode/atlantis-graphics/internal/input"
)

// TestGraph shows each of the example's tabs (saved to $ATLUI_SHOTS, a
// folder, if set), then picks a node, pans, zooms and fits.
func TestGraph(t *testing.T) {
	src, _ := os.ReadFile("../../examples/graph.lua")
	a := load(t, string(src), Options{Args: []string{"../.."}})
	a.tree.Resize(1200, 760, 18)
	a.rerender()
	click := func(p image.Point) {
		a.tree.Pointer(input.MouseDown, input.ButtonLeft, p)
		_, c := a.tree.Pointer(input.MouseUp, input.ButtonLeft, p)
		if c != nil {
			c()
		}
	}
	for i := 0; i < 4; i++ {
		r, ok := a.tree.Rect("tabs.tab" + string(rune('0'+i)))
		if !ok {
			t.Fatalf("no tab %d", i)
		}
		click(image.Pt(int(r.X0+r.X1)/2, int(r.Y0+r.Y1)/2))
		if dir := os.Getenv("ATLUI_SHOTS"); dir != "" {
			img := image.NewRGBA(image.Rect(0, 0, 1200, 760))
			a.Paint(img)
			f, _ := os.Create(filepath.Join(dir, "graph"+string(rune('1'+i))+".png"))
			png.Encode(f, img)
			f.Close()
		}
	}
	// Back to the services: pick the node in the middle of the first one.
	r, _ := a.tree.Rect("tabs.tab0")
	click(image.Pt(int(r.X0+r.X1)/2, int(r.Y0+r.Y1)/2))
	g := a.tree.GraphNodes("graph1")
	if len(g) != 10 {
		t.Fatalf("%d nodes", len(g))
	}
	web := g["web"]
	click(web.Center())
	if _, ok := a.tree.Rect("go-Toapi"); !ok {
		t.Fatal("picking web didn't show where it goes")
	}
	// Pan: the node moves with the drag.
	gr, _ := a.tree.Rect("graph1")
	from := image.Pt(int(gr.X0)+10, int(gr.Y0)+10)
	a.tree.Pointer(input.MouseDown, input.ButtonLeft, from)
	a.tree.Pointer(input.MouseDrag, input.ButtonLeft, from.Add(image.Pt(50, 30)))
	a.tree.Pointer(input.MouseUp, input.ButtonLeft, from.Add(image.Pt(50, 30)))
	if moved := a.tree.GraphNodes("graph1")["web"]; !near(moved.X0, web.X0+50) || !near(moved.Y0, web.Y0+30) {
		t.Fatalf("web at %v after a pan, was %v", moved, web)
	}
	// Zoom in on the pointer, then 0 fits again.
	a.tree.Pointer(input.ScrollUp, 0, web.Center())
	if z := a.tree.GraphNodes("graph1")["web"]; z.X1-z.X0 <= web.X1-web.X0 {
		t.Fatal("the wheel didn't zoom in")
	}
	a.tree.Key(input.Char('0'))
	if back := a.tree.GraphNodes("graph1")["web"]; !near(back.X0, web.X0) || !near(back.Y1, web.Y1) {
		t.Fatalf("0 didn't fit again: %v, was %v", back, web)
	}
}

func near(a, b float32) bool { return a-b < 0.5 && b-a < 0.5 }
