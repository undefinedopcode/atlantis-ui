package luaui

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/undefinedopcode/atlantis-ui/internal/input"
	"github.com/undefinedopcode/atlantis-ui/internal/surface"
	lua "github.com/undefinedopcode/gopher-lua"
)

func writePNG(t *testing.T, path string, img image.Image) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

// canvasApp is a script with one 200x100 canvas, id "c", drawn by body.
func canvasApp(t *testing.T, body string, extra string) *App {
	t.Helper()
	return load(t, `local ui = require("ui")
`+extra+`
ui.run{render = function()
  return ui.column{ui.canvas{id = "c", width = 200, height = 100, draw = function(c)
`+body+`
  end}}
end}`, Options{})
}

// pixelAt is the canvas's pixel at x, y, as painted.
func pixelAt(t *testing.T, a *App, x, y int) color.RGBA {
	t.Helper()
	if e := a.Err(); e != "" {
		t.Fatal(e)
	}
	r, ok := a.tree.Rect("c")
	if !ok {
		t.Fatal("no canvas")
	}
	img := image.NewRGBA(image.Rect(0, 0, 800, 600))
	a.tree.Paint(img)
	return img.RGBAAt(int(r.X0)+x, int(r.Y0)+y)
}

func TestCanvasShapes(t *testing.T) {
	a := canvasApp(t, `
    c:clear("#000000")
    c:rect(10, 10, 20, 20, {fill = "#ff0000"})
    c:circle(100, 50, 10, {fill = "#00ff00"})
    c:path({150, 10, 190, 10, 170, 50}, {fill = "#0000ff"})
    c:push(); c:translate(50, 70); c:rect(0, 0, 10, 10, {fill = "#ffffff"}); c:pop()
    c:rect(0, 70, 10, 10, {stroke = "#ffff00", width = 2})
    c:line(0, 95, 200, 95, {color = "#ff00ff", width = 3})
    c:text(120, 70, "hi", {color = "#ffffff"})
    assert(c.width == 200 and c.height == 100)`, "")
	for _, tc := range []struct {
		x, y int
		want color.RGBA
	}{
		{15, 15, color.RGBA{255, 0, 0, 255}},  // the rect
		{5, 5, color.RGBA{0, 0, 0, 255}},      // cleared
		{100, 50, color.RGBA{0, 255, 0, 255}}, // the circle's middle
		{170, 20, color.RGBA{0, 0, 255, 255}}, // in the triangle
		{185, 45, color.RGBA{0, 0, 0, 255}},   // beside it
		{55, 75, color.RGBA{255, 255, 255, 255}},
		{5, 75, color.RGBA{0, 0, 0, 255}}, // a stroked rect is hollow
		{0, 75, color.RGBA{255, 255, 0, 255}},
		{100, 95, color.RGBA{255, 0, 255, 255}},
	} {
		if got := pixelAt(t, a, tc.x, tc.y); got != tc.want {
			t.Errorf("(%d, %d) is %v, want %v", tc.x, tc.y, got, tc.want)
		}
	}
}

func TestCanvasSprites(t *testing.T) {
	a := canvasApp(t, `
    c:clear("#000000")
    c:sprite(s, 10, 10, {scale = 4})
    c:sprite(s, 10, 30, {scale = 4, flip = true})
    c:sprite(s, 60, 60, {scale = 4, frame = 2, center = true})
    c:sprite(s, 100, 10, {scale = 4, angle = math.pi})`,
		`s = ui.sprite{frames = {{"ab."}, {"bb."}}, palette = {a = "#0000ff", b = "#ffffff"}}
assert(s.width == 3 and s.height == 1 and s.frames == 2)`)
	blue, white, black := color.RGBA{0, 0, 255, 255}, color.RGBA{255, 255, 255, 255}, color.RGBA{0, 0, 0, 255}
	for _, tc := range []struct {
		x, y int
		want color.RGBA
	}{
		{11, 11, blue}, {15, 11, white}, {19, 11, black}, // a, b, clear
		{11, 31, black}, {15, 31, white}, {19, 31, blue}, // flipped
		{55, 60, white},                               // frame 2, centred: from 54 to 66
		{97, 7, blue}, {93, 7, white}, {89, 7, black}, // turned about its top left: leftward and up
	} {
		if got := pixelAt(t, a, tc.x, tc.y); got != tc.want {
			t.Errorf("(%d, %d) is %v, want %v", tc.x, tc.y, got, tc.want)
		}
	}
}

