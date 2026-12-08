package ui

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/undefinedopcode/atlantis-graphics/internal/layout"
	"github.com/undefinedopcode/atlantis-graphics/internal/paint"
)

// Heatmaps, treemaps and timelines: each lays its data out as cells,
// which are drawn, lit under the pointer with a tip, and pressed (for
// those with ids) to give on_pick(id).

// VizItem is a treemap's or timeline's item.
type VizItem struct {
	ID, Label string
	Value     float64 // a treemap's size
	Start     float64 // a timeline's span
	End       float64
	Row       string // a timeline's row (none: its own)
	Color     *color.RGBA
	Children  []*VizItem
}

// Viz is a heatmap's, treemap's or timeline's data.
type Viz struct {
	// A heatmap's: Values[row][column], with labels for both.
	Grid      [][]float64
	RowLabels []string
	ColLabels []string
	Items     []*VizItem
	Unit      string
	Min, Max  *float64 // the scale's ends, where given
	Time      bool     // a timeline's axis: Start and End are Unix seconds
	Palette   []color.RGBA
}

type vizCell struct {
	r     paint.Rect
	fill  color.RGBA
	label string
	tip   []string
	id    string
	text  color.RGBA // the label's colour
}

func (t *Tree) vizBox(b *box, n *Node, s *layout.Style, size float32) {
	b.face = t.face(&Node{}, size*0.85)
	h := float32(220)
	if n.Type == "heatmap" && n.Viz != nil {
		h = float32(len(n.Viz.Grid))*(size*1.4+3) + size*2
	}
	if n.Type == "timeline" && n.Viz != nil {
		h = float32(totalLanes(n.Viz))*(size*1.8+4) + size*2.4
	}
	s.Size[1] = layout.Length(h)
	s.MinSize[0] = layout.Length(80)
}

func (t *Tree) vizCells(b *box) []vizCell {
	if b.n.Viz == nil {
		return nil
	}
	pad := b.ln.Style.Padding
	in := paint.Rect{X0: b.rect.X0 + pad.Left, Y0: b.rect.Y0 + pad.Top, X1: b.rect.X1 - pad.Right, Y1: b.rect.Y1 - pad.Bottom}
	switch b.n.Type {
	case "heatmap":
		return t.heatCells(b, in)
	case "treemap":
		return t.treeCells(b, in)
	case "timeline":
		return t.timeCells(b, in)
	}
	return nil
}

func (v *Viz) format(x float64) string {
	if v.Unit == "bytes" {
		return bytesText(x)
	}
	return trimZeros(fmt.Sprintf("%.2f", x)) + v.Unit
}

// bytesText is a size in B, KB, MB, GB or TB.
func bytesText(x float64) string {
	for _, u := range []string{"B", "KB", "MB", "GB", "TB"} {
		if math.Abs(x) < 1024 || u == "TB" {
			if u == "B" {
				return fmt.Sprintf("%.0f B", x)
			}
			return trimZeros(fmt.Sprintf("%.1f", x)) + " " + u
		}
		x /= 1024
	}
	return ""
}

// Heatmap.

