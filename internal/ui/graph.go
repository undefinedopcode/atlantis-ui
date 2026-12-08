package ui

import (
	"fmt"
	"hash/fnv"
	"image"
	"image/color"
	"math"
	"sort"
	"time"

	"github.com/undefinedopcode/atlantis-graphics/internal/input"
	"github.com/undefinedopcode/atlantis-graphics/internal/layout"
	"github.com/undefinedopcode/atlantis-graphics/internal/paint"
	"github.com/undefinedopcode/atlantis-graphics/internal/text"
)

// A graph view: nodes and the edges between them, laid out in layers
// (flowing right or down, crossings few, edges curving through the
// layers between) or by force. It pans (drag the background, arrows),
// zooms (the wheel, + and -), fits (double click, 0), and its nodes can
// be dragged; the pointer over a node lights it and its neighbours.

// GraphNode is a node of a graph.
type GraphNode struct {
	ID, Label, Detail string
	Kind              string // info, success, warning, error: its colour
	Color             *color.RGBA
	Shape             string // box (the default), pill or circle
	Group             string // the id of a group it's framed with
	stack             bool   // a collapsed group's: drawn as a stack
}

// GraphEdge is an edge, from one node's id to another's.
type GraphEdge struct {
	From, To, Label, Kind string
	Color                 *color.RGBA
	Dashed                bool
}

// Graph is a graph view's data.
type Graph struct {
	Nodes  []GraphNode
	Edges  []GraphEdge
	Layout string // layered (the default) or force
	Flow   string // a layered graph's direction: right (the default) or down
	// Undirected draws edges without arrows.
	Undirected bool
	// OnActivate is given a node's id for Enter on the selected node.
	OnActivate func(id string)
	// Groups label and colour the groups nodes name, and collapse them.
	Groups []GraphGroup
	// OnGroup is given a group's id for a press on its label (to collapse
	// it, say); a collapsed group's node is picked by the group's id.
	OnGroup func(id string)
}

// gnode is a node laid out, in world units (a zoom of 1); dummies are a
// long edge's bends.
type gnode struct {
	x, y, w, h float32
	dummy      bool
	n          *GraphNode
	grp        int // its group, from 1 (0: none)
	layer      int // a layered graph's
}

// gedge is an edge laid out: its ends, and the bends between.
type gedge struct {
	from, to int
	via      []int // dummies, from's end first
	e        *GraphEdge
}

type graphState struct {
	sig        uint64
	nodes      []gnode
	edges      []gedge
	index      map[string]int
	nbrs       [][]int
	bw, bh     float32 // the world's extent
	zoom       float32
	panX, panY float32 // where the world's origin is, from the box's corner
	fit        bool    // following the box: fitted to it
	hover      int
	lastClick  time.Time
	groups     []GraphGroup
	frames     []groupFrame
	cuts       []float32 // a layered graph's: where each layer ends, along the flow
}

type graphDrag struct {
	key        string
	node       int // -1: the background (panning)
	from       image.Point
	startX     float32
	startY     float32
	moved      bool
	pick, step func()
	group      string // a press on its label
}

func (g *Graph) sig() uint64 {
	h := fnv.New64a()
	fmt.Fprint(h, g.Layout, g.Flow, g.Undirected, len(g.Nodes), len(g.Edges))
	for _, n := range g.Nodes {
		fmt.Fprint(h, "\x00", n.ID, "\x01", n.Label, "\x01", n.Detail, "\x01", n.Shape, "\x01", n.Group)
	}
	for _, gr := range g.Groups {
		fmt.Fprint(h, "\x02", gr.ID, "\x01", gr.Label, "\x01", gr.Collapsed)
	}
	for _, e := range g.Edges {
		fmt.Fprint(h, "\x00", e.From, "\x01", e.To, "\x01", e.Label)
	}
	return h.Sum64()
}

// look sums up what a graph shows besides its layout: kinds and colours.
func (g *Graph) look() string {
	s := ""
	for _, n := range g.Nodes {
		s += n.Kind
		if n.Color != nil {
			s += fmt.Sprint(*n.Color)
		}
	}
	for _, gr := range g.Groups {
		s += gr.Kind
		if gr.Color != nil {
			s += fmt.Sprint(*gr.Color)
		}
	}
	s += fmt.Sprint(g.OnGroup != nil)
	for _, e := range g.Edges {
		s += e.Kind + fmt.Sprint(e.Dashed)
		if e.Color != nil {
			s += fmt.Sprint(*e.Color)
		}
	}
	return s
}

func (t *Tree) graphBox(b *box, n *Node, s *layout.Style, size float32) {
	s.Size[1] = layout.Length(420)
	s.MinSize[0] = layout.Length(120)
	b.focusable = true
	if t.graphs == nil {
		t.graphs = map[string]*graphState{}
	}
	g := n.Graph
	if g == nil {
		g = &Graph{}
		n.Graph = g
	}
	st := t.graphs[b.key]
	sig := g.sig()
	if st == nil || st.sig != sig {
		old := st
		st = t.layoutGraph(g.effective(), size)
		st.sig = sig
		st.fit = old == nil || old.fit
		if old != nil && !old.fit {
			st.zoom, st.panX, st.panY = old.zoom, old.panX, old.panY
		}
		t.graphs[b.key] = st
	}
}

// nodeSize is a node's size: its label and detail, padded.
func (t *Tree) nodeSize(n *GraphNode, size float32) (float32, float32) {
	bold, reg := t.Bold.Face(size), t.Regular.Face(size*0.85)
	w := bold.Advance(n.Label)
	h := bold.LineHeight
	if n.Detail != "" {
		w = max(w, reg.Advance(n.Detail))
		h += reg.LineHeight
	}
	w += size * 1.6
	h += size * 0.9
	switch n.Shape {
	case "circle":
		d := max(w, h)
		return d, d
	case "pill":
		w += h * 0.5
	}
	return max(w, size*3), h
}

