package ui

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strconv"
	"strings"

	"github.com/undefinedopcode/atlantis-graphics/internal/layout"
	"github.com/undefinedopcode/atlantis-graphics/internal/paint"
	"github.com/undefinedopcode/atlantis-graphics/internal/text"
)

// Charts: line, area and bar charts of series over labelled points,
// with axes, a legend, and a readout of the point under the pointer;
// gauges and donuts.

// Series is a chart's line, area or set of bars.
type Series struct {
	Name   string
	Values []float64
	Color  color.RGBA
}

// Chart is a chart node's data.
type Chart struct {
	Kind    string // line (the default), area or bar
	Series  []Series
	Labels  []string // the points' labels, along the bottom
	Stacked bool
	Unit    string // after each value shown
}

// chartLayout is where a chart's parts are.
type chartLayout struct {
	plot      paint.Rect
	lo, hi    float64
	step      float64
	n         int // points
	legendY   float32
	sums      [][]float64 // stacked: each series' top
	hoverable bool
}

func (t *Tree) chartBox(b *box, n *Node, s *layout.Style, size float32) {
	b.face = t.face(&Node{}, size*0.85)
	s.Size[1] = layout.Length(200)
	s.MinSize[0] = layout.Length(80)
}

func (c *Chart) points() int {
	n := len(c.Labels)
	for _, s := range c.Series {
		n = max(n, len(s.Values))
	}
	return n
}

func (c *Chart) value(s, i int) float64 {
	if v := c.Series[s].Values; i < len(v) {
		return v[i]
	}
	return math.NaN()
}

// layoutChart works out the plot area and the value axis.
func (t *Tree) layoutChart(b *box) chartLayout {
	c, f := b.n.Chart, b.face
	var l chartLayout
	l.n = c.points()
	lo, hi := math.Inf(1), math.Inf(-1)
	if c.Stacked {
		l.sums = make([][]float64, len(c.Series))
		run := make([]float64, l.n)
		for s := range c.Series {
			l.sums[s] = make([]float64, l.n)
			for i := range l.n {
				if v := c.value(s, i); !math.IsNaN(v) {
					run[i] += v
				}
				l.sums[s][i] = run[i]
				lo, hi = math.Min(lo, run[i]), math.Max(hi, run[i])
			}
		}
	} else {
		for s := range c.Series {
			for i := range l.n {
				if v := c.value(s, i); !math.IsNaN(v) {
					lo, hi = math.Min(lo, v), math.Max(hi, v)
				}
			}
		}
	}
	if math.IsInf(lo, 1) {
		lo, hi = 0, 1
	}
	if c.Kind != "line" || c.Stacked {
		lo, hi = math.Min(lo, 0), math.Max(hi, 0)
	}
	if r := b.n.Props.Range; r != nil {
		lo, hi = float64(r[0]), float64(r[1])
	}
	if hi <= lo {
		hi = lo + 1
	}
	pad := b.ln.Style.Padding
	box := paint.Rect{X0: b.rect.X0 + pad.Left, Y0: b.rect.Y0 + pad.Top, X1: b.rect.X1 - pad.Right, Y1: b.rect.Y1 - pad.Bottom}
	top := box.Y0 + 4
	named := 0
	for _, s := range c.Series {
		if s.Name != "" {
			named++
		}
	}
	if named > 0 {
		l.legendY = box.Y0
		top += f.LineHeight + 6
	}
	bottom := box.Y1
	if len(c.Labels) > 0 {
		bottom -= f.LineHeight + 4
	} else {
		bottom -= f.LineHeight/2 + 2 // the lowest tick's label, centred on the line
	}
	ticks := max(int((bottom-top)/(f.LineHeight*2.2)), 1)
	l.step = niceStep((hi - lo) / float64(ticks))
	if b.n.Props.Range == nil {
		lo, hi = math.Floor(lo/l.step)*l.step, math.Ceil(hi/l.step)*l.step
	}
	l.lo, l.hi = lo, hi
	labelW := float32(0)
	for v := lo; v <= hi+l.step/2; v += l.step {
		labelW = max(labelW, f.Advance(c.format(v, l.step)))
	}
	l.plot = paint.Rect{X0: box.X0 + labelW + 8, Y0: top, X1: box.X1 - 4, Y1: bottom}
	l.hoverable = l.n > 0
	return l
}

