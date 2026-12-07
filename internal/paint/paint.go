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
	for y := clip.Min.Y; y < clip.Max.Y; y++ {
		py := float32(y) + 0.5 - cy
		off := dst.PixOffset(clip.Min.X, y)
		for x := clip.Min.X; x < clip.Max.X; x, off = x+1, off+4 {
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
	a := cov * float32(c.A) / 255
	if a >= 1 {
		p[0], p[1], p[2], p[3] = c.R, c.G, c.B, 255
		return
	}
	l := func(dst, src uint8) uint8 { return uint8(float32(dst) + (float32(src)-float32(dst))*a + 0.5) }
	p[0], p[1], p[2], p[3] = l(p[0], c.R), l(p[1], c.G), l(p[2], c.B), 255
}

// Overlaps is whether r and o share any area.
func (r Rect) Overlaps(o Rect) bool {
	return r.X0 < o.X1 && o.X0 < r.X1 && r.Y0 < o.Y1 && o.Y0 < r.Y1
}

// Center is r's middle pixel.
func (r Rect) Center() image.Point {
	return image.Pt(int((r.X0+r.X1)/2), int((r.Y0+r.Y1)/2))
}