func (t *Tree) heatCells(b *box, in paint.Rect) []vizCell {
	v, f, th := b.n.Viz, b.face, t.Theme
	rows := len(v.Grid)
	cols := 0
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, r := range v.Grid {
		cols = max(cols, len(r))
		for _, x := range r {
			if !math.IsNaN(x) {
				lo, hi = math.Min(lo, x), math.Max(hi, x)
			}
		}
	}
	lo, hi = v.ends(lo, hi)
	if rows == 0 || cols == 0 {
		return nil
	}
	if hi <= lo {
		hi = lo + 1
	}
	labelW := float32(0)
	for _, s := range v.RowLabels {
		labelW = max(labelW, f.Advance(s)+8)
	}
	top := in.Y0
	if len(v.ColLabels) > 0 {
		top += f.LineHeight + 4
	}
	gap := float32(3)
	cw := (in.X1 - in.X0 - labelW - gap*float32(cols-1)) / float32(cols)
	ch := min((in.Y1-top-gap*float32(rows-1))/float32(rows), cw*1.2)
	cw = max(cw, 2)
	hot := or(b.n.Props.Color, th.Accent)
	cold := mix(th.Panel, th.Line, 0.8)
	var out []vizCell
	for r, row := range v.Grid {
		for c, x := range row {
			x0 := in.X0 + labelW + float32(c)*(cw+gap)
			y0 := top + float32(r)*(ch+gap)
			cell := vizCell{r: paint.Rect{X0: x0, Y0: y0, X1: x0 + cw, Y1: y0 + ch}, fill: cold}
			name := ""
			if r < len(v.RowLabels) {
				name = v.RowLabels[r]
			}
			if c < len(v.ColLabels) {
				name = strings.TrimSpace(name + " " + v.ColLabels[c])
			}
			if math.IsNaN(x) {
				cell.tip = []string{name, "no value"}
			} else {
				k := float32((math.Min(math.Max(x, lo), hi) - lo) / (hi - lo))
				cell.fill = mix(cold, hot, 0.12+0.88*k)
				cell.tip = []string{name, v.format(x)}
			}
			out = append(out, cell)
		}
	}
	return out
}

func (t *Tree) paintHeatLabels(dst *image.RGBA, b *box, cells []vizCell) {
	v, f, th := b.n.Viz, b.face, t.Theme
	if len(cells) == 0 {
		return
	}
	cols := 0
	for _, r := range v.Grid {
		cols = max(cols, len(r))
	}
	pad := b.ln.Style.Padding
	x0 := b.rect.X0 + pad.Left
	for r, s := range v.RowLabels {
		if i := r * cols; i < len(cells) && r < len(v.Grid) {
			c := cells[i].r
			f.Draw(dst, x0, (c.Y0+c.Y1-f.LineHeight)/2+f.Ascent, s, th.Dim)
		}
	}
	// Column labels, thinned to fit.
	if len(v.ColLabels) > 0 {
		cw := cells[0].r.X1 - cells[0].r.X0 + 3
		widest := float32(0)
		for _, s := range v.ColLabels {
			widest = max(widest, f.Advance(s))
		}
		every := max(int(math.Ceil(float64((widest+6)/cw))), 1)
		for c := 0; c < len(v.ColLabels) && c < cols; c += every {
			r := cells[c].r
			f.Draw(dst, r.X0, r.Y0-4-f.LineHeight+f.Ascent, v.ColLabels[c], th.Dim)
		}
	}
}

// Treemap: squarified (Bruls, Huizing and van Wijk), two levels deep.

func (t *Tree) treeCells(b *box, in paint.Rect) []vizCell {
	v, th := b.n.Viz, t.Theme
	var out []vizCell
	var place func(items []*VizItem, r paint.Rect, depth int, base color.RGBA, path string)
	place = func(items []*VizItem, r paint.Rect, depth int, base color.RGBA, path string) {
		rects := squarify(items, r)
		for i, it := range items {
			if i >= len(rects) {
				break
			}
			rr := rects[i]
			col := base
			if depth == 0 {
				col = v.Palette[i%len(v.Palette)]
			}
			if it.Color != nil {
				col = *it.Color
			}
			fill := mix(th.Panel, col, 0.75)
			if depth > 0 {
				fill = mix(th.Panel, col, 0.78-0.14*float32(i%3))
			}
			name := it.Label
			if path != "" {
				name = path + " / " + it.Label
			}
			cell := vizCell{r: rr.Inset(1), fill: fill, label: it.Label, id: it.ID,
				tip: []string{name, v.format(it.Value)}, text: th.FG}
			out = append(out, cell)
			// Children inside, under a header line, while there's room.
			f := b.face
			if len(it.Children) > 0 && depth == 0 && rr.Y1-rr.Y0 > f.LineHeight*3 && rr.X1-rr.X0 > 60 {
				inner := paint.Rect{X0: rr.X0 + 3, Y0: rr.Y0 + f.LineHeight + 6, X1: rr.X1 - 3, Y1: rr.Y1 - 3}
				out[len(out)-1].label = it.Label + "  " + v.format(it.Value)
				out[len(out)-1].fill = mix(th.Panel, col, 0.32) // its children show over it
				place(it.Children, inner, depth+1, col, name)
			}
		}
	}
	place(sortedItems(v.Items), in, 0, th.Accent, "")
	return out
}

