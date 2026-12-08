package luaui

import (
	"bytes"
	"image"
	"io"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/undefinedopcode/atlantis-ui/internal/input"
	"github.com/undefinedopcode/atlantis-ui/internal/surface"
)

// paintHost is a Host over a surface, as the real one is.
type paintHost struct{ s *surface.Surface }

func (h paintHost) Invalidate(r image.Rectangle)    { h.s.Invalidate(r) }
func (h paintHost) InvalidateAll()                  { h.s.InvalidateAll() }
func (h paintHost) Point(m input.Mouse) image.Point { return image.Pt(m.X, m.Y) }
func (h paintHost) Copy(string)                     {}
func (h paintHost) Quit()                           {}

// Frames repaint only what was invalidated. So every change must be: what
// each example shows after its timers tick and the pointer goes over it
// is what a full paint gives.
func TestPartialPaintMatchesFull(t *testing.T) {
	files, _ := filepath.Glob("../../examples/*.lua")
	for _, f := range files {
		name := filepath.Base(f)
		if strings.HasSuffix(name, "_test.lua") || name == "claudes.lua" || name == "sessions.lua" { // theirs; needs atlantis
			continue
		}
		t.Run(name, func(t *testing.T) {
			a, err := Load(f, Options{NoAtlantis: true, Log: io.Discard, StateDir: t.TempDir()})
			if err != nil {
				t.Fatal(err)
			}
			defer a.Close()
			g := surface.Geometry{Cols: 100, Rows: 40, CellW: 9, CellH: 18}
			s := surface.New(g, 0)
			h := paintHost{s}
			a.onDirty = s.Invalidate
			a.startSim(g)
			full := image.NewRGBA(s.Img.Rect)
			frame := func(what string) {
				t.Helper()
				for _, r := range s.Dirty() {
					a.Paint(s.Img.SubImage(r).(*image.RGBA))
				}
				s.Flush(io.Discard)
				clear(full.Pix)
				a.Paint(full)
				if !bytes.Equal(full.Pix, s.Img.Pix) {
					for i := range full.Pix {
						if full.Pix[i] != s.Img.Pix[i] {
							t.Fatalf("after %s: differs from a full paint at %d,%d", what, (i/4)%full.Rect.Dx(), (i/4)/full.Rect.Dx())
						}
					}
				}
			}
			frame("the first frame")
			for i := range 3 {
				a.advance(700 * time.Millisecond)
				frame("tick " + string(rune('1'+i)))
			}
			px := g.Px()
			for y := 9; y < px.Y; y += 83 {
				for x := 4; x < px.X; x += 151 {
					a.event(h, input.Mouse{Kind: input.MouseMoved, X: x, Y: y})
					frame("moving the pointer")
				}
			}
			a.advance(time.Second) // tooltips
			frame("a pause")
		})
	}
}
