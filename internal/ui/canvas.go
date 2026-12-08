package ui

// Canvas: a node the app draws on in its own pixels, with shapes, text
// and sprites. Its Draw is called once its size is known (each render,
// after layout), giving a list of operations; the canvas is painted from
// that list, and repainted only when it changes. An animated canvas is
// drawn again every frame (Animate), between renders.

import (
	"encoding/binary"
	"hash/fnv"
	"image"
	"image/color"
	"math"
	"sync/atomic"
	"time"

	"github.com/undefinedopcode/atlantis-ui/internal/input"
	"github.com/undefinedopcode/atlantis-ui/internal/layout"
	"github.com/undefinedopcode/atlantis-ui/internal/paint"
)

// Canvas is a canvas node's drawing and callbacks.
type Canvas struct {
	// Draw records the canvas's contents for its size, in its pixels.
	Draw func(w, h float32) *Drawing
	// Animate draws it again every frame, FPS a second (30; at most 60).
	Animate bool
	FPS     float32
	// OnPointer is given what the pointer did on it ("down", "up",
	// "drag", "move"), where, in its pixels. Events says which of those
	// it wants.
	OnPointer func(ev string, x, y float32)
	Events    uint8
}

// Canvas events.
const (
	CanvasDown uint8 = 1 << iota
	CanvasUp
	CanvasDrag
	CanvasMove
)

// OpKind is what a canvas operation draws.
type OpKind uint8

const (
	OpClear  OpKind = iota // the canvas filled with Fill
	OpRect                 // X, Y, W, H, corners of radius R
	OpCircle               // centre X, Y, radius R
	OpPath                 // Pts, Closed
	OpText                 // Text at X, Y
	OpSprite               // a Sprite's Frame, placed by M
)

// CanvasOp is one thing drawn on a canvas. A colour with no alpha is
// none: a shape's Fill, its Stroke (Width wide), a text's Fill.
type CanvasOp struct {
	Kind         OpKind
	X, Y, W, H   float32
	R            float32
	Pts          []paint.Point
	Closed       bool
	Fill, Stroke color.RGBA
	Width        float32
	Text         string
	Size         float32
	Bold, Mono   bool
	// Align is a text's place across X: 0 starts there, 1 centres on
	// it, 2 ends there; VAlign the same down from Y (0: its top).
	Align, VAlign uint8
	Sprite        *Sprite
	Frame         int
	// M places the sprite: a sprite pixel (u, v) goes to (M[0]u + M[2]v
	// + M[4], M[1]u + M[3]v + M[5]).
	M     [6]float32
	Alpha float32
}

// Drawing is a canvas's operations, and their sum.
type Drawing struct {
	Ops []CanvasOp
	sum uint64
	h   [8]byte
}

// Add records op.
func (d *Drawing) Add(op CanvasOp) {
	d.Ops = append(d.Ops, op)
	h := fnv.New64a()
	binary.LittleEndian.PutUint64(d.h[:], d.sum)
	h.Write(d.h[:])
	f := func(vs ...float32) {
		for _, v := range vs {
			binary.LittleEndian.PutUint32(d.h[:4], math.Float32bits(v))
			h.Write(d.h[:4])
		}
	}
	h.Write([]byte{byte(op.Kind), b2i(op.Closed), b2i(op.Bold), b2i(op.Mono), op.Align, op.VAlign,
		op.Fill.R, op.Fill.G, op.Fill.B, op.Fill.A, op.Stroke.R, op.Stroke.G, op.Stroke.B, op.Stroke.A})
	f(op.X, op.Y, op.W, op.H, op.R, op.Width, op.Size, op.Alpha)
	for _, p := range op.Pts {
		f(p.X, p.Y)
	}
	f(op.M[:]...)
	h.Write([]byte(op.Text))
	if op.Sprite != nil {
		binary.LittleEndian.PutUint64(d.h[:], op.Sprite.id)
		h.Write(d.h[:])
		binary.LittleEndian.PutUint64(d.h[:], uint64(op.Frame))
		h.Write(d.h[:])
	}
	d.sum = h.Sum64()
}

// Sum stands for everything drawn.
func (d *Drawing) Sum() uint64 { return d.sum }

func b2i(b bool) byte {
	if b {
		return 1
	}
	return 0
}

// Sprite is an image to draw on canvases, in frames of one size.
type Sprite struct {
	Frames []*image.RGBA
	id     uint64
}

