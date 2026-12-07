package ui

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/undefinedopcode/atlantis-graphics/internal/layout"
)

// testPNG writes a w×h PNG: red on the left half, blue on the right.
func testPNG(t *testing.T, w, h int) string {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			c := color.RGBA{255, 0, 0, 255}
			if x >= w/2 {
				c = color.RGBA{0, 0, 255, 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	path := filepath.Join(t.TempDir(), "t.png")
	f, _ := os.Create(path)
	png.Encode(f, img)
	f.Close()
	return path
}

func TestImageSizeAndPaint(t *testing.T) {
	src := testPNG(t, 200, 100)
	tr := tree()
	tr.Set(&Node{Type: "column", Props: Props{Align: "start"}, Children: []*Node{
		{Type: "image", ID: "natural", Props: Props{Src: src}},
		{Type: "image", ID: "wide", Props: Props{Src: src, Width: layout.Length(100)}},
		{Type: "image", ID: "cover", Props: Props{Src: src, Width: layout.Length(50), Height: layout.Length(50), Fit: "cover"}},
		{Type: "image", ID: "missing", Props: Props{Src: "/no/such.png"}},
	}})
	size := func(id string) (float32, float32) {
		r, _ := tr.Rect(id)
		return r.X1 - r.X0, r.Y1 - r.Y0
	}
	if w, h := size("natural"); w != 200 || h != 100 {
		t.Fatalf("natural %vx%v", w, h)
	}
	if w, h := size("wide"); w != 100 || h != 50 {
		t.Fatalf("width 100: %vx%v", w, h)
	}
	if _, h := size("missing"); h <= 0 {
		t.Fatal("a missing image takes no room")
	}
	img := image.NewRGBA(image.Rect(0, 0, 800, 600))
	tr.Paint(img)
	at := func(id string, fx, fy float32) color.RGBA {
		r, _ := tr.Rect(id)
		return img.RGBAAt(int(r.X0+(r.X1-r.X0)*fx), int(r.Y0+(r.Y1-r.Y0)*fy))
	}
	if c := at("wide", 0.2, 0.5); c.R < 200 || c.B > 50 {
		t.Fatalf("left of the scaled image is %v", c)
	}
	if c := at("wide", 0.8, 0.5); c.B < 200 || c.R > 50 {
		t.Fatalf("right of the scaled image is %v", c)
	}
	// Cover fills the square: 100x50 of image cropped to its middle.
	if c := at("cover", 0.05, 0.05); c.R < 200 {
		t.Fatalf("cover left corner %v", c)
	}
	if c := at("cover", 0.95, 0.95); c.B < 200 {
		t.Fatalf("cover right corner %v", c)
	}
	// A changed file is read again.
	os.WriteFile(src, nil, 0o644)
	os.Chtimes(src, timeLater(), timeLater())
	tr.Set(&Node{Type: "image", ID: "natural", Props: Props{Src: src}})
	if tr.byKey["#natural"].picture.err == nil {
		t.Fatal("the emptied file still shows")
	}
}

func timeLater() time.Time { return time.Now().Add(time.Hour) }
