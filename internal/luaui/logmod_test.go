package luaui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	lua "github.com/undefinedopcode/gopher-lua"

	"github.com/undefinedopcode/atlantis-ui/internal/surface"
)

const logScript = `
local ui, log = require("ui"), require("log")
l = log.new{max = 100}
ok, why = l:follow(arg[1])
l:append("ERROR first", "INFO second")
ui.run{render = function()
  return ui.log{id = "log", source = l, filter = "error", marks = {{"ERROR", "red"}}, numbers = true}
end}
`

func TestLogModule(t *testing.T) {
	dir := t.TempDir()
	named := filepath.Join(dir, "named.log")
	os.WriteFile(named, []byte("ERROR from the file\nINFO also\n"), 0o644)

	// Named after the script: may be followed.
	a := load(t, logScript, Options{Args: []string{named}})
	if a.L.GetGlobal("ok") != lua.LTrue {
		t.Fatalf("refused: %v", a.L.GetGlobal("why"))
	}
	if s := lua.LVAsString(a.L.GetGlobal("arg").(*lua.LTable).RawGetInt(1)); s != named {
		t.Fatalf("arg[1] = %q", s)
	}
	a.Snapshot(surface.Geometry{Cols: 80, Rows: 24, CellW: 9, CellH: 18})
	if n := a.tree.Shown("log"); n != 2 { // "ERROR first" and the file's
		t.Fatalf("%d shown", n)
	}
	a.L.DoString(`n_all, n_err, n_fold = #l, l:count("ERROR"), l:count("error", true)`)
	for k, want := range map[string]int{"n_all": 4, "n_err": 2, "n_fold": 2} {
		if got := int(lua.LVAsNumber(a.L.GetGlobal(k))); got != want {
			t.Errorf("%s = %d, want %d", k, got, want)
		}
	}

	// Not named, not --unsafe: refused; and run only as exec.allow lists.
	other := filepath.Join(dir, "other.log")
	b := load(t, strings.Replace(logScript, "arg[1]", "'"+other+"'", 1), Options{Args: []string{named}})
	if b.L.GetGlobal("ok") != lua.LNil || !strings.Contains(lua.LVAsString(b.L.GetGlobal("why")), "command line") {
		t.Fatalf("followed %s: %v %v", other, b.L.GetGlobal("ok"), b.L.GetGlobal("why"))
	}
	// In a folder named after the script: may be followed.
	c := load(t, strings.Replace(logScript, "arg[1]", "'"+other+"'", 1), Options{Args: []string{dir}})
	if c.L.GetGlobal("ok") != lua.LTrue {
		t.Fatalf("refused in a named folder: %v", c.L.GetGlobal("why"))
	}
	b.L.DoString(`run_ok, run_why = l:run{"journalctl", "-f"}`)
	if b.L.GetGlobal("run_ok") != lua.LNil || !strings.Contains(lua.LVAsString(b.L.GetGlobal("run_why")), "exec.allow") {
		t.Fatalf("run without exec.allow: %v %v", b.L.GetGlobal("run_ok"), b.L.GetGlobal("run_why"))
	}
}
