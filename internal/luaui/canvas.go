package luaui

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/image/draw"

	"github.com/undefinedopcode/atlantis-ui/internal/paint"
	"github.com/undefinedopcode/atlantis-ui/internal/ui"
	lua "github.com/undefinedopcode/gopher-lua"
)

// ui.canvas{draw = function(c) ... end, animate = true, fps = 30,
// on_press = function(x, y) end, on_release, on_drag, on_move}: a node
// drawn by the script. draw is given c, which draws in the canvas's
// pixels, from its top left:
//
//	c.width, c.height       its size
//	c.time, c.dt            seconds since atlui started, and since this
//	                        canvas was last drawn
//	c:clear(color)
//	c:rect(x, y, w, h, {fill, stroke, width, radius, alpha})
//	c:circle(x, y, r, {fill, stroke, width, alpha})
//	c:line(x1, y1, x2, y2, {color, width, alpha})
//	c:path({x1, y1, x2, y2, ...}, {fill, stroke, width, closed, alpha})
//	c:text(x, y, text, {color, size, bold, mono, align, valign, alpha})
//	c:sprite(s, x, y, {frame, scale, flip, flip_y, angle, center, alpha})
//	c:measure(text, {size, bold, mono})  its width and height
//	c:push(), c:pop(), c:translate(x, y), c:rotate(radians), c:scale(sx [, sy])
//
// ui.sprite{"..##..", ".#oo#.", palette = {["#"] = "#4a9", o = "#fff"}}
// is pixel art, a character a pixel ("." and " " are clear); frames =
// {{rows...}, {rows...}} for several. ui.sprite{src = "sheet.png",
// frame_width = 16, frame_height = 16} cuts an image beside the script
// into frames, left to right, then down.

// recorder is what a canvas's draw is given: its drawing so far, and the
// transform.
type recorder struct {
	d       *ui.Drawing
	w, h    float32
	now, dt float64
	m       [6]float32
	stack   [][6]float32
	done    bool
	colors  map[string]color.RGBA
	app     *App
}

var identity = [6]float32{1, 0, 0, 1, 0, 0}

// mul is m·n: n first, then m.
func mul(m, n [6]float32) [6]float32 {
	return [6]float32{
		m[0]*n[0] + m[2]*n[1], m[1]*n[0] + m[3]*n[1],
		m[0]*n[2] + m[2]*n[3], m[1]*n[2] + m[3]*n[3],
		m[0]*n[4] + m[2]*n[5] + m[4], m[1]*n[4] + m[3]*n[5] + m[5],
	}
}

func (r *recorder) apply(x, y float32) paint.Point {
	m := r.m
	return paint.Point{X: m[0]*x + m[2]*y + m[4], Y: m[1]*x + m[3]*y + m[5]}
}

// scaleOf is how much the transform scales lengths, on the whole.
func (r *recorder) scaleOf() float32 {
	return float32(math.Sqrt(math.Abs(float64(r.m[0]*r.m[3] - r.m[1]*r.m[2]))))
}

// axisAligned: no rotation or shear, and no flip.
func (r *recorder) axisAligned() bool {
	return r.m[1] == 0 && r.m[2] == 0 && r.m[0] > 0 && r.m[3] > 0
}

// canvasNode reads a canvas's draw, animate, fps and pointer callbacks.
func (a *App) canvasNode(n *ui.Node, t *lua.LTable, where string) error {
	c := &ui.Canvas{Animate: lua.LVAsBool(t.RawGetString("animate"))}
	if f, ok := t.RawGetString("fps").(lua.LNumber); ok {
		c.FPS = float32(f)
	}
	key := where
	if n.ID != "" {
		key = "#" + n.ID
	}
	switch d := t.RawGetString("draw").(type) {
	case *lua.LFunction:
		c.Draw = func(w, h float32) *ui.Drawing { return a.drawCanvas(d, key, w, h) }
	case *lua.LNilType:
	default:
		return fmt.Errorf("%s: draw is a function, not a %s", where, d.Type())
	}
	handlers := map[string]*lua.LFunction{}
	for ev, name := range map[string]string{"down": "on_press", "up": "on_release", "drag": "on_drag", "move": "on_move"} {
		if f, ok := t.RawGetString(name).(*lua.LFunction); ok {
			handlers[ev] = f
			c.Events |= map[string]uint8{"down": ui.CanvasDown, "up": ui.CanvasUp, "drag": ui.CanvasDrag, "move": ui.CanvasMove}[ev]
		}
	}
	if len(handlers) > 0 {
		c.OnPointer = func(ev string, x, y float32) {
			if f := handlers[ev]; f != nil {
				a.call(f, 0, lua.LNumber(x), lua.LNumber(y))
				a.rerender()
			}
		}
	}
	n.Canvas = c
	return nil
}

