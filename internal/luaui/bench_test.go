package luaui

import (
	"image"
	"runtime"
	"testing"
	"time"

	lua "github.com/undefinedopcode/gopher-lua"

	"github.com/undefinedopcode/atlantis-graphics/internal/surface"
)

// A refresh of the process monitor, by its parts: the script's render,
// its tree read into nodes, the tree laid out, and a full repaint. Run
// with: go test ./internal/luaui -run ProcessRefresh -v
func TestProcessRefresh(t *testing.T) {
	if runtime.GOOS != "linux" || testing.Short() {
		t.Skip("needs /proc")
	}
	a, err := Load("../../examples/processes.lua", Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	g := surface.Geometry{Cols: 160, Rows: 50, CellW: 9, CellH: 18}
	a.Snapshot(g)
	img := image.NewRGBA(image.Rectangle{Max: g.Px()})
	const n = 10
	var render, convert, set, paint time.Duration
	for range n {
		t0 := time.Now()
		out := a.call(a.render, 1)
		t1 := time.Now()
		root, err := a.node(out[0], "render()")
		if err != nil {
			t.Fatal(err)
		}
		t2 := time.Now()
		a.tree.Set(root)
		t3 := time.Now()
		a.tree.Paint(img)
		render, convert, set, paint = render+t1.Sub(t0), convert+t2.Sub(t1), set+t3.Sub(t2), paint+time.Since(t3)
	}
	t.Logf("%d processes: render %v, nodes %v, set (build+layout) %v, paint %v (each, mean of %d)",
		countProcs(a), render/n, convert/n, set/n, paint/n, n)
}

func countProcs(a *App) int {
	a.L.DoString(`__n = #require("proc").list()`)
	return int(lua.LVAsNumber(a.L.GetGlobal("__n")))
}
