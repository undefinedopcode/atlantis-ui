// demo runs the engine core without Lua: a flex and grid layout of
// cards in the pane, which follow its size; the mouse hovers and clicks
// them, Tab moves focus, Enter or space selects, r sends everything
// again, q quits.
package main

import (
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"

	"github.com/undefinedopcode/atlantis-graphics/internal/host"
	"github.com/undefinedopcode/atlantis-graphics/internal/input"
	"github.com/undefinedopcode/atlantis-graphics/internal/layout"
	"github.com/undefinedopcode/atlantis-graphics/internal/paint"
	"github.com/undefinedopcode/atlantis-graphics/internal/surface"
	"github.com/undefinedopcode/atlantis-graphics/internal/text"
)

var (
	bg       = color.RGBA{0x1b, 0x1d, 0x26, 0xff}
	panel    = color.RGBA{0x26, 0x29, 0x36, 0xff}
	line     = color.RGBA{0x3a, 0x3e, 0x52, 0xff}
	hover    = color.RGBA{0x32, 0x36, 0x4a, 0xff}
	selected = color.RGBA{0xe0, 0x8a, 0x3c, 0xff}
	focus    = color.RGBA{0x7a, 0xa2, 0xf7, 0xff}
	header   = color.RGBA{0x2f, 0x33, 0x45, 0xff}
	ink      = color.RGBA{0xdc, 0xdf, 0xe8, 0xff}
	dim      = color.RGBA{0x8a, 0x90, 0xa6, 0xff}
)

var cardText = []struct{ title, body string }{
	{"Layout", "Flex rows and columns, and CSS grid, from zeropoint's Taffy port. Resize the pane and everything follows."},
	{"Tiles", "The pane is cut into tiles of whole cells. Only tiles that changed are painted and sent again, as Kitty images."},
	{"Input", "Hover and click with the mouse. Tab and Shift+Tab move focus; Enter or space selects. r sends everything again; q quits."},
}

type demo struct {
	header paint.Rect
	items  []paint.Rect
	hover  int // -1: none
	focus  int
	sel    map[int]bool

	body, title *text.Face
	stats       string
}

func main() {
	shot := flag.String("png", "", "paint one frame of a 120x40 pane (9x18 cells) to this PNG and quit")
	flag.Parse()
	d := &demo{hover: -1, sel: map[int]bool{}}
	if *shot != "" {
		g := surface.Geometry{Cols: 120, Rows: 40, CellW: 9, CellH: 18}
		d.Resize(nil, g)
		d.hover, d.focus, d.sel[1] = 2, 4, true
		img := image.NewRGBA(image.Rectangle{Max: g.Px()})
		d.Paint(img)
		f, err := os.Create(*shot)
		if err == nil {
			err = png.Encode(f, img)
			f.Close()
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, "demo:", err)
			os.Exit(1)
		}
		return
	}
	if err := host.Run(d, host.Options{}); err != nil {
		fmt.Fprintln(os.Stderr, "demo:", err)
		os.Exit(1)
	}
}

func style(f func(*layout.Style)) layout.Style {
	s := layout.NewStyle()
	f(&s)
	return s
}

func (d *demo) Resize(h *host.Host, g surface.Geometry) {
	fr := layout.Track{Kind: layout.TrackFr, Value: 1}
	var cards, cells []*layout.Node
	for range 3 {
		cards = append(cards, &layout.Node{Style: style(func(s *layout.Style) { s.Grow, s.Basis = 1, layout.Length(0) })})
	}
	for range 6 {
		cells = append(cells, &layout.Node{Style: layout.NewStyle()})
	}
	hdr := &layout.Node{Style: style(func(s *layout.Style) { s.Size[1], s.Shrink = layout.Length(48), 0 })}
	row := &layout.Node{Style: style(func(s *layout.Style) {
		s.Direction, s.Grow, s.Gap = layout.Row, 1, [2]float32{16, 16}
	}), Children: cards}
	grid := &layout.Node{Style: style(func(s *layout.Style) {
		s.Display, s.Gap = layout.Grid, [2]float32{12, 12}
		s.Columns = []layout.Track{fr, fr, fr}
		s.Rows = []layout.Track{fr, fr}
		s.Size[1], s.Shrink = layout.Percent(0.35), 0
	}), Children: cells}
	root := &layout.Node{Style: style(func(s *layout.Style) {
		s.Direction, s.Gap = layout.Column, [2]float32{16, 16}
		s.Padding = layout.Edges{Left: 24, Right: 24, Top: 24, Bottom: 24}
		s.Size = [2]layout.Dimension{layout.Percent(1), layout.Percent(1)}
	}), Children: []*layout.Node{hdr, row, grid}}

	size := float32(g.CellH) * 0.78
	d.body, d.title = text.GoRegular().Face(size), text.GoBold().Face(size*1.25)

	px := g.Px()
	layout.Compute(root, float32(px.X), float32(px.Y))

	abs := func(parent, n *layout.Node) paint.Rect {
		return paint.RectXYWH(parent.Layout.X+n.Layout.X, parent.Layout.Y+n.Layout.Y, n.Layout.W, n.Layout.H)
	}
	d.header = abs(root, hdr)
	d.items = d.items[:0]
	for _, parent := range []*layout.Node{row, grid} {
		at := abs(root, parent)
		for _, n := range parent.Children {
			d.items = append(d.items, paint.RectXYWH(at.X0+n.Layout.X, at.Y0+n.Layout.Y, n.Layout.W, n.Layout.H))
		}
	}
}