// now is seconds since the app started: on the simulated clock, while
// one runs.
func (a *App) now() float64 {
	if a.clock != nil {
		return a.clock.now.Seconds()
	}
	return time.Since(a.started).Seconds()
}

// drawCanvas runs a canvas's draw for its size, recording what it draws.
func (a *App) drawCanvas(f *lua.LFunction, key string, w, h float32) *ui.Drawing {
	if a.errMsg != "" {
		return nil
	}
	now := a.now()
	dt := 0.0
	if last, ok := a.lastDraw[key]; ok {
		dt = max(now-last, 0)
	}
	a.lastDraw[key] = now
	r := &recorder{d: &ui.Drawing{}, w: w, h: h, now: now, dt: dt, m: identity, app: a, colors: map[string]color.RGBA{}}
	ud := a.L.NewUserData()
	ud.Value = r
	a.L.SetMetatable(ud, a.canvasMeta())
	a.call(f, 0, ud)
	r.done = true
	return r.d
}

// canvasMeta is the drawing context's metatable, made once.
func (a *App) canvasMeta() *lua.LTable {
	if a.canvasMT != nil {
		return a.canvasMT
	}
	L := a.L
	methods := map[string]lua.LGFunction{
		"clear": func(L *lua.LState) int {
			r := checkRec(L)
			c := r.color(L, L.Get(2), "clear", 1)
			r.d.Add(ui.CanvasOp{Kind: ui.OpClear, Fill: c})
			return 0
		},
		"rect": func(L *lua.LState) int {
			r := checkRec(L)
			x, y, w, h := argNum(L, 2), argNum(L, 3), argNum(L, 4), argNum(L, 5)
			o := L.OptTable(6, L.NewTable())
			fill, stroke, width, alpha := r.style(L, o, "rect")
			rad := optNum(o, "radius", 0)
			if r.axisAligned() {
				p := r.apply(x, y)
				sx, sy := r.m[0], r.m[3]
				if w < 0 {
					p.X, w = p.X+w*sx, -w
				}
				if h < 0 {
					p.Y, h = p.Y+h*sy, -h
				}
				r.d.Add(ui.CanvasOp{Kind: ui.OpRect, X: p.X, Y: p.Y, W: w * sx, H: h * sy, R: rad * min(sx, sy),
					Fill: fill, Stroke: stroke, Width: width * r.scaleOf(), Alpha: alpha})
				return 0
			}
			pts := roundRect(x, y, w, h, rad)
			r.addPath(pts, true, fill, stroke, width)
			return 0
		},
		"circle": func(L *lua.LState) int {
			r := checkRec(L)
			x, y, rad := argNum(L, 2), argNum(L, 3), argNum(L, 4)
			o := L.OptTable(5, L.NewTable())
			fill, stroke, width, alpha := r.style(L, o, "circle")
			m := r.m
			// Round still: the same scale both ways, at right angles.
			l1 := m[0]*m[0] + m[1]*m[1]
			l2 := m[2]*m[2] + m[3]*m[3]
			if math.Abs(float64(l1-l2)) < 1e-4*float64(max(l1, 1)) && math.Abs(float64(m[0]*m[2]+m[1]*m[3])) < 1e-4*float64(max(l1, 1)) {
				p := r.apply(x, y)
				s := r.scaleOf()
				r.d.Add(ui.CanvasOp{Kind: ui.OpCircle, X: p.X, Y: p.Y, R: rad * s, Fill: fill, Stroke: stroke, Width: width * s, Alpha: alpha})
				return 0
			}
			n := 48
			pts := make([]paint.Point, n)
			for i := range pts {
				t := float64(i) / float64(n) * 2 * math.Pi
				pts[i] = paint.Point{X: x + rad*float32(math.Cos(t)), Y: y + rad*float32(math.Sin(t))}
			}
			r.addPath(pts, true, fill, stroke, width)
			return 0
		},
		"line": func(L *lua.LState) int {
			r := checkRec(L)
			x1, y1, x2, y2 := argNum(L, 2), argNum(L, 3), argNum(L, 4), argNum(L, 5)
			o := L.OptTable(6, L.NewTable())
			c := r.strokeColor(L, o, "line")
			r.addPath([]paint.Point{{X: x1, Y: y1}, {X: x2, Y: y2}}, false, color.RGBA{}, c, optNum(o, "width", 1))
			return 0
		},
		"path": func(L *lua.LState) int {
			r := checkRec(L)
			pts := points(L, L.CheckTable(2))
			o := L.OptTable(3, L.NewTable())
			fill, stroke, width, _ := r.style(L, o, "path")
			if stroke.A == 0 && fill.A == 0 && o.RawGetString("color") == lua.LNil {
				stroke = r.color(L, lua.LString("fg"), "path", alphaOf(o))
			}
			if c := o.RawGetString("color"); c != lua.LNil {
				stroke = r.color(L, c, "path", alphaOf(o))
			}
			r.addPath(pts, lua.LVAsBool(o.RawGetString("closed")), fill, stroke, width)
			return 0
		},
		"text": func(L *lua.LState) int {
			r := checkRec(L)
			x, y := argNum(L, 2), argNum(L, 3)
			s := L.CheckString(4)
			o := L.OptTable(5, L.NewTable())
			c := r.color(L, orNil(o.RawGetString("color"), lua.LString("fg")), "text", alphaOf(o))
			p := r.apply(x, y)
			op := ui.CanvasOp{Kind: ui.OpText, X: p.X, Y: p.Y, Text: s, Fill: c,
				Size: optNum(o, "size", 0) * r.scaleOf(), Bold: lua.LVAsBool(o.RawGetString("bold")), Mono: lua.LVAsBool(o.RawGetString("mono"))}
			if op.Size == 0 && r.scaleOf() != 1 {
				op.Size = a.tree.FontSize() * r.scaleOf()
			}
			switch lua.LVAsString(o.RawGetString("align")) {
			case "", "left", "start":
			case "center":
				op.Align = 1
			case "right", "end":
				op.Align = 2
			default:
				L.ArgError(5, "align is left, center or right")
			}
			switch lua.LVAsString(o.RawGetString("valign")) {
			case "", "top":
			case "middle", "center":
				op.VAlign = 1
			case "bottom":
				op.VAlign = 2
			default:
				L.ArgError(5, "valign is top, middle or bottom")
			}
			r.d.Add(op)
			return 0
		},
		"measure": func(L *lua.LState) int {
			r := checkRec(L)
			s := L.CheckString(2)
			o := L.OptTable(3, L.NewTable())
			w, h := a.measureText(s, optNum(o, "size", 0), lua.LVAsBool(o.RawGetString("bold")), lua.LVAsBool(o.RawGetString("mono")))
			_ = r
			L.Push(lua.LNumber(w))
			L.Push(lua.LNumber(h))
			return 2
		},
		"sprite": func(L *lua.LState) int {
			r := checkRec(L)
			s := checkSprite(L, 2)
			x, y := argNum(L, 3), argNum(L, 4)
			o := L.OptTable(5, L.NewTable())
			sw, sh := s.Size()
			sc := optNum(o, "scale", 1)
			// Sprite pixels to canvas: flip in its own pixels, about the
			// origin (its middle, with center), scale, turn, then place.
			m := identity
			if lua.LVAsBool(o.RawGetString("flip")) {
				m = mul([6]float32{-1, 0, 0, 1, float32(sw), 0}, m)
			}
			if lua.LVAsBool(o.RawGetString("flip_y")) {
				m = mul([6]float32{1, 0, 0, -1, 0, float32(sh)}, m)
			}
			if lua.LVAsBool(o.RawGetString("center")) {
				m = mul([6]float32{1, 0, 0, 1, -float32(sw) / 2, -float32(sh) / 2}, m)
			}
			m = mul([6]float32{sc, 0, 0, sc, 0, 0}, m)
			if a := optNum(o, "angle", 0); a != 0 {
				c, sn := float32(math.Cos(float64(a))), float32(math.Sin(float64(a)))
				m = mul([6]float32{c, sn, -sn, c, 0, 0}, m)
			}
			m = mul([6]float32{1, 0, 0, 1, x, y}, m)
			m = mul(r.m, m)
			frame := 0
			if f, ok := o.RawGetString("frame").(lua.LNumber); ok {
				frame = int(math.Floor(float64(f))) - 1
			}
			r.d.Add(ui.CanvasOp{Kind: ui.OpSprite, Sprite: s, Frame: frame, M: m, Alpha: min(max(optNum(o, "alpha", 1), 0), 1)})
			return 0
		},
		"push": func(L *lua.LState) int {
			r := checkRec(L)
			if len(r.stack) >= 64 {
				L.RaiseError("canvas: push without pop, 64 deep")
			}
			r.stack = append(r.stack, r.m)
			return 0
		},
		"pop": func(L *lua.LState) int {
			r := checkRec(L)
			if len(r.stack) == 0 {
				L.RaiseError("canvas: pop without push")
			}
			r.m = r.stack[len(r.stack)-1]
			r.stack = r.stack[:len(r.stack)-1]
			return 0
		},
		"translate": func(L *lua.LState) int {
			r := checkRec(L)
			r.m = mul(r.m, [6]float32{1, 0, 0, 1, argNum(L, 2), argNum(L, 3)})
			return 0
		},
		"rotate": func(L *lua.LState) int {
			r := checkRec(L)
			a := float64(argNum(L, 2))
			c, s := float32(math.Cos(a)), float32(math.Sin(a))
			r.m = mul(r.m, [6]float32{c, s, -s, c, 0, 0})
			return 0
		},
		"scale": func(L *lua.LState) int {
			r := checkRec(L)
			sx := argNum(L, 2)
			sy := sx
			if v, ok := L.Get(3).(lua.LNumber); ok {
				sy = float32(v)
			}
			r.m = mul(r.m, [6]float32{sx, 0, 0, sy, 0, 0})
			return 0
		},
	}
	mt := L.NewTable()
	fns := L.NewTable()
	for k, f := range methods {
		fns.RawSetString(k, L.NewFunction(f))
	}
	mt.RawSetString("__index", L.NewFunction(func(L *lua.LState) int {
		ud := L.CheckUserData(1)
		r, _ := ud.Value.(*recorder)
		k := L.CheckString(2)
		switch k {
		case "width":
			L.Push(lua.LNumber(r.w))
		case "height":
			L.Push(lua.LNumber(r.h))
		case "time":
			L.Push(lua.LNumber(r.now))
		case "dt":
			L.Push(lua.LNumber(r.dt))
		default:
			L.Push(fns.RawGetString(k))
		}
		return 1
	}))
	mt.RawSetString("__newindex", L.NewFunction(func(L *lua.LState) int {
		L.RaiseError("canvas: %s can't be set", L.CheckString(2))
		return 0
	}))
	a.canvasMT = mt
	return mt
}