func sortedItems(items []*VizItem) []*VizItem {
	out := append([]*VizItem(nil), items...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Value > out[j].Value })
	for _, it := range out {
		it.Children = sortedItems(it.Children)
	}
	return out
}

// squarify divides r among items (largest first), by value, keeping
// rectangles near square.
func squarify(items []*VizItem, r paint.Rect) []paint.Rect {
	total := 0.0
	for _, it := range items {
		total += math.Max(it.Value, 0)
	}
	out := make([]paint.Rect, len(items))
	if total <= 0 {
		return out
	}
	area := float64((r.X1 - r.X0) * (r.Y1 - r.Y0))
	scale := area / total
	i := 0
	for i < len(items) {
		w, h := float64(r.X1-r.X0), float64(r.Y1-r.Y0)
		short := math.Min(w, h)
		// Grow the row while its worst ratio improves.
		j := i
		sum := 0.0
		worst := math.Inf(1)
		for j < len(items) {
			a := math.Max(items[j].Value, 0) * scale
			s2 := sum + a
			mx, mn := 0.0, math.Inf(1)
			for k := i; k <= j; k++ {
				ak := math.Max(items[k].Value, 0) * scale
				mx, mn = math.Max(mx, ak), math.Min(mn, ak)
			}
			wr := math.Max(short*short*mx/(s2*s2), s2*s2/(short*short*mn))
			if j > i && wr > worst {
				break
			}
			worst, sum = wr, s2
			j++
		}
		// Lay the row along the short side.
		thick := float32(sum / short)
		pos := float32(0)
		for k := i; k < j; k++ {
			a := float32(math.Max(items[k].Value, 0) * scale)
			l := a / thick
			if w >= h { // a column on the left
				out[k] = paint.Rect{X0: r.X0, Y0: r.Y0 + pos, X1: r.X0 + thick, Y1: r.Y0 + pos + l}
			} else { // a row on top
				out[k] = paint.Rect{X0: r.X0 + pos, Y0: r.Y0, X1: r.X0 + pos + l, Y1: r.Y0 + thick}
			}
			pos += l
		}
		if w >= h {
			r.X0 += thick
		} else {
			r.Y0 += thick
		}
		i = j
	}
	return out
}

// Timeline.

func timelineRows(v *Viz) []string {
	var rows []string
	seen := map[string]bool{}
	for i, it := range v.Items {
		row := itemRow(it, i)
		if !seen[row] {
			seen[row] = true
			rows = append(rows, row)
		}
	}
	return rows
}

func (t *Tree) timeAxis(b *box, in paint.Rect) (lo, hi, step float64, plot paint.Rect, labelW float32) {
	v, f := b.n.Viz, b.face
	lo, hi = math.Inf(1), math.Inf(-1)
	for _, it := range v.Items {
		lo, hi = math.Min(lo, it.Start), math.Max(hi, it.End)
	}
	lo, hi = v.ends(lo, hi)
	if math.IsInf(lo, 1) {
		lo, hi = 0, 1
	}
	if hi <= lo {
		hi = lo + 1
	}
	for _, r := range timelineRows(v) {
		if !strings.HasPrefix(r, "\x00") {
			labelW = max(labelW, f.Advance(r)+12)
		}
	}
	plot = paint.Rect{X0: in.X0 + labelW, Y0: in.Y0, X1: in.X1 - 4, Y1: in.Y1 - f.LineHeight - 6}
	ticks := max(int((plot.X1-plot.X0)/90), 1)
	if v.Time {
		step = niceTimeStep((hi - lo) / float64(ticks))
	} else {
		step = niceStep((hi - lo) / float64(ticks))
	}
	return
}