// niceStep is the nearest of 1, 2, 2.5 or 5 times a power of ten at or
// above raw.
func niceStep(raw float64) float64 {
	if raw <= 0 || math.IsNaN(raw) {
		return 1
	}
	p := math.Pow(10, math.Floor(math.Log10(raw)))
	for _, m := range []float64{1, 2, 2.5, 5, 10} {
		if m*p >= raw*0.999 {
			return m * p
		}
	}
	return 10 * p
}

// format shows v as an axis or readout does: k, M and G for big ones,
// as many decimals as step needs.
func (c *Chart) format(v, step float64) string {
	a := math.Abs(v)
	var s string
	switch {
	case a >= 1e9:
		s = trimZeros(strconv.FormatFloat(v/1e9, 'f', 1, 64)) + "G"
	case a >= 1e6:
		s = trimZeros(strconv.FormatFloat(v/1e6, 'f', 1, 64)) + "M"
	case a >= 1e4:
		s = trimZeros(strconv.FormatFloat(v/1e3, 'f', 1, 64)) + "k"
	default:
		dec := 0
		if step > 0 && step < 1 {
			dec = int(math.Ceil(-math.Log10(step) - 1e-9))
		}
		s = strconv.FormatFloat(v, 'f', dec, 64)
	}
	return s + c.Unit
}

func trimZeros(s string) string {
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	return s
}

func (l *chartLayout) y(v float64) float32 {
	f := (v - l.lo) / (l.hi - l.lo)
	return l.plot.Y1 - float32(f)*(l.plot.Y1-l.plot.Y0)
}

// x is point i's place: spread edge to edge for lines, centred in its
// slot for bars.
func (l *chartLayout) x(i int, bars bool) float32 {
	w := l.plot.X1 - l.plot.X0
	if bars {
		return l.plot.X0 + w*(float32(i)+0.5)/float32(l.n)
	}
	if l.n <= 1 {
		return l.plot.X0 + w/2
	}
	return l.plot.X0 + w*float32(i)/float32(l.n-1)
}