func checkRec(L *lua.LState) *recorder {
	ud := L.CheckUserData(1)
	r, ok := ud.Value.(*recorder)
	if !ok {
		L.ArgError(1, "want a canvas (call it as c:rect(...), with a colon)")
	}
	if r.done {
		L.RaiseError("canvas: drawn on after its draw returned")
	}
	return r
}

func argNum(L *lua.LState, i int) float32 { return float32(L.CheckNumber(i)) }

func optNum(t *lua.LTable, k string, def float32) float32 {
	if v, ok := t.RawGetString(k).(lua.LNumber); ok {
		return float32(v)
	}
	return def
}

func orNil(v, def lua.LValue) lua.LValue {
	if v == lua.LNil {
		return def
	}
	return v
}

func alphaOf(o *lua.LTable) float32 { return min(max(optNum(o, "alpha", 1), 0), 1) }

// color reads a colour (as nodes take them), at alpha; cached for the
// draw.
func (r *recorder) color(L *lua.LState, v lua.LValue, what string, alpha float32) color.RGBA {
	s := lua.LVAsString(v)
	c, ok := r.colors[s]
	if !ok {
		p, err := r.app.color(v)
		if err != nil {
			L.RaiseError("canvas %s: %s", what, err)
		}
		c = *p
		r.colors[s] = c
	}
	c.A = uint8(float32(c.A)*alpha + 0.5)
	return c
}

