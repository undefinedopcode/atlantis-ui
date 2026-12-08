package luaui

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestDroppedPaths(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a file.txt")
	b := filepath.Join(dir, "it's.png")
	os.WriteFile(a, nil, 0o644)
	os.WriteFile(b, nil, 0o644)
	for _, c := range []struct {
		text string
		want []string
	}{
		{filepath.Join(dir, `a\ file.txt`), []string{a}},
		{"'" + a + "' \"" + b + "\"", []string{a, b}},
		{"'" + dir + `/it'\''s.png'`, []string{b}},
		{"file://" + filepath.ToSlash(dir) + "/a%20file.txt\n", []string{a}},
		{a + "\n" + b + "\n", []string{a, b}}, // a path a line, unquoted
		{"hello world", nil},
		{"'" + a + "' /nowhere/at/all", nil}, // one isn't a file: not a drop
		{"a\\ file.txt", nil},                // relative
		{"'" + a, nil},                       // a quote left open
		{"", nil},
	} {
		if got := droppedPaths(c.text); !slices.Equal(got, c.want) {
			t.Errorf("%q: %q, want %q", c.text, got, c.want)
		}
	}
}

// Dropped files may be read, as if named on the command line.
func TestDroppedReadable(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "notes.txt")
	os.WriteFile(f, []byte("hi"), 0o644)
	a := load(t, `
local ui = require("ui")
local fs = require("fs")
local got = "none"
ui.run{on_files = function(paths) got = fs.read(paths[1]) end,
  render = function() return ui.label{got, id = "got"} end}`, Options{NoAtlantis: true})
	if a.mayRead(f) {
		t.Fatal("readable before the drop")
	}
	if !a.dropFiles("'" + f + "'") {
		t.Fatal("not taken as a drop")
	}
	if got := a.tree.Find("got").Text; got != "hi" {
		t.Fatalf("read %q (err %q)", got, a.Err())
	}
}
