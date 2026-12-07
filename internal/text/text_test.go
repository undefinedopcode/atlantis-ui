package text

import (
	"image"
	"image/color"
	"strings"
	"testing"
)

var white = color.RGBA{255, 255, 255, 255}

func face() *Face { return GoRegular().Face(16) }

func TestMetricsAndAdvance(t *testing.T) {
	f := face()
	if f.Ascent <= 0 || f.Descent <= 0 || f.LineHeight < f.Ascent+f.Descent-1 {
		t.Fatalf("metrics %v %v %v", f.Ascent, f.Descent, f.LineHeight)
	}
	if GoRegular().Face(16) != f {
		t.Fatal("faces aren't kept per size")
	}
	a, b := f.Advance("a"), f.Advance("ab")
	if a <= 0 || b <= a || f.Advance("") != 0 {
		t.Fatalf("advances %v %v", a, b)
	}
	if mono := GoMono().Face(16); mono.Advance("iii") != mono.Advance("MMM") {
		t.Fatal("mono advances differ")
	}
}

// ink is the bounding box of what was drawn on a black image.
func ink(img *image.RGBA) image.Rectangle {
	var r image.Rectangle
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if img.RGBAAt(x, y).R > 0 {
				r = r.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return r
}

func TestDrawPlacesTextOnTheBaseline(t *testing.T) {
	f := face()
	img := image.NewRGBA(image.Rect(0, 0, 200, 40))
	end := f.Draw(img, 10, 30, "Hxg", white)
	got := ink(img)
	if got.Empty() {
		t.Fatal("nothing drawn")
	}
	if got.Min.X < 10 || got.Min.Y < 30-int(f.Ascent)-1 || got.Max.Y > 30+int(f.Descent)+1 {
		t.Fatalf("ink %v for baseline 30, ascent %v, descent %v", got, f.Ascent, f.Descent)
	}
	if got.Max.Y <= 30 {
		t.Fatal("g's descender isn't below the baseline")
	}
	if want := 10 + f.Advance("Hxg"); end != want {
		t.Fatalf("ends at %v, want %v", end, want)
	}
	if img.RGBAAt(0, 0).A != 0 {
		t.Fatal("painted where there's no text")
	}
}

func TestSubpixelPositions(t *testing.T) {
	f := face()
	a := image.NewRGBA(image.Rect(0, 0, 40, 30))
	b := image.NewRGBA(image.Rect(0, 0, 40, 30))
	f.Draw(a, 10, 20, "l", white)
	f.Draw(b, 10.5, 20, "l", white)
	if string(a.Pix) == string(b.Pix) {
		t.Fatal("a half pixel to the right drew the same")
	}
}

func TestDrawClips(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 100, 30))
	sub := img.SubImage(image.Rect(0, 0, 20, 30)).(*image.RGBA)
	face().Draw(sub, 2, 20, "WWWWWWWW", white)
	if r := ink(img); r.Max.X > 20 || r.Empty() {
		t.Fatalf("ink %v outside the sub-image", r)
	}
}

func TestWrap(t *testing.T) {
	f := face()
	w := f.Advance("the quick brown")
	lines := f.Wrap("the quick brown fox jumps\nover", w)
	if strings.Join(lines, "|") != "the quick brown|fox jumps|over" {
		t.Fatalf("%q", lines)
	}
	for _, l := range f.Wrap("a supercalifragilistic word", f.Advance("supercal")) {
		if f.Advance(l) > f.Advance("supercal") {
			t.Fatalf("%q is too wide", l)
		}
	}
	if got := f.Wrap("ab", 1); len(got) != 2 {
		t.Fatalf("a width under one rune: %q, want one rune a line", got)
	}
	w2, h := f.Measure("one two three", f.Advance("one two"))
	if h != 2*f.LineHeight || w2 != f.Advance("one two") {
		t.Fatalf("measured %v×%v", w2, h)
	}
}

func TestLightTextIsThickened(t *testing.T) {
	white, black := coverageLUT(color.RGBA{255, 255, 255, 255}), coverageLUT(color.RGBA{0, 0, 0, 255})
	if white[128] <= black[128] || white[0] != 0 || white[255] != 255 || black[255] != 255 {
		t.Fatalf("white %v, black %v at half coverage", white[128], black[128])
	}
}

func TestFallback(t *testing.T) {
	if _, _, err := fcMatch("sans-serif"); err != nil {
		t.Skip("no fontconfig")
	}
	f := GoRegular().Face(20)
	if GoRegular().Has('✓') {
		t.Skip("the Go font has ✓ now")
	}
	fffd := f.glyph(0xfffd, 0)
	for _, r := range []rune{'✓', '中'} {
		if fb := Fallback(r); fb == nil {
			t.Logf("no font here has %c", r)
			continue
		}
		if g := f.glyph(r, 0); g.mask == nil || g.mask == fffd.mask || g.adv == 0 {
			t.Errorf("%c drew as the replacement", r)
		}
	}
	// Off: the replacement glyph.
	defer func(old func(rune) *Font) { Fallback = old }(Fallback)
	Fallback = func(rune) *Font { return nil }
	g := GoRegular().Face(21).glyph('✓', 0)
	if g.adv != GoRegular().Face(21).glyph(0xfffd, 0).adv {
		t.Error("no fallback, yet not the replacement")
	}
}
