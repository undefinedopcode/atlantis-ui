package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/undefinedopcode/atlantis-ui/internal/luaui"
	"github.com/undefinedopcode/atlantis-ui/internal/surface"
)

const watched = `
local ui = require("ui")
local state = require("store").keep("s", {n = 0})
ui.run(function()
  return ui.button{"%s " .. state.n, id = "b", on_click = function() state.n = state.n + 1 end}
end)`

func TestWatchReload(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "app.lua")
	write := func(s string) {
		os.WriteFile(path, []byte(s), 0o644)
		// A later time, as a save a moment after would have.
		later := time.Now().Add(time.Duration(len(s)) * time.Second)
		os.Chtimes(path, later, later)
	}
	write(strings.Replace(watched, "%s", "one", 1))
	w := newWatcher(path, luaui.Options{NoAtlantis: true, StateDir: filepath.Join(dir, "state")})
	defer w.Close()
	g := surface.Geometry{Cols: 40, Rows: 10, CellW: 9, CellH: 18}
	label := func() string { w.app.Snapshot(g); return w.app.Text("b") }
	if got := label(); got != "one 0" {
		t.Fatalf("first: %q", got)
	}
	w.app.Click("b")
	before := stamp(path)

	write(strings.Replace(watched, "%s", "two", 1))
	if stamp(path) == before {
		t.Fatal("the stamp didn't change")
	}
	w.reload()
	if got := label(); got != "two 1" {
		t.Fatalf("reloaded: %q (what was kept should carry over)", got)
	}

	write("local ui = require('ui') ui.run(function( end)")
	w.reload()
	w.app.Snapshot(g)
	if !strings.Contains(w.app.Err(), "app.lua") {
		t.Fatalf("a broken save: err %q", w.app.Err())
	}

	write(strings.Replace(watched, "%s", "three", 1))
	w.reload()
	if got := label(); got != "three 1" {
		t.Fatalf("fixed: %q", got)
	}
}

func TestStampSkipsTests(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "app.lua")
	os.WriteFile(path, []byte("x"), 0o644)
	s := stamp(path)
	os.WriteFile(filepath.Join(dir, "app_test.lua"), []byte("x"), 0o644)
	if stamp(path) != s {
		t.Fatal("a test file reloads the app")
	}
	os.WriteFile(filepath.Join(dir, "lib.lua"), []byte("x"), 0o644)
	if stamp(path) == s {
		t.Fatal("a module beside it doesn't")
	}
}
