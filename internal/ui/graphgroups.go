package ui

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"sort"

	"github.com/undefinedopcode/atlantis-graphics/internal/paint"
)

// Groups: a node may name a group (GraphNode.Group). A group's nodes are
// kept together (in a layered graph, side by side in each layer, with
// room around them; by force, pulled toward each other) and framed,
// with the group's label on the frame. A collapsed group is one node
// standing for all of its own, their edges joined to it.

// GraphGroup is a group of nodes, named by their Group.
type GraphGroup struct {
	ID, Label, Kind string
	Color           *color.RGBA
	Collapsed       bool
}

// groupFrame is a group's frame as last painted: for a press on its
// label.
type groupFrame struct {
	label paint.Rect
	id    string
}

// effective is the graph as laid out: collapsed groups made single nodes.
func (g *Graph) effective() *Graph {
	collapsed := map[string]*GraphGroup{}
	for i := range g.Groups {
		if g.Groups[i].Collapsed {
			collapsed[g.Groups[i].ID] = &g.Groups[i]
		}
	}
	if len(collapsed) == 0 {
		return g
	}
	out := *g
	out.Nodes, out.Edges = nil, nil
	into := map[string]string{} // a hidden node's id: its group's
	count := map[string]int{}
	for _, n := range g.Nodes {
		if gr := collapsed[n.Group]; gr != nil {
			into[n.ID] = gr.ID
			count[gr.ID]++
		}
	}
	added := map[string]bool{}
	for _, n := range g.Nodes {
		gr := collapsed[n.Group]
		if gr == nil {
			out.Nodes = append(out.Nodes, n)
			continue
		}
		if added[gr.ID] {
			continue
		}
		added[gr.ID] = true
		label := gr.Label
		if label == "" {
			label = gr.ID
		}
		detail := fmt.Sprintf("%d nodes", count[gr.ID])
		if count[gr.ID] == 1 {
			detail = "1 node"
		}
		out.Nodes = append(out.Nodes, GraphNode{ID: gr.ID, Label: label, Detail: detail, Kind: gr.Kind, Color: gr.Color, stack: true})
	}
	type pair struct{ a, b string }
	seen := map[pair]int{}
	for _, e := range g.Edges {
		a, b := into[e.From], into[e.To]
		if a != "" && a == b {
			continue // inside a collapsed group
		}
		if a != "" {
			e.From = a
		}
		if b != "" {
			e.To = b
		}
		k := pair{e.From, e.To}
		if i, ok := seen[k]; ok {
			out.Edges[i].Label = "" // several joined: no one label is theirs
			continue
		}
		seen[k] = len(out.Edges)
		out.Edges = append(out.Edges, e)
	}
	return &out
}

// setGroups numbers the groups nodes name, declared ones first; a
// group named but not declared is labelled with its name.
func (st *graphState) setGroups(g *Graph) {
	st.groups = nil
	at := map[string]int{}
	for _, gr := range g.Groups {
		if _, dup := at[gr.ID]; !dup && !gr.Collapsed {
			at[gr.ID] = len(st.groups)
			st.groups = append(st.groups, gr)
		}
	}
	for i := range st.nodes {
		n := st.nodes[i].n
		if n == nil || n.Group == "" {
			continue
		}
		k, ok := at[n.Group]
		if !ok {
			k = len(st.groups)
			at[n.Group] = k
			st.groups = append(st.groups, GraphGroup{ID: n.Group, Label: n.Group})
		}
		st.nodes[i].grp = k + 1
	}
}

// regroup orders a layer so each group's nodes are side by side: by
// their group's mean place over all layers, then their own.
func regroup(L []int, nodes []gnode, pos []float64, groupKey []float64) {
	type k struct {
		a   float64
		grp int
		b   float64
	}
	keys := make(map[int]k, len(L))
	for _, v := range L {
		if g := nodes[v].grp; g > 0 {
			keys[v] = k{groupKey[g], g, pos[v]}
		} else {
			keys[v] = k{pos[v], 0, pos[v]}
		}
	}
	sort.SliceStable(L, func(i, j int) bool {
		a, b := keys[L[i]], keys[L[j]]
		if a.a != b.a {
			return a.a < b.a
		}
		if a.grp != b.grp {
			return a.grp < b.grp
		}
		return a.b < b.b
	})
}

// groupKeys is each group's mean place (index 0: none).
func groupKeys(nodes []gnode, pos []float64, ngroups int) []float64 {
	sum := make([]float64, ngroups+1)
	cnt := make([]float64, ngroups+1)
	for v, n := range nodes {
		if n.grp > 0 {
			sum[n.grp] += pos[v]
			cnt[n.grp]++
		}
	}
	for i := range sum {
		if cnt[i] > 0 {
			sum[i] /= cnt[i]
		}
	}
	return sum
}

// groupLabelH is the room a frame's label takes.
func groupLabelH(size float32) float32 { return size * 1.5 }

