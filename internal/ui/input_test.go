package ui

import (
	"image"
	"testing"

	"github.com/undefinedopcode/atlantis-graphics/internal/input"
)

type form struct {
	value     *string
	changes   []string
	submitted string
}

func (f *form) node() *Node {
	return &Node{Type: "column", Children: []*Node{
		{Type: "row", Children: []*Node{
			{Type: "input", ID: "name", Props: Props{Value: f.value, Placeholder: "Your name"},
				OnChange: func(s string) { f.changes = append(f.changes, s); v := s; f.value = &v },
				OnSubmit: func(s string) { f.submitted = s }},
			{Type: "button", ID: "go", Text: "Go", OnClick: func() {}},
		}},
	}}
}

func typeKeys(t *testing.T, tr *Tree, f *form, keys ...input.Key) {
	t.Helper()
	for _, k := range keys {
		_, call, ok := tr.Key(k)
		if !ok {
			t.Fatalf("%v wasn't the input's", k)
		}
		if call != nil {
			call()
			tr.Set(f.node())
		}
	}
}

func chars(s string) []input.Key {
	var ks []input.Key
	for _, r := range s {
		ks = append(ks, input.Char(r))
	}
	return ks
}

func ctrl(r rune) input.Key { return input.Key{Code: input.KeyChar, Rune: r, Mods: input.Ctrl} }

func TestInputEditing(t *testing.T) {
	f := &form{}
	tr := tree()
	tr.Set(f.node())
	in, _ := tr.Rect("name")
	if g, _ := tr.Rect("go"); in.X1-in.X0 < 400 || g.X0 < in.X1 {
		t.Fatalf("the input %v doesn't fill its row (button at %v)", in, g)
	}
	tr.Key(input.Key{Code: input.KeyTab})
	if tr.Focused() != "name" {
		t.Fatalf("focus %q", tr.Focused())
	}
	typeKeys(t, tr, f, chars("hello world")...)
	if *f.value != "hello world" || len(f.changes) != 11 {
		t.Fatalf("value %q after %d changes", *f.value, len(f.changes))
	}
	// Editing in the middle keeps the cursor there, though the app
	// echoes each change back as value.
	typeKeys(t, tr, f, input.Key{Code: input.KeyLeft, Mods: input.Ctrl}, input.Key{Code: input.KeyLeft})
	typeKeys(t, tr, f, chars(",")...)
	if *f.value != "hello, world" {
		t.Fatalf("%q", *f.value)
	}
	typeKeys(t, tr, f, chars("!")...)
	if *f.value != "hello,! world" {
		t.Fatalf("the cursor moved: %q", *f.value)
	}
	typeKeys(t, tr, f, input.Key{Code: input.KeyBackspace}, input.Key{Code: input.KeyEnd}, ctrl('w'))
	if *f.value != "hello, " {
		t.Fatalf("after backspace and ctrl+w: %q", *f.value)
	}
	typeKeys(t, tr, f, ctrl('a'), input.Key{Code: input.KeyDelete}, ctrl('e'), chars("x")[0])
	if *f.value != "ello, x" {
		t.Fatalf("%q", *f.value)
	}
	typeKeys(t, tr, f, input.Key{Code: input.KeyLeft}, ctrl('k'))
	if *f.value != "ello, " {
		t.Fatalf("ctrl+k: %q", *f.value)
	}
	typeKeys(t, tr, f, ctrl('u'))
	if *f.value != "" {
		t.Fatalf("ctrl+u: %q", *f.value)
	}
	typeKeys(t, tr, f, chars("ok")...)
	typeKeys(t, tr, f, input.Key{Code: input.KeyEnter})
	if f.submitted != "ok" {
		t.Fatalf("submitted %q", f.submitted)
	}
	// Space is text here, not a click; Tab still moves on.
	typeKeys(t, tr, f, chars(" ")...)
	if *f.value != "ok " {
		t.Fatalf("%q", *f.value)
	}
	tr.Key(input.Key{Code: input.KeyTab})
	if tr.Focused() != "go" {
		t.Fatalf("tab from the input: %q", tr.Focused())
	}
	if _, _, ok := tr.Key(input.Char('z')); ok {
		t.Fatal("a key went to an input without focus")
	}
}

func TestInputValueAndPaste(t *testing.T) {
	f := &form{}
	v := "preset"
	f.value = &v
	tr := tree()
	tr.Set(f.node())
	if string(tr.inputs["#name"].text) != "preset" {
		t.Fatal("value not applied")
	}
	// The app sets a new value: applied, cursor at the end.
	w := "Changed"
	f.value = &w
	tr.Set(f.node())
	if st := tr.inputs["#name"]; string(st.text) != "Changed" || st.cursor != 7 {
		t.Fatalf("%q at %d", string(st.text), st.cursor)
	}
	// A click focuses and puts the cursor near where it was.
	in, _ := tr.Rect("name")
	p := image.Pt(int(in.X0)+3, int(in.Y0+in.Y1)/2)
	tr.Pointer(input.MouseDown, input.ButtonLeft, p)
	tr.Pointer(input.MouseUp, input.ButtonLeft, p)
	if tr.Focused() != "name" || tr.inputs["#name"].cursor != 0 {
		t.Fatalf("focus %q, cursor %d", tr.Focused(), tr.inputs["#name"].cursor)
	}
	_, call := tr.Paste("two  lines\nhere")
	call()
	if *f.value != "two  lines hereChanged" {
		t.Fatalf("pasted: %q", *f.value)
	}
}

