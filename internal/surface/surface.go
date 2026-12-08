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
	// damage is what of it must be painted again (within r): the
	// rest of Img is as it was, so only it is.
	damage image.Rectangle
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
			s.tiles = append(s.tiles, tile{id: id, col: col, row: row, r: r, dirty: true, damage: r})
			id++
		}
	}
	s.clear = true
}

// Invalidate says r must be painted again, and the tiles it touches sent
// again.
func (s *Surface) Invalidate(r image.Rectangle) {
	for i := range s.tiles {
		t := &s.tiles[i]
		if t.r.Overlaps(r) {
			t.dirty = true
			t.damage = t.damage.Union(t.r.Intersect(r))
		}
	}
}

// InvalidateAll marks every tile, as after the client dropped the
// images: each is sent again, changed or not.
func (s *Surface) InvalidateAll() {
	for i := range s.tiles {
		s.tiles[i].dirty = true
		s.tiles[i].damage = s.tiles[i].r
		s.tiles[i].sent = 0
	}
}

// Resend marks every tile to be sent again as it is, as after the client
// dropped the images: nothing is repainted.
func (s *Surface) Resend() {
	for i := range s.tiles {
		s.tiles[i].dirty = true
		s.tiles[i].sent = 0
	}
}

// Pending says whether a tile is to be sent (repainted or not).
func (s *Surface) Pending() bool {
	for _, t := range s.tiles {
		if t.dirty {
			return true
		}
	}
	return false
}

// Dirty gives what must be repainted before Flush: within each tile to
// be sent, what changed.
func (s *Surface) Dirty() []image.Rectangle {
	var rs []image.Rectangle
	for _, t := range s.tiles {
		if t.dirty && !t.damage.Empty() {
			rs = append(rs, t.damage)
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
		f := s.pack(t.r)
		t.dirty, t.damage = false, image.Rectangle{}
		if h := maphash.Bytes(tileSeed, s.pix) | 1; h == t.sent {
			st.Same++
			continue
		} else {
			t.sent = h
		}
		fmt.Fprintf(&s.frame, "\x1b[%d;%dH", t.row+1, t.col+1)
		s.enc.Place(t.id, f, t.r.Dx(), t.r.Dy(), s.pix)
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

// pack copies r's pixels out of Img, row after row: as RGB when they're
// all opaque (a quarter fewer bytes to compress, send and convert),
// else RGBA.
func (s *Surface) pack(r image.Rectangle) kitty.Format {
	opaque := true
	for y := r.Min.Y; y < r.Max.Y && opaque; y++ {
		off := s.Img.PixOffset(r.Min.X, y)
		row := s.Img.Pix[off : off+r.Dx()*4]
		for i := 3; i < len(row); i += 4 {
			if row[i] != 255 {
				opaque = false
				break
			}
		}
	}
	bpp := 4
	if opaque {
		bpp = 3
	}
	rowBytes := r.Dx() * bpp
	n := rowBytes * r.Dy()
	if cap(s.pix) < n {
		s.pix = make([]byte, n)
	}
	s.pix = s.pix[:n]
	for y := 0; y < r.Dy(); y++ {
		off := s.Img.PixOffset(r.Min.X, r.Min.Y+y)
		if !opaque {
			copy(s.pix[y*rowBytes:], s.Img.Pix[off:off+rowBytes])
			continue
		}
		src, dst := s.Img.Pix[off:off+r.Dx()*4], s.pix[y*rowBytes:(y+1)*rowBytes]
		for i, j := 0, 0; j < len(dst); i, j = i+4, j+3 {
			dst[j], dst[j+1], dst[j+2] = src[i], src[i+1], src[i+2]
		}
	}
	if opaque {
		return kitty.RGB
	}
	return kitty.RGBA
}
