package luaui

import (
	"testing"
	"time"

	"github.com/undefinedopcode/atlantis-ui/internal/surface"
	lua "github.com/undefinedopcode/gopher-lua"
)

// SnapshotAfter runs timers, and timers they start, up to its time.
func TestSnapshotAfter(t *testing.T) {
	a := load(t, `local ui = require("ui")
ticks, later, loaded = 0, false, false
ui.after(0, function()
  loaded = true
  ui.after(500, function() later = true end)
end)
ui.every(1000, function() ticks = ticks + 1 end)
ui.run{render = function() return ui.label{loaded and "loaded" or "loading"} end}`, Options{})
	a.SnapshotAfter(surface.Geometry{Cols: 40, Rows: 10, CellW: 9, CellH: 18}, 2500*time.Millisecond)
	if e := a.Err(); e != "" {
		t.Fatal(e)
	}
	g := a.L.GetGlobal
	if g("loaded").String() != "true" || g("later").String() != "true" || g("ticks").String() != "2" {
		t.Fatalf("loaded %v, later %v, ticks %v; want true, true, 2", g("loaded"), g("later"), g("ticks"))
	}
	if !a.tree.HasText("loaded") {
		t.Fatal(`want "loaded" on screen`)
	}
}

// A timer of a millisecond doesn't run forever.
func TestSnapshotAfterBounded(t *testing.T) {
	a := load(t, `local ui = require("ui")
n = 0
ui.every(1, function() n = n + 1 end)
ui.run{render = function() return ui.label{"x"} end}`, Options{})
	a.SnapshotAfter(surface.Geometry{Cols: 20, Rows: 5, CellW: 9, CellH: 18}, time.Hour)
	if n, _ := a.L.GetGlobal("n").(lua.LNumber); n != maxSimFires {
		t.Fatalf("%v ticks; want %d", n, maxSimFires)
	}
}