// pointAt is the point nearest x, or -1 off the plot.
func (t *Tree) pointAt(b *box, p image.Point) int {
	l := t.layoutChart(b)
	if !l.hoverable || float32(p.X) < l.plot.X0-6 || float32(p.X) > l.plot.X1+6 ||
		float32(p.Y) < l.plot.Y0 || float32(p.Y) > l.plot.Y1 {
		return -1
	}
	bars := b.n.Chart.Kind == "bar"
	best, bestD := -1, float32(math.MaxFloat32)
	for i := range l.n {
		if d := abs32(l.x(i, bars) - float32(p.X)); d < bestD {
			best, bestD = i, d
		}
	}
	return best
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// chartHover follows the pointer over charts, giving what to paint
// again when the point under it changes.
func (t *Tree) chartHover(p image.Point) []image.Rectangle {
	key, idx := "", -1
	for i := len(t.boxes) - 1; i >= 0; i-- {
		b := t.boxes[i]
		if (b.n.Type == "chart" || b.n.Type == "donut" || isViz(b.n.Type)) && b.rect.Contains(p) && b.clip.Contains(p) {
			j := -1
			switch {
			case b.n.Type == "chart":
				j = t.pointAt(b, p)
			case b.n.Type == "donut":
				j = t.shareAt(b, p)
			default:
				j = t.vizAt(b, p)
			}
			if j >= 0 {
				key, idx = b.key, j
			}
			break
		}
	}
	if key == t.chartKey && idx == t.chartPoint {
		return nil
	}
	old := t.chartKey
	t.chartKey, t.chartPoint, t.chartAt = key, idx, p
	return t.restate(old, key)
}

func (t *Tree) paintChart(dst *image.RGBA, b *box) {
	c, th, f := b.n.Chart, t.Theme, b.face
	if c == nil {
		return
	}
	l := t.layoutChart(b)
	bars := c.Kind == "bar"
	// The value axis: gridlines and their labels.
	grid := mix(th.Panel, th.Line, 0.7)
	for v := l.lo; v <= l.hi+l.step/2; v += l.step {
		y := float32(math.Round(float64(l.y(v))))
		col := grid
		if v == 0 && l.lo < 0 {
			col = th.Line
		}
		paint.Fill(dst, paint.Rect{X0: l.plot.X0, Y0: y, X1: l.plot.X1, Y1: y + 1}.Bounds(), col)
		s := c.format(v, l.step)
		f.Draw(dst, l.plot.X0-8-f.Advance(s), y-f.LineHeight/2+f.Ascent, s, th.Dim)
	}
	// The labels along the bottom, as many as fit without touching.
	if len(c.Labels) > 0 && l.n > 0 {
		widest := float32(0)
		for _, s := range c.Labels {
			widest = max(widest, f.Advance(s))
		}
		slot := (l.plot.X1 - l.plot.X0) / float32(max(l.n, 1))
		every := max(int(math.Ceil(float64((widest+f.Size())/slot))), 1)
		for i := 0; i < len(c.Labels) && i < l.n; i += every {
			s := c.Labels[i]
			x := l.x(i, bars) - f.Advance(s)/2
			x = min(max(x, l.plot.X0-4), b.rect.X1-f.Advance(s))
			f.Draw(dst, x, l.plot.Y1+4+f.Ascent, s, th.Dim)
		}
	}
	hover := -1
	if t.chartKey == b.key {
		hover = t.chartPoint
	}
	if hover >= 0 && bars {
		w := (l.plot.X1 - l.plot.X0) / float32(l.n)
		x := l.x(hover, true)
		paint.Box{Radius: 4, Fill: mix(th.Panel, th.Line, 0.5)}.Draw(dst, paint.Rect{X0: x - w/2, Y0: l.plot.Y0, X1: x + w/2, Y1: l.plot.Y1})
	}
	plot := clipTo(dst, l.plot.Inset(-2))
	switch {
	case bars:
		t.paintBars(plot, c, &l)
	default:
		for s := len(c.Series) - 1; s >= 0; s-- { // the first on top
			pts := t.seriesPoints(c, &l, s)
			col := c.Series[s].Color
			if c.Kind == "area" {
				fill := col
				fill.A = 60
				base := l.y(math.Max(l.lo, math.Min(0, l.hi)))
				if c.Stacked && s > 0 {
					paintBetween(plot, pts, t.seriesPoints(c, &l, s-1), fill)
				} else {
					for _, run := range pts {
						paint.Area(plot, run, base, fill)
					}
				}
			}
			for _, run := range pts {
				paint.Polyline(plot, run, 2, col)
			}
		}
	}
	if named := c.legend(); len(named) > 0 {
		x := l.plot.X0
		for _, s := range named {
			sw := f.Size() * 0.7
			cy := l.legendY + f.LineHeight/2
			paint.Box{Radius: 2, Fill: s.Color}.Draw(dst, paint.RectXYWH(x, cy-sw/2, sw, sw))
			x += sw + 6
			f.Draw(dst, x, l.legendY+f.Ascent, s.Name, th.FG)
			x += f.Advance(s.Name) + f.Size()*1.2
		}
	}
	if hover >= 0 {
		t.paintReadout(dst, b, &l, hover)
	}
}

func (c *Chart) legend() []Series {
	var out []Series
	for _, s := range c.Series {
		if s.Name != "" {
			out = append(out, s)
		}
	}
	return out
}

// seriesPoints are series s's points, in runs broken where values are
// missing (NaN).
func (t *Tree) seriesPoints(c *Chart, l *chartLayout, s int) [][]paint.Point {
	var runs [][]paint.Point
	var run []paint.Point
	for i := range l.n {
		v := c.value(s, i)
		if c.Stacked && !math.IsNaN(v) {
			v = l.sums[s][i]
		}
		if math.IsNaN(v) {
			if len(run) > 0 {
				runs = append(runs, run)
			}
			run = nil
			continue
		}
		run = append(run, paint.Point{X: l.x(i, false), Y: l.y(v)})
	}
	if len(run) > 0 {
		runs = append(runs, run)
	}
	return runs
}

// paintBetween fills between a stacked series' line and the one below.
func paintBetween(dst *image.RGBA, top, below [][]paint.Point, c color.RGBA) {
	if len(top) != 1 || len(below) != 1 || len(top[0]) != len(below[0]) {
		for _, run := range top {
			paint.Area(dst, run, float32(dst.Bounds().Max.Y), c)
		}
		return
	}
	// Each column from the lower line up to the upper.
	tp, bp := top[0], below[0]
	for i := 1; i < len(tp); i++ {
		x0, x1 := int(tp[i-1].X), int(math.Ceil(float64(tp[i].X)))
		for x := x0; x < x1; x++ {
			fx := (float32(x) + 0.5 - tp[i-1].X) / max(tp[i].X-tp[i-1].X, 1e-3)
			fx = min(max(fx, 0), 1)
			yt := tp[i-1].Y + (tp[i].Y-tp[i-1].Y)*fx
			yb := bp[i-1].Y + (bp[i].Y-bp[i-1].Y)*fx
			paint.Area(dst, []paint.Point{{X: float32(x), Y: yt}, {X: float32(x + 1), Y: yt}}, yb, c)
		}
	}
}

func (t *Tree) paintBars(dst *image.RGBA, c *Chart, l *chartLayout) {
	if l.n == 0 || len(c.Series) == 0 {
		return
	}
	slot := (l.plot.X1 - l.plot.X0) / float32(l.n)
	group := slot * 0.72
	zero := l.y(math.Max(l.lo, math.Min(0, l.hi)))
	for i := range l.n {
		cx := l.x(i, true)
		if c.Stacked {
			w := min(group, 48)
			prev := zero
			for s := range c.Series {
				if math.IsNaN(c.value(s, i)) {
					continue
				}
				y := l.y(l.sums[s][i])
				r := paint.Rect{X0: cx - w/2, Y0: min(y, prev), X1: cx + w/2, Y1: max(y, prev)}
				paint.Box{Radius: 2, Fill: c.Series[s].Color}.Draw(dst, r)
				prev = y
			}
			continue
		}
		w := min(group/float32(len(c.Series)), 40)
		x := cx - w*float32(len(c.Series))/2
		for s := range c.Series {
			v := c.value(s, i)
			if !math.IsNaN(v) {
				y := l.y(v)
				r := paint.Rect{X0: x + 1, Y0: min(y, zero), X1: x + w - 1, Y1: max(y, zero)}
				paint.Box{Radius: min(3, w/4), Fill: c.Series[s].Color}.Draw(dst, r)
			}
			x += w
		}
	}
}

// paintReadout shows point i's label and values by it, and marks it.
func (t *Tree) paintReadout(dst *image.RGBA, b *box, l *chartLayout, i int) {
	c, th, f := b.n.Chart, t.Theme, b.face
	bars := c.Kind == "bar"
	x := l.x(i, bars)
	if !bars {
		paint.Fill(dst, paint.Rect{X0: x, Y0: l.plot.Y0, X1: x + 1, Y1: l.plot.Y1}.Bounds(), th.Dim)
		for s := range c.Series {
			v := c.value(s, i)
			if math.IsNaN(v) {
				continue
			}
			if c.Stacked {
				v = l.sums[s][i]
			}
			y := l.y(v)
			paint.Box{Radius: 4, Fill: c.Series[s].Color, Border: th.Panel, BorderW: 1.5}.Draw(dst, paint.Rect{X0: x - 4, Y0: y - 4, X1: x + 4, Y1: y + 4})
		}
	}
	var lines []string
	title := ""
	if i < len(c.Labels) {
		title = c.Labels[i]
	}
	for s, ser := range c.Series {
		v := c.value(s, i)
		val := "–"
		if !math.IsNaN(v) {
			val = c.format(v, l.step/10)
		}
		name := ser.Name
		if name == "" && len(c.Series) == 1 {
			name = "Value"
		}
		lines = append(lines, fmt.Sprintf("%s  %s", name, val))
	}
	w := f.Advance(title)
	for _, s := range lines {
		w = max(w, f.Advance(s)+f.Size())
	}
	pad := float32(8)
	h := f.LineHeight*float32(len(lines)) + 2*pad
	if title != "" {
		h += f.LineHeight
	}
	bx := x + 12
	if bx+w+2*pad > b.rect.X1 {
		bx = x - 12 - w - 2*pad
	}
	by := l.plot.Y0
	r := paint.RectXYWH(bx, by, w+2*pad, h)
	paint.Box{Radius: 6, Fill: th.BG, Border: th.Line, BorderW: 1}.Draw(dst, r)
	y := by + pad
	if title != "" {
		f.Draw(dst, bx+pad, y+f.Ascent, title, th.Dim)
		y += f.LineHeight
	}
	for s, line := range lines {
		sw := f.Size() * 0.6
		paint.Box{Radius: 2, Fill: c.Series[s].Color}.Draw(dst, paint.RectXYWH(bx+pad, y+(f.LineHeight-sw)/2, sw, sw))
		f.Draw(dst, bx+pad+f.Size(), y+f.Ascent, line, th.FG)
		y += f.LineHeight
	}
}

// Gauge and donut.

// paintGauge draws a 270° arc filled to Progress, with Text in the
// middle and the node's text under it.
func (t *Tree) paintGauge(dst *image.RGBA, b *box, in paint.Rect) {
	th, p := t.Theme, b.n.Props
	size := min(in.X1-in.X0, in.Y1-in.Y0)
	w := max(size*0.09, 4)
	r := size/2 - w/2 - 1
	cx, cy := (in.X0+in.X1)/2, in.Y0+size/2
	const a0, sweep = -3 * math.Pi / 4, 3 * math.Pi / 2
	paint.Arc(dst, cx, cy, r, w, a0, a0+sweep, true, th.Line)
	if v := min(max(p.Progress, 0), 1); v > 0 {
		paint.Arc(dst, cx, cy, r, w, a0, a0+sweep*v, true, or(p.Color, th.Accent))
	}
	if s := b.n.Items; len(s) > 0 && s[0] != "" {
		big := t.fitFace(s[0], size*0.2, r*1.45)
		big.Draw(dst, cx-big.Advance(s[0])/2, cy-big.LineHeight/2+big.Ascent, s[0], th.FG)
	}
	if b.n.Text != "" {
		f := b.face
		f.Draw(dst, cx-f.Advance(b.n.Text)/2, cy+r*0.55, b.n.Text, th.Dim)
	}
}

// paintDonut draws the series' first values as a ring's shares, with
// the node's text in the middle and a legend beside it.
func (t *Tree) paintDonut(dst *image.RGBA, b *box, in paint.Rect) {
	th, c, f := t.Theme, b.n.Chart, b.face
	if c == nil {
		return
	}
	cx, cy, r, w := donutGeometry(b)
	size := 2 * (r + w/2 + 1)
	legend := c.legend()
	if in.X1-in.X0 < size+donutLegendW(b) { // no room for it beside the ring
		legend = nil
	}
	total := 0.0
	for s := range c.Series {
		if v := c.value(s, 0); v > 0 {
			total += v
		}
	}
	if total <= 0 {
		paint.Arc(dst, cx, cy, r, w, 0, 2*math.Pi, false, th.Line)
	}
	a := float32(0)
	gap := float32(0.025)
	if len(c.Series) == 1 {
		gap = 0
	}
	for s, ser := range c.Series {
		v := c.value(s, 0)
		if !(v > 0) || total <= 0 {
			continue
		}
		da := float32(v/total) * 2 * math.Pi
		col := ser.Color
		if t.chartKey == b.key && t.chartPoint == s {
			col = mix(col, th.FG, 0.25)
		}
		paint.Arc(dst, cx, cy, r, w, a+gap/2, a+max(da-gap/2, gap/2+0.001), false, col)
		a += da
	}
	if b.n.Text != "" {
		big := t.fitFace(b.n.Text, size*0.16, (r-w/2)*1.7)
		big.Draw(dst, cx-big.Advance(b.n.Text)/2, cy-big.LineHeight/2+big.Ascent, b.n.Text, th.FG)
	}
	if legend != nil {
		x := in.X0 + size + 20
		y := cy - float32(len(c.Series))*f.LineHeight*1.3/2
		for s, ser := range c.Series {
			sw := f.Size() * 0.7
			paint.Box{Radius: 2, Fill: ser.Color}.Draw(dst, paint.RectXYWH(x, y+(f.LineHeight-sw)/2, sw, sw))
			label := ser.Name
			if v := c.value(s, 0); total > 0 && v > 0 {
				label += fmt.Sprintf("  %s (%.0f%%)", c.format(v, 0.1), v/total*100)
			}
			f.Draw(dst, x+sw+8, y+f.Ascent, label, th.FG)
			y += f.LineHeight * 1.3
		}
	}
}

// donutGeometry is where a donut's ring is.
func donutGeometry(b *box) (cx, cy, r, w float32) {
	pad := b.ln.Style.Padding
	in := paint.Rect{X0: b.rect.X0 + pad.Left, Y0: b.rect.Y0 + pad.Top, X1: b.rect.X1 - pad.Right, Y1: b.rect.Y1 - pad.Bottom}
	size := min(in.X1-in.X0-donutLegendW(b), in.Y1-in.Y0)
	if size < (in.X1-in.X0)*0.35 { // too little: no legend, a bigger ring
		size = min(in.X1-in.X0, in.Y1-in.Y0)
	}
	w = max(size*0.14, 6)
	return in.X0 + size/2, in.Y0 + size/2, size/2 - w/2 - 1, w
}

// shareAt is the donut share under p, or -1.
func (t *Tree) shareAt(b *box, p image.Point) int {
	c := b.n.Chart
	if c == nil {
		return -1
	}
	cx, cy, r, w := donutGeometry(b)
	dx, dy := float64(float32(p.X)+0.5-cx), float64(float32(p.Y)+0.5-cy)
	if d := float32(math.Hypot(dx, dy)); d < r-w || d > r+w {
		return -1
	}
	ang := math.Atan2(dx, -dy)
	if ang < 0 {
		ang += 2 * math.Pi
	}
	total := 0.0
	for s := range c.Series {
		if v := c.value(s, 0); v > 0 {
			total += v
		}
	}
	a := 0.0
	for s := range c.Series {
		v := c.value(s, 0)
		if !(v > 0) || total <= 0 {
			continue
		}
		a += v / total * 2 * math.Pi
		if ang <= a {
			return s
		}
	}
	return -1
}

// donutLegendW is the room a donut's legend takes beside it.
func donutLegendW(b *box) float32 {
	c, f := b.n.Chart, b.face
	if c == nil || f == nil || len(c.legend()) == 0 {
		return 0
	}
	total := 0.0
	for s := range c.Series {
		if v := c.value(s, 0); v > 0 {
			total += v
		}
	}
	w := float32(0)
	for s, ser := range c.Series {
		label := ser.Name
		if v := c.value(s, 0); total > 0 && v > 0 {
			label += fmt.Sprintf("  %s (%.0f%%)", c.format(v, 0.1), v/total*100)
		}
		w = max(w, f.Advance(label))
	}
	return w + f.Size()*0.7 + 8 + 20
}

// fitFace is the bold face, at most size, that fits s in w.
func (t *Tree) fitFace(s string, size, w float32) *text.Face {
	f := t.Bold.Face(size)
	if a := f.Advance(s); a > w && a > 0 {
		f = t.Bold.Face(max(size*w/a, 8))
	}
	return f
}
