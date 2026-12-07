package paint

import (
	"image"
	"image/color"
	"math"
)

// Point is a point in pixels.
type Point struct{ X, Y float32 }

// Polyline strokes the segments through pts, w wide with round joins,
// antialiased.
func Polyline(dst *image.RGBA, pts []Point, w float32, c color.RGBA) {
	if len(pts) == 0 {
		return
	}
	if len(pts) == 1 {
		pts = append(pts, pts[0])
	}
	h := w / 2
	// Each pixel takes its nearest segment's coverage: overlapping
	// segments don't draw their joins twice.
	var r Rect
	r.X0, r.Y0, r.X1, r.Y1 = pts[0].X, pts[0].Y, pts[0].X, pts[0].Y
	for _, p := range pts {
		r.X0, r.Y0, r.X1, r.Y1 = min(r.X0, p.X), min(r.Y0, p.Y), max(r.X1, p.X), max(r.Y1, p.Y)
	}
	clip := r.Inset(-h - 1).Bounds().Intersect(dst.Bounds())
	for y := clip.Min.Y; y < clip.Max.Y; y++ {
		py := float32(y) + 0.5
		for x := clip.Min.X; x < clip.Max.X; x++ {
			px := float32(x) + 0.5
			d := float32(math.MaxFloat32)
			for i := 1; i < len(pts); i++ {
				a, b := pts[i-1], pts[i]
				if px < min(a.X, b.X)-h-1 || px > max(a.X, b.X)+h+1 {
					continue
				}
				d = min(d, segDist(px, py, a, b))
			}
			if cov := coverage(d - h); cov > 0 {
				off := dst.PixOffset(x, y)
				blend(dst.Pix[off:off+4], c, cov)
			}
		}
	}
}

func segDist(px, py float32, a, b Point) float32 {
	dx, dy := b.X-a.X, b.Y-a.Y
	l2 := dx*dx + dy*dy
	t := float32(0)
	if l2 > 0 {
		t = min(max(((px-a.X)*dx+(py-a.Y)*dy)/l2, 0), 1)
	}
	ex, ey := px-(a.X+t*dx), py-(a.Y+t*dy)
	return float32(math.Sqrt(float64(ex*ex + ey*ey)))
}

// Area fills between the line through pts (by x, rising) and the
// horizontal line at base.
func Area(dst *image.RGBA, pts []Point, base float32, c color.RGBA) {
	if len(pts) < 2 {
		return
	}
	b := dst.Bounds()
	x0, x1 := max(int(pts[0].X), b.Min.X), min(int(math.Ceil(float64(pts[len(pts)-1].X))), b.Max.X)
	seg := 1
	for x := x0; x < x1; x++ {
		px := float32(x) + 0.5
		for seg < len(pts)-1 && pts[seg].X < px {
			seg++
		}
		p, q := pts[seg-1], pts[seg]
		t := float32(0)
		if q.X > p.X {
			t = min(max((px-p.X)/(q.X-p.X), 0), 1)
		}
		top := p.Y + (q.Y-p.Y)*t
		lo, hi := min(top, base), max(top, base)
		for y := max(int(lo), b.Min.Y); y < min(int(math.Ceil(float64(hi))), b.Max.Y); y++ {
			cov := min(float32(y+1), hi) - max(float32(y), lo)
			if cov > 0 {
				off := dst.PixOffset(x, y)
				blend(dst.Pix[off:off+4], c, min(cov, 1))
			}
		}
	}
}
