package luaui

import (
	"image"
	"testing"

	"github.com/undefinedopcode/atlantis-graphics/internal/input"
)

func TestStatus(t *testing.T) {
	a := load(t, `
local ui = require("ui")
for i = 1, 7 do ui.toast("note " .. i) end
local closed = ui.toast("last", {title = "Saved", kind = "success", duration = 0})
ui.run{render = function()
  return ui.column{padding = 20, gap = 10,
    ui.row{ui.badge{"ok", id = "b", kind = "success", dot = true}},
    ui.stat{"CPU", id = "s", value = 42, delta = "-3%", good = "down", values = {1, 2, 3}},
  }
end}`, Options{})
	a.tree.Resize(800, 600, 18)
	a.rerender()
	if got := len(a.tree.Toasts); got != maxToasts {
		t.Fatalf("%d toasts shown, want %d", got, maxToasts)
	}
	if a.tree.Toasts[maxToasts-1].Title != "Saved" {
		t.Fatalf("the newest toast is %+v", a.tree.Toasts[maxToasts-1])
	}
	if _, ok := a.tree.Rect("b"); !ok {
		t.Fatal("no badge")
	}
	if r, ok := a.tree.Rect("s"); !ok || r.Y1-r.Y0 < 60 {
		t.Fatalf("stat tile %v", r)
	}
	// Press the newest toast (bottom right): it goes.
	p := image.Pt(800-40, 600-30)
	a.tree.Pointer(input.MouseDown, input.ButtonLeft, p)
	_, c := a.tree.Pointer(input.MouseUp, input.ButtonLeft, p)
	if c == nil {
		t.Fatal("a toast press gave nothing")
	}
	c()
	if len(a.tree.Toasts) != maxToasts-1 || a.tree.Toasts[len(a.tree.Toasts)-1].Text != "note 7" {
		t.Fatalf("after closing: %+v", a.tree.Toasts)
	}
}

func TestStatBadGood(t *testing.T) {
	a := load(t, `local ui = require("ui")
ui.run{render = function() return ui.stat{"x", value = 1, good = "sideways"} end}`, Options{})
	a.tree.Resize(400, 300, 18)
	a.rerender()
	if a.errMsg == "" {
		t.Fatal("good = sideways was accepted")
	}
}