func (t *Tree) layoutGraph(g *Graph, size float32) *graphState {
	st := &graphState{index: map[string]int{}, hover: -1, zoom: 1}
	for i := range g.Nodes {
		n := &g.Nodes[i]
		if _, dup := st.index[n.ID]; dup {
			continue
		}
		w, h := t.nodeSize(n, size)
		st.index[n.ID] = len(st.nodes)
		st.nodes = append(st.nodes, gnode{w: w, h: h, n: n})
	}
	real := len(st.nodes)
	st.setGroups(g)
	st.nbrs = make([][]int, real)
	for i := range g.Edges {
		e := &g.Edges[i]
		a, okA := st.index[e.From]
		b, okB := st.index[e.To]
		if !okA || !okB {
			continue
		}
		st.edges = append(st.edges, gedge{from: a, to: b, e: e})
		if a != b {
			st.nbrs[a] = append(st.nbrs[a], b)
			st.nbrs[b] = append(st.nbrs[b], a)
		}
	}
	if g.Layout == "force" {
		forceLayout(st, size)
	} else {
		layeredLayout(st, g.Flow == "down", size)
	}
	if len(st.nodes) == 0 {
		st.cuts = nil
	}
	// The world from (0, 0).
	if len(st.nodes) > 0 {
		x0, y0 := float32(math.MaxFloat32), float32(math.MaxFloat32)
		var x1, y1 float32 = -math.MaxFloat32, -math.MaxFloat32
		gp := size * 0.7 // a frame's padding, and its label's room (paintGroups)
		for _, n := range st.nodes {
			l, tp, r, bt := n.x, n.y, n.x+n.w, n.y+n.h
			if n.grp > 0 && !n.dummy {
				l, tp, r, bt = l-gp, tp-gp-groupLabelH(size), r+gp, bt+gp
			}
			x0, y0 = min(x0, l), min(y0, tp)
			x1, y1 = max(x1, r), max(y1, bt)
		}
		for i := range st.nodes {
			st.nodes[i].x -= x0
			st.nodes[i].y -= y0
		}
		for i := range st.cuts {
			if g.Flow == "down" {
				st.cuts[i] -= y0
			} else {
				st.cuts[i] -= x0
			}
		}
		st.bw, st.bh = x1-x0, y1-y0
	}
	_ = real
	return st
}