// style is a shape's fill, stroke and its width (1), and alpha. Without
// either colour, it's filled with fg.
func (r *recorder) style(L *lua.LState, o *lua.LTable, what string) (fill, stroke color.RGBA, width, alpha float32) {
	alpha = alphaOf(o)
	f, s := o.RawGetString("fill"), o.RawGetString("stroke")
	if f == lua.LNil && s == lua.LNil && o.RawGetString("color") == lua.LNil {
		f = lua.LString("fg")
	}
	if f == lua.LNil {
		f = o.RawGetString("color")
	}
	if f != lua.LNil && f != lua.LFalse {
		fill = r.color(L, f, what, alpha)
	}
	if s != lua.LNil && s != lua.LFalse {
		stroke = r.color(L, s, what, alpha)
	}
	return fill, stroke, optNum(o, "width", 1), alpha
}

func (r *recorder) strokeColor(L *lua.LState, o *lua.LTable, what string) color.RGBA {
	return r.color(L, orNil(orNil(o.RawGetString("color"), o.RawGetString("stroke")), lua.LString("fg")), what, alphaOf(o))
}

// addPath records pts through the transform.
func (r *recorder) addPath(pts []paint.Point, closed bool, fill, stroke color.RGBA, width float32) {
	out := make([]paint.Point, len(pts))
	for i, p := range pts {
		out[i] = r.apply(p.X, p.Y)
	}
	r.d.Add(ui.CanvasOp{Kind: ui.OpPath, Pts: out, Closed: closed, Fill: fill, Stroke: stroke, Width: width * r.scaleOf()})
}

