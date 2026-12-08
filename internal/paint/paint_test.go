package paint

import (
	"bytes"
	"image"
	"image/color"
	"math/rand/v2"
	"testing"
)

var (
	black = color.RGBA{0, 0, 0, 255}
	red   = color.RGBA{255, 0, 0, 255}
	white = color.RGBA{255, 255, 255, 255}
)

func TestBoxFillsBorderAndCorners(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 40, 40))
	Fill(img, img.Bounds(), black)
	Box{Radius: 8, Fill: red, Border: white, BorderW: 2}.Draw(img, Rect{4, 4, 36, 36})
	at := func(x, y int) color.RGBA { return img.RGBAAt(x, y) }

	if at(20, 20) != red {
		t.Errorf("middle %v, want the fill", at(20, 20))
	}
	if at(20, 4) != white || at(20, 5) != white || at(4, 20) != white {
		t.Errorf("edges %v %v %v, want the border", at(20, 4), at(20, 5), at(4, 20))
	}
	if at(20, 3) != black || at(36, 20) != black {
		t.Error("painted outside the box")
	}
	if at(4, 4) != black {
		t.Errorf("corner %v, want it rounded off", at(4, 4))
	}
	// Antialiased: the corner's curve has pixels part covered.
	partial := false
	for x := 4; x < 12; x++ {
		if c := at(x, 5); c.R > 0 && c.R < 255 {
			partial = true
		}
	}
	if !partial {
		t.Error("no antialiased pixels at the corner")
	}
}

func TestDrawingIsClippedToTheSubImage(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 40, 40))
	sub := img.SubImage(image.Rect(0, 0, 20, 40)).(*image.RGBA)
	Box{Fill: red}.Draw(sub, Rect{10, 10, 30, 30})
	if img.RGBAAt(15, 15) != red || img.RGBAAt(25, 15) != (color.RGBA{}) {
		t.Fatalf("left %v right %v", img.RGBAAt(15, 15), img.RGBAAt(25, 15))
	}
}

// slowBox is Box.Draw without its core fast path: the distance field at
// every pixel.
func slowBox(b Box, dst *image.RGBA, r Rect) {
	clip := r.Bounds().Intersect(dst.Bounds())
	cx, cy := (r.X0+r.X1)/2, (r.Y0+r.Y1)/2
	hw, hh := (r.X1-r.X0)/2, (r.Y1-r.Y0)/2
	rad := min(b.Radius, hw, hh)
	for y := clip.Min.Y; y < clip.Max.Y; y++ {
		for x := clip.Min.X; x < clip.Max.X; x++ {
			d := roundBox(float32(x)+0.5-cx, float32(y)+0.5-cy, hw, hh, rad)
			outer := coverage(d)
			if outer == 0 {
				continue
			}
			c := b.Fill
			if b.BorderW > 0 {
				c = mix(b.Border, b.Fill, coverage(d+b.BorderW)/outer)
			}
			blend(dst.Pix[dst.PixOffset(x, y):][:4], c, outer)
		}
	}
}

// The fast path paints exactly what the distance field would.
func TestBoxCoreExact(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	f := func(lo, hi float32) float32 { return lo + rng.Float32()*(hi-lo) }
	for i := range 3000 {
		x0, y0 := f(-20, 80), f(-20, 80)
		r := Rect{x0, y0, x0 + f(0, 90), y0 + f(0, 90)}
		b := Box{Radius: f(0, 20), BorderW: f(0, 4),
			Fill:   color.RGBA{uint8(rng.IntN(256)), 40, 200, uint8([]int{255, 255, 128, 0}[rng.IntN(4)])},
			Border: color.RGBA{10, 220, 30, uint8(rng.IntN(256))}}
		if rng.IntN(3) == 0 {
			b.BorderW = 0
		}
		if rng.IntN(4) == 0 {
			r = Rect{float32(int(x0)), float32(int(y0)), float32(int(x0) + rng.IntN(90)), float32(int(y0) + rng.IntN(90))}
		}
		bounds := image.Rect(rng.IntN(30), rng.IntN(30), 70+rng.IntN(30), 70+rng.IntN(30)) // a sub-image's
		want, got := image.NewRGBA(image.Rect(0, 0, 100, 100)), image.NewRGBA(image.Rect(0, 0, 100, 100))
		for j := range want.Pix {
			want.Pix[j] = uint8(j * 7)
		}
		copy(got.Pix, want.Pix)
		slowBox(b, want.SubImage(bounds).(*image.RGBA), r)
		b.Draw(got.SubImage(bounds).(*image.RGBA), r)
		if !bytes.Equal(want.Pix, got.Pix) {
			t.Fatalf("case %d: %+v at %+v differs", i, b, r)
		}
	}
}

func BenchmarkBox(b *testing.B) {
	dst := image.NewRGBA(image.Rect(0, 0, 400, 200))
	box := Box{Radius: 6, BorderW: 1, Fill: color.RGBA{30, 30, 40, 255}, Border: color.RGBA{90, 90, 100, 255}}
	for b.Loop() {
		box.Draw(dst, Rect{10, 10, 390, 190})
	}
}
