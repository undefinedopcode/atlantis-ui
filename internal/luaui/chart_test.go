package luaui

import (
	"image"
	"image/png"
	"os"
	"testing"

	"github.com/undefinedopcode/atlantis-graphics/internal/input"
)

const chartScript = `
local ui = require("ui")
local a, b, labels = {}, {}, {}
for i = 1, 40 do
  a[i] = 50 + 30 * math.sin(i / 5)
  b[i] = (i % 9 == 0) and "gap" or 20 + i
  labels[i] = string.format("%02d:00", i % 24)
end
ui.run{render = function()
  return ui.column{padding = 20, gap = 10,
    ui.chart{id = "line", kind = "area", labels = labels, unit = "%", height = 220,
      series = {{name = "Busy", values = a}, {name = "Queue", values = b}}},
    ui.row{gap = 10, height = 200,
      ui.chart{id = "bars", kind = "bar", labels = {"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"}, grow = 1,
        height = 200, series = {{name = "4xx", values = {310, 280, 420, 390, 450, 160, 140}},
                                {name = "5xx", values = {20, 45, 12, 80, 30, 5, 9}}}},
      ui.donut{"Total", id = "donut", values = {5, 3, 2}, labels = {"A", "B", "C"}, grow = 1, height = 200},
    },
  }
end}
`

func TestCharts(t *testing.T) {
	a := load(t, chartScript, Options{})
	a.tree.Resize(1000, 520, 18)
	a.rerender()
	r, ok := a.tree.Rect("line")
	if !ok {
		t.Fatal("no chart")
	}
	// The pointer over the chart's middle: a readout, painted.
	p := image.Pt(int(r.X0+r.X1)/2, int(r.Y0+r.Y1)/2)
	dirty, _ := a.tree.Pointer(input.MouseMoved, 0, p)
	if len(dirty) == 0 {
		t.Fatal("moving over the chart repaints nothing")
	}
	if again, _ := a.tree.Pointer(input.MouseMoved, 0, p.Add(image.Pt(1, 0))); len(again) != 0 {
		t.Fatal("moving within a point repaints")
	}
	img := image.NewRGBA(image.Rect(0, 0, 1000, 520))
	a.Paint(img)
	if path := os.Getenv("ATLUI_SHOT"); path != "" {
		f, _ := os.Create(path)
		png.Encode(f, img)
		f.Close()
	}
	// Off the chart, the readout goes.
	if d, _ := a.tree.Pointer(input.MouseMoved, 0, image.Pt(2, 2)); len(d) == 0 {
		t.Fatal("leaving the chart repaints nothing")
	}
}
