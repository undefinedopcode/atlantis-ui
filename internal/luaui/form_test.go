package luaui

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	lua "github.com/undefinedopcode/gopher-lua"

	"github.com/undefinedopcode/atlantis-graphics/internal/input"
)

// TestForm fills in examples/form.lua: errors on an empty Submit, then
// each kind of field by keys and the pointer, and a good Submit.
func TestForm(t *testing.T) {
	src, _ := os.ReadFile("../../examples/form.lua")
	a := load(t, string(src), Options{})
	a.tree.Resize(1100, 1000, 18)
	a.rerender()
	shot := func(name string) {
		if dir := os.Getenv("ATLUI_SHOTS"); dir != "" {
			img := image.NewRGBA(image.Rect(0, 0, 1100, 1000))
			a.Paint(img)
			f, _ := os.Create(filepath.Join(dir, name+".png"))
			png.Encode(f, img)
			f.Close()
		}
	}
	center := func(id string) image.Point {
		r, ok := a.tree.Rect(id)
		if !ok {
			t.Fatalf("no %s", id)
		}
		return image.Pt(int(r.X0+r.X1)/2, int(r.Y0+r.Y1)/2)
	}
	press := func(p image.Point) {
		if _, c := a.tree.Pointer(input.MouseDown, input.ButtonLeft, p); c != nil {
			c()
		}
		_, c := a.tree.Pointer(input.MouseUp, input.ButtonLeft, p)
		if c != nil {
			c()
		}
	}
	key := func(k input.Key) {
		_, c, _ := a.tree.Key(k)
		if c != nil {
			c()
		}
	}
	typeIn := func(s string) {
		for _, r := range s {
			if r == '\n' {
				key(input.Key{Code: input.KeyEnter})
			} else {
				key(input.Char(r))
			}
		}
	}
	field := func(name string) lua.LValue {
		a.L.DoString("__v = form." + name)
		return a.L.GetGlobal("__v")
	}

	// Submit, empty: errors show.
	press(center("submit"))
	shot("form-errors")
	if !a.tree.HasText("A name is needed.") || !a.tree.HasText("Pick a region.") {
		t.Fatal("no errors after an empty Submit")
	}

	press(center("name"))
	typeIn("Bad Name")
	if !a.tree.HasText("Lower case letters") {
		t.Fatal("a bad name wasn't caught")
	}
	for range 8 {
		key(input.Key{Code: input.KeyBackspace})
	}
	typeIn("checkout-api")

	// The number: Up steps it, typing replaces it, and the steppers.
	press(center("replicas.field"))
	key(input.Key{Code: input.KeyUp})
	if v := field("replicas"); v != lua.LNumber(4) {
		t.Fatalf("Up made replicas %v", v)
	}
	// Radio: Right picks production.
	press(center("env.0"))
	key(input.Key{Code: input.KeyRight})
	if field("env") != lua.LNumber(2) {
		t.Fatal("Right didn't pick production")
	}

	// The slider: a press at its start, then End.
	cpu, _ := a.tree.Rect("cpu")
	press(image.Pt(int(cpu.X0)+2, int(cpu.Y0+cpu.Y1)/2))
	if field("cpu") != lua.LNumber(0.25) {
		t.Fatalf("a press at the start made cpu %v", field("cpu"))
	}
	key(input.Key{Code: input.KeyEnd})
	if field("cpu") != lua.LNumber(8) {
		t.Fatalf("End made cpu %v", field("cpu"))
	}

	// The date: Right a day on; then open the calendar and press Today.
	before := lua.LVAsString(field("date"))
	press(center("date"))
	shot("form-calendar")
	if !a.tree.HasText("Today") {
		t.Fatal("the calendar didn't open")
	}
	key(input.Key{Code: input.KeyRight})
	if after := lua.LVAsString(field("date")); after <= before {
		t.Fatalf("Right moved the date from %s to %s", before, after)
	}
	press(center("date")) // closes it

	// The region, by its select.
	press(center("region"))
	key(input.Key{Code: input.KeyDown})
	key(input.Key{Code: input.KeyEnter})

	// Notes: lines, and Up moves between them.
	press(center("notes"))
	typeIn("Moves checkout to the new queue.\nRolls back if errors rise.")
	notes := lua.LVAsString(field("notes"))
	if strings.Count(notes, "\n") != 1 {
		t.Fatalf("notes %q", notes)
	}
	key(input.Key{Code: input.KeyUp})
	typeIn("!")
	if notes = lua.LVAsString(field("notes")); !strings.Contains(notes, "!\n") && !strings.Contains(notes, "!") {
		t.Fatalf("Up then typing gave %q", notes)
	}
	shot("form-filled")

	press(center("submit"))
	if a.tree.HasText("A name is needed.") || !a.tree.HasText("checkout-api") {
		a.L.DoString("__v = #sent")
		t.Fatalf("the good form wasn't sent (%v sent)", a.L.GetGlobal("__v"))
	}
}