// layeredLayout: cycles broken by reversing the edges a depth-first walk
// finds going back, nodes put in layers by their longest path in, long
// edges given a dummy in each layer they cross, each layer ordered by its
// neighbours' places (sweeping down and up), then placed across near
// their neighbours.
func layeredLayout(st *graphState, down bool, size float32) {
	n := len(st.nodes)
	out := make([][]int, n) // edge indices
	for i, e := range st.edges {
		if e.from != e.to {
			out[e.from] = append(out[e.from], i)
		}
	}
	reversed := make([]bool, len(st.edges))
	state := make([]byte, n)
	var walk func(v int)
	walk = func(v int) {
		state[v] = 1
		for _, ei := range out[v] {
			w := st.edges[ei].to
			switch state[w] {
			case 0:
				walk(w)
			case 1:
				reversed[ei] = true
			}
		}
		state[v] = 2
	}
	for v := 0; v < n; v++ {
		if state[v] == 0 {
			walk(v)
		}
	}
	// The DAG's edges: from, to.
	type arc struct{ a, b, edge int }
	var arcs []arc
	succ := make([][]int, n)
	indeg := make([]int, n)
	for i, e := range st.edges {
		if e.from == e.to {
			continue
		}
		a, b := e.from, e.to
		if reversed[i] {
			a, b = b, a
		}
		arcs = append(arcs, arc{a, b, i})
		succ[a] = append(succ[a], b)
		indeg[b]++
	}
	layer := make([]int, n)
	var order []int
	deg := append([]int(nil), indeg...)
	for v := 0; v < n; v++ {
		if deg[v] == 0 {
			order = append(order, v)
		}
	}
	for i := 0; i < len(order); i++ {
		v := order[i]
		for _, w := range succ[v] {
			layer[w] = max(layer[w], layer[v]+1)
			if deg[w]--; deg[w] == 0 {
				order = append(order, w)
			}
		}
	}
	// Sources sit just before their first successor.
	for i := len(order) - 1; i >= 0; i-- {
		v := order[i]
		if indeg[v] == 0 && len(succ[v]) > 0 {
			m := math.MaxInt
			for _, w := range succ[v] {
				m = min(m, layer[w])
			}
			layer[v] = m - 1
		}
	}
	nl := 0
	for _, l := range layer {
		nl = max(nl, l+1)
	}
	// Dummies for long edges.
	layers := make([][]int, nl)
	for v := 0; v < n; v++ {
		layers[layer[v]] = append(layers[layer[v]], v)
	}
	up := make([][]int, n)    // neighbours a layer before
	downN := make([][]int, n) // and after
	link := func(a, b int) {
		for len(up) <= max(a, b) {
			up, downN = append(up, nil), append(downN, nil)
		}
		downN[a] = append(downN[a], b)
		up[b] = append(up[b], a)
	}
	for _, ar := range arcs {
		prev := ar.a
		var via []int
		for l := layer[ar.a] + 1; l < layer[ar.b]; l++ {
			d := len(st.nodes)
			grp := 0
			if g := st.nodes[ar.a].grp; g > 0 && g == st.nodes[ar.b].grp {
				grp = g
			}
			st.nodes = append(st.nodes, gnode{dummy: true, grp: grp})
			layer = append(layer, l)
			layers[l] = append(layers[l], d)
			link(prev, d)
			via = append(via, d)
			prev = d
		}
		link(prev, ar.b)
		if reversed[ar.edge] { // from the edge's own from
			for i, j := 0, len(via)-1; i < j; i, j = i+1, j-1 {
				via[i], via[j] = via[j], via[i]
			}
		}
		st.edges[ar.edge].via = via
	}
	for len(up) < len(st.nodes) {
		up, downN = append(up, nil), append(downN, nil)
	}
	// Order: barycentres, sweeping down then up.
	pos := make([]float64, len(st.nodes))
	setPos := func(l int) {
		for i, v := range layers[l] {
			pos[v] = float64(i)
		}
	}
	for l := range layers {
		setPos(l)
	}
	grouped := len(st.groups) > 0
	regroupAll := func() {
		if !grouped {
			return
		}
		gk := groupKeys(st.nodes, pos, len(st.groups))
		for l := range layers {
			regroup(layers[l], st.nodes, pos, gk)
			setPos(l)
		}
	}
	regroupAll()
	bary := func(v int, nb []int) float64 {
		if len(nb) == 0 {
			return pos[v]
		}
		s := 0.0
		for _, w := range nb {
			s += pos[w]
		}
		return s / float64(len(nb))
	}
	for sweep := 0; sweep < 16; sweep++ {
		if sweep%2 == 0 {
			for l := 1; l < nl; l++ {
				key := map[int]float64{}
				for _, v := range layers[l] {
					key[v] = bary(v, up[v])
				}
				sort.SliceStable(layers[l], func(i, j int) bool { return key[layers[l][i]] < key[layers[l][j]] })
				setPos(l)
			}
			regroupAll()
		} else {
			for l := nl - 2; l >= 0; l-- {
				key := map[int]float64{}
				for _, v := range layers[l] {
					key[v] = bary(v, downN[v])
				}
				sort.SliceStable(layers[l], func(i, j int) bool { return key[layers[l][i]] < key[layers[l][j]] })
				setPos(l)
			}
			regroupAll()
		}
	}
	// Along the flow: each layer as deep as its deepest node.
	along := func(v int) float32 { // a node's size along the flow
		if down {
			return st.nodes[v].h
		}
		return st.nodes[v].w
	}
	across := func(v int) float32 {
		if st.nodes[v].dummy {
			return size * 0.8 // room for the edge to pass
		}
		if down {
			return st.nodes[v].w
		}
		return st.nodes[v].h
	}
	gapL := size * 4.5
	gapC := size * 1.2
	if down {
		gapL, gapC = size*3.2, size*1.4
	}
	// Between groups, room for their frames (and, across a right flow,
	// a label); along a down flow, for a label before a layer.
	gapG := size*1.6 + 0.2*size
	if !down {
		gapG += groupLabelH(size)
	}
	if grouped && down {
		gapL += groupLabelH(size)
	}
	flow := make([]float32, nl)
	deeps := make([]float32, nl)
	at := float32(0)
	for l := range layers {
		deep := float32(0)
		for _, v := range layers[l] {
			deep = max(deep, along(v))
		}
		flow[l] = at + deep/2 // the layer's middle
		deeps[l] = deep
		at += deep + gapL
	}
	// Across: centres, packed, then pulled toward their neighbours.
	c := make([]float32, len(st.nodes))
	gap := func(a, b int) float32 {
		g := gapC
		if st.nodes[a].dummy || st.nodes[b].dummy {
			g = gapC * 0.5
		}
		if ga, gb := st.nodes[a].grp, st.nodes[b].grp; ga != gb {
			g += gapG
			if ga == 0 || gb == 0 { // one side has no frame
				g -= gapG / 2
			}
		}
		return (across(a)+across(b))/2 + g
	}
	for _, L := range layers {
		x := float32(0)
		for i, v := range L {
			if i > 0 {
				x += gap(L[i-1], v)
			}
			c[v] = x
		}
	}
	place := func(L []int, want []float32) {
		if len(L) == 0 {
			return
		}
		f := make([]float32, len(L))
		bk := make([]float32, len(L))
		for i := range L {
			f[i] = want[i]
			if i > 0 {
				f[i] = max(f[i], f[i-1]+gap(L[i-1], L[i]))
			}
		}
		for i := len(L) - 1; i >= 0; i-- {
			bk[i] = want[i]
			if i < len(L)-1 {
				bk[i] = min(bk[i], bk[i+1]-gap(L[i], L[i+1]))
			}
		}
		for i, v := range L {
			c[v] = (f[i] + bk[i]) / 2
		}
	}
	mean := func(v int, nb ...[]int) (float32, bool) {
		s, k := float32(0), 0
		for _, list := range nb {
			for _, w := range list {
				s += c[w]
				k++
			}
		}
		if k == 0 {
			return c[v], false
		}
		return s / float32(k), true
	}
	for it := 0; it < 12; it++ {
		ls := make([]int, nl)
		for i := range ls {
			ls[i] = i
		}
		if it%2 == 1 {
			for i, j := 0, nl-1; i < j; i, j = i+1, j-1 {
				ls[i], ls[j] = ls[j], ls[i]
			}
		}
		for _, l := range ls {
			L := layers[l]
			want := make([]float32, len(L))
			for i, v := range L {
				switch {
				case it >= 8:
					want[i], _ = mean(v, up[v], downN[v])
				case it%2 == 0:
					want[i], _ = mean(v, up[v])
				default:
					want[i], _ = mean(v, downN[v])
				}
			}
			place(L, want)
		}
	}
	st.cuts = make([]float32, nl)
	for l := range flow {
		if l+1 < nl {
			st.cuts[l] = (flow[l] + deeps[l]/2 + flow[l+1] - deeps[l+1]/2) / 2
		}
	}
	for v := range st.nodes {
		nd := &st.nodes[v]
		l := layer[v]
		nd.layer = l
		if down {
			nd.x, nd.y = c[v]-nd.w/2, flow[l]-nd.h/2
		} else {
			nd.x, nd.y = flow[l]-nd.w/2, c[v]-nd.h/2
		}
	}
}