// points reads {x1, y1, x2, y2, ...} or {{x1, y1}, {x2, y2}, ...}.
func points(L *lua.LState, t *lua.LTable) []paint.Point {
	var out []paint.Point
	n := t.MaxN()
	if _, nested := t.RawGetInt(1).(*lua.LTable); nested {
		for i := 1; i <= n; i++ {
			p, ok := t.RawGetInt(i).(*lua.LTable)
			if !ok {
				L.ArgError(2, "points: want {x, y} pairs")
			}
			x, _ := p.RawGetInt(1).(lua.LNumber)
			y, _ := p.RawGetInt(2).(lua.LNumber)
			out = append(out, paint.Point{X: float32(x), Y: float32(y)})
		}
		return out
	}
	if n%2 != 0 {
		L.ArgError(2, "points: want x, y pairs (an even count)")
	}
	for i := 1; i+1 <= n; i += 2 {
		x, ok1 := t.RawGetInt(i).(lua.LNumber)
		y, ok2 := t.RawGetInt(i + 1).(lua.LNumber)
		if !ok1 || !ok2 {
			L.ArgError(2, "points: want numbers")
		}
		out = append(out, paint.Point{X: float32(x), Y: float32(y)})
	}
	return out
}

// roundRect is a rectangle's outline with corners of radius rad.
func roundRect(x, y, w, h, rad float32) []paint.Point {
	rad = max(min(rad, abs32(w)/2, abs32(h)/2), 0)
	if rad == 0 {
		return []paint.Point{{X: x, Y: y}, {X: x + w, Y: y}, {X: x + w, Y: y + h}, {X: x, Y: y + h}}
	}
	var pts []paint.Point
	corner := func(cx, cy float32, from float64) {
		for i := 0; i <= 6; i++ {
			t := from + float64(i)/6*math.Pi/2
			pts = append(pts, paint.Point{X: cx + rad*float32(math.Cos(t)), Y: cy + rad*float32(math.Sin(t))})
		}
	}
	corner(x+w-rad, y+rad, -math.Pi/2)
	corner(x+w-rad, y+h-rad, 0)
	corner(x+rad, y+h-rad, math.Pi/2)
	corner(x+rad, y+rad, math.Pi)
	return pts
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// measureText is text's width and height at size (0: the theme's).
func (a *App) measureText(s string, size float32, bold, mono bool) (float32, float32) {
	return a.tree.MeasureText(s, size, bold, mono)
}

// Sprites.

const spriteType = "atlui.sprite"

func checkSprite(L *lua.LState, i int) *ui.Sprite {
	ud, ok := L.Get(i).(*lua.LUserData)
	if ok {
		if s, ok := ud.Value.(*ui.Sprite); ok {
			return s
		}
	}
	L.ArgError(i, "want a sprite (from ui.sprite)")
	return nil
}

// maxSpritePx bounds a sprite's frames, in all.
const maxSpritePx = 16 << 20

// spriteFn is ui.sprite.
func (a *App) spriteFn(L *lua.LState) int {
	t := L.CheckTable(1)
	var frames []*image.RGBA
	var err error
	if src := lua.LVAsString(t.RawGetString("src")); src != "" {
		frames, err = a.spriteSheet(src, int(optNum(t, "frame_width", 0)), int(optNum(t, "frame_height", 0)))
	} else {
		frames, err = a.pixelArt(L, t)
	}
	if err != nil {
		L.RaiseError("ui.sprite: %s", err)
	}
	ud := L.NewUserData()
	ud.Value = ui.NewSprite(frames)
	L.SetMetatable(ud, a.spriteMeta())
	L.Push(ud)
	return 1
}

func (a *App) spriteMeta() *lua.LTable {
	if a.spriteMT != nil {
		return a.spriteMT
	}
	L := a.L
	mt := L.NewTable()
	mt.RawSetString("__index", L.NewFunction(func(L *lua.LState) int {
		s := checkSprite(L, 1)
		w, h := s.Size()
		switch L.CheckString(2) {
		case "width":
			L.Push(lua.LNumber(w))
		case "height":
			L.Push(lua.LNumber(h))
		case "frames":
			L.Push(lua.LNumber(len(s.Frames)))
		default:
			L.Push(lua.LNil)
		}
		return 1
	}))
	mt.RawSetString("__tostring", L.NewFunction(func(L *lua.LState) int {
		s := checkSprite(L, 1)
		w, h := s.Size()
		L.Push(lua.LString(fmt.Sprintf("sprite %dx%d, %d frames", w, h, len(s.Frames))))
		return 1
	}))
	a.spriteMT = mt
	return mt
}

// pixelArt makes frames from rows of characters and a palette.
func (a *App) pixelArt(L *lua.LState, t *lua.LTable) ([]*image.RGBA, error) {
	pal := map[rune]color.RGBA{}
	if p, ok := t.RawGetString("palette").(*lua.LTable); ok {
		var perr error
		p.ForEach(func(k, v lua.LValue) {
			s, ok := k.(lua.LString)
			if !ok || len([]rune(string(s))) != 1 {
				perr = fmt.Errorf("palette: keys are single characters, not %s", k.String())
				return
			}
			c, err := a.color(v)
			if err != nil {
				perr = fmt.Errorf("palette[%q]: %w", string(s), err)
				return
			}
			pal[[]rune(string(s))[0]] = *c
		})
		if perr != nil {
			return nil, perr
		}
	}
	var sets [][]string
	rowsOf := func(t *lua.LTable) ([]string, error) {
		var rows []string
		for i := 1; i <= t.MaxN(); i++ {
			s, ok := t.RawGetInt(i).(lua.LString)
			if !ok {
				return nil, fmt.Errorf("row %d isn't a string", i)
			}
			rows = append(rows, string(s))
		}
		return rows, nil
	}
	if fs, ok := t.RawGetString("frames").(*lua.LTable); ok {
		for i := 1; i <= fs.MaxN(); i++ {
			ft, ok := fs.RawGetInt(i).(*lua.LTable)
			if !ok {
				return nil, fmt.Errorf("frame %d isn't a list of rows", i)
			}
			rows, err := rowsOf(ft)
			if err != nil {
				return nil, fmt.Errorf("frame %d: %w", i, err)
			}
			sets = append(sets, rows)
		}
	} else {
		rows, err := rowsOf(t)
		if err != nil {
			return nil, err
		}
		sets = append(sets, rows)
	}
	w, h := 0, 0
	for _, rows := range sets {
		h = max(h, len(rows))
		for _, r := range rows {
			w = max(w, len([]rune(r)))
		}
	}
	if w == 0 || h == 0 {
		return nil, fmt.Errorf("no pixels: give rows of characters, or src")
	}
	if w*h*len(sets) > maxSpritePx {
		return nil, fmt.Errorf("%dx%d, %d frames: too big", w, h, len(sets))
	}
	var frames []*image.RGBA
	for fi, rows := range sets {
		img := image.NewRGBA(image.Rect(0, 0, w, h))
		for y, row := range rows {
			for x, ch := range []rune(row) {
				if ch == '.' || ch == ' ' {
					continue
				}
				c, ok := pal[ch]
				if !ok {
					return nil, fmt.Errorf("frame %d, row %d: no colour for %q in the palette", fi+1, y+1, string(ch))
				}
				// image.RGBA is premultiplied.
				img.SetRGBA(x, y, color.RGBA{uint8(int(c.R) * int(c.A) / 255), uint8(int(c.G) * int(c.A) / 255), uint8(int(c.B) * int(c.A) / 255), c.A})
			}
		}
		frames = append(frames, img)
	}
	return frames, nil
}

// spriteSheet cuts an image file, beside the script unless absolute, into
// frames of fw×fh (0: the whole width or height).
func (a *App) spriteSheet(src string, fw, fh int) ([]*image.RGBA, error) {
	if !filepath.IsAbs(src) {
		src = filepath.Join(a.dir, src)
	}
	f, err := os.Open(src)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	cfg, _, err := image.DecodeConfig(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", src, err)
	}
	if cfg.Width*cfg.Height > maxSpritePx {
		return nil, fmt.Errorf("%s: %dx%d is too big", src, cfg.Width, cfg.Height)
	}
	if _, err := f.Seek(0, 0); err != nil {
		return nil, err
	}
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", src, err)
	}
	b := img.Bounds()
	if fw <= 0 || fw > b.Dx() {
		fw = b.Dx()
	}
	if fh <= 0 || fh > b.Dy() {
		fh = b.Dy()
	}
	var frames []*image.RGBA
	for y := b.Min.Y; y+fh <= b.Max.Y; y += fh {
		for x := b.Min.X; x+fw <= b.Max.X; x += fw {
			fr := image.NewRGBA(image.Rect(0, 0, fw, fh))
			draw.Draw(fr, fr.Bounds(), img, image.Pt(x, y), draw.Src)
			frames = append(frames, fr)
		}
	}
	return frames, nil
}

// animate keeps the animated canvases drawing, a frame at a time, while
// any shows.
func (a *App) animate() {
	if a.frameSoon || a.errMsg != "" || (a.h == nil && a.clock == nil) {
		return
	}
	every := a.tree.Animating()
	if every == 0 {
		return
	}
	a.frameSoon = true
	a.after(every, func() {
		a.frameSoon = false
		if a.perms.state == permAsking {
			return
		}
		dirty := a.tree.Animate()
		if a.errMsg != "" {
			a.rerender()
			return
		}
		if a.h != nil {
			for _, r := range dirty {
				a.h.Invalidate(r)
			}
		}
		a.animate()
	})
}
