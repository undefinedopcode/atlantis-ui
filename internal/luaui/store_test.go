package luaui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	lua "github.com/undefinedopcode/gopher-lua"
)

// TestMain keeps tests' stores out of the real state folder.
func TestMain(m *testing.M) {
	dir, _ := os.MkdirTemp("", "atlui-state")
	os.Setenv("XDG_STATE_HOME", dir)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

func TestStore(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(t.TempDir(), "app.lua")
	open := func(src string) *App {
		os.WriteFile(script, []byte(`local store = require("store")
local ui = require("ui")
`+src+`
ui.run{render = function() return ui.label{"x"} end}`), 0o644)
		a, err := Load(script, Options{StateDir: dir})
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	a := open(`
store.set("tab", 3)
store.set("filters", {level = "error", hosts = {"a", "b"}})
store.set("gone", true)
store.set("gone", nil)
local f = store.get("filters")
f.level = "changed" -- a copy: not kept
missing = store.get("nope", "dflt")
file = store.file`)
	if lua.LVAsString(a.L.GetGlobal("missing")) != "dflt" {
		t.Fatal("no default")
	}
	file := lua.LVAsString(a.L.GetGlobal("file"))
	if !strings.HasPrefix(file, dir) || !strings.HasPrefix(filepath.Base(file), "app-") {
		t.Fatalf("file %s", file)
	}
	a.Close()

	b := open(`
tab = store.get("tab")
level = store.get("filters").level
host2 = store.get("filters").hosts[2]
gone = store.get("gone")
keys = table.concat(store.keys(), ",")`)
	for k, want := range map[string]string{"tab": "3", "level": "error", "host2": "b", "keys": "filters,tab"} {
		if got := lua.LVAsString(b.L.GetGlobal(k)); got != want {
			t.Errorf("%s = %q, want %q", k, got, want)
		}
	}
	if b.L.GetGlobal("gone") != lua.LNil {
		t.Error("a removed key came back")
	}
	// Written a moment after a change, without closing.
	b.L.DoString(`require("store").set("tab", 4)`)
	time.Sleep(storeDelay + 300*time.Millisecond)
	if data, _ := os.ReadFile(file); !strings.Contains(string(data), `"tab": 4`) {
		t.Fatalf("not written: %s", data)
	}
	// Too big, a function: refused.
	if err := b.L.DoString(`require("store").set("big", string.rep("x", 5 * 1024 * 1024))`); err == nil {
		t.Error("5 MB was taken")
	}
	if err := b.L.DoString(`require("store").set("f", function() end)`); err == nil {
		t.Error("a function was taken")
	}
	b.L.DoString(`require("store").clear()`)
	b.Close()
	if data, _ := os.ReadFile(file); strings.TrimSpace(string(data)) != "{}" {
		t.Fatalf("after clear: %s", data)
	}

	// A broken file is set aside, not written over.
	os.WriteFile(file, []byte("{not json"), 0o600)
	c := open(`tab = store.get("tab", "none")`)
	if lua.LVAsString(c.L.GetGlobal("tab")) != "none" {
		t.Fatal("read a broken file")
	}
	c.Close()
	if _, err := os.Stat(file + ".bad"); err != nil {
		t.Fatal("the broken file wasn't kept aside")
	}
}

func TestStoreKeep(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(t.TempDir(), "keep.lua")
	os.WriteFile(script, []byte(`local store = require("store")
local ui = require("ui")
prefs = store.keep("prefs", {tab = 1, sidebar = true, collapsed = {}})
ui.run{render = function() return ui.label{"x"} end}`), 0o644)
	open := func() *App {
		a, err := Load(script, Options{StateDir: dir})
		if err != nil {
			t.Fatal(err)
		}
		a.tree.Resize(400, 300, 18)
		a.rerender()
		return a
	}
	a := open()
	a.L.DoString(`prefs.tab = 3; prefs.sidebar = false; prefs.collapsed.core = true`)
	a.rerender() // as after a handler
	a.Close()
	b := open()
	defer b.Close()
	b.L.DoString(`tab, sidebar, core = prefs.tab, prefs.sidebar, prefs.collapsed.core`)
	if lua.LVAsString(b.L.GetGlobal("tab")) != "3" || b.L.GetGlobal("sidebar") != lua.LFalse || b.L.GetGlobal("core") != lua.LTrue {
		t.Fatalf("kept: %v %v %v", b.L.GetGlobal("tab"), b.L.GetGlobal("sidebar"), b.L.GetGlobal("core"))
	}
}
