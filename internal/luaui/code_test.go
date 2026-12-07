package luaui

import (
	"image"
	"testing"

	"github.com/undefinedopcode/atlantis-graphics/internal/input"
)

func TestCodeSelect(t *testing.T) {
	a := load(t, `
local ui = require("ui")
ui.run{render = function()
  return ui.code{"one\ntwo\nthree\nfour", id = "c", language = "lua", numbers = true}
end}`, Options{})
	r, _ := a.tree.Rect("c")
	lh := float32(18 * 0.78 * 1.2) // about a line; the drag spans 2-3 of them
	from := image.Pt(int(r.X0)+60, int(r.Y0+1+8+lh*1.5))
	to := image.Pt(int(r.X0)+60, int(r.Y0+1+8+lh*2.5))
	a.tree.Pointer(input.MouseDown, input.ButtonLeft, from)
	a.tree.Pointer(input.MouseDrag, input.ButtonLeft, to)
	a.tree.Pointer(input.MouseUp, input.ButtonLeft, to)
	if got := a.tree.Selection(); got != "two\nthree\n" {
		t.Fatalf("selected %q", got)
	}
	a.tree.Key(input.Key{Code: input.KeyEsc})
	if got := a.tree.Selection(); got != "" {
		t.Fatalf("after Esc %q", got)
	}
}
