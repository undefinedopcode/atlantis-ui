package luaui

import (
	"bytes"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/undefinedopcode/atlantis-graphics/internal/input"
	"github.com/undefinedopcode/atlantis-graphics/internal/layout"
)

func load(t *testing.T, src string, o Options) *App {
	t.Helper()
	path := filepath.Join(t.TempDir(), "app.lua")
	os.WriteFile(path, []byte(src), 0o644)
	a, err := Load(path, o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Close)
	a.tree.Resize(800, 600, 18)
	a.rerender()
	return a
}

func click(t *testing.T, a *App, id string) {
	t.Helper()
	r, ok := a.tree.Rect(id)
	if !ok {
		t.Fatalf("no node %q", id)
	}
	p := image.Pt(int(r.X0+r.X1)/2, int(r.Y0+r.Y1)/2)
	a.tree.Pointer(input.MouseDown, input.ButtonLeft, p)
	_, c := a.tree.Pointer(input.MouseUp, input.ButtonLeft, p)
	if c == nil {
		t.Fatalf("%q didn't click", id)
	}
	c()
}

const counter = `
local ui = require("ui")
local n = 0
ui.run{render = function()
  return ui.column{padding = 24, gap = {8, 12},
    ui.label{"Clicked " .. n .. " times", id = "count"},
    ui.row{gap = 8,
      ui.button{"Add", id = "add", primary = true, on_click = function() n = n + 1 end},
      n > 0 and ui.button{"Reset", id = "reset", on_click = function() n = 0 end},
    },
    "a plain string is a label",
  }
end}
`

func TestCounter(t *testing.T) {
	a := load(t, counter, Options{})
	if got := a.tree.Find("count").Text; got != "Clicked 0 times" {
		t.Fatalf("label %q", got)
	}
	if a.tree.Find("reset") != nil {
		t.Fatal("reset shown before any clicks (false should be left out)")
	}
	click(t, a, "add")
	click(t, a, "add")
	if got := a.tree.Find("count").Text; got != "Clicked 2 times" {
		t.Fatalf("label %q after two clicks", got)
	}
	click(t, a, "reset")
	if got := a.tree.Find("count").Text; got != "Clicked 0 times" {
		t.Fatalf("label %q after reset", got)
	}
	if a.tree.Find("add").Props.Primary != true {
		t.Fatal("primary lost")
	}
}

func TestPropsConvert(t *testing.T) {
	a := load(t, `
local ui = require("ui")
ui.run(function()
  return ui.grid{id = "g", columns = {"1fr", 120, "25%", "auto"}, rows = 2, padding = {4, 8},
    width = "50%", bg = "#123", border = "accent", radius = 6,
    ui.label{"x", id = "l", column = 2, row_span = 2, style = "dim", nowrap = true, size = 20, color = "#11223380"},
  }
end)`, Options{})
	g := a.tree.Find("g").Props
	if len(g.Columns) != 4 || g.Columns[0].Kind != layout.TrackFr || g.Columns[1].Value != 120 ||
		g.Columns[2].Value != 0.25 || g.Columns[3].Kind != layout.TrackAuto || len(g.Rows) != 2 {
		t.Fatalf("tracks %+v %+v", g.Columns, g.Rows)
	}
	if *g.Padding != (layout.Edges{Top: 4, Bottom: 4, Left: 8, Right: 8}) || g.Width.Kind != layout.DimPercent || g.Width.Value != 0.5 {
		t.Fatalf("padding %+v width %+v", *g.Padding, g.Width)
	}
	if g.BG.R != 0x11 || g.BG.B != 0x33 || *g.Border != a.tree.Theme.Accent || *g.Radius != 6 {
		t.Fatalf("look %+v %+v", *g.BG, *g.Border)
	}
	l := a.tree.Find("l").Props
	if l.Column != 2 || l.RowSpan != 2 || l.Style != "dim" || !l.NoWrap || l.Size != 20 || l.Color.A != 0x80 {
		t.Fatalf("label %+v", l)
	}
}

func TestErrorsAreShownNotFatal(t *testing.T) {
	var log bytes.Buffer
	a := load(t, `
local ui = require("ui")
local broken = false
ui.run{render = function()
  if broken then error("boom") end
  return ui.column{ui.button{"Break", id = "b", on_click = function() broken = true end}}
end}`, Options{Log: &log})
	click(t, a, "b")
	if !strings.Contains(a.errMsg, "boom") || !strings.Contains(log.String(), "boom") {
		t.Fatalf("error %q, log %q", a.errMsg, log.String())
	}
	if a.tree.Find("b") != nil {
		t.Fatal("the broken UI is still up")
	}

	b := load(t, `local ui = require("ui"); ui.run(function() return ui.column{ui.row{wdith = 3}} end)`, Options{})
	if !strings.Contains(b.errMsg, "wdith: unknown field") {
		t.Fatalf("a misspelt field: %q", b.errMsg)
	}
}

func TestGuards(t *testing.T) {
	var log bytes.Buffer
	a := load(t, `
local ui = require("ui")
print("hello", 42)
local leaked = os.remove ~= nil or io ~= nil
ui.run(function() return ui.label{tostring(leaked), id = "l"} end)`, Options{Log: &log})
	if log.String() != "hello\t42\n" {
		t.Fatalf("print went to %q", log.String())
	}
	if a.tree.Find("l").Text != "false" {
		t.Fatal("os.remove or io is there without --unsafe")
	}

	path := filepath.Join(t.TempDir(), "app.lua")
	os.WriteFile(path, []byte(`require("ui").run(function() return "x" end)`), 0o644)
	if _, err := Load(path, Options{}); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(path, []byte(`local x = 1`), 0o644)
	if _, err := Load(path, Options{}); err == nil || !strings.Contains(err.Error(), "ui.run") {
		t.Fatalf("a script without ui.run: %v", err)
	}
	u := load(t, `
local ui = require("ui")
local ok, err = pcall(io.read)
ui.run(function() return ui.label{tostring(err), id = "l"} end)`, Options{Unsafe: true})
	if !strings.Contains(u.tree.Find("l").Text, "stdin is the UI's input") {
		t.Fatalf("io.read: %q", u.tree.Find("l").Text)
	}
}