var spriteIDs atomic.Uint64

// NewSprite makes a sprite of frames, all of the first's size.
func NewSprite(frames []*image.RGBA) *Sprite {
	return &Sprite{Frames: frames, id: spriteIDs.Add(1)}
}

// Size is a frame's size.
func (s *Sprite) Size() (w, h int) {
	if len(s.Frames) == 0 {
		return 0, 0
	}
	b := s.Frames[0].Bounds()
	return b.Dx(), b.Dy()
}

// measureCanvas: a canvas is as big as it's made; else as wide as it
// may be (300 px, with no limit) and 200 px high.
func measureCanvas(known [2]float32, avail [2]layout.AvailableSpace) [2]float32 {
	w, h := known[0], known[1]
	if w != w {
		w = 300
		if avail[0].IsDefinite() {
			w = avail[0].Value()
		}
	}
	if h != h {
		h = 200
	}
	return [2]float32{w, h}
}

// drawCanvas records b's drawing for its size.
func (t *Tree) drawCanvas(b *box) {
	c := b.n.Canvas
	b.drawing = nil
	if c == nil || c.Draw == nil {
		return
	}
	w, h := b.rect.X1-b.rect.X0, b.rect.Y1-b.rect.Y0
	if w <= 0 || h <= 0 {
		return
	}
	b.drawing = c.Draw(w, h)
}

// canvasSum is b's drawing's sum.
func canvasSum(b *box) uint64 {
	if b.drawing == nil {
		return 0
	}
	return b.drawing.sum
}

// Animating is how often the animated canvases shown want drawing (0:
// none shows).
func (t *Tree) Animating() time.Duration {
	var every time.Duration
	for _, b := range t.boxes {
		c := b.n.Canvas
		if c == nil || !c.Animate || b.visible().Empty() {
			continue
		}
		fps := c.FPS
		if fps <= 0 {
			fps = 30
		}
		d := time.Duration(float32(time.Second) / min(fps, 60))
		if every == 0 || d < every {
			every = d
		}
	}
	return every
}

// Animate draws the animated canvases shown again, giving where they
// changed.
func (t *Tree) Animate() []image.Rectangle {
	var dirty []image.Rectangle
	for _, b := range t.boxes {
		c := b.n.Canvas
		if c == nil || !c.Animate || b.visible().Empty() {
			continue
		}
		before := canvasSum(b)
		t.drawCanvas(b)
		if canvasSum(b) != before {
			b.sig = t.signature(b)
			dirty = append(dirty, b.visible())
		}
	}
	return dirty
}

// paintCanvas draws b's operations, from its top left.
func (t *Tree) paintCanvas(dst *image.RGBA, b *box) {
	if bg := b.n.Props.BG; bg != nil {
		paint.Box{Radius: or(b.n.Props.Radius, 0), Fill: *bg}.Draw(dst, b.rect)
	}
	if b.drawing == nil {
		return
	}
	ox, oy := b.rect.X0, b.rect.Y0
	at := func(p paint.Point) paint.Point { return paint.Point{X: p.X + ox, Y: p.Y + oy} }
	for i := range b.drawing.Ops {
		op := &b.drawing.Ops[i]
		switch op.Kind {
		case OpClear:
			paint.FillRect(dst, b.rect, op.Fill)
		case OpRect, OpCircle:
			if op.Kind == OpRect && op.R <= 0 && (op.Stroke.A == 0 || op.Width <= 0) {
				paint.FillRect(dst, paint.RectXYWH(op.X+ox, op.Y+oy, op.W, op.H), op.Fill)
				continue
			}
			r := paint.RectXYWH(op.X+ox, op.Y+oy, op.W, op.H)
			rad := op.R
			if op.Kind == OpCircle {
				r = paint.Rect{X0: op.X + ox - op.R, Y0: op.Y + oy - op.R, X1: op.X + ox + op.R, Y1: op.Y + oy + op.R}
			}
			bw := float32(0)
			if op.Stroke.A > 0 {
				bw = op.Width
			}
			fill := op.Fill
			if fill.A == 0 && bw > 0 {
				fill = color.RGBA{op.Stroke.R, op.Stroke.G, op.Stroke.B, 0} // the border fades to nothing inside
			}
			paint.Box{Radius: rad, Fill: fill, Border: op.Stroke, BorderW: bw}.Draw(dst, r)
		case OpPath:
			pts := make([]paint.Point, len(op.Pts))
			for i, p := range op.Pts {
				pts[i] = at(p)
			}
			if op.Fill.A > 0 && len(pts) >= 3 {
				paint.FillPath(dst, pts, op.Fill)
			}
			if op.Stroke.A > 0 && op.Width > 0 {
				if op.Closed && len(pts) > 2 {
					pts = append(pts, pts[0])
				}
				paint.Polyline(dst, pts, op.Width, op.Stroke)
			}
		case OpText:
			if op.Fill.A == 0 || op.Text == "" {
				continue
			}
			f := t.Regular
			if op.Bold {
				f = t.Bold
			}
			if op.Mono {
				f = t.Mono
			}
			size := op.Size
			if size <= 0 {
				size = t.FontSize()
			}
			face := t.graphFace(f, size)
			x, y := op.X+ox, op.Y+oy
			x -= face.Advance(op.Text) * float32(op.Align) / 2
			y -= face.LineHeight * float32(op.VAlign) / 2
			face.Draw(dst, x, y+face.Ascent, op.Text, op.Fill)
		case OpSprite:
			if op.Sprite == nil || len(op.Sprite.Frames) == 0 {
				continue
			}
			fr := op.Sprite.Frames[((op.Frame%len(op.Sprite.Frames))+len(op.Sprite.Frames))%len(op.Sprite.Frames)]
			m := op.M
			m[4] += ox
			m[5] += oy
			drawSprite(dst, fr, m, op.Alpha)
		}
	}
}

