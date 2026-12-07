package paint

import (
	"image"
	"image/color"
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
