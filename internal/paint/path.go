package paint

import (
	"image"
	"image/color"
	"math"
	"sort"
)

// FillPath fills the polygon pts, of any shape (concave, crossing
// itself: the nonzero rule decides what's inside), antialiased: four
// scanlines a pixel row, each span's ends covering pixels in part. Its
// cost is about rows × edges plus the area filled.
func FillPath(dst *image.RGBA, pts []Point, c color.RGBA) {
	if len(pts) < 3 || c.A == 0 {
		return
	}
	var r Rect
	r.X0, r.Y0, r.X1, r.Y1 = pts[0].X, pts[0].Y, pts[0].X, pts[0].Y
	for _, p := range pts {
		if p.X != p.X || p.Y != p.Y { // NaN: nothing sensible to fill
			return
		}
		r.X0, r.Y0, r.X1, r.Y1 = min(r.X0, p.X), min(r.Y0, p.Y), max(r.X1, p.X), max(r.Y1, p.Y)
	}
	clip := image.Rect(int(math.Floor(float64(r.X0))), int(math.Floor(float64(r.Y0))),
		int(math.Ceil(float64(r.X1))), int(math.Ceil(float64(r.Y1)))).Intersect(dst.Bounds())
	if clip.Empty() {
		return
	}
	const sub = 4
	x0 := float32(clip.Min.X)
	cov := make([]float32, clip.Dx())
	type cross struct {
		x   float32
		dir int
	}
	var xs []cross
	for y := clip.Min.Y; y < clip.Max.Y; y++ {
		clear(cov)
		any := false
		for s := 0; s < sub; s++ {
			sy := float32(y) + (float32(s)+0.5)/sub
			xs = xs[:0]
			for i := range pts {
				a, b := pts[i], pts[(i+1)%len(pts)]
				if a.Y == b.Y || sy < min(a.Y, b.Y) || sy >= max(a.Y, b.Y) {
					continue
				}
				dir := 1
				if b.Y < a.Y {
					dir = -1
				}
				xs = append(xs, cross{a.X + (sy-a.Y)*(b.X-a.X)/(b.Y-a.Y), dir})
			}
			if len(xs) < 2 {
				continue
			}
			sort.Slice(xs, func(i, j int) bool { return xs[i].x < xs[j].x })
			wind := 0
			for i := 0; i < len(xs)-1; i++ {
				wind += xs[i].dir
				if wind == 0 {
					continue
				}
				span(cov, xs[i].x-x0, xs[i+1].x-x0, 1.0/sub)
				any = true
			}
		}
		if !any {
			continue
		}
		off := dst.PixOffset(clip.Min.X, y)
		for i, v := range cov {
			if v > 0 {
				blend(dst.Pix[off+i*4:off+i*4+4], c, min(v, 1))
			}
		}
	}
}

// span adds w to the pixels [a, b) covers, in part at its ends.
func span(cov []float32, a, b, w float32) {
	a, b = max(a, 0), min(b, float32(len(cov)))
	if b <= a {
		return
	}
	ia, ib := int(a), int(b)
	if ia == ib {
		cov[ia] += (b - a) * w
		return
	}
	cov[ia] += (float32(ia+1) - a) * w
	for i := ia + 1; i < ib; i++ {
		cov[i] += w
	}
	if ib < len(cov) {
		cov[ib] += (b - float32(ib)) * w
	}
}