// paintGroups draws each group's frame under the nodes: in a layered
// graph a band from layer to layer, stepping where the layers meet; by
// force a box around them. It notes where the labels are.
func (t *Tree) paintGroups(dst *image.RGBA, b *box, st *graphState, size float32, down, force bool, onGroup bool) {
	st.frames = st.frames[:0]
	th := t.Theme
	z := st.zoom
	pad := size * 0.7 * z
	lh := groupLabelH(size) * z
	face := t.graphFace(t.Bold, size*0.85*z)
	for gi, gr := range st.groups {
		// The group's rects on screen, a piece per layer (by force, one).
		pieces := map[int]*paint.Rect{}
		var order []int
		for i, nd := range st.nodes {
			if nd.grp != gi+1 || nd.dummy {
				continue
			}
			r := st.nodeRect(b, i)
			l := nd.layer
			if force {
				l = 0
			}
			if p := pieces[l]; p != nil {
				*p = paint.Rect{X0: min(p.X0, r.X0), Y0: min(p.Y0, r.Y0), X1: max(p.X1, r.X1), Y1: max(p.Y1, r.Y1)}
			} else {
				pieces[l] = &r
				order = append(order, l)
			}
		}
		if len(order) == 0 {
			continue
		}
		sort.Ints(order)
		c := th.Dim
		if gr.Kind != "" || gr.Color != nil {
			c = t.kindColor(gr.Kind, gr.Color)
		}
		fill := mix(th.BG, c, 0.07)
		line := mix(th.BG, c, 0.45)
		// Padded: the label's room before them, across (right flow) or
		// along (down, and force).
		for _, l := range order {
			p := pieces[l]
			*p = p.Inset(-pad)
			if !down || force {
				p.Y0 -= lh
			}
		}
		var poly []paint.Point
		var rects []paint.Rect
		if force || len(order) == 1 {
			if down && !force {
				pieces[order[0]].Y0 -= lh
			}
			p := *pieces[order[0]]
			poly = []paint.Point{{X: p.X0, Y: p.Y0}, {X: p.X1, Y: p.Y0}, {X: p.X1, Y: p.Y1}, {X: p.X0, Y: p.Y1}}
			rects = []paint.Rect{p}
		} else {
			if down {
				pieces[order[0]].Y0 -= lh
			}
			poly, rects = staircase(pieces, order, down, func(l int) float32 { return st.cutAt(b, l, down) })
		}
		for _, r := range rects {
			paint.Fill(dst, intersect(r, b.rect).Bounds(), fill)
		}
		stroke(dst, append(poly, poly[0]), max(1, 1.2*min(z, 1.2)), line, false)
		// The label at the first piece's start.
		first := *pieces[order[0]]
		s := gr.Label
		if onGroup {
			s = "▾ " + s
		}
		if face.Size() >= 6 {
			s = fitText(face, s, first.X1-first.X0-2*pad)
			x, y := first.X0+pad*0.8, first.Y0+(lh+pad-face.LineHeight)/2
			face.Draw(dst, x, y+face.Ascent, s, mix(th.BG, c, 0.9))
			st.frames = append(st.frames, groupFrame{label: paint.Rect{X0: x, Y0: first.Y0, X1: x + face.Advance(s), Y1: first.Y0 + lh + pad}, id: gr.ID})
		}
	}
}

// staircase is the outline of pieces, one a layer in order, joined: each
// piece runs along the flow to the cut between its layer and the next.
func staircase(pieces map[int]*paint.Rect, order []int, down bool, cut func(l int) float32) ([]paint.Point, []paint.Rect) {
	// Work as if the flow were right: along is x, across y.
	type span struct{ a0, a1, c0, c1 float32 }
	sp := make([]span, len(order))
	for i, l := range order {
		p := pieces[l]
		if down {
			sp[i] = span{p.Y0, p.Y1, p.X0, p.X1}
		} else {
			sp[i] = span{p.X0, p.X1, p.Y0, p.Y1}
		}
	}
	for i := 0; i < len(order)-1; i++ {
		m := cut(order[i])
		if m <= sp[i].a1 || m >= sp[i+1].a0 { // moved nodes: meet halfway
			m = (sp[i].a1 + sp[i+1].a0) / 2
		}
		sp[i].a1, sp[i+1].a0 = m, m
	}
	var pts []paint.Point
	var rects []paint.Rect
	for _, s := range sp {
		if down {
			rects = append(rects, paint.Rect{X0: s.c0, Y0: s.a0, X1: s.c1, Y1: s.a1})
		} else {
			rects = append(rects, paint.Rect{X0: s.a0, Y0: s.c0, X1: s.a1, Y1: s.c1})
		}
	}
	pt := func(a, c float32) {
		if down {
			pts = append(pts, paint.Point{X: c, Y: a})
		} else {
			pts = append(pts, paint.Point{X: a, Y: c})
		}
	}
	for _, s := range sp { // the near side, along
		pt(s.a0, s.c0)
		pt(s.a1, s.c0)
	}
	for i := len(sp) - 1; i >= 0; i-- { // the far side, back
		pt(sp[i].a1, sp[i].c1)
		pt(sp[i].a0, sp[i].c1)
	}
	return pts, rects
}

// cutAt is where layer l ends and the next begins, on screen along the
// flow.
func (st *graphState) cutAt(b *box, l int, down bool) float32 {
	if l < 0 || l >= len(st.cuts) {
		return float32(math.NaN())
	}
	p := st.screen(b, st.cuts[l], st.cuts[l])
	if down {
		return p.Y
	}
	return p.X
}

// groupAt is the group whose label is at p, if any.
func (st *graphState) groupAt(p image.Point) string {
	for _, f := range st.frames {
		if f.label.Contains(p) {
			return f.id
		}
	}
	return ""
}

// GraphGroupLabels is where the graph keyed id last painted its groups'
// labels, by group id.
func (t *Tree) GraphGroupLabels(id string) map[string]paint.Rect {
	st := t.graphs["#"+id]
	if st == nil {
		return nil
	}
	out := map[string]paint.Rect{}
	for _, f := range st.frames {
		out[f.id] = f.label
	}
	return out
}