// drawSprite draws src through m (its pixels to dst's), nearest pixel,
// so pixel art stays sharp, at alpha.
func drawSprite(dst *image.RGBA, src *image.RGBA, m [6]float32, alpha float32) {
	sb := src.Bounds()
	sw, sh := float32(sb.Dx()), float32(sb.Dy())
	det := m[0]*m[3] - m[1]*m[2]
	if det == 0 || alpha <= 0 {
		return
	}
	// Where the sprite's corners land.
	x0, y0 := float32(math.Inf(1)), float32(math.Inf(1))
	x1, y1 := float32(math.Inf(-1)), float32(math.Inf(-1))
	for _, c := range [4][2]float32{{0, 0}, {sw, 0}, {0, sh}, {sw, sh}} {
		x := m[0]*c[0] + m[2]*c[1] + m[4]
		y := m[1]*c[0] + m[3]*c[1] + m[5]
		x0, y0, x1, y1 = min(x0, x), min(y0, y), max(x1, x), max(y1, y)
	}
	clip := image.Rect(int(math.Floor(float64(x0))), int(math.Floor(float64(y0))),
		int(math.Ceil(float64(x1))), int(math.Ceil(float64(y1)))).Intersect(dst.Bounds())
	// The inverse: a screen pixel's centre back to the sprite.
	ia, ib, ic, id := m[3]/det, -m[1]/det, -m[2]/det, m[0]/det
	for y := clip.Min.Y; y < clip.Max.Y; y++ {
		py := float32(y) + 0.5 - m[5]
		off := dst.PixOffset(clip.Min.X, y)
		for x := clip.Min.X; x < clip.Max.X; x, off = x+1, off+4 {
			px := float32(x) + 0.5 - m[4]
			u := ia*px + ic*py
			v := ib*px + id*py
			if u < 0 || v < 0 || u >= sw || v >= sh {
				continue
			}
			so := src.PixOffset(sb.Min.X+int(u), sb.Min.Y+int(v))
			a := src.Pix[so+3]
			if a == 0 {
				continue
			}
			c := color.RGBA{src.Pix[so], src.Pix[so+1], src.Pix[so+2], a}
			if a < 255 { // premultiplied in an image.RGBA: back to straight
				c.R = uint8(min(int(c.R)*255/int(a), 255))
				c.G = uint8(min(int(c.G)*255/int(a), 255))
				c.B = uint8(min(int(c.B)*255/int(a), 255))
			}
			paint.Blend(dst.Pix[off:off+4], c, alpha)
		}
	}
}

// canvasAt is the canvas at p, on top, if any.
func (t *Tree) canvasAt(p image.Point) *box {
	stop := t.layerFrom()
	if t.inPopup(p) {
		return nil
	}
	for i := len(t.boxes) - 1; i >= stop; i-- {
		b := t.boxes[i]
		if !b.rect.Contains(p) || !b.clip.Contains(p) {
			continue
		}
		if b.n.Canvas != nil {
			return b
		}
		if b.focusable || b.n.Type == "dialog" {
			return nil // something over it takes the pointer
		}
	}
	return nil
}