// niceTimeStep is a step of whole seconds, minutes, hours or days.
func niceTimeStep(raw float64) float64 {
	for _, s := range []float64{1, 2, 5, 10, 15, 30, 60, 120, 300, 600, 900, 1800, 3600, 7200, 10800, 21600, 43200, 86400, 172800, 604800} {
		if s >= raw {
			return s
		}
	}
	return niceStep(raw/86400) * 86400
}

func (v *Viz) timeLabel(x, step float64) string {
	if !v.Time {
		return v.format(x)
	}
	tm := time.Unix(int64(x), 0)
	switch {
	case step >= 86400:
		return tm.Format("Jan 2")
	case step >= 60:
		return tm.Format("15:04")
	}
	return tm.Format("15:04:05")
}

func (v *Viz) span(it *VizItem) string {
	d := it.End - it.Start
	if v.Time || v.Unit == "s" {
		return (time.Duration(d * float64(time.Second))).Round(time.Second).String()
	}
	return v.format(d)
}

func (t *Tree) timeCells(b *box, in paint.Rect) []vizCell {
	v, th := b.n.Viz, t.Theme
	lo, hi, _, plot, _ := t.timeAxis(b, in)
	rows := timelineRows(v)
	rowOf := map[string]int{}
	for i, r := range rows {
		rowOf[r] = i
	}
	x := func(s float64) float32 { return plot.X0 + float32((s-lo)/(hi-lo))*(plot.X1-plot.X0) }
	lane, rowY, lh, _ := timelineGeometry(v, rows, plot)
	var out []vizCell
	for i, it := range v.Items {
		ri := rowOf[itemRow(it, i)]
		col := v.Palette[ri%len(v.Palette)]
		if it.Color != nil {
			col = *it.Color
		}
		y0 := rowY[ri] + float32(lane[i])*lh + 2
		r := paint.Rect{X0: x(it.Start), Y0: y0, X1: max(x(it.End), x(it.Start)+2), Y1: y0 + lh - 4}
		when := v.timeLabel(it.Start, 1) + " – " + v.timeLabel(it.End, 1)
		out = append(out, vizCell{r: r, fill: mix(th.Panel, col, 0.8), label: it.Label, id: it.ID,
			tip: []string{it.Label, when + "  (" + v.span(it) + ")"}, text: th.BG})
	}
	return out
}

func (t *Tree) paintTimeAxis(dst *image.RGBA, b *box) {
	v, f, th := b.n.Viz, b.face, t.Theme
	pad := b.ln.Style.Padding
	in := paint.Rect{X0: b.rect.X0 + pad.Left, Y0: b.rect.Y0 + pad.Top, X1: b.rect.X1 - pad.Right, Y1: b.rect.Y1 - pad.Bottom}
	lo, hi, step, plot, _ := t.timeAxis(b, in)
	x := func(s float64) float32 { return plot.X0 + float32((s-lo)/(hi-lo))*(plot.X1-plot.X0) }
	grid := mix(th.Panel, th.Line, 0.7)
	first := math.Ceil(lo/step) * step
	if v.Time { // ticks on the local clock's round times
		_, off := time.Unix(int64(lo), 0).Zone()
		first = math.Ceil((lo+float64(off))/step)*step - float64(off)
	}
	for s := first; s <= hi+1e-9; s += step {
		px := float32(math.Round(float64(x(s))))
		paint.Fill(dst, paint.Rect{X0: px, Y0: plot.Y0, X1: px + 1, Y1: plot.Y1}.Bounds(), grid)
		l := v.timeLabel(s, step)
		lx := min(max(px-f.Advance(l)/2, plot.X0-4), b.rect.X1-f.Advance(l))
		f.Draw(dst, lx, plot.Y1+4+f.Ascent, l, th.Dim)
	}
	rows := timelineRows(v)
	_, rowY, lh, _ := timelineGeometry(v, rows, plot)
	for i, r := range rows {
		if strings.HasPrefix(r, "\x00") {
			continue
		}
		f.Draw(dst, in.X0, rowY[i]+(lh-f.LineHeight)/2+f.Ascent, r, th.FG)
	}
}