// forceLayout: Fruchterman and Reingold's springs, then overlaps pushed
// apart.
func forceLayout(st *graphState, size float32) {
	n := len(st.nodes)
	if n == 0 {
		return
	}
	k := float64(size) * 7
	px, py := make([]float64, n), make([]float64, n)
	r := k * math.Sqrt(float64(n)) / 2
	for i := range px { // a circle, the same every time
		a := 2 * math.Pi * float64(i) / float64(n)
		px[i], py[i] = r*math.Cos(a), r*math.Sin(a)
	}
	iters := min(300, max(40, int(3e7/float64(n*n))))
	temp := r
	dx, dy := make([]float64, n), make([]float64, n)
	for it := 0; it < iters; it++ {
		for i := range dx {
			dx[i], dy[i] = 0, 0
		}
		for i := 0; i < n; i++ {
			for j := i + 1; j < n; j++ {
				ex, ey := px[i]-px[j], py[i]-py[j]
				d2 := max(ex*ex+ey*ey, 1)
				f := k * k / d2
				dx[i] += ex * f
				dy[i] += ey * f
				dx[j] -= ex * f
				dy[j] -= ey * f
			}
		}
		for _, e := range st.edges {
			a, b := e.from, e.to
			if a == b {
				continue
			}
			ex, ey := px[a]-px[b], py[a]-py[b]
			d := math.Max(math.Hypot(ex, ey), 1)
			f := d / k
			dx[a] -= ex * f
			dy[a] -= ey * f
			dx[b] += ex * f
			dy[b] += ey * f
		}
		if len(st.groups) > 0 { // members pulled toward their group's middle
			gx, gy, gn := make([]float64, len(st.groups)+1), make([]float64, len(st.groups)+1), make([]float64, len(st.groups)+1)
			for i := range px {
				g := st.nodes[i].grp
				gx[g] += px[i]
				gy[g] += py[i]
				gn[g]++
			}
			for i := range px {
				if g := st.nodes[i].grp; g > 0 {
					dx[i] += (gx[g]/gn[g] - px[i]) * 0.6
					dy[i] += (gy[g]/gn[g] - py[i]) * 0.6
				}
			}
		}
		for i := range px {
			dx[i] -= px[i] * 0.02 // a little pull to the middle
			dy[i] -= py[i] * 0.02
			d := math.Max(math.Hypot(dx[i], dy[i]), 1e-9)
			m := math.Min(d, temp)
			px[i] += dx[i] / d * m
			py[i] += dy[i] / d * m
		}
		temp = math.Max(temp*0.97, k*0.02)
	}
	for i := range st.nodes {
		st.nodes[i].x = float32(px[i]) - st.nodes[i].w/2
		st.nodes[i].y = float32(py[i]) - st.nodes[i].h/2
	}
	pad := size * 1.2
	for pass := 0; pass < 60; pass++ {
		moved := false
		for i := 0; i < n; i++ {
			for j := i + 1; j < n; j++ {
				a, b := &st.nodes[i], &st.nodes[j]
				ox := min(a.x+a.w, b.x+b.w) - max(a.x, b.x) + pad
				oy := min(a.y+a.h, b.y+b.h) - max(a.y, b.y) + pad
				if ox <= 0 || oy <= 0 {
					continue
				}
				moved = true
				if ox < oy {
					s := ox / 2
					if a.x+a.w/2 < b.x+b.w/2 {
						s = -s
					}
					a.x += s
					b.x -= s
				} else {
					s := oy / 2
					if a.y+a.h/2 < b.y+b.h/2 {
						s = -s
					}
					a.y += s
					b.y -= s
				}
			}
		}
		if !moved {
			break
		}
	}
}

// view fits the graph to b while it follows the box.
func (t *Tree) graphView(b *box) *graphState {
	st := t.graphs[b.key]
	if st == nil {
		return nil
	}
	if st.fit {
		w, h := b.rect.X1-b.rect.X0, b.rect.Y1-b.rect.Y0
		m := float32(24)
		z := float32(1)
		if st.bw > 0 && st.bh > 0 {
			z = min(1.25, (w-2*m)/st.bw, (h-2*m)/st.bh)
		}
		st.zoom = max(z, 0.15)
		st.panX = (w - st.bw*st.zoom) / 2
		st.panY = (h - st.bh*st.zoom) / 2
	}
	return st
}

func (st *graphState) screen(b *box, x, y float32) paint.Point {
	return paint.Point{X: b.rect.X0 + st.panX + x*st.zoom, Y: b.rect.Y0 + st.panY + y*st.zoom}
}

func (st *graphState) nodeRect(b *box, i int) paint.Rect {
	n := st.nodes[i]
	p := st.screen(b, n.x, n.y)
	return paint.Rect{X0: p.X, Y0: p.Y, X1: p.X + n.w*st.zoom, Y1: p.Y + n.h*st.zoom}
}

// nodeAt is the real node under p, or -1.
func (st *graphState) nodeAt(b *box, p image.Point) int {
	for i := len(st.nodes) - 1; i >= 0; i-- {
		if !st.nodes[i].dummy && st.nodeRect(b, i).Contains(p) {
			return i
		}
	}
	return -1
}

