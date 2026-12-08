package surface

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"image"
	"image/color"
	"io"
	"regexp"
	"strings"
	"testing"
)

func TestTilesCoverThePane(t *testing.T) {
	s := New(Geometry{Cols: 50, Rows: 20, CellW: 10, CellH: 20}, 256)
	// 25 cells (250 px) wide, 12 cells (240 px) high: 2×2 tiles.
	if len(s.tiles) != 4 {
		t.Fatalf("%d tiles", len(s.tiles))
	}
	var area int
	for i, a := range s.tiles {
		area += a.r.Dx() * a.r.Dy()
		if a.r.Min.X%10 != 0 || a.r.Min.Y%20 != 0 {
			t.Fatalf("tile %d isn't on cells: %v", i, a.r)
		}
		for _, b := range s.tiles[i+1:] {
			if a.r.Overlaps(b.r) {
				t.Fatalf("%v overlaps %v", a.r, b.r)
			}
		}
	}
	if area != 500*400 {
		t.Fatalf("tiles cover %d px, want %d", area, 500*400)
	}
}

var place = regexp.MustCompile(`\x1b\[(\d+);(\d+)H\x1b_Ga=T,i=(\d+),p=1,f=32,s=(\d+),v=(\d+)`)

func TestFlushSendsDirtyTilesOnly(t *testing.T) {
	s := New(Geometry{Cols: 50, Rows: 20, CellW: 10, CellH: 20}, 256)
	var out bytes.Buffer
	st, _ := s.Flush(&out)
	if st.Tiles != 4 || !strings.Contains(out.String(), "\x1b_Ga=d,d=A") {
		t.Fatalf("first frame: %d tiles, delete-all %v", st.Tiles, strings.Contains(out.String(), "a=d"))
	}
	out.Reset()
	if st, _ := s.Flush(&out); st.Tiles != 0 || out.Len() != 0 {
		t.Fatalf("nothing changed, but %d tiles, %d bytes", st.Tiles, out.Len())
	}

	// A change in the bottom right tile only.
	s.Img.Set(300, 300, color.RGBA{255, 0, 0, 255})
	s.Invalidate(image.Rect(300, 300, 301, 301))
	if d := s.Dirty(); len(d) != 1 || d[0] != image.Rect(300, 300, 301, 301) { // in tile 250,240-500,400
		t.Fatalf("dirty %v", d)
	}
	out.Reset()
	s.Flush(&out)
	m := place.FindAllStringSubmatch(out.String(), -1)
	if len(m) != 1 || m[0][1] != "13" || m[0][2] != "26" || m[0][3] != "4" || m[0][4] != "250" || m[0][5] != "160" {
		t.Fatalf("placed %q", m)
	}
	if strings.Contains(out.String(), "a=d") {
		t.Fatal("deleted the images again")
	}

	// The tile's pixels, unpacked: the red pixel at (50, 60) in it.
	var enc strings.Builder
	for _, c := range strings.Split(out.String(), "\x1b_G")[1:] {
		_, p, _ := strings.Cut(c, ";")
		p, _, _ = strings.Cut(p, "\x1b\\")
		enc.WriteString(p)
	}
	z, _ := base64.StdEncoding.DecodeString(enc.String())
	r, err := zlib.NewReader(bytes.NewReader(z))
	if err != nil {
		t.Fatal(err)
	}
	pix, _ := io.ReadAll(r)
	if len(pix) != 250*160*4 {
		t.Fatalf("%d bytes of pixels", len(pix))
	}
	if i := (60*250 + 50) * 4; pix[i] != 255 || pix[i+1] != 0 || pix[i+3] != 255 {
		t.Fatalf("pixel %v", pix[i:i+4])
	}
}

// An opaque tile goes as RGB (f=24), the same pixels a quarter smaller.
func TestOpaqueTilesSendRGB(t *testing.T) {
	s := New(Geometry{Cols: 10, Rows: 5, CellW: 10, CellH: 20}, 256)
	for i := range s.Img.Pix {
		s.Img.Pix[i] = 255
	}
	s.Img.Set(3, 4, color.RGBA{10, 20, 30, 255})
	var out bytes.Buffer
	s.Flush(&out)
	head, rest, _ := strings.Cut(strings.TrimPrefix(out.String()[strings.Index(out.String(), "\x1b_Ga=T"):], "\x1b_G"), ";")
	if !strings.Contains(head, "f=24,s=100,v=100") {
		t.Fatalf("sent %q", head)
	}
	payload, _, _ := strings.Cut(rest, "\x1b\\")
	z, _ := base64.StdEncoding.DecodeString(payload)
	r, _ := zlib.NewReader(bytes.NewReader(z))
	pix, _ := io.ReadAll(r)
	if len(pix) != 100*100*3 {
		t.Fatalf("%d bytes", len(pix))
	}
	if i := (4*100 + 3) * 3; pix[i] != 10 || pix[i+1] != 20 || pix[i+2] != 30 || pix[i+3] != 255 {
		t.Fatalf("pixel %v", pix[i:i+4])
	}

	s.Img.Set(5, 5, color.RGBA{1, 2, 3, 128}) // not opaque now
	s.Invalidate(image.Rect(5, 5, 6, 6))
	out.Reset()
	s.Flush(&out)
	if !strings.Contains(out.String(), "f=32") {
		t.Fatal("a translucent tile went as RGB")
	}
}
