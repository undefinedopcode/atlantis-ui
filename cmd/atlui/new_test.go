package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/undefinedopcode/atlantis-graphics/internal/luaui"
	"github.com/undefinedopcode/atlantis-graphics/internal/surface"
)

// TestNew writes each kind and runs it: loaded, rendered big and small,
// without an error.
func TestNew(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	for _, kind := range kinds() {
		name := "my-" + kind
		if err := newScript([]string{name, "--kind", kind}, io.Discard); err != nil {
			t.Fatal(err)
		}
		file := filepath.Join(dir, name+".lua")
		src, _ := os.ReadFile(file)
		if strings.Contains(string(src), "{{") {
			t.Fatalf("%s: a placeholder left", kind)
		}
		if !strings.Contains(string(src), "My "+kind) {
			t.Fatalf("%s: no title", kind)
		}
		// Unsafe: past the permission screen, to run the tool's command.
		app, err := luaui.Load(file, luaui.Options{Unsafe: true})
		if err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		for _, g := range []surface.Geometry{{Cols: 120, Rows: 40, CellW: 9, CellH: 18}, {Cols: 50, Rows: 20, CellW: 9, CellH: 18}} {
			app.Snapshot(g)
			if e := app.Err(); e != "" {
				t.Fatalf("%s at %dx%d: %s", kind, g.Cols, g.Rows, e)
			}
		}
		app.Close()
	}
	// Never written over.
	if err := newScript([]string{"my-app"}, io.Discard); err == nil {
		t.Fatal("wrote over my-app.lua")
	}
	if err := newScript([]string{"x", "--kind", "nope"}, io.Discard); err == nil {
		t.Fatal("took a kind that isn't")
	}
}