// route is an edge's points on screen, end to end, and whether it flows
// across (right) rather than down.
func (st *graphState) route(b *box, e gedge, flowDown, force bool) []paint.Point {
	ra, rb := st.nodeRect(b, e.from), st.nodeRect(b, e.to)
	ca, cb := rectCenter(ra), rectCenter(rb)
	if e.from == e.to { // a loop over its top
		w := (ra.X1 - ra.X0) * 0.3
		return []paint.Point{{X: ca.X - w, Y: ra.Y0}, {X: ca.X - w, Y: ra.Y0 - 24*st.zoom}, {X: ca.X + w, Y: ra.Y0 - 24*st.zoom}, {X: ca.X + w, Y: ra.Y0}}
	}
	if force {
		return []paint.Point{edgeOf(ra, cb), edgeOf(rb, ca)}
	}
	var mids []paint.Point
	for _, d := range e.via {
		n := st.nodes[d]
		mids = append(mids, st.screen(b, n.x, n.y))
	}
	first, last := cb, ca
	if len(mids) > 0 {
		first, last = mids[0], mids[len(mids)-1]
	}
	port := func(r paint.Rect, toward paint.Point) paint.Point {
		c := rectCenter(r)
		if flowDown {
			if toward.Y >= c.Y {
				return paint.Point{X: c.X, Y: r.Y1}
			}
			return paint.Point{X: c.X, Y: r.Y0}
		}
		if toward.X >= c.X {
			return paint.Point{X: r.X1, Y: c.Y}
		}
		return paint.Point{X: r.X0, Y: c.Y}
	}
	pts := []paint.Point{port(ra, first)}
	pts = append(pts, mids...)
	return append(pts, port(rb, last))
}

func rectCenter(r paint.Rect) paint.Point {
	return paint.Point{X: (r.X0 + r.X1) / 2, Y: (r.Y0 + r.Y1) / 2}
}

// edgeOf is where the line from r's centre toward p leaves r.
func edgeOf(r paint.Rect, p paint.Point) paint.Point {
	c := rectCenter(r)
	dx, dy := p.X-c.X, p.Y-c.Y
	hw, hh := (r.X1-r.X0)/2, (r.Y1-r.Y0)/2
	if dx == 0 && dy == 0 {
		return c
	}
	s := min(hw/max(abs32(dx), 1e-6), hh/max(abs32(dy), 1e-6))
	return paint.Point{X: c.X + dx*s, Y: c.Y + dy*s}
}

// curve smooths pts: a cubic between each pair, its handles along the
// flow.
func curve(pts []paint.Point, flowDown bool) []paint.Point {
	if len(pts) < 2 {
		return pts
	}
	out := []paint.Point{pts[0]}
	for i := 1; i < len(pts); i++ {
		a, b := pts[i-1], pts[i]
		var c1, c2 paint.Point
		if flowDown {
			m := (b.Y - a.Y) / 2
			c1, c2 = paint.Point{X: a.X, Y: a.Y + m}, paint.Point{X: b.X, Y: b.Y - m}
		} else {
			m := (b.X - a.X) / 2
			c1, c2 = paint.Point{X: a.X + m, Y: a.Y}, paint.Point{X: b.X - m, Y: b.Y}
		}
		l := float32(math.Hypot(float64(b.X-a.X), float64(b.Y-a.Y)))
		steps := max(int(l/10), 4)
		for s := 1; s <= steps; s++ {
			u := float32(s) / float32(steps)
			v := 1 - u
			out = append(out, paint.Point{
				X: v*v*v*a.X + 3*v*v*u*c1.X + 3*v*u*u*c2.X + u*u*u*b.X,
				Y: v*v*v*a.Y + 3*v*v*u*c1.Y + 3*v*u*u*c2.Y + u*u*u*b.Y,
			})
		}
	}
	return out
}

// stroke draws pts in short runs (a long one's box would be slow to
// scan), skipping every other run's length if dashed.
func stroke(dst *image.RGBA, pts []paint.Point, w float32, c color.RGBA, dashed bool) {
	if !dashed {
		for i := 0; i+1 < len(pts); i += 3 {
			paint.Polyline(dst, pts[i:min(i+4, len(pts))], w, c)
		}
		return
	}
	dash := w * 4
	on := true
	left := dash
	for i := 1; i < len(pts); i++ {
		a, b := pts[i-1], pts[i]
		l := float32(math.Hypot(float64(b.X-a.X), float64(b.Y-a.Y)))
		at := float32(0)
		for at < l {
			step := min(left, l-at)
			if on {
				p := paint.Point{X: a.X + (b.X-a.X)*at/l, Y: a.Y + (b.Y-a.Y)*at/l}
				q := paint.Point{X: a.X + (b.X-a.X)*(at+step)/l, Y: a.Y + (b.Y-a.Y)*(at+step)/l}
				paint.Polyline(dst, []paint.Point{p, q}, w, c)
			}
			at += step
			left -= step
			if left <= 0 {
				on = !on
				left = dash
				if !on {
					left = dash * 0.7
				}
			}
		}
	}
}

func (t *Tree) graphFace(f *text.Font, size float32) *text.Face {
	return f.Face(float32(math.Round(float64(size)*2)) / 2) // a few sizes, cached
}

