package ui

// Images: PNG, JPEG, GIF (its first frame) and WebP files, decoded once
// and scaled once per size they're shown at.
//
// An image's natural size is its pixel size, shrunk to the room it has;
// given only a width or a height, it keeps its shape. Fit says how it
// fills a box of another shape: "contain" (all of it, letterboxed; the
// default), "cover" (the box filled, cropped) or "fill" (stretched).

import (
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"os"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"

	"github.com/undefinedopcode/atlantis-graphics/internal/layout"
	"github.com/undefinedopcode/atlantis-graphics/internal/paint"
)

type picture struct {
	img    image.Image // nil if it couldn't be read
	err    error
	mod    int64 // the file's modification time, to notice changes
	scaled map[scaleKey]*image.RGBA
}

type scaleKey struct {
	w, h int
	fit  string
}

// picture loads src, or gives what was loaded, unless the file changed.
func (t *Tree) picture(src string) *picture {
	var mod int64
	if fi, err := os.Stat(src); err == nil {
		mod = fi.ModTime().UnixNano()
	}
	if p := t.pictures[src]; p != nil && p.mod == mod {
		return p
	}
	p := &picture{mod: mod, scaled: map[scaleKey]*image.RGBA{}}
	f, err := os.Open(src)
	if err == nil {
		p.img, _, err = image.Decode(f)
		f.Close()
	}
	if err != nil {
		p.err = fmt.Errorf("%s: %w", src, err)
	}
	t.pictures[src] = p
	return p
}

// measureImage keeps an image's shape: a known width or height decides
// the other; with neither, it's the image's size, shrunk to fit.
func measureImage(p *picture) layout.MeasureFunc {
	iw, ih := float32(160), float32(90) // for one that couldn't be read
	if p.img != nil {
		b := p.img.Bounds()
		iw, ih = float32(max(b.Dx(), 1)), float32(max(b.Dy(), 1))
	}
	return func(known [2]float32, avail [2]layout.AvailableSpace) [2]float32 {
		w, h := known[0], known[1]
		switch {
		case w == w && h == h:
		case w == w:
			h = w * ih / iw
		case h == h:
			w = h * iw / ih
		default:
			w, h = iw, ih
			if avail[0].IsDefinite() && avail[0].Value() < w {
				w, h = avail[0].Value(), avail[0].Value()*ih/iw
			}
		}
		return [2]float32{w, h}
	}
}

// paintImage draws b's image into its box.
func (t *Tree) paintImage(dst *image.RGBA, b *box) {
	p := b.picture
	t.paintPlain(dst, b)
	r := b.rect.Bounds()
	if p.img == nil {
		paint.Box{Radius: 6, Border: t.Theme.Line, BorderW: 1}.Draw(dst, b.rect)
		if f := t.face(b.n, t.FontSize()*0.85); f != nil {
			f.DrawBox(dst, b.rect.X0+8, b.rect.Y0+6, b.rect.X1-8, b.rect.Y1, "Can't show "+b.n.Props.Src, t.Theme.Dim)
		}
		return
	}
	fit := b.n.Props.Fit
	ib := p.img.Bounds()
	iw, ih := float64(ib.Dx()), float64(ib.Dy())
	bw, bh := float64(r.Dx()), float64(r.Dy())
	if bw < 1 || bh < 1 {
		return
	}
	// The size the image is drawn at, centred on the box.
	w, h := bw, bh
	switch fit {
	case "fill":
	case "cover":
		s := max(bw/iw, bh/ih)
		w, h = iw*s, ih*s
	default:
		s := min(bw/iw, bh/ih)
		w, h = iw*s, ih*s
	}
	k := scaleKey{int(w + 0.5), int(h + 0.5), fit}
	if k.w < 1 || k.h < 1 {
		return
	}
	img := p.scaled[k]
	if img == nil {
		if len(p.scaled) >= 4 { // sizes from resizing; keep only the latest
			clear(p.scaled)
		}
		img = image.NewRGBA(image.Rect(0, 0, k.w, k.h))
		draw.CatmullRom.Scale(img, img.Bounds(), p.img, ib, draw.Src, nil)
		p.scaled[k] = img
	}
	at := image.Pt(r.Min.X+(r.Dx()-k.w)/2, r.Min.Y+(r.Dy()-k.h)/2)
	area := r.Intersect(dst.Bounds())
	draw.Draw(dst, area, img, area.Min.Sub(at), draw.Over)
}