// canvasPointer gives a canvas what the pointer did: a press on one is
// followed (drags, and its release) wherever the pointer goes.
func (t *Tree) canvasPointer(kind pointerKind, p image.Point) (handled bool, call func()) {
	send := func(b *box, ev string, want uint8) func() {
		c := b.n.Canvas
		if c == nil || c.OnPointer == nil || c.Events&want == 0 {
			return nil
		}
		x, y := float32(p.X)-b.rect.X0, float32(p.Y)-b.rect.Y0
		return func() { c.OnPointer(ev, x, y) }
	}
	if t.canvasPress != "" {
		b := t.byKey[t.canvasPress]
		switch kind {
		case pointerDrag:
			if b == nil {
				return true, nil
			}
			return true, send(b, "drag", CanvasDrag)
		case pointerUp:
			t.canvasPress = ""
			if b == nil {
				return true, nil
			}
			return true, send(b, "up", CanvasUp)
		}
	}
	b := t.canvasAt(p)
	if b == nil {
		return false, nil
	}
	switch kind {
	case pointerDown:
		t.canvasPress = b.key
		return true, send(b, "down", CanvasDown)
	case pointerMove:
		return false, send(b, "move", CanvasMove)
	}
	return false, nil
}

type pointerKind uint8

const (
	pointerDown pointerKind = iota
	pointerUp
	pointerDrag
	pointerMove
)

// canvasKind is a pointer event as a canvas sees it.
func canvasKind(kind input.MouseKind, button input.Button) (pointerKind, bool) {
	switch {
	case kind == input.MouseDown && button == input.ButtonLeft:
		return pointerDown, true
	case kind == input.MouseUp:
		return pointerUp, true
	case kind == input.MouseDrag:
		return pointerDrag, true
	case kind == input.MouseMoved:
		return pointerMove, true
	}
	return 0, false
}

// MeasureText is text's width and line height at size (0: the theme's),
// as a canvas draws it.
func (t *Tree) MeasureText(s string, size float32, bold, mono bool) (float32, float32) {
	f := t.Regular
	if bold {
		f = t.Bold
	}
	if mono {
		f = t.Mono
	}
	if size <= 0 {
		size = t.FontSize()
	}
	face := t.graphFace(f, size)
	return face.Advance(s), face.LineHeight
}

// FocusedInput is the focused node's OnInput, if it has one.
func (t *Tree) FocusedInput() func(name, text string) {
	if b := t.byKey[t.focus]; b != nil {
		return b.n.OnInput
	}
	return nil
}

// Root is the tree last Set.
func (t *Tree) Root() *Node { return t.root }

// InputText is what an input (or textarea) with id holds now, as typed,
// and whether there is one.
func (t *Tree) InputText(id string) (string, bool) {
	if b := t.byKey["#"+id]; b != nil && b.input != nil {
		return string(b.input.text), true
	}
	return "", false
}

// RectOfText is where the first node showing text (its own text) was
// laid out, topmost layer first.
func (t *Tree) RectOfText(text string) (paint.Rect, bool) {
	for i := len(t.boxes) - 1; i >= 0; i-- {
		b := t.boxes[i]
		if b.n != nil && b.n.Text == text && b.rect.X1 > b.rect.X0 {
			// The nearest clickable box holding it: a button's label is
			// its own box.
			for c := b; c != nil; c = c.parent {
				if c.clickable || c.focusable {
					return c.rect, true
				}
			}
			return b.rect, true
		}
	}
	return paint.Rect{}, false
}

// Reveal scrolls the scroll boxes holding the node with id so it's in
// view, as a user would before clicking it, and gives where it is then
// (only the part in view; ok false if none is).
func (t *Tree) Reveal(id string) (r paint.Rect, ok bool) {
	b := t.byKey["#"+id]
	if b == nil {
		return paint.Rect{}, false
	}
	for p := b.parent; p != nil; p = p.parent {
		if p.scroll != nil {
			t.scrollShow(p, b.rect.Y0, b.rect.Y1)
		}
	}
	r = intersect(b.rect, b.clip)
	return r, r.X1 > r.X0 && r.Y1 > r.Y0
}