func (t *Tree) paintGraph(dst *image.RGBA, b *box) {
	st := t.graphView(b)
	g := b.n.Graph
	th := t.Theme
	paint.Box{Radius: or(b.n.Props.Radius, 10), Fill: or(b.n.Props.BG, mix(th.BG, th.Panel, 0.5)), Border: th.Line, BorderW: 1}.Draw(dst, b.rect)
	if st == nil {
		return
	}
	size := t.FontSize()
	if b.n.Props.Size > 0 {
		size = b.n.Props.Size
	}
	// A dot grid, moving with the view.
	step := 24 * st.zoom
	for step < 14 {
		step *= 2
	}
	dot := mix(th.BG, th.Line, 0.6)
	ox := float32(math.Mod(float64(st.panX), float64(step)))
	oy := float32(math.Mod(float64(st.panY), float64(step)))
	for y := b.rect.Y0 + oy; y < b.rect.Y1; y += step {
		for x := b.rect.X0 + ox; x < b.rect.X1; x += step {
			paint.Fill(dst, image.Rect(int(x), int(y), int(x)+1, int(y)+1), dot)
		}
	}
	down, force := g.Flow == "down", g.Layout == "force"
	if len(st.groups) > 0 {
		t.paintGroups(dst, b, st, size, down, force, g.OnGroup != nil)
	}
	lit := map[int]bool{}
	if st.hover >= 0 {
		lit[st.hover] = true
		for _, w := range st.nbrs[st.hover] {
			lit[w] = true
		}
	}
	selected := -1
	if id := b.n.Props.SelectedID; id != nil {
		if i, ok := st.index[*id]; ok {
			selected = i
		}
	}
	small := t.graphFace(t.Regular, size*0.8*st.zoom)
	type label struct {
		at paint.Point
		s  string
		c  color.RGBA
	}
	var labels []label
	routes := make([][]paint.Point, len(st.edges))
	for i, e := range st.edges {
		routes[i] = st.route(b, e, down, force)
	}
	if !force {
		st.spreadPorts(b, routes, down)
	}
	// The lit edges last, over the rest.
	order := make([]int, 0, len(st.edges))
	for pass := 0; pass < 2; pass++ {
		for i, e := range st.edges {
			if (st.hover >= 0 && (e.from == st.hover || e.to == st.hover)) == (pass == 1) {
				order = append(order, i)
			}
		}
	}
	for _, ei := range order {
		e := st.edges[ei]
		col := mix(th.Panel, th.Dim, 0.7)
		if e.e.Kind != "" || e.e.Color != nil {
			col = t.kindColor(e.e.Kind, e.e.Color)
		}
		w := min(max(1.3, 1.6*st.zoom), 3)
		if st.hover >= 0 {
			if e.from == st.hover || e.to == st.hover {
				if e.e.Kind == "" && e.e.Color == nil {
					col = th.Accent
				}
				w *= 1.4
			} else {
				col = mix(th.BG, col, 0.3)
			}
		}
		pts := routes[ei]
		switch {
		case e.from == e.to:
			pts = curve(pts, true)
		case !force:
			pts = curve(pts, down)
		}
		// An arrow at the end: the line stops at its base.
		n := len(pts)
		tip, back := pts[n-1], pts[max(n-2, 0)]
		for i := n - 2; i >= 0; i-- {
			back = pts[i]
			if math.Hypot(float64(tip.X-back.X), float64(tip.Y-back.Y)) > 3 {
				break
			}
		}
		dx, dy := tip.X-back.X, tip.Y-back.Y
		l := float32(math.Hypot(float64(dx), float64(dy)))
		al := 6 + 3*min(st.zoom, 1.5)
		if l > 0 && !g.Undirected {
			dx, dy = dx/l, dy/l
			base := paint.Point{X: tip.X - dx*al, Y: tip.Y - dy*al}
			pts[n-1] = base
			stroke(dst, pts, w, col, e.e.Dashed)
			aw := al * 0.55
			paint.Polygon(dst, []paint.Point{tip, {X: base.X - dy*aw, Y: base.Y + dx*aw}, {X: base.X + dy*aw, Y: base.Y - dx*aw}}, col)
		} else {
			stroke(dst, pts, w, col, e.e.Dashed)
		}
		if e.e.Label != "" && small.Size() >= 7 {
			lc := th.Dim
			if st.hover >= 0 && !(e.from == st.hover || e.to == st.hover) {
				lc = mix(th.BG, lc, 0.4)
			}
			labels = append(labels, label{pathMid(pts), e.e.Label, lc})
		}
	}
	for _, lb := range labels {
		w := small.Advance(lb.s)
		r := paint.Rect{X0: lb.at.X - w/2 - 5, Y0: lb.at.Y - small.LineHeight/2 - 1, X1: lb.at.X + w/2 + 5, Y1: lb.at.Y + small.LineHeight/2 + 1}
		paint.Box{Radius: (r.Y1 - r.Y0) / 2, Fill: mix(th.BG, th.Panel, 0.5), Border: mix(th.BG, th.Line, 0.8), BorderW: 1}.Draw(dst, r)
		small.Draw(dst, r.X0+5, r.Y0+1+small.Ascent, lb.s, lb.c)
	}
	bold := t.graphFace(t.Bold, size*st.zoom)
	reg := t.graphFace(t.Regular, size*0.85*st.zoom)
	area := paint.Rect{X0: float32(dst.Rect.Min.X), Y0: float32(dst.Rect.Min.Y), X1: float32(dst.Rect.Max.X), Y1: float32(dst.Rect.Max.Y)}
	for i, nd := range st.nodes {
		if nd.dummy {
			continue
		}
		r := st.nodeRect(b, i)
		if !r.Overlaps(area) {
			continue
		}
		n := nd.n
		c := th.Dim
		if n.Kind != "" || n.Color != nil {
			c = t.kindColor(n.Kind, n.Color)
		}
		fill := mix(th.Panel, c, 0.12)
		border := mix(th.Line, c, 0.5)
		fg, dim := th.FG, th.Dim
		if i == st.hover {
			fill = mix(th.Panel, c, 0.22)
			border = mix(th.Line, c, 0.85)
		}
		if st.hover >= 0 && !lit[i] {
			fill, border = mix(th.BG, fill, 0.55), mix(th.BG, border, 0.5)
			fg, dim = mix(th.BG, fg, 0.45), mix(th.BG, dim, 0.45)
		}
		h := r.Y1 - r.Y0
		rad := min(8*st.zoom, h/3)
		switch n.Shape {
		case "pill", "circle":
			rad = h / 2
		}
		if i == selected {
			paint.Box{Radius: rad + 4, Border: mix(th.BG, th.Accent, 0.45), BorderW: 3}.Draw(dst, r.Inset(-4))
			border = th.Accent
		}
		if n.stack { // a collapsed group: cards behind it
			o := 4 * min(st.zoom, 1.5)
			for k := float32(2); k >= 1; k-- {
				behind := paint.Rect{X0: r.X0 + o*k, Y0: r.Y0 - o*k, X1: r.X1 + o*k, Y1: r.Y1 - o*k}
				paint.Box{Radius: rad, Fill: mix(th.BG, fill, 0.8), Border: mix(th.BG, border, 0.6), BorderW: 1}.Draw(dst, behind)
			}
		}
		paint.Box{Radius: rad, Fill: fill, Border: border, BorderW: max(1, 1.5*min(st.zoom, 1.2))}.Draw(dst, r)
		pad := size * 0.8 * st.zoom
		if n.Shape == "pill" {
			pad += h * 0.25
		}
		if n.Shape == "" || n.Shape == "box" {
			if n.Kind != "" || n.Color != nil {
				sw := max(2, 3*st.zoom)
				paint.Box{Radius: sw / 2, Fill: c}.Draw(dst, paint.Rect{X0: r.X0 + sw, Y0: r.Y0 + h*0.22, X1: r.X0 + 2*sw, Y1: r.Y1 - h*0.22})
			}
		}
		if bold.Size() < 5 {
			continue
		}
		inner := r.X1 - r.X0 - 2*pad
		th0 := bold.LineHeight
		if n.Detail != "" {
			th0 += reg.LineHeight
		}
		y := (r.Y0 + r.Y1 - th0) / 2
		center := n.Shape == "circle"
		draw := func(f *text.Face, s string, col color.RGBA) {
			s = fitText(f, s, inner)
			x := r.X0 + pad
			if center || n.Shape == "pill" && n.Detail == "" {
				x = (r.X0 + r.X1 - f.Advance(s)) / 2
			}
			f.Draw(dst, x, y+f.Ascent, s, col)
			y += f.LineHeight
		}
		draw(bold, n.Label, fg)
		if n.Detail != "" {
			draw(reg, n.Detail, dim)
		}
	}
	if !st.fit {
		s := fmt.Sprintf("%.0f%%", st.zoom*100)
		f := t.graphFace(t.Regular, size*0.8)
		f.Draw(dst, b.rect.X1-f.Advance(s)-10, b.rect.Y1-8-f.LineHeight+f.Ascent, s, th.Dim)
	}
}

