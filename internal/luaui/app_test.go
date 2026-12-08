package luaui

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/undefinedopcode/atlantis-graphics/internal/input"
)

func TestNormalKey(t *testing.T) {
	for in, want := range map[string]string{
		"ctrl+k": "ctrl+k", "Ctrl+K": "ctrl+k", "ctrl+shift+p": "ctrl+P", "shift+tab": "shift+tab",
		"alt+Enter": "alt+enter", "ctrl++": "ctrl++", "?": "?", "f5": "f5", "shift+F5": "shift+f5",
	} {
		if got, err := normalKey(in); err != nil || got != want {
			t.Errorf("%q: %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := normalKey("hyper+x"); err == nil {
		t.Error("hyper+x was taken")
	}
	if got := prettyKey("ctrl+P"); got != "Ctrl+Shift+P" {
		t.Errorf("prettyKey: %q", got)
	}
}

func TestFuzzy(t *testing.T) {
	if fuzzy("tsb", "Toggle sidebar") < 0 || fuzzy("xyz", "Toggle sidebar") >= 0 {
		t.Fatal("subsequences")
	}
	if fuzzy("go", "Go to file…") <= fuzzy("go", "Toggle sidebar") {
		t.Fatal("a word's start should win")
	}
}

// TestApp drives examples/app.lua: the palette, a command's key, a
// dialog and Esc, and a divider's drag. $ATLUI_SHOTS, a folder, gets
// pictures.
func TestApp(t *testing.T) {
	src, _ := os.ReadFile("../../examples/app.lua")
	a := load(t, string(src), Options{Args: []string{"../.."}})
	a.tree.Resize(1100, 700, 18)
	a.rerender()
	shot := func(name string) {
		if dir := os.Getenv("ATLUI_SHOTS"); dir != "" {
			img := image.NewRGBA(image.Rect(0, 0, 1100, 700))
			a.Paint(img)
			f, _ := os.Create(filepath.Join(dir, name+".png"))
			png.Encode(f, img)
			f.Close()
		}
	}
	key := func(k input.Key) {
		if a.pal != nil && a.paletteKey(k) {
			return
		}
		if a.shortcut(KeyName(k)) {
			return
		}
		_, c, _ := a.tree.Key(k)
		if c != nil {
			c()
		}
	}
	typeIn := func(s string) {
		for _, r := range s {
			key(input.Char(r))
		}
	}

	// The palette: ctrl+k, a query, down, Enter.
	key(input.Key{Code: input.KeyChar, Rune: 'k', Mods: input.Ctrl})
	if a.pal == nil || !a.tree.DialogOpen() {
		t.Fatal("ctrl+k didn't open the palette")
	}
	if !a.tree.Typing() {
		t.Fatal("the palette's input isn't focused")
	}
	typeIn("tog")
	if len(a.pal.matches) != 3 {
		t.Fatalf("%d matches for tog", len(a.pal.matches))
	}
	shot("palette")
	key(input.Key{Code: input.KeyDown})
	want := a.pal.matches[1].name
	key(input.Key{Code: input.KeyEnter})
	if a.pal != nil || a.tree.DialogOpen() {
		t.Fatal("Enter didn't close the palette")
	}
	if want != "Toggle details pane" {
		t.Fatalf("second match %q", want)
	}
	if _, ok := a.tree.Rect("main-split"); ok {
		t.Fatal("the details pane is still there")
	}

	// A key: ctrl+b hides the sidebar, and again shows it.
	key(input.Key{Code: input.KeyChar, Rune: 'b', Mods: input.Ctrl})
	if _, ok := a.tree.Rect("side-split"); ok {
		t.Fatal("ctrl+b didn't hide the sidebar")
	}
	key(input.Key{Code: input.KeyChar, Rune: 'b', Mods: input.Ctrl})

	// Go to file: ctrl+o, a query, Enter opens it; then Esc on another.
	key(input.Key{Code: input.KeyChar, Rune: 'o', Mods: input.Ctrl})
	if !a.tree.DialogOpen() {
		t.Fatalf("ctrl+o opened no dialog: %s", a.errMsg)
	}
	typeIn("go.mod")
	shot("goto")
	key(input.Key{Code: input.KeyEnter})
	if a.tree.DialogOpen() {
		t.Fatal("Enter didn't close Go to file")
	}
	if _, ok := a.tree.Rect("code"); !ok {
		t.Fatal("go.mod didn't open")
	}
	key(input.Key{Code: input.KeyChar, Rune: 'w', Mods: input.Ctrl})
	if !a.tree.DialogOpen() {
		t.Fatal("ctrl+w asked nothing")
	}
	// A press on the dialog doesn't close it; outside, it does.
	d, _ := a.tree.Rect("close")
	press := func(p image.Point) {
		a.tree.Pointer(input.MouseDown, input.ButtonLeft, p)
		_, c := a.tree.Pointer(input.MouseUp, input.ButtonLeft, p)
		if c != nil {
			c()
		}
	}
	press(image.Pt(int(d.X0)+8, int(d.Y0)+8))
	if !a.tree.DialogOpen() {
		t.Fatal("a press on the dialog closed it")
	}
	shot("dialog")
	// Under the dialog, the tree takes no presses.
	files, _ := a.tree.Rect("files")
	press(image.Pt(int(files.X0)+40, int(files.Y0)+12))
	if a.tree.DialogOpen() {
		t.Fatal("a press outside the dialog didn't close it")
	}
	key(input.Key{Code: input.KeyEsc}) // nothing open now: harmless
	key(input.Key{Code: input.KeyChar, Rune: 'w', Mods: input.Ctrl})
	key(input.Key{Code: input.KeyEsc})
	if a.tree.DialogOpen() {
		t.Fatal("Esc didn't close the dialog")
	}
	if _, ok := a.tree.Rect("code"); !ok {
		t.Fatal("Esc closed the file too")
	}

	// Drag the sidebar's divider right by 100.
	side, _ := a.tree.Rect("files")
	at := image.Pt(int(side.X1)+6+3, int(side.Y0+side.Y1)/2) // past the card's padding, on the divider
	if a.tree.Pointer(input.MouseDown, input.ButtonLeft, at); true {
		a.tree.Pointer(input.MouseDrag, input.ButtonLeft, at.Add(image.Pt(100, 0)))
		a.tree.Pointer(input.MouseUp, input.ButtonLeft, at.Add(image.Pt(100, 0)))
	}
	if now, _ := a.tree.Rect("files"); now.X1-side.X1 < 95 || now.X1-side.X1 > 105 {
		t.Fatalf("the sidebar is %v wide, was %v", now.X1-now.X0, side.X1-side.X0)
	}
	a.rerender() // a render keeps it
	if now, _ := a.tree.Rect("files"); now.X1-side.X1 < 95 {
		t.Fatal("a render undid the drag")
	}
	shot("app")
}
