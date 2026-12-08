package surface

import (
	"image"
	"image/color"
	"io"
	"testing"
)

// A dirty tile painted as it was isn't sent again, unless everything is
// to be (the images were dropped).
func TestUnchangedTilesSkipped(t *testing.T) {
	s := New(Geometry{Cols: 80, Rows: 24, CellW: 9, CellH: 18}, 0)
	st, _ := s.Flush(io.Discard)
	all := st.Tiles
	if all == 0 {
		t.Fatal("nothing sent at first")
	}
	s.Invalidate(s.Img.Bounds())
	if st, _ = s.Flush(io.Discard); st.Tiles != 0 || st.Same != all {
		t.Fatalf("repainted the same: sent %d, same %d; want 0, %d", st.Tiles, st.Same, all)
	}
	s.Img.Set(5, 5, color.RGBA{255, 0, 0, 255})
	s.Invalidate(image.Rect(0, 0, 10, 10))
	if st, _ = s.Flush(io.Discard); st.Tiles != 1 {
		t.Fatalf("one tile changed: sent %d", st.Tiles)
	}
	s.InvalidateAll()
	if st, _ = s.Flush(io.Discard); st.Tiles != all {
		t.Fatalf("after InvalidateAll: sent %d of %d", st.Tiles, all)
	}
	s.Resend()
	if d := s.Dirty(); len(d) != 0 || !s.Pending() {
		t.Fatalf("Resend asks for a repaint of %v", d)
	}
	if st, _ = s.Flush(io.Discard); st.Tiles != all {
		t.Fatalf("after Resend: sent %d of %d", st.Tiles, all)
	}
}