// graphAt is the graph box at p, topmost, if there is one.
func (t *Tree) graphAt(p image.Point) *box {
	if t.inPopup(p) {
		return nil
	}
	if b := t.hit(p); b != nil && b.n.Type == "graph" {
		return b
	}
	return nil
}

// graphHover lights the node under p.
func (t *Tree) graphHover(p image.Point) []image.Rectangle {
	var dirty []image.Rectangle
	gb := t.graphAt(p)
	for key, st := range t.graphs {
		b := t.byKey[key]
		if b == nil || b.n.Type != "graph" {
			continue
		}
		h := -1
		if b == gb {
			h = t.graphView(b).nodeAt(b, p)
		}
		if h != st.hover {
			st.hover = h
			dirty = append(dirty, t.restate(key)...)
		}
	}
	return dirty
}

// graphZoom zooms b by f around p.
func (t *Tree) graphZoom(b *box, f float32, p paint.Point) []image.Rectangle {
	st := t.graphView(b)
	z := min(max(st.zoom*f, 0.1), 4)
	f = z / st.zoom
	ox, oy := p.X-b.rect.X0, p.Y-b.rect.Y0
	st.panX = ox - (ox-st.panX)*f
	st.panY = oy - (oy-st.panY)*f
	st.zoom, st.fit = z, false
	return t.restate(b.key)
}

// graphPress starts a drag on b at p: a node's, or the background's.
func (t *Tree) graphPress(b *box, p image.Point) {
	st := t.graphView(b)
	d := &graphDrag{key: b.key, node: st.nodeAt(b, p), from: p, startX: st.panX, startY: st.panY}
	if d.node < 0 && b.n.Graph.OnGroup != nil {
		d.group = st.groupAt(p)
	}
	if d.node >= 0 {
		d.startX, d.startY = st.nodes[d.node].x, st.nodes[d.node].y
		id := st.nodes[d.node].n.ID
		if f := b.n.OnPick; f != nil {
			d.pick = func() { f(id) }
		}
	}
	t.gdrag = d
}

func (t *Tree) graphDragTo(p image.Point) []image.Rectangle {
	d := t.gdrag
	b := t.byKey[d.key]
	if b == nil {
		return nil
	}
	st := t.graphView(b)
	dx, dy := float32(p.X-d.from.X), float32(p.Y-d.from.Y)
	if !d.moved && dx*dx+dy*dy < 16 {
		return nil
	}
	d.moved = true
	st.fit = false
	if d.node < 0 {
		st.panX, st.panY = d.startX+dx, d.startY+dy
	} else {
		nd := &st.nodes[d.node]
		nd.x, nd.y = d.startX+dx/st.zoom, d.startY+dy/st.zoom
		// Its edges go straight to it now: their bends were for where it was.
		for i := range st.edges {
			if st.edges[i].from == d.node || st.edges[i].to == d.node {
				st.edges[i].via = nil
			}
		}
	}
	return t.restate(b.key)
}

