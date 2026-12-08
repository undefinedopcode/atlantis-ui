package luaui

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/undefinedopcode/atlantis-graphics/internal/input"
)

// TestGraphGroups: examples/graph.lua's groups framed in each layout,
// and one collapsed by its label and expanded again.
func TestGraphGroups(t *testing.T) {
	src, _ := os.ReadFile("../../examples/graph.lua")
	a := load(t, string(src), Options{})
	a.tree.Resize(1100, 720, 18)
	a.rerender()
	img := image.NewRGBA(image.Rect(0, 0, 1100, 720))
	paintNow := func(name string) {
		a.Paint(img)
		if dir := os.Getenv("ATLUI_SHOTS"); dir != "" {
			f, _ := os.Create(filepath.Join(dir, name+".png"))
			png.Encode(f, img)
			f.Close()
		}
	}
	press := func(p image.Point) {
		if _, c := a.tree.Pointer(input.MouseDown, input.ButtonLeft, p); c != nil {
			c()
		}
		if _, c := a.tree.Pointer(input.MouseUp, input.ButtonLeft, p); c != nil {
			c()
		}
	}
	tab := func(i int) {
		r, _ := a.tree.Rect("tabs")
		// The tabs' labels sit at the left; step by their rough width.
		press(image.Pt(int(r.X0)+40+i*85, int(r.Y0+r.Y1)/2))
	}
	paintNow("groups-services")
	labels := a.tree.GraphGroupLabels("graph1")
	if len(labels) != 3 {
		t.Fatalf("labels %v", labels)
	}
	r := labels["core"]
	press(image.Pt(int(r.X0+r.X1)/2, int(r.Y0+r.Y1)/2))
	nodes := a.tree.GraphNodes("graph1")
	if _, ok := nodes["core"]; !ok {
		t.Fatal("no node for the collapsed group")
	}
	if _, ok := nodes["api"]; ok {
		t.Fatal("a collapsed group's node still shows")
	}
	paintNow("groups-collapsed")
	nr := nodes["core"]
	press(image.Pt(int(nr.X0+nr.X1)/2, int(nr.Y0+nr.Y1)/2))
	if !a.tree.HasText("Expand") {
		t.Fatal("no Expand for the collapsed group")
	}
	er, _ := a.tree.Rect("expand")
	press(image.Pt(int(er.X0+er.X1)/2, int(er.Y0+er.Y1)/2))
	if _, ok := a.tree.GraphNodes("graph1")["api"]; !ok {
		t.Fatal("Expand didn't bring the nodes back")
	}
	tab(1)
	paintNow("groups-pipeline")
	if len(a.tree.GraphGroupLabels("graph2")) != 3 {
		t.Fatal("no pipeline groups")
	}
	tab(2)
	paintNow("groups-network")
	if len(a.tree.GraphGroupLabels("graph3")) != 3 {
		t.Fatal("no racks")
	}
}