func TestKeyNames(t *testing.T) {
	for k, want := range map[input.Key]string{
		input.Char('a'): "a",
		input.Char('A'): "A",
		{Code: input.KeyChar, Rune: 's', Mods: input.Ctrl}: "ctrl+s",
		{Code: input.KeyChar, Rune: ' '}:                   "space",
		{Code: input.KeyUp, Mods: input.Shift | input.Alt}: "alt+shift+up",
		{Code: input.KeyF, F: 5}:                           "f5",
		{Code: input.KeyBackTab, Mods: input.Shift}:        "backtab",
		{Code: input.KeyEnter}:                             "enter",
	} {
		if got := KeyName(k); got != want {
			t.Errorf("%+v: %q, want %q", k, got, want)
		}
	}
}

func TestInputAndScrollFromLua(t *testing.T) {
	a := load(t, `
local ui = require("ui")
local items, draft = {}, ""
ui.run(function()
  local rows = {}
  for i, s in ipairs(items) do rows[i] = ui.label{s, id = "item" .. i} end
  return ui.column{padding = 10, gap = 8,
    ui.scroll{id = "list", height = 120, follow = true, children = rows},
    ui.row{gap = 8,
      ui.input{id = "draft", value = draft, placeholder = "New item",
        on_change = function(s) draft = s end,
        on_submit = function(s) table.insert(items, s); draft = "" end},
    },
  }
end)`, Options{})
	a.tree.Key(input.Key{Code: input.KeyTab})
	for i := range 12 {
		for _, r := range "item" {
			_, c, _ := a.tree.Key(input.Char(r))
			c()
		}
		_, c, _ := a.tree.Key(input.Char(rune('a' + i)))
		c()
		_, c, _ = a.tree.Key(input.Key{Code: input.KeyEnter})
		c()
	}
	if n := a.tree.Find("item12"); n == nil || n.Text != "iteml" {
		t.Fatalf("item 12: %+v", n)
	}
	if v := a.tree.Find("draft").Props.Value; v == nil || *v != "" {
		t.Fatal("the draft wasn't cleared on submit")
	}
	r12, _ := a.tree.Rect("item12")
	l, _ := a.tree.Rect("list")
	if r12.Y1 > l.Y1 || r12.Y0 < l.Y0 {
		t.Fatalf("follow: the newest item %v isn't in view %v", r12, l)
	}
}

func TestTableFromLua(t *testing.T) {
	a := load(t, `
local ui = require("ui")
local picked, opened = 2, nil
ui.run(function()
  return ui.column{
    ui.label{"picked " .. picked .. " opened " .. tostring(opened), id = "state"},
    ui.table{id = "files", header = {"Name", "Size", "Dir"}, columns = {"1fr", 80, 50},
      rows = {{"a", 1, false}, {"b", 2.5, true}, {"c"}},
      selected = picked,
      on_select = function(i) picked = i end,
      on_activate = function(i) opened = i end},
  }
end)`, Options{})
	if a.tree.Selected("files") != 1 {
		t.Fatalf("selected %d", a.tree.Selected("files"))
	}
	a.tree.Key(input.Key{Code: input.KeyTab})
	for _, k := range []input.Key{{Code: input.KeyDown}, {Code: input.KeyEnter}} {
		_, c, _ := a.tree.Key(k)
		c()
	}
	if got := a.tree.Find("state").Text; got != "picked 3 opened 3" {
		t.Fatalf("%q", got)
	}
}

func TestTerminalTheme(t *testing.T) {
	src := `
local ui = require("ui")
ui.run{theme = {warning = "#ff0000"}, render = function() return ui.label{"x", bg = "accent", id = "x"} end}`
	a := load(t, src, Options{})
	a.palette.Set("11;rgb:ffff/ffff/ffff")
	a.palette.Set("4;4;rgb:00/00/80")
	a.palette.Set("4;3;rgb:80/80/00")
	a.applyPalette()
	a.rerender()
	th := a.tree.Theme
	if th.BG != (color.RGBA{255, 255, 255, 255}) || th.Accent != (color.RGBA{0, 0, 0x80, 255}) {
		t.Fatalf("bg %v accent %v", th.BG, th.Accent)
	}
	if th.Warning != (color.RGBA{255, 0, 0, 255}) {
		t.Fatalf("the script's warning lost to the terminal's: %v", th.Warning)
	}
	if bg := a.tree.Find("x").Props.BG; bg == nil || *bg != th.Accent {
		t.Fatal("a named colour isn't the terminal's")
	}
}

// A call ending a node's table after named fields is that field's value,
// not a child too (fixed in atlantis's gopher-lua, v1.1.2-atlantis.1).
func TestCallEndingTable(t *testing.T) {
	a := load(t, `local ui = require("ui")
local function s() return {40, 41} end
ui.run{render = function() return ui.grid{ui.stat{"Load", value = "x", values = s()}} end}`, Options{})
	if e := a.Err(); e != "" {
		t.Fatal(e)
	}
}