func TestInputScrollsToItsCursor(t *testing.T) {
	f := &form{}
	tr := tree()
	tr.Set(f.node())
	tr.Key(input.Key{Code: input.KeyTab})
	long := ""
	for range 60 {
		long += "word "
	}
	typeKeys(t, tr, f, chars(long)...)
	st := tr.inputs["#name"]
	if st.scrollX <= 0 {
		t.Fatal("the text didn't scroll")
	}
	img := image.NewRGBA(image.Rect(0, 0, 800, 600))
	tr.Paint(img)
	in, _ := tr.Rect("name")
	g, _ := tr.Rect("go")
	// Text never spills onto the button.
	if c := img.RGBAAt(int(g.X0+g.X1)/2, int(g.Y0)+2); c == tr.Theme.FG {
		t.Fatalf("text drawn over the button: %v", in)
	}
	typeKeys(t, tr, f, input.Key{Code: input.KeyHome})
	if st.scrollX != 0 {
		t.Fatalf("Home left it scrolled to %v", st.scrollX)
	}
}

func shifted(c input.KeyCode, mods input.Mods) input.Key {
	return input.Key{Code: c, Mods: mods | input.Shift}
}

func TestInputSelection(t *testing.T) {
	v := "hello brave world"
	f := &form{value: &v}
	tr := tree()
	tr.Set(f.node())
	tr.Key(input.Key{Code: input.KeyTab})
	// The cursor's at the end; select the last word.
	typeKeys(t, tr, f, shifted(input.KeyLeft, input.Ctrl))
	if s := tr.Selection(); s != "world" {
		t.Fatalf("selected %q", s)
	}
	typeKeys(t, tr, f, chars("there")...)
	if *f.value != "hello brave there" || tr.Selection() != "" {
		t.Fatalf("typing over it: %q, still selected %q", *f.value, tr.Selection())
	}
	// Shift+Home, then Backspace.
	typeKeys(t, tr, f, input.Key{Code: input.KeyLeft, Mods: input.Ctrl}, shifted(input.KeyHome, 0))
	if s := tr.Selection(); s != "hello brave " {
		t.Fatalf("selected %q", s)
	}
	// Right without Shift goes to the selection's end and drops it.
	typeKeys(t, tr, f, input.Key{Code: input.KeyRight})
	if tr.Selection() != "" || tr.inputs["#name"].cursor != 12 {
		t.Fatalf("cursor %d", tr.inputs["#name"].cursor)
	}
	typeKeys(t, tr, f, shifted(input.KeyLeft, 0), shifted(input.KeyLeft, 0), input.Key{Code: input.KeyBackspace})
	if *f.value != "hello bravthere" {
		t.Fatalf("%q", *f.value)
	}
	// Paste replaces a selection; Cut removes one.
	typeKeys(t, tr, f, shifted(input.KeyRight, 0))
	_, call := tr.Paste("e t")
	call()
	tr.Set(f.node())
	if *f.value != "hello brave there" {
		t.Fatalf("%q", *f.value)
	}
	typeKeys(t, tr, f, shifted(input.KeyEnd, 0))
	sel, _, call := tr.Cut()
	call()
	tr.Set(f.node())
	if sel != "here" || *f.value != "hello brave t" {
		t.Fatalf("cut %q, left %q", sel, *f.value)
	}
	// Dragging across the text selects it.
	in, _ := tr.Rect("name")
	y := int(in.Y0+in.Y1) / 2
	tr.Pointer(input.MouseDown, input.ButtonLeft, image.Pt(int(in.X0)+2, y))
	tr.Pointer(input.MouseDrag, input.ButtonLeft, image.Pt(int(in.X1)-4, y))
	tr.Pointer(input.MouseUp, input.ButtonLeft, image.Pt(int(in.X1)-4, y))
	if s := tr.Selection(); s != "hello brave t" {
		t.Fatalf("drag selected %q", s)
	}
	img := image.NewRGBA(image.Rect(0, 0, 800, 600))
	tr.Paint(img)
	ir := inputInner(tr.byKey["#name"])
	if c := img.RGBAAt(int(ir.X0)+1, int(ir.Y0)+1); c == tr.Theme.BG {
		t.Fatal("the selection isn't drawn")
	}
}
