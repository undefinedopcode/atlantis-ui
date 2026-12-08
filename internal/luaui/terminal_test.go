package luaui

import (
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/undefinedopcode/atlantis-ui/internal/input"
)

// fakeTerm answers capture with a coloured screen (a count of captures
// in it, so each differs) and writes each argv it gets to a file.
const fakeTerm = `#!/bin/sh
d="$(dirname "$0")"
echo "$*" >> "$d/argv"
case "$1" in
capture) n=$(grep -c '^capture' "$d/argv")
         printf '\033[32m$\033[0m make\r\n\033[1;31merror\033[0m: %s\r\n\r\n\r\n' "$n" ;;
esac
`

func TestTerminalNode(t *testing.T) {
	t.Setenv("REX_SERVER", "")
	dir := t.TempDir()
	cmd := filepath.Join(dir, "atlantis")
	os.WriteFile(cmd, []byte(fakeTerm), 0o755)
	a := load(t, `
local ui = require("ui")
ui.run(function()
  return ui.column{
    ui.terminal{block = "dev", session = "work", every = 100, input = true, id = "t", grow = 1},
    ui.button{"x", id = "b"},
  }
end)`, Options{AtlantisCmd: cmd})
	ch := make(chan func(), 64)
	a.post = func(f func()) { ch <- f }
	wait := func(what string, ok func() bool) {
		t.Helper()
		deadline := time.After(5 * time.Second)
		for !ok() {
			a.mu.Lock()
			pending := a.pending
			a.pending = nil
			a.mu.Unlock()
			for _, f := range pending {
				f()
			}
			if ok() {
				return
			}
			select {
			case f := <-ch:
				f()
			case <-deadline:
				t.Fatalf("waited for %s", what)
			}
		}
	}
	lines := func() []string { return a.tree.Find("t").Log.Lines }
	wait("the screen", func() bool { return len(lines()) == 2 })
	if l := lines(); !strings.Contains(l[1], "\x1b[1;31merror") || !a.tree.Find("t").Log.ANSI {
		t.Fatalf("lines %q", l)
	}
	if n := a.tree.Find("t"); !n.Props.Follow {
		t.Fatal("a terminal follows its end unless told not to")
	}
	first := lines()[1]
	wait("another read", func() bool { return lines()[1] != first })

	// Focused, it takes keys: text together, then named keys.
	r, _ := a.tree.Rect("t")
	p := image.Pt(int(r.X0+r.X1)/2, int(r.Y0+r.Y1)/2)
	a.tree.Pointer(input.MouseDown, input.ButtonLeft, p)
	a.tree.Pointer(input.MouseUp, input.ButtonLeft, p)
	in := a.tree.FocusedInput()
	if in == nil {
		t.Fatal("the focused terminal takes no input")
	}
	in("l", "l")
	in("s", "s")
	in("enter", "")
	in("backtab", "")
	argv := func() string { b, _ := os.ReadFile(filepath.Join(dir, "argv")); return string(b) }
	wait("the keys", func() bool { return strings.Contains(argv(), "send-key -b dev -s work shift+tab") })
	for _, want := range []string{"capture --format vt -b dev -s work", "send -b dev -s work -- ls", "send-key -b dev -s work enter"} {
		if !strings.Contains(argv(), want) {
			t.Errorf("no %q in\n%s", want, argv())
		}
	}

	// Gone from the UI, it isn't read any more.
	if err := a.L.DoString(`local ui = require("ui"); ui.run(function() return ui.label{"gone"} end)`); err != nil {
		t.Fatal(err)
	}
	a.rerender()
	if len(a.terms) != 0 {
		t.Fatal("still reading a terminal no node shows")
	}
}

func TestTerminalNeedsBlock(t *testing.T) {
	a := load(t, `
local ui = require("ui")
ui.run(function() return ui.terminal{} end)`, Options{NoAtlantis: true})
	if !strings.Contains(a.Err(), "block names the terminal") {
		t.Fatalf("err %q", a.Err())
	}
}