// graphRelease ends a drag: a press that didn't move picks its node, or
// on the background, twice, fits the graph again.
func (t *Tree) graphRelease() ([]image.Rectangle, func()) {
	d := t.gdrag
	t.gdrag = nil
	b := t.byKey[d.key]
	if b == nil || d.moved {
		return nil, nil
	}
	st := t.graphs[d.key]
	if d.node >= 0 {
		return nil, d.pick
	}
	if d.group != "" {
		f, id := b.n.Graph.OnGroup, d.group
		return nil, func() { f(id) }
	}
	now := time.Now()
	if now.Sub(st.lastClick) < 400*time.Millisecond {
		st.fit = true
		st.lastClick = time.Time{}
		return t.restate(b.key), nil
	}
	st.lastClick = now
	return nil, nil
}

// graphKey: arrows pan, + and - zoom, 0 or Home fits, Enter activates
// the selected node.
func (t *Tree) graphKey(b *box, k input.Key) ([]image.Rectangle, func(), bool) {
	st := t.graphView(b)
	c := rectCenter(b.rect)
	pan := func(dx, dy float32) ([]image.Rectangle, func(), bool) {
		st.panX += dx
		st.panY += dy
		st.fit = false
		return t.restate(b.key), nil, true
	}
	switch k.Code {
	case input.KeyLeft:
		return pan(60, 0)
	case input.KeyRight:
		return pan(-60, 0)
	case input.KeyUp:
		return pan(0, 60)
	case input.KeyDown:
		return pan(0, -60)
	case input.KeyHome:
		st.fit = true
		return t.restate(b.key), nil, true
	case input.KeyEnter:
		if id := b.n.Props.SelectedID; id != nil && b.n.Graph.OnActivate != nil {
			f, s := b.n.Graph.OnActivate, *id
			return nil, func() { f(s) }, true
		}
	case input.KeyChar:
		switch k.Rune {
		case '+', '=':
			return t.graphZoom(b, 1.25, c), nil, true
		case '-', '_':
			return t.graphZoom(b, 0.8, c), nil, true
		case '0':
			st.fit = true
			return t.restate(b.key), nil, true
		}
	}
	return nil, nil, false
}

// graphSig is what a graph box shows beyond its data's layout.
func (t *Tree) graphSig(b *box) string {
	st := t.graphs[b.key]
	if st == nil {
		return ""
	}
	sel := ""
	if id := b.n.Props.SelectedID; id != nil {
		sel = *id
	}
	moved := 0.0
	for _, n := range st.nodes {
		moved += float64(n.x*3 + n.y*7)
	}
	return fmt.Sprint(st.sig, b.n.Graph.look(), st.zoom, st.panX, st.panY, st.fit, st.hover, sel, moved)
}

// spreadPorts moves the ends of edges meeting a node's side apart along
// it, in the order of where they go, so they don't all meet at a point.
func (st *graphState) spreadPorts(b *box, routes [][]paint.Point, down bool) {
	type end struct {
		route, at int     // which route, and which of its ends (0 or last)
		key       float32 // where the edge goes from here, across
	}
	sides := map[[2]int][]end{}
	for ri, pts := range routes {
		e := st.edges[ri]
		if e.from == e.to || len(pts) < 2 {
			continue
		}
		for k, node := range []int{e.from, e.to} {
			at, next := 0, 1
			if k == 1 {
				at, next = len(pts)-1, len(pts)-2
			}
			r := st.nodeRect(b, node)
			side := 0
			if down && pts[at].Y > (r.Y0+r.Y1)/2 || !down && pts[at].X > (r.X0+r.X1)/2 {
				side = 1
			}
			key := pts[next].Y
			if down {
				key = pts[next].X
			}
			sides[[2]int{node, side}] = append(sides[[2]int{node, side}], end{ri, at, key})
		}
	}
	for k, ends := range sides {
		if len(ends) < 2 {
			continue
		}
		sort.SliceStable(ends, func(i, j int) bool { return ends[i].key < ends[j].key })
		r := st.nodeRect(b, k[0])
		span := (r.Y1 - r.Y0) * 0.6
		if down {
			span = (r.X1 - r.X0) * 0.6
		}
		for i, en := range ends {
			off := (float32(i)+0.5)/float32(len(ends)) - 0.5
			if down {
				routes[en.route][en.at].X += off * span
			} else {
				routes[en.route][en.at].Y += off * span
			}
		}
	}
}

// GraphNodes are graph id's nodes' places on screen, by id.
func (t *Tree) GraphNodes(id string) map[string]paint.Rect {
	b := t.byKey["#"+id]
	if b == nil || b.n.Type != "graph" {
		return nil
	}
	st := t.graphView(b)
	out := map[string]paint.Rect{}
	for i, n := range st.nodes {
		if !n.dummy {
			out[n.n.ID] = st.nodeRect(b, i)
		}
	}
	return out
}

// pathMid is the point halfway along pts.
func pathMid(pts []paint.Point) paint.Point {
	total := float32(0)
	for i := 1; i < len(pts); i++ {
		total += float32(math.Hypot(float64(pts[i].X-pts[i-1].X), float64(pts[i].Y-pts[i-1].Y)))
	}
	half := total / 2
	for i := 1; i < len(pts); i++ {
		a, b := pts[i-1], pts[i]
		l := float32(math.Hypot(float64(b.X-a.X), float64(b.Y-a.Y)))
		if l >= half && l > 0 {
			return paint.Point{X: a.X + (b.X-a.X)*half/l, Y: a.Y + (b.Y-a.Y)*half/l}
		}
		half -= l
	}
	return pts[len(pts)-1]
}
