package luaui

import (
	"image"
	"image/png"
	"os"
	"testing"

	lua "github.com/undefinedopcode/gopher-lua"

	"github.com/undefinedopcode/atlantis-graphics/internal/input"
)

const widgetsScript = `
local ui = require("ui")
on, tab, pick = false, 1, nil
ui.run{render = function()
  return ui.column{padding = 20, gap = 10,
    ui.tabs{id = "tabs", items = {"One", "Two", "Three"}, selected = tab, on_select = function(i) tab = i end},
    ui.checkbox{"Check", id = "check", checked = on, on_change = function(v) on = v end},
    ui.select{id = "pick", items = {"Red", "Green", "Blue"}, selected = pick, placeholder = "Colour",
      on_select = function(i) pick = i end},
    ui.button{"Below", id = "below", on_click = function() below = true end},
    ui.progress{value = 0.5},
    ui.sparkline{values = {1, 3, 2, 5}, min = 0},
  }
end}
`

func num(a *App, name string) float64 { return float64(lua.LVAsNumber(a.L.GetGlobal(name))) }

func key(a *App, code input.KeyCode) {
	_, c, _ := a.tree.Key(input.Key{Code: code})
	if c != nil {
		c()
	}
}

func TestWidgets(t *testing.T) {
	a := load(t, widgetsScript, Options{})
	click(t, a, "check")
	click(t, a, "check")
	click(t, a, "check")
	if a.L.GetGlobal("on") != lua.LTrue {
		t.Fatal("three clicks didn't check it")
	}
	click(t, a, "tabs.tab2")
	if num(a, "tab") != 3 {
		t.Fatalf("tab %v", num(a, "tab"))
	}
	key(a, input.KeyLeft) // the focused tab's neighbour
	if num(a, "tab") != 2 || a.tree.Focused() != "tabs.tab1" {
		t.Fatalf("tab %v, focus %q", num(a, "tab"), a.tree.Focused())
	}

	// The select opens over the button below it, and a choice closes it.
	click(t, a, "pick")
	opts := a.tree.PopupOptions()
	if len(opts) != 3 {
		t.Fatalf("%d options", len(opts))
	}
	below, _ := a.tree.Rect("below")
	if !opts[0].Overlaps(below) {
		t.Fatal("the popup doesn't cover what's below the select")
	}
	if path := os.Getenv("ATLUI_SHOT"); path != "" {
		img := image.NewRGBA(image.Rect(0, 0, 800, 600))
		a.Paint(img)
		f, _ := os.Create(path)
		png.Encode(f, img)
		f.Close()
	}
	// A press on the popup over the button picks, not clicks the button.
	pt := opts[1].Center()
	a.tree.Pointer(input.MouseDown, input.ButtonLeft, pt)
	_, c := a.tree.Pointer(input.MouseUp, input.ButtonLeft, pt)
	if c == nil {
		t.Fatal("an option didn't click")
	}
	c()
	if num(a, "pick") != 2 || a.L.GetGlobal("below") != lua.LNil || len(a.tree.PopupOptions()) != 0 {
		t.Fatalf("pick %v, below %v, %d options showing", num(a, "pick"), a.L.GetGlobal("below"), len(a.tree.PopupOptions()))
	}
	// Keys: arrows choose while it's closed; Enter opens, Down and Enter
	// choose the next; Esc closes.
	if a.tree.Focused() != "pick" {
		t.Fatalf("focus %q", a.tree.Focused())
	}
	key(a, input.KeyUp)
	if num(a, "pick") != 1 {
		t.Fatalf("up: pick %v", num(a, "pick"))
	}
	key(a, input.KeyEnter)
	key(a, input.KeyDown)
	key(a, input.KeyDown)
	key(a, input.KeyEnter)
	if num(a, "pick") != 3 || len(a.tree.PopupOptions()) != 0 {
		t.Fatalf("keys: pick %v", num(a, "pick"))
	}
	key(a, input.KeyEnter)
	key(a, input.KeyEsc)
	if len(a.tree.PopupOptions()) != 0 || a.tree.Focused() != "pick" {
		t.Fatal("esc didn't close it")
	}
	// A press elsewhere closes it, and still clicks what's there.
	click(t, a, "pick")
	click(t, a, "check")
	if len(a.tree.PopupOptions()) != 0 || a.L.GetGlobal("on") != lua.LFalse {
		t.Fatal("a press outside")
	}
}