// dirty marks item i (and its focus ring) to be painted again.
func (d *demo) dirty(h *host.Host, i int) {
	if i >= 0 && i < len(d.items) {
		h.Invalidate(d.items[i].Inset(-4).Bounds())
	}
}

func (d *demo) Event(h *host.Host, ev input.Event) {
	if h != nil {
		st, n := h.LastFrame()
		g := h.Geometry()
		d.stats = fmt.Sprintf("%d×%d px · %d frames · last %d tiles, %.1f KB", g.Px().X, g.Px().Y, n, st.Tiles, float64(st.Bytes)/1024)
		h.Invalidate(d.header.Bounds())
	}
	switch e := ev.(type) {
	case input.Mouse:
		hit := -1
		p := h.Point(e)
		for i, r := range d.items {
			if r.Contains(p) {
				hit = i
			}
		}
		if hit != d.hover {
			d.dirty(h, d.hover)
			d.dirty(h, hit)
			d.hover = hit
		}
		if e.Kind == input.MouseDown && e.Button == input.ButtonLeft && hit >= 0 {
			d.dirty(h, d.focus)
			d.focus = hit
			d.sel[hit] = !d.sel[hit]
		}
	case input.Key:
		if e.Release {
			return
		}
		switch {
		case e.Code == input.KeyTab, e.Code == input.KeyBackTab:
			d.dirty(h, d.focus)
			step := 1
			if e.Code == input.KeyBackTab {
				step = len(d.items) - 1
			}
			d.focus = (d.focus + step) % len(d.items)
			d.dirty(h, d.focus)
		case e.Code == input.KeyEnter, e.Code == input.KeyChar && e.Rune == ' ':
			d.sel[d.focus] = !d.sel[d.focus]
			d.dirty(h, d.focus)
		case e.Code == input.KeyChar && e.Rune == 'r':
			h.InvalidateAll()
		case e.Code == input.KeyChar && (e.Rune == 'q' || e.Rune == 'c' && e.Mods&input.Ctrl != 0):
			h.Quit()
		}
	}
}

func (d *demo) Paint(dst *image.RGBA) {
	paint.Fill(dst, dst.Bounds(), bg)
	paint.Box{Radius: 10, Fill: header, Border: line, BorderW: 1}.Draw(dst, d.header)
	mid := (d.header.Y0 + d.header.Y1) / 2
	d.title.Draw(dst, d.header.X0+16, mid+d.title.Ascent/2-2, "atlantis-graphics", ink)
	if d.stats != "" {
		d.body.Draw(dst, d.header.X1-16-d.body.Advance(d.stats), mid+d.body.Ascent/2-2, d.stats, dim)
	}
	for i, r := range d.items {
		b := paint.Box{Radius: 12, Fill: panel, Border: line, BorderW: 1}
		if i == d.hover {
			b.Fill = hover
		}
		if d.sel[i] {
			b.Border, b.BorderW = selected, 3
		}
		b.Draw(dst, r)
		pad := float32(16)
		in := r.Inset(pad)
		if i < len(cardText) {
			d.title.Draw(dst, in.X0, in.Y0+d.title.Ascent, cardText[i].title, ink)
			d.body.DrawBox(dst, in.X0, in.Y0+d.title.LineHeight+8, in.X1, in.Y1, cardText[i].body, dim)
		} else {
			label := fmt.Sprintf("Cell %d", i-len(cardText)+1)
			if d.sel[i] {
				label += " · selected"
			}
			d.body.Draw(dst, in.X0, in.Y0+d.body.Ascent, label, ink)
		}
		if i == d.focus {
			paint.Box{Radius: 15, Border: focus, BorderW: 2}.Draw(dst, r.Inset(-4))
		}
	}
}
