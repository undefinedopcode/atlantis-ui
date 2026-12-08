// Package paint draws shapes into an RGBA image on the CPU: fills and
// antialiased rounded rectangles with borders, evaluated as signed
// distance fields as zeropoint's shaders do. Drawing is clipped to the
// destination's bounds, so painting a sub-image paints only that part.
package paint

import (
	"image"
	"image/color"
	"image/draw"
	"math"
)

// Rect is a box in pixels, with fractional edges.
type Rect struct{ X0, Y0, X1, Y1 float32 }

// RectXYWH is a Rect from a position and size, as layouts give them.
func RectXYWH(x, y, w, h float32) Rect { return Rect{x, y, x + w, y + h} }

// Bounds are the pixels r touches.
func (r Rect) Bounds() image.Rectangle {
	return image.Rect(int(math.Floor(float64(r.X0))), int(math.Floor(float64(r.Y0))),
		int(math.Ceil(float64(r.X1))), int(math.Ceil(float64(r.Y1))))
}

// Inset is r with d taken off every side.
func (r Rect) Inset(d float32) Rect { return Rect{r.X0 + d, r.Y0 + d, r.X1 - d, r.Y1 - d} }

// Contains says whether p is inside r.
func (r Rect) Contains(p image.Point) bool {
	x, y := float32(p.X), float32(p.Y)
	return x >= r.X0 && x < r.X1 && y >= r.Y0 && y < r.Y1
}

// Fill paints r (whole pixels) with c, replacing what's there.
func Fill(dst *image.RGBA, r image.Rectangle, c color.RGBA) {
	draw.Draw(dst, r.Intersect(dst.Bounds()), image.NewUniform(c), image.Point{}, draw.Src)
}

// Box is a rounded rectangle: a fill, and a border inside its edge.
type Box struct {
	Radius float32
	Fill   color.RGBA
	// Border is drawn BorderW wide inside the edge, with the inner radius
	// Radius - BorderW, as CSS draws it.
	Border  color.RGBA
	BorderW float32
}

// Draw paints b over dst at r, antialiased.
func (b Box) Draw(dst *image.RGBA, r Rect) {
	clip := r.Bounds().Intersect(dst.Bounds())
	if clip.Empty() {
		return
	}
	cx, cy := (r.X0+r.X1)/2, (r.Y0+r.Y1)/2
	hw, hh := (r.X1-r.X0)/2, (r.Y1-r.Y0)/2
	rad := min(b.Radius, hw, hh)
	// The core: pixels far enough inside (past the corners' radius and
	// the border, and a pixel more for rounding) that they're the fill,
	// wholly covered. Painted without the distance field.
	m := max(rad, b.BorderW+0.5) + 1
	var core image.Rectangle // image.Rect would swap a backwards one's edges
	core.Min = image.Pt(int(math.Ceil(float64(cx-hw+m))), int(math.Ceil(float64(cy-hh+m))))
	core.Max = image.Pt(int(math.Floor(float64(cx+hw-m))), int(math.Floor(float64(cy+hh-m))))
	core = core.Intersect(clip) // empty if backwards
	for y := clip.Min.Y; y < clip.Max.Y; y++ {
		py := float32(y) + 0.5 - cy
		off := dst.PixOffset(clip.Min.X, y)
		for x := clip.Min.X; x < clip.Max.X; x, off = x+1, off+4 {
			if y >= core.Min.Y && y < core.Max.Y && x == core.Min.X {
				fillSpan(dst.Pix[off:off+4*core.Dx()], b.Fill)
				x += core.Dx() - 1
				off += 4 * (core.Dx() - 1)
				continue
			}
			d := roundBox(float32(x)+0.5-cx, py, hw, hh, rad)
			outer := coverage(d)
			if outer == 0 {
				continue
			}
			c := b.Fill
			if b.BorderW > 0 {
				inner := coverage(d + b.BorderW)
				c = mix(b.Border, b.Fill, inner/outer)
			}
			blend(dst.Pix[off:off+4], c, outer)
		}
	}
}

// fillSpan draws c over a run of pixels, wholly covered: as blend with
// coverage 1 does each.
func fillSpan(p []byte, c color.RGBA) {
	if c.A == 255 {
		for i := 0; i < len(p); i += 4 {
			p[i], p[i+1], p[i+2], p[i+3] = c.R, c.G, c.B, 255
		}
		return
	}
	for i := 0; i < len(p); i += 4 {
		blendA(p[i:i+4], c, uint32(c.A))
	}
}