// Shared: painting, hover, presses.

func (t *Tree) paintViz(dst *image.RGBA, b *box) {
	cells := t.vizCells(b)
	th, f := t.Theme, b.face
	switch b.n.Type {
	case "heatmap":
		t.paintHeatLabels(dst, b, cells)
	case "timeline":
		t.paintTimeAxis(dst, b)
	}
	hover := -1
	if t.chartKey == b.key {
		hover = t.chartPoint
	}
	for i, c := range cells {
		fill := c.fill
		if i == hover {
			fill = mix(fill, th.FG, 0.25)
		}
		radius := float32(3)
		if b.n.Type == "heatmap" {
			radius = min(3, (c.r.X1-c.r.X0)/4)
		}
		paint.Box{Radius: radius, Fill: fill}.Draw(dst, c.r)
		if c.label != "" {
			pad := float32(6)
			room := c.r.X1 - c.r.X0 - 2*pad
			if room > f.Size()*2 && c.r.Y1-c.r.Y0 >= f.LineHeight+2 {
				s := fitText(f, c.label, room)
				ty := c.r.Y0 + 3
				if b.n.Type == "timeline" {
					ty = (c.r.Y0 + c.r.Y1 - f.LineHeight) / 2
				}
				fg := th.FG
				if b.n.Type == "timeline" {
					fg = readableOn(fill, th)
				}
				f.Draw(clipTo(dst, c.r), c.r.X0+pad, ty+f.Ascent, s, fg)
			}
		}
	}
	if hover >= 0 && hover < len(cells) {
		near := c0(t.chartAt) // by the pointer: cells can be bigger than the box shows
		t.paintTip(dst, b, near, cells[hover].tip)
	}
}

// readableOn is the theme's foreground or background, whichever reads
// better on c.
func readableOn(c color.RGBA, th Theme) color.RGBA {
	lum := func(c color.RGBA) float32 { return 0.299*float32(c.R) + 0.587*float32(c.G) + 0.114*float32(c.B) }
	if math.Abs(float64(lum(c)-lum(th.FG))) > math.Abs(float64(lum(c)-lum(th.BG))) {
		return th.FG
	}
	return th.BG
}

// paintTip draws lines in a box by near (above it, or below if there's
// no room), inside b.
func (t *Tree) paintTip(dst *image.RGBA, b *box, near paint.Rect, lines []string) {
	if len(lines) == 0 {
		return
	}
	th, f := t.Theme, b.face
	w := float32(0)
	for _, s := range lines {
		w = max(w, f.Advance(s))
	}
	pad := float32(8)
	tw, h := w+2*pad, f.LineHeight*float32(len(lines))+2*pad
	x := min(max((near.X0+near.X1)/2-tw/2, b.rect.X0), b.rect.X1-tw)
	y := near.Y0 - h - 6
	if y < b.clip.Y0 || y < b.rect.Y0 {
		y = near.Y1 + 6
	}
	y = min(y, b.rect.Y1-h)
	paint.Box{Radius: 6, Fill: th.BG, Border: th.Line, BorderW: 1}.Draw(dst, paint.RectXYWH(x, y, tw, h))
	for i, s := range lines {
		fg := th.FG
		if i == 0 && len(lines) > 1 {
			fg = th.Dim
		}
		f.Draw(dst, x+pad, y+pad+float32(i)*f.LineHeight+f.Ascent, s, fg)
	}
}

// vizAt is the cell of viz box b under p, or -1.
func (t *Tree) vizAt(b *box, p image.Point) int {
	cells := t.vizCells(b)
	for i := len(cells) - 1; i >= 0; i-- { // nested cells come after their parents
		if cells[i].r.Contains(p) {
			return i
		}
	}
	return -1
}

