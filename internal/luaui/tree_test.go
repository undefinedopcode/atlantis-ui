package luaui

import (
	"os"
	"path/filepath"
	"testing"

	lua "github.com/undefinedopcode/gopher-lua"

	"github.com/undefinedopcode/atlantis-graphics/internal/input"
)

func TestTreeFiles(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "sub"), 0o755)
	os.WriteFile(filepath.Join(dir, "sub", "inner.txt"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(dir, "top.txt"), []byte("hello"), 0o644)
	a := load(t, `
local ui, fs = require("ui"), require("fs")
local listed = {}
listed[arg[1]] = fs.list(arg[1])
refused, why = fs.list("/etc")
local function items(d)
  if not listed[d] then return true end
  local out = {}
  for _, e in ipairs(listed[d]) do
    out[#out + 1] = {e.name, id = e.path, children = e.dir and items(e.path) or nil}
  end
  return out
end
ui.run{render = function()
  return ui.tree{id = "t", items = items(arg[1]), selected = sel,
    on_select = function(id) sel = id end,
    on_expand = function(id, open) if open then listed[id] = fs.list(id) end end,
    on_activate = function(id) opened = id end}
end}`, Options{Args: []string{dir}})
	if a.L.GetGlobal("refused") != lua.LNil {
		t.Fatal("listed /etc without it being named")
	}
	a.tree.Key(input.Key{Code: input.KeyTab}) // focus the tree
	for _, k := range []input.KeyCode{input.KeyDown, input.KeyRight, input.KeyRight, input.KeyEnter} {
		_, c, _ := a.tree.Key(input.Key{Code: k})
		if c != nil {
			c()
		}
	}
	if got := lua.LVAsString(a.L.GetGlobal("opened")); got != filepath.Join(dir, "sub", "inner.txt") {
		t.Fatalf("opened %q, selected %q", got, lua.LVAsString(a.L.GetGlobal("sel")))
	}
}