func TestSpriteSheet(t *testing.T) {
	dir := t.TempDir()
	img := image.NewRGBA(image.Rect(0, 0, 4, 2))
	img.Set(2, 0, color.RGBA{255, 0, 0, 255})
	writePNG(t, filepath.Join(dir, "sheet.png"), img)
	path := filepath.Join(dir, "app.lua")
	os.WriteFile(path, []byte(`local ui = require("ui")
s = ui.sprite{src = "sheet.png", frame_width = 2, frame_height = 2}
assert(s.frames == 2 and s.width == 2)
ui.run{render = function() return ui.canvas{id = "c", width = 20, height = 20, draw = function(c)
  c:sprite(s, 0, 0, {frame = 2, scale = 2})
end} end}`), 0o644)
	a, err := Load(path, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	a.tree.Resize(800, 600, 18)
	a.rerender()
	if got := pixelAt(t, a, 1, 1); got != (color.RGBA{255, 0, 0, 255}) {
		t.Fatalf("frame 2's first pixel: %v", got)
	}
}

func TestCanvasPointer(t *testing.T) {
	a := load(t, `local ui = require("ui")
events = {}
local function log(ev) return function(x, y) events[#events + 1] = ev .. " " .. x .. " " .. y end end
ui.run{render = function()
  return ui.column{ui.canvas{id = "c", width = 200, height = 100,
    on_press = log("press"), on_drag = log("drag"), on_release = log("release")}}
end}`, Options{})
	r, _ := a.tree.Rect("c")
	at := func(x, y int) image.Point { return image.Pt(int(r.X0)+x, int(r.Y0)+y) }
	run := func(kind input.MouseKind, p image.Point) {
		if _, c := a.tree.Pointer(kind, input.ButtonLeft, p); c != nil {
			c()
		}
	}
	run(input.MouseMoved, at(5, 5)) // no on_move: nothing
	run(input.MouseDown, at(30, 40))
	run(input.MouseDrag, at(250, 40)) // outside: still its
	run(input.MouseUp, at(250, 40))
	run(input.MouseDown, at(500, 500)) // not on it
	got := []string{}
	ev := a.L.GetGlobal("events").(*lua.LTable)
	for i := 1; i <= ev.MaxN(); i++ {
		got = append(got, ev.RawGetInt(i).String())
	}
	want := "press 30 40|drag 250 40|release 250 40"
	if strings.Join(got, "|") != want {
		t.Fatalf("events %q, want %q", strings.Join(got, "|"), want)
	}
}

func TestCanvasAnimates(t *testing.T) {
	a := load(t, `local ui = require("ui")
frames, last = 0, 0
ui.run{render = function()
  return ui.canvas{id = "c", width = 50, height = 50, animate = true, fps = 10, draw = function(c)
    frames = frames + 1
    last = c.time
    c:rect(0, 0, 10 + frames, 10, {fill = "accent"})
  end}
end}`, Options{})
	a.SnapshotAfter(surface.Geometry{Cols: 20, Rows: 5, CellW: 9, CellH: 18}, time.Second)
	if e := a.Err(); e != "" {
		t.Fatal(e)
	}
	if f := num(a, "frames"); f < 10 || f > 14 {
		t.Fatalf("%v frames in a second at 10 a second", f)
	}
	if l := num(a, "last"); l < 0.95 || l > 1.0001 {
		t.Fatalf("last drawn at %v s", l)
	}
	// Drawn again: what changed is given to repaint.
	if len(a.tree.Animate()) == 0 {
		t.Fatal("a changed frame gave nothing to repaint")
	}
}

func TestCanvasErrors(t *testing.T) {
	a := canvasApp(t, `c:rect(0, 0, 10, 10, {fill = "nope"})`, "")
	if e := a.Err(); !strings.Contains(e, "nope") || !strings.Contains(e, "app.lua:") {
		t.Fatalf("a bad colour: %q", e)
	}
	b := load(t, `local ui = require("ui")
ui.run{render = function() return ui.canvas{draw = function(c) c:pop() end} end}`, Options{})
	if e := b.Err(); !strings.Contains(e, "pop without push") {
		t.Fatalf("pop: %q", e)
	}
	path := filepath.Join(t.TempDir(), "s.lua")
	os.WriteFile(path, []byte(`local ui = require("ui")
ui.sprite{"ax", palette = {a = "#fff"}}
ui.run{render = function() return ui.label{"x"} end}`), 0o644)
	if _, err := Load(path, Options{}); err == nil || !strings.Contains(err.Error(), `no colour for "x"`) {
		t.Fatalf("a sprite with no colour for a character: %v", err)
	}
}

// Drawing on a canvas after its draw returned is refused.
func TestCanvasKeptRefused(t *testing.T) {
	a := canvasApp(t, `kept = c`, "")
	err := a.L.DoString(`kept:rect(0, 0, 1, 1)`)
	if err == nil || !strings.Contains(err.Error(), "after its draw returned") {
		t.Fatalf("drawing later: %v", err)
	}
}