// vizPick is a press on a viz cell with an id: on_pick's call.
func (t *Tree) vizPick(p image.Point) func() {
	for i := len(t.boxes) - 1; i >= 0; i-- {
		b := t.boxes[i]
		if !isViz(b.n.Type) || b.n.OnPick == nil || !b.rect.Contains(p) || !b.clip.Contains(p) {
			continue
		}
		if j := t.vizAt(b, p); j >= 0 {
			if id := t.vizCells(b)[j].id; id != "" {
				f := b.n.OnPick
				return func() { f(id) }
			}
		}
		return nil
	}
	return nil
}

func isViz(typ string) bool { return typ == "heatmap" || typ == "treemap" || typ == "timeline" }

// vizSig sums up a viz's data for its signature.
func vizSig(v *Viz) string {
	if v == nil {
		return ""
	}
	var s strings.Builder
	fmt.Fprint(&s, v.Grid, v.RowLabels, v.ColLabels, v.Unit, v.Time, v.Palette)
	for _, e := range []*float64{v.Min, v.Max} {
		if e != nil {
			fmt.Fprint(&s, *e)
		}
		s.WriteByte(',')
	}
	var items func([]*VizItem)
	items = func(its []*VizItem) {
		for _, it := range its {
			fmt.Fprint(&s, it.ID, it.Label, it.Value, it.Start, it.End, it.Row, it.Color != nil)
			if it.Color != nil {
				fmt.Fprint(&s, *it.Color)
			}
			s.WriteByte('(')
			items(it.Children)
			s.WriteByte(')')
		}
	}
	items(v.Items)
	return s.String()
}

// timelineLanes puts items overlapping in a row in lanes (each the
// first free): each item's lane, and each row's lane count.
func timelineLanes(v *Viz, rows []string) (lane, lanes []int) {
	rowOf := map[string]int{}
	for i, r := range rows {
		rowOf[r] = i
	}
	lane = make([]int, len(v.Items))
	lanes = make([]int, len(rows))
	ends := make([][]float64, len(rows))
	order := make([]int, len(v.Items))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool { return v.Items[order[a]].Start < v.Items[order[b]].Start })
	for _, i := range order {
		it := v.Items[i]
		ri := rowOf[itemRow(it, i)]
		l := 0
		for l < len(ends[ri]) && ends[ri][l] > it.Start {
			l++
		}
		if l == len(ends[ri]) {
			ends[ri] = append(ends[ri], 0)
		}
		ends[ri][l] = it.End
		lane[i] = l
		lanes[ri] = max(lanes[ri], l+1)
	}
	for i := range lanes {
		lanes[i] = max(lanes[i], 1)
	}
	return lane, lanes
}

// itemRow is the row item i of a timeline goes in: its own if unnamed.
func itemRow(it *VizItem, i int) string {
	if it.Row == "" {
		return fmt.Sprintf("\x00%d", i)
	}
	return it.Row
}

// timelineGeometry is each row's top, and a lane's height.
func timelineGeometry(v *Viz, rows []string, plot paint.Rect) (lane []int, rowY []float32, laneH float32, lanes []int) {
	lane, lanes = timelineLanes(v, rows)
	total := 0
	for _, n := range lanes {
		total += n
	}
	laneH = (plot.Y1 - plot.Y0) / float32(max(total, 1))
	y := plot.Y0
	for _, n := range lanes {
		rowY = append(rowY, y)
		y += float32(n) * laneH
	}
	return lane, rowY, laneH, lanes
}

// totalLanes is how many lanes a timeline's rows take in all.
func totalLanes(v *Viz) int {
	_, lanes := timelineLanes(v, timelineRows(v))
	n := 0
	for _, l := range lanes {
		n += l
	}
	return n
}

// c0 is a small rect around p, for a tip to keep clear of.
func c0(p image.Point) paint.Rect {
	x, y := float32(p.X), float32(p.Y)
	return paint.Rect{X0: x - 4, Y0: y - 12, X1: x + 4, Y1: y + 16}
}

// ends are lo and hi, or the ends given instead.
func (v *Viz) ends(lo, hi float64) (float64, float64) {
	if v.Min != nil {
		lo = *v.Min
	}
	if v.Max != nil {
		hi = *v.Max
	}
	return lo, hi
}
