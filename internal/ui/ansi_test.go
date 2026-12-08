package ui

import (
	"image"
	"image/color"
	"strings"

	"github.com/undefinedopcode/atlantis-ui/internal/input"
	"github.com/undefinedopcode/atlantis-ui/internal/layout"
	"testing"
)

func TestParseANSI(t *testing.T) {
	runs := parseANSI("a\x1b[1;31mred\x1b[0m \x1b[38;5;208mo\x1b[38;2;1;2;3mt\x1b[7mr\x1b]0;title\x07x\x1b[K", ansiStyle{})
	var got []string
	for _, r := range runs {
		got = append(got, r.text)
	}
	if len(runs) != 6 || runs[1].text != "red" || !runs[1].st.bold || runs[1].st.fg != (ansiColor{kind: 1, idx: 1}) {
		t.Fatalf("runs %q %+v", got, runs)
	}
	if runs[2].st != (ansiStyle{}) || runs[3].st.fg != (ansiColor{kind: 1, idx: 208}) {
		t.Fatalf("reset or 256: %+v", runs)
	}
	if r := runs[5]; r.text != "rx" || !r.st.reverse || r.st.fg.rgb != (color.RGBA{1, 2, 3, 255}) {
		t.Fatalf("rgb, reverse, OSC skipped: %+v", r)
	}
	if s := StripANSI("a\x1b[1;31mred\x1b[0m\x1b]8;;http://x\x1b\\link\x1b]8;;\x1b\\"); s != "aredlink" {
		t.Fatalf("stripped %q", s)
	}
}

func TestANSIColors(t *testing.T) {
	tr := New()
	if c := tr.ansiRGB(ansiColor{kind: 1, idx: 16 + 36*5}); c != (color.RGBA{255, 0, 0, 255}) {
		t.Fatalf("cube red %v", c)
	}
	if c := tr.ansiRGB(ansiColor{kind: 1, idx: 232}); c != (color.RGBA{8, 8, 8, 255}) {
		t.Fatalf("grey %v", c)
	}
	fg, bg := tr.runColors(ansiStyle{reverse: true}, color.RGBA{200, 200, 200, 255}, color.RGBA{10, 10, 10, 255})
	if fg != (color.RGBA{10, 10, 10, 255}) || bg != (color.RGBA{200, 200, 200, 255}) {
		t.Fatalf("reverse %v %v", fg, bg)
	}
}

// An ANSI log draws its runs' colours; filters see the text alone.
func TestANSILog(t *testing.T) {
	tr := New()
	tr.Resize(400, 200, 16)
	tr.Set(&Node{Type: "log", ID: "l", Log: &Log{ANSI: true, Filter: "red", Version: 1,
		Lines: []string{"plain", "\x1b[41m\x1b[30mon red\x1b[0m", "\x1b[31mre\x1b[0md"}}})
	if n := tr.Shown("l"); n != 2 {
		t.Fatalf("shown %d, want 2 (escapes kept out of the filter)", n)
	}
	img := image.NewRGBA(image.Rect(0, 0, 400, 200))
	tr.Paint(img)
	red := tr.ANSI(1)
	found := false
	for y := 0; y < 60 && !found; y++ {
		for x := 0; x < 100; x++ {
			if img.RGBAAt(x, y) == red {
				found = true
				break
			}
		}
	}
	if !found {
		t.Fatal("no red background drawn")
	}
}

// A log taking keys (a terminal's) selects only when dragged, and a
// click away leaves it.
func TestInputLogClicks(t *testing.T) {
	tr := New()
	tr.Resize(400, 300, 16)
	lines := []string{"one", "two", "three", "four"}
	tr.Set(&Node{Type: "column", Children: []*Node{
		{Type: "log", ID: "l", Log: &Log{Lines: lines, Version: 1}, OnInput: func(string, string) {}, Props: Props{Height: layout.Length(200)}},
		{Type: "spacer", Props: Props{Height: layout.Length(80)}},
	}})
	r, _ := tr.Rect("l")
	x := int(r.X0) + 30
	tr.Pointer(input.MouseDown, input.ButtonLeft, image.Pt(x, int(r.Y0)+10))
	tr.Pointer(input.MouseUp, input.ButtonLeft, image.Pt(x, int(r.Y0)+10))
	if tr.Selection() != "" || tr.FocusedInput() == nil {
		t.Fatalf("a click selected %q, or didn't focus", tr.Selection())
	}
	tr.Pointer(input.MouseDown, input.ButtonLeft, image.Pt(x, int(r.Y0)+10))
	tr.Pointer(input.MouseDrag, input.ButtonLeft, image.Pt(x, int(r.Y0)+50))
	tr.Pointer(input.MouseUp, input.ButtonLeft, image.Pt(x, int(r.Y0)+50))
	if s := tr.Selection(); !strings.HasPrefix(s, "one\ntwo\n") {
		t.Fatalf("dragged, selected %q", s)
	}
	tr.Pointer(input.MouseDown, input.ButtonLeft, image.Pt(x, int(r.Y1)+40))
	if tr.FocusedInput() != nil {
		t.Fatal("still focused after a click away")
	}
}