// roundBox is the signed distance from (px, py), relative to the box's
// centre, to a box of half-size hw×hh with corners of radius rad.
func roundBox(px, py, hw, hh, rad float32) float32 {
	qx := abs(px) - (hw - rad)
	qy := abs(py) - (hh - rad)
	ox, oy := max(qx, 0), max(qy, 0)
	return float32(math.Sqrt(float64(ox*ox+oy*oy))) + min(max(qx, qy), 0) - rad
}

func coverage(d float32) float32 { return min(max(0.5-d, 0), 1) }

func abs(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// mix is a at t=0, b at t=1.
func mix(a, b color.RGBA, t float32) color.RGBA {
	l := func(x, y uint8) uint8 { return uint8(float32(x) + (float32(y)-float32(x))*t + 0.5) }
	return color.RGBA{l(a.R, b.R), l(a.G, b.G), l(a.B, b.B), l(a.A, b.A)}
}

// blend draws c (straight alpha) over the pixel p with coverage cov.
// The surface is opaque, so p's alpha stays 255.
func blend(p []byte, c color.RGBA, cov float32) {
	a := uint32(cov*float32(c.A) + 0.5)
	if a >= 255 {
		p[0], p[1], p[2], p[3] = c.R, c.G, c.B, 255
		return
	}
	blendA(p, c, a)
}

// Blend draws c (straight alpha) over the pixel p with coverage cov.
func Blend(p []byte, c color.RGBA, cov float32) { blend(p, c, cov) }

// blendA draws c over p at alpha a, 0 to 255.
func blendA(p []byte, c color.RGBA, a uint32) {
	na := 255 - a
	p[0] = uint8((uint32(p[0])*na + uint32(c.R)*a + 127) / 255)
	p[1] = uint8((uint32(p[1])*na + uint32(c.G)*a + 127) / 255)
	p[2] = uint8((uint32(p[2])*na + uint32(c.B)*a + 127) / 255)
	p[3] = 255
}

// FillRect fills r, its edges covering pixels in part: quicker than a
// Box for a plain rectangle.
func FillRect(dst *image.RGBA, r Rect, c color.RGBA) {
	if c.A == 0 || r.X1 <= r.X0 || r.Y1 <= r.Y0 {
		return
	}
	clip := image.Rect(int(math.Floor(float64(r.X0))), int(math.Floor(float64(r.Y0))),
		int(math.Ceil(float64(r.X1))), int(math.Ceil(float64(r.Y1)))).Intersect(dst.Bounds())
	if clip.Empty() {
		return
	}
	over := func(i int, lo, hi float32) float32 {
		return max(min(float32(i+1), hi)-max(float32(i), lo), 0)
	}
	// A row of the interior at full coverage, to copy when opaque.
	var row []byte
	if c.A == 255 {
		row = make([]byte, clip.Dx()*4)
		for i := 0; i < len(row); i += 4 {
			row[i], row[i+1], row[i+2], row[i+3] = c.R, c.G, c.B, 255
		}
	}
	for y := clip.Min.Y; y < clip.Max.Y; y++ {
		cy := over(y, r.Y0, r.Y1)
		off := dst.PixOffset(clip.Min.X, y)
		full := cy >= 1
		for x := clip.Min.X; x < clip.Max.X; x, off = x+1, off+4 {
			cx := over(x, r.X0, r.X1)
			if full && cx >= 1 && row != nil {
				// The run of whole pixels to the last one wholly in.
				end := min(int(math.Floor(float64(r.X1))), clip.Max.X)
				if end > x {
					n := (end - x) * 4
					copy(dst.Pix[off:off+n], row[:n])
					off += n - 4
					x = end - 1
					continue
				}
			}
			if cov := cx * cy; cov > 0 {
				blend(dst.Pix[off:off+4], c, cov)
			}
		}
	}
}

// Overlaps is whether r and o share any area.
func (r Rect) Overlaps(o Rect) bool {
	return r.X0 < o.X1 && o.X0 < r.X1 && r.Y0 < o.Y1 && o.Y0 < r.Y1
}

// Center is r's middle pixel.
func (r Rect) Center() image.Point {
	return image.Pt(int((r.X0+r.X1)/2), int((r.Y0+r.Y1)/2))
}
