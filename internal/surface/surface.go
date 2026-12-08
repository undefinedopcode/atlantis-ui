// Package surface is a pane's framebuffer, shown through Kitty graphics: an
// RGBA image cut into tiles of whole cells, each its own Kitty image, of
// which only those marked dirty are sent again.
package surface

import (
	"bytes"
	"fmt"
	"hash/maphash"
	"image"
	"io"

	"github.com/undefinedopcode/atlantis-ui/internal/kitty"
)

// TilePx is the default tile size in pixels, rounded to whole cells.
const TilePx = 256

// Geometry is a pane's size: cells, and a cell in pixels.
type Geometry struct {
	Cols, Rows   int
	CellW, CellH int
}

// Px is the pane's size in pixels.
func (g Geometry) Px() image.Point { return image.Pt(g.Cols*g.CellW, g.Rows*g.CellH) }

type tile struct {
	id       uint32
	col, row int             // its top left cell
	r        image.Rectangle // the pixels it covers
	dirty    bool
	// sent is a hash of the pixels last sent (0: none, or not to be
	// trusted): a dirty tile repainted the same isn't sent again.
	sent uint64
}

// Surface is a framebuffer and its tiles. It isn't safe for concurrent use.
type Surface struct {
	// Img is what's drawn. Its bounds start at 0, 0.
	Img *image.RGBA

	geo    Geometry
	tilePx int
	tiles  []tile
	pix    []byte // one tile's pixels, packed
	enc    kitty.Encoder
	frame  bytes.Buffer
	clear  bool // images were dropped (resize): delete all first
}

// New makes a surface for geo, with tiles of about tilePx pixels (0:
// TilePx).
func New(geo Geometry, tilePx int) *Surface {
	if tilePx <= 0 {
		tilePx = TilePx
	}
	s := &Surface{tilePx: tilePx}
	s.enc.W = &s.frame
	s.Resize(geo)
	return s
}

// Geometry is the surface's size.
func (s *Surface) Geometry() Geometry { return s.geo }

// Resize reallocates the framebuffer and tiles for geo. Everything is
// dirty after; the old images are deleted with the next frame.
func (s *Surface) Resize(geo Geometry) {
	s.geo = geo
	px := geo.Px()
	s.Img = image.NewRGBA(image.Rectangle{Max: px})
	tc, tr := max(1, s.tilePx/max(1, geo.CellW)), max(1, s.tilePx/max(1, geo.CellH))
	s.tiles = s.tiles[:0]
	id := uint32(1)
	for row := 0; row < geo.Rows; row += tr {
		for col := 0; col < geo.Cols; col += tc {
			r := image.Rect(col*geo.CellW, row*geo.CellH,
				min(col+tc, geo.Cols)*geo.CellW, min(row+tr, geo.Rows)*geo.CellH)
			s.tiles = append(s.tiles, tile{id: id, col: col, row: row, r: r, dirty: true})
			id++
		}
	}
	s.clear = true
}

// Invalidate marks the tiles r touches to be sent again.
func (s *Surface) Invalidate(r image.Rectangle) {
	for i := range s.tiles {
		if s.tiles[i].r.Overlaps(r) {
			s.tiles[i].dirty = true
		}
	}
}

// InvalidateAll marks every tile, as after the client dropped the
// images: each is sent again, changed or not.
func (s *Surface) InvalidateAll() {
	for i := range s.tiles {
		s.tiles[i].dirty = true
		s.tiles[i].sent = 0
	}
}

// Dirty gives the rectangles of the tiles to be sent: what must be
// repainted before Flush.
func (s *Surface) Dirty() []image.Rectangle {
	var rs []image.Rectangle
	for _, t := range s.tiles {
		if t.dirty {
			rs = append(rs, t.r)
		}
	}
	return rs
}

// tileSeed hashes tiles' pixels.
var tileSeed = maphash.MakeSeed()

// Stats are what one Flush sent.
type Stats struct {
	Tiles, Bytes int
	// Same is how many dirty tiles were left out, painted as they were.
	Same int
}

// Flush writes the dirty tiles to w as one synchronized update and marks
// them clean.
func (s *Surface) Flush(w io.Writer) (Stats, error) {
	var st Stats
	s.frame.Reset()
	s.frame.WriteString("\x1b[?2026h")
	if s.clear {
		s.frame.WriteString(kitty.DeleteAll)
		s.clear = false
	}
	for i := range s.tiles {
		t := &s.tiles[i]
		if !t.dirty {
			continue
		}
		s.pack(t.r)
		t.dirty = false
		if h := maphash.Bytes(tileSeed, s.pix) | 1; h == t.sent {
			st.Same++
			continue
		} else {
			t.sent = h
		}
		fmt.Fprintf(&s.frame, "\x1b[%d;%dH", t.row+1, t.col+1)
		s.enc.Place(t.id, kitty.RGBA, t.r.Dx(), t.r.Dy(), s.pix)
		st.Tiles++
	}
	s.frame.WriteString("\x1b[?2026l")
	st.Bytes = s.frame.Len()
	if st.Tiles == 0 {
		return st, nil
	}
	_, err := w.Write(s.frame.Bytes())
	return st, err
}

// pack copies r's pixels out of Img, row after row.
func (s *Surface) pack(r image.Rectangle) {
	rowBytes := r.Dx() * 4
	n := rowBytes * r.Dy()
	if cap(s.pix) < n {
		s.pix = make([]byte, n)
	}
	s.pix = s.pix[:n]
	for y := 0; y < r.Dy(); y++ {
		off := s.Img.PixOffset(r.Min.X, r.Min.Y+y)
		copy(s.pix[y*rowBytes:], s.Img.Pix[off:off+rowBytes])
	}
}
