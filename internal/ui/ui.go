// Package ui is a retained widget tree drawn on a surface. An app
// describes the whole UI as a tree of Nodes each time something changes
// (Set); the tree lays it out, works out which parts look different from
// last time, and keeps per-widget state (hover, press, focus) by key
// across those renders.
//
// Node types and their fields follow puddle's protocol: column, row,
// grid, card, label, button, spacer, box, scroll and input. Sizes are
// pixels. Scroll containers and cards clip what's in them.
package ui

import (
	"fmt"
	"hash/fnv"
	"image"
	"image/color"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/undefinedopcode/atlantis-ui/internal/input"
	"github.com/undefinedopcode/atlantis-ui/internal/layout"
	"github.com/undefinedopcode/atlantis-ui/internal/paint"
	"github.com/undefinedopcode/atlantis-ui/internal/text"
)

// Node is one element of a UI description.
type Node struct {
	Type string
	// ID keeps the node's state (focus, hover) across renders, and names
	// it to the app. Without one, a node is known by its place.
	ID string
	// Text is a label's text, a button's label or a card's title.
	Text     string
	Props    Props
	Children []*Node
	// OnClick makes a node clickable and focusable.
	OnClick func()
	// OnChange and OnSubmit are an input's: its text after each edit, and
	// when Enter is pressed.
	OnChange, OnSubmit func(string)
	// OnSelect and OnActivate are a list's or table's: an item became
	// the selection; an item was double-clicked, or Enter pressed on it.
	OnSelect, OnActivate func(int)
	// OnSort makes a table's headers clickable: a header was clicked.
	OnSort func(column int)
	// Header and Rows are a table's cells; Cells a table row's.
	Header []string
	Rows   [][]string
	Cells  []string
	// Log is a log's lines and what to show of them.
	Log *Log
	// Items are a select's choices or a tabs' tabs; Values a sparkline's
	// points.
	Items  []string
	Values []float64
	// Runs are rich text's; OnLink is given a link's target when it's
	// pressed.
	Runs   []Run
	OnLink func(target string)
	// Viz is a heatmap's, treemap's or timeline's data; OnPick is given
	// the id of an item pressed.
	Viz *Viz
	// OnClose is a dialog's: Esc, or a press outside it. OnResize is a
	// split's: its divider was dragged to share r.
	OnClose  func()
	OnResize func(r float32)
	// Num is a number field's or slider's value and bounds; OnNumber is
	// given a new value.
	Num      *Num
	OnNumber func(float64)
	// Graph is a graph view's nodes and edges.
	Graph *Graph
	// Stat is a stat tile's figures.
	Stat   *Stat
	OnPick func(id string)
	// Code is a code view's text.
	Code *Code
	// Chart is a chart's or donut's data.
	Chart *Chart
	// TreeItems are a tree's items, Tree its callbacks.
	TreeItems []*TreeItem
	Tree      TreeHandlers
	// Canvas is a canvas's drawing and callbacks (canvas.go).
	Canvas *Canvas
	// OnInput, set on a log, takes the keys while it has focus: a key's
	// name ("enter", "ctrl+c"), and the text it types, if any.
	OnInput func(name, text string)
	// Menu makes a menubutton open these items; ContextMenu, on any node,
	// opens at the pointer on a right press (menu.go).
	Menu, ContextMenu []MenuItem
	menuInfo          *menuInfo // a menuitem's
	// Drag makes a node draggable; OnDrop makes it take drops of the
	// kinds it Accepts (none: any); OnReorder makes a container's
	// children draggable among themselves, from and to counting from 0
	// (dnd.go).
	Drag      *DragSpec
	OnDrop    DropFunc
	Accepts   []string
	OnReorder func(from, to int)
	// OnFiles takes files dropped on the pane while the pointer is over
	// the node.
	OnFiles func(paths []string)
}

// Props are a node's layout and look. Zero values mean the type's
// default.
type Props struct {
	Width, Height, MinWidth, MinHeight, MaxWidth, MaxHeight, Basis layout.Dimension
	Grow, Shrink                                                   *float32
	Padding, Margin                                                *layout.Edges
	Gap                                                            *[2]float32
	// Align is align-items (start, center, end, stretch), Justify
	// justify-content (also space_between, space_around, space_evenly),
	// AlignSelf the node's own alignment.
	Align, Justify, AlignSelf string
	// Kind is a badge's or toast's status: info, success, warning,
	// error, or neutral. Dot puts a dot of its colour in a badge.
	Kind string
	Dot  bool
	// Ratio is a split's first side's share (0.5 by default); MinSide
	// the least either side is dragged to (60).
	Ratio, MinSide *float32
	// Placement puts a dialog near the top ("top") rather than in the
	// middle.
	Placement string
	// Wrap lets a row's or column's children wrap onto more lines.
	Wrap bool
	// Lines is a textarea's height in lines (5). Invalid marks a field
	// in red.
	Lines   int
	Invalid bool
	// Error and Hint are a field's message under its control; Unit
	// follows a slider's value, unless HideValue.
	Error, Hint, Unit string
	HideValue         bool
	Columns, Rows     []layout.Track
	// Stack, HideBelow and MinColumn: responsive.go.
	Stack, HideBelow, MinColumn float32
	// ColumnHideBelow: a table\'s columns (from 0) left out while it\'s
	// narrower than their widths.
	ColumnHideBelow map[int]float32
	// Column and Row are grid lines to start at (from 1), and the spans
	// how many tracks to cover.
	Column, Row, ColumnSpan, RowSpan int

	BG, Border, Color   *color.RGBA
	BorderWidth, Radius *float32
	// Size is the font size in pixels (0: the theme's).
	Size float32
	// Style is a label's: normal, dim, bold, accent or warning.
	Style  string
	NoWrap bool
	// TextAlign places a nowrap label's text: start (the default),
	// center or end.
	TextAlign string
	Primary   bool
	// Direction is a scroll container's: vertical (the default),
	// horizontal or both. Follow keeps it at the end as content grows,
	// while it is there.
	Direction string
	Follow    bool
	// Value is an input's text, applied when it differs from the last
	// render's (nil: the input keeps its own). Placeholder shows while
	// it's empty.
	Value       *string
	Placeholder string
	// Src is an image's file; Fit how it fills its box ("contain",
	// "cover" or "fill").
	Src, Fit string
	// Selected is a list's or table's selected item, counting from 0
	// (nil: the list keeps its own; -1: none).
	Selected *int
	// SelectedID is a tree's selected item (applied when it changes;
	// nil: the tree keeps its own).
	SelectedID *string
	// Aligns are a table's columns' TextAlign. Sort is the column a
	// table's rows are sorted by (from 0; nil: none), shown by its
	// header, Descending which way.
	Aligns     []string
	Sort       *int
	Descending bool
	// Checked is a checkbox's or switch's state; Progress a progress
	// bar's fraction (0 to 1); Range a sparkline's bottom and top (nil:
	// its values').
	Checked bool
	// Tooltip shows beside the node once the pointer rests on it.
	Tooltip  string
	Progress float32
	Range    *[2]float32
}

// Theme is the UI's colours, and its font size relative to the
// terminal's cells.
type Theme struct {
	BG, Panel, Line, FG, Dim, Accent, Warning color.RGBA
	Button, ButtonHover, ButtonPress, Focus   color.RGBA
	// FontScale is the base font size as a fraction of a cell's height.
	FontScale float32
}

// DefaultTheme is a dark theme.
func DefaultTheme() Theme {
	return Theme{
		BG: rgb(0x1b1d26), Panel: rgb(0x262936), Line: rgb(0x3a3e52),
		FG: rgb(0xdcdfe8), Dim: rgb(0x8a90a6), Accent: rgb(0x7aa2f7), Warning: rgb(0xe0af68),
		Button: rgb(0x32364a), ButtonHover: rgb(0x3d4259), ButtonPress: rgb(0x2a2d3d),
		Focus: rgb(0x7aa2f7), FontScale: 0.78,
	}
}

func rgb(v uint32) color.RGBA { return color.RGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), 0xff} }

// focusRing is how far outside its box a focused node's ring is drawn.
const focusRing = 4

// box is a node laid out.
type box struct {
	menu      *menuInfo // a menuitem's place
	n         *Node
	key       string
	parent    *box
	ln        *layout.Node
	rect      paint.Rect
	clickable bool
	face      *text.Face
	sig       uint64
	// clip is what of the surface the box may draw on; inner what its
	// children may (less, for a scroll container or card).
	clip, inner paint.Rect
	scroll      *scrollState // a scroll container's
	input       *inputState  // an input's
	focusable   bool
	list        *listState // a list's
	items       []*box     // a list's items
	owner       *box       // an item's list
	item        int        // an item's place in its list
	picture     *picture   // an image's
	log         *logCache  // a log's lines'
	tree        *treeState // a tree's
	code        *codeCache // a code view's lines'
	codeLines   *box       // a code view's lines box
	logLines    *box       // a log's lines box
	header      *box       // a table's header grid, or a table row's table's
	drawing     *Drawing   // a canvas's, for its size
}

// inputState is an input's text and cursor, kept by key.
type inputState struct {
	text    []rune
	cursor  int
	anchor  int // the selection's other end: the cursor when there's none
	scrollX float32
	value   *string // the Value last applied
	// A textarea's: it has lines, scrolled by scrollY; goalX is where Up
	// and Down aim (-1: from the cursor).
	multi   bool
	scrollY float32
	goalX   float32
}

// scrollState is a scroll container's position, kept by key.
type scrollState struct {
	x, y       float32
	maxX, maxY float32
	view       paint.Rect // the part that shows content
	atEnd      bool
	seen       bool
}

// scrollbarW is the room a scroll container keeps for its bar.
const scrollbarW = 10

// Tree is a laid-out UI. It isn't safe for concurrent use.
type Tree struct {
	Theme              Theme
	Regular, Bold      *text.Font
	Mono               *text.Font // a log's, and a "mono" label's
	Italic, BoldItalic *text.Font
	// Palette is the terminal's colours, for code and charts (nil: the
	// defaults).
	Palette *Palette

	w, h  float32
	cellH int
	root  *Node
	boxes []*box
	byKey map[string]*box

	hover, press, focus string // keys
	drag                *drag
	scrolls             map[string]*scrollState
	inputs              map[string]*inputState
	lists               map[string]*listState
	pictures            map[string]*picture
	resp                map[string]respState // responsive decisions, by key
	logs                map[string]*logCache
	trees               map[string]*treeState
	codes               map[string]*codeCache
	graphs              map[string]*graphState
	calView             map[string]time.Time // a date field's calendar's month
	slideKey            string               // the slider being dragged
	splits              map[string]*splitState
	sdrag               *splitDrag
	splitHover          string
	// found are the dialogs met building the tree, shown over it from
	// dialogFrom; returnFocus is where focus was before one opened.
	found       []*Node
	inLayer     bool
	dialogFrom  int
	returnFocus string
	gdrag       *graphDrag
	// open is the select whose popup shows (its key); popupFrom the
	// popup's first box in boxes (0: none).
	open      string
	popupFrom int
	// chartKey is the chart under the pointer and chartPoint the point
	// (or a donut's share) under it, -1 for none.
	chartKey   string
	chartPoint int
	// canvasPress is the canvas pressed on, until the release.
	canvasPress string
	chartAt     image.Point // where the pointer entered the hovered item
	// hoverRich and hoverLink are the rich text and link under the
	// pointer.
	hoverRich string
	hoverLink *Run
	// Refresh renders again after a change the tree made itself (a
	// select opened): the app's render, or nil to lay out t.root again.
	Refresh func()
	// Toasts are shown in the corner over everything, newest last.
	Toasts []Toast
	// Dialogs are shown over everything, after the tree's own.
	Dialogs []*Node
	pointer image.Point
	// After runs f on the UI's loop d from now, for tooltips (nil: none
	// show).
	After func(d time.Duration, f func())
	menu  *menuState
	tip   tipState
	dnd   *dndState
}

// New makes an empty tree with the default theme and the Go fonts.
func New() *Tree {
	return &Tree{Theme: DefaultTheme(), Regular: text.GoRegular(), Bold: text.GoBold(), Mono: text.GoMono(),
		Italic: text.GoItalic(), BoldItalic: text.GoBoldItalic(),
		byKey: map[string]*box{}, logs: map[string]*logCache{}, trees: map[string]*treeState{}, codes: map[string]*codeCache{},
		scrolls: map[string]*scrollState{}, inputs: map[string]*inputState{}, lists: map[string]*listState{},
		pictures: map[string]*picture{}}
}

// Resize sets the surface's size in pixels and the terminal's cell
// height, and lays the tree out again. Everything must be repainted.
func (t *Tree) Resize(w, h, cellH int) {
	t.w, t.h, t.cellH = float32(w), float32(h), cellH
	if t.root != nil {
		t.Set(t.root)
	}
}

// FontSize is the base font size in pixels.
func (t *Tree) FontSize() float32 {
	return float32(math.Round(float64(float32(max(t.cellH, 8)) * t.Theme.FontScale)))
}

// Set replaces the UI with root and gives the rectangles that look
// different from before.
func (t *Tree) Set(root *Node) []image.Rectangle {
	old := t.byKey
	t.root = root
	t.found = nil
	t.boxes = t.boxes[:0]
	t.byKey = map[string]*box{}
	if root == nil {
		return t.diff(old)
	}
	for pass := 0; ; pass++ {
		lroot := t.build(root, nil, "0")
		if root.Props.Width.Kind == layout.DimAuto {
			lroot.Style.Size[0] = layout.Percent(1)
		}
		if root.Props.Height.Kind == layout.DimAuto {
			lroot.Style.Size[1] = layout.Percent(1)
		}
		layout.Compute(lroot, t.w, t.h)
		if pass == 2 || !t.decide() {
			break
		}
		// Again, as decided: from a clean slate.
		t.found = nil
		t.boxes = t.boxes[:0]
		t.byKey = map[string]*box{}
	}
	t.place()
	t.buildDialogs()
	if t.dialogFrom == 0 && t.returnFocus != "" {
		if t.byKey[t.returnFocus] != nil {
			t.focus = t.returnFocus
		}
		t.returnFocus = ""
	}
	if t.open != "" {
		t.buildPopup()
	} else {
		t.popupFrom = 0
	}
	t.buildToasts()
	t.buildMenus()
	t.buildTip()
	for _, k := range []*string{&t.hover, &t.press, &t.focus} {
		if t.byKey[*k] == nil || !t.byKey[*k].focusable {
			*k = ""
		}
	}
	for k := range t.scrolls {
		if t.byKey[k] == nil || t.byKey[k].scroll == nil {
			delete(t.scrolls, k)
		}
	}
	for k := range t.inputs {
		if t.byKey[k] == nil || t.byKey[k].input == nil {
			delete(t.inputs, k)
		}
	}
	for k := range t.resp {
		if t.byKey[k] == nil {
			delete(t.resp, k)
		}
	}
	for k := range t.codes {
		if t.byKey[k] == nil || t.byKey[k].codeLines == nil {
			delete(t.codes, k)
		}
	}
	for k := range t.graphs {
		if t.byKey[k] == nil || t.byKey[k].n.Type != "graph" {
			delete(t.graphs, k)
		}
	}
	for k := range t.trees {
		if t.byKey[k] == nil || t.byKey[k].tree == nil {
			delete(t.trees, k)
		}
	}
	for k := range t.logs {
		if lb := t.byKey[strings.TrimSuffix(k, "/lines")]; lb == nil || lb.n.Type != "log" {
			delete(t.logs, k)
		}
	}
	if t.canvasPress != "" && t.byKey[t.canvasPress] == nil {
		t.canvasPress = ""
	}
	for _, b := range t.boxes {
		if b.n.Canvas != nil {
			t.drawCanvas(b)
		}
		b.sig = t.signature(b)
	}
	return t.diff(old)
}

// place puts every box where its layout and its scroll containers'
// positions say, with what it may draw on.
func (t *Tree) place() {
	for _, b := range t.boxes {
		x, y := b.ln.Layout.X, b.ln.Layout.Y
		b.clip = paint.Rect{X1: t.w, Y1: t.h}
		if p := b.parent; p != nil {
			x, y = x+p.rect.X0, y+p.rect.Y0
			if p.scroll != nil {
				x, y = x-p.scroll.x, y-p.scroll.y
			}
			b.clip = p.inner
		}
		b.rect = paint.RectXYWH(x, y, b.ln.Layout.W, b.ln.Layout.H)
		b.inner = b.clip
		switch {
		case b.scroll != nil:
			l := b.ln.Layout
			st := b.scroll
			st.view = paint.RectXYWH(b.rect.X0, b.rect.Y0, l.W-l.ScrollbarW, l.H-l.ScrollbarH)
			// The content's extent, from the children's boxes: leaves
			// report overflow past their own (text past its padding).
			var right, bottom float32
			for _, c := range b.ln.Children {
				right = max(right, c.Layout.X+c.Layout.W+c.Style.Margin.Right)
				bottom = max(bottom, c.Layout.Y+c.Layout.H+c.Style.Margin.Bottom)
			}
			pad := b.ln.Style.Padding
			st.maxX = max(0, right+pad.Right-(l.W-l.ScrollbarW))
			st.maxY = max(0, bottom+pad.Bottom-(l.H-l.ScrollbarH))
			if b.n.Props.Follow && (st.atEnd || !st.seen) {
				st.y = st.maxY
			}
			st.x, st.y = min(max(st.x, 0), st.maxX), min(max(st.y, 0), st.maxY)
			st.atEnd, st.seen = st.y >= st.maxY-0.5, true
			b.inner = intersect(b.clip, st.view)
		case b.n.Type == "card":
			b.inner = intersect(b.clip, b.rect)
		case b.input != nil:
			t.keepCursorShown(b)
		}
	}
}

func intersect(a, b paint.Rect) paint.Rect {
	r := paint.Rect{X0: max(a.X0, b.X0), Y0: max(a.Y0, b.Y0), X1: min(a.X1, b.X1), Y1: min(a.Y1, b.Y1)}
	if r.X1 < r.X0 || r.Y1 < r.Y0 {
		return paint.Rect{}
	}
	return r
}

// visible is the part of b's box (with room for a focus ring) that shows.
func (b *box) visible() image.Rectangle {
	return intersect(b.rect.Inset(-focusRing), b.clip).Bounds()
}

// diff gives the rectangles of boxes that came, went, or changed since
// old.
func (t *Tree) diff(old map[string]*box) []image.Rectangle {
	var rs []image.Rectangle
	add := func(b *box) {
		if r := b.visible(); !r.Empty() {
			rs = append(rs, r)
		}
	}
	for k, b := range t.byKey {
		o := old[k]
		if o == nil || o.sig != b.sig {
			add(b)
			if o != nil {
				add(o)
			}
		}
	}
	for k, o := range old {
		if t.byKey[k] == nil {
			add(o)
		}
	}
	return rs
}

// signature sums up everything that decides how b looks.
func (t *Tree) signature(b *box) uint64 {
	h := fnv.New64a()
	p := b.n.Props
	none := color.RGBA{1, 2, 3, 4} // stands for unset
	f := float32(-1)
	fmt.Fprint(h, b.n.Type, "\x00", b.n.Text, "\x00", b.rect,
		or(p.BG, none), or(p.Border, none), or(p.Color, none), or(p.BorderWidth, f), or(p.Radius, f),
		p.Size, p.Style, p.NoWrap, p.TextAlign, p.Primary, p.Kind, p.Dot, b.clickable, b.key == t.hover, b.key == t.press, b.key == t.focus, b.clip)
	if b.scroll != nil {
		fmt.Fprint(h, *b.scroll, t.drag != nil && t.drag.key == b.key)
	}
	if b.owner != nil {
		fmt.Fprint(h, b.selected(), t.focus == b.owner.key)
	}
	if b.n.Type == "tablerow" {
		fmt.Fprint(h, b.n.Cells, p.Aligns, b.columns())
	}
	switch b.n.Type {
	case "checkbox", "switch", "tab", "option":
		fmt.Fprint(h, p.Checked)
	case "treerow":
		if r, st, ok := b.row(); ok {
			it := r.item
			fmt.Fprint(h, it.ID, it.Text, it.Detail, it.Icon, or(it.Color, color.RGBA{}), it.branch(), r.depth, st.open[it.ID])
		}
	case "text":
		fmt.Fprint(h, runsText(b.n.Runs), t.hoverRich == b.key && t.hoverLink != nil, p.Color)
	case "codelines":
		lo, hi := b.code.selection()
		fmt.Fprint(h, b.code.sum, lo, hi, t.focus == b.parent.key)
	case "progress", "gauge":
		fmt.Fprint(h, p.Progress, b.n.Items)
	case "graph":
		fmt.Fprint(h, t.graphSig(b))
	case "heatmap", "treemap", "timeline":
		fmt.Fprintf(h, "%v", vizSig(b.n.Viz))
		if t.chartKey == b.key {
			fmt.Fprint(h, t.chartPoint)
		}
	case "chart", "donut":
		fmt.Fprintf(h, "%v", b.n.Chart)
		if t.chartKey == b.key {
			fmt.Fprint(h, t.chartPoint)
		}
	case "sparkline":
		fmt.Fprint(h, b.n.Values, p.Range)
	case "canvas":
		fmt.Fprint(h, canvasSum(b))
	case "select":
		fmt.Fprint(h, b.n.Items, or(p.Selected, -1), p.Placeholder, t.open == b.key)
	case "menubutton":
		fmt.Fprint(h, t.menu != nil && t.menu.owner == b.key)
	case "menuitem":
		it := b.menu.item
		open := t.menu != nil && b.menu.level < len(t.menu.path) && t.menu.path[b.menu.level] == b.menu.index
		fmt.Fprint(h, it.Key, it.Checked, it.Disabled, len(it.Items), open)
	}
	if c := b.log; c != nil {
		l := b.n.Log
		fmt.Fprint(h, c.version, c.filter, len(c.shown), l.Highlight, l.Numbers, l.Marks)
		lo, hi, ok := c.selection()
		fmt.Fprint(h, lo, hi, ok, t.focus == b.parent.key)
	}
	if b.picture != nil {
		fmt.Fprint(h, p.Src, p.Fit, b.picture.mod)
	}
	if in := b.input; in != nil {
		fmt.Fprint(h, string(in.text), in.cursor, in.anchor, in.scrollX, in.scrollY, p.Placeholder, p.Invalid, p.Lines)
	}
	if b.n.Num != nil {
		fmt.Fprint(h, *b.n.Num, t.slideKey == b.key, p.Unit, p.HideValue)
	}
	if p.Value != nil {
		fmt.Fprint(h, *p.Value, t.open == b.key)
	}
	return h.Sum64()
}

func (t *Tree) build(n *Node, parent *box, path string) *layout.Node {
	key := path
	if n.ID != "" {
		key = "#" + n.ID
	}
	if n.Type == "select" || n.Type == "date" {
		k := key
		if t.byKey[k] != nil {
			k += "@" + path
		}
		n.OnClick = t.selectClick(k)
	}
	if n.Type == "menubutton" {
		k := key
		if t.byKey[k] != nil {
			k += "@" + path
		}
		n.OnClick = t.menuClick(k)
	}
	b := &box{n: n, key: key, parent: parent, clickable: n.OnClick != nil, menu: n.menuInfo}
	b.focusable = b.clickable
	if parent != nil && parent.n.Type == "table" && parent.header == nil {
		parent.header = b // its first child: the columns
	}
	if t.byKey[key] != nil {
		key += "@" + path // a repeated id: known by its place too
		b.key = key
	}
	t.byKey[key] = b
	t.boxes = append(t.boxes, b)

	s := layout.NewStyle()
	ln := &layout.Node{}
	b.ln = ln
	children := n.Children
	size := t.FontSize()
	if n.Props.Size > 0 {
		size = n.Props.Size
	}
	switch n.Type {
	case "row":
		s.Direction = layout.Row
	case "grid":
		s.Display = layout.Grid
		s.AlignContent = layout.ContentStart
	case "card":
		s.Direction = layout.Column
		s.Padding = layout.Edges{Left: 16, Right: 16, Top: 14, Bottom: 16}
		s.Gap = [2]float32{8, 8}
		if n.Text != "" {
			title := &Node{Type: "label", Text: n.Text, Props: Props{Style: "bold", Size: n.Props.Size * 1.15}}
			if title.Props.Size == 0 {
				title.Props.Size = size * 1.15
			}
			children = append([]*Node{title}, children...)
		}
	case "label":
		b.face = t.face(n, size)
		ln.Measure = measureText(b.face, n.Text, n.Props.NoWrap)
	case "button":
		b.face = t.face(n, size)
		ln.Measure = measureText(b.face, n.Text, true)
		s.Padding = layout.Edges{Left: size, Right: size, Top: size * 0.45, Bottom: size * 0.45}
		s.AlignSelf = layout.AlignStart
	case "spacer":
		s.Grow = 1
	case "input", "textarea":
		st := t.inputs[key]
		if st == nil {
			st = &inputState{goalX: -1}
			t.inputs[key] = st
		}
		st.multi = n.Type == "textarea"
		if v := n.Props.Value; v != nil && (st.value == nil || *st.value != *v) && *v != string(st.text) {
			// The app changed it (not just echoed an edit back).
			st.text, st.cursor = []rune(*v), len([]rune(*v))
			st.anchor = st.cursor
		}
		st.value = n.Props.Value
		st.cursor = min(st.cursor, len(st.text))
		b.input, b.focusable = st, true
		b.face = t.face(n, size)
		face := b.face
		ln.Measure = func(known [2]float32, _ [2]layout.AvailableSpace) [2]float32 {
			w, h := known[0], known[1]
			if w != w {
				w = 14 * face.Size()
			}
			if h != h {
				h = face.LineHeight
				if st.multi {
					h *= float32(max(n.Props.Lines, 1))
				}
			}
			return [2]float32{w, h}
		}
		s.Padding = layout.Edges{Left: size * 0.6, Right: size * 0.6, Top: size * 0.4, Bottom: size * 0.4}
		if parent != nil && parent.ln.Style.Display == layout.Flex && parent.ln.Style.Direction == layout.Row {
			s.Grow = 1
		}
		if st.multi && n.Props.Lines == 0 {
			n.Props.Lines = 5
		}
	case "list":
		t.listBox(b, n, &s)
	case "tree":
		children = t.treeBox(b, n, &s)
	case "chart":
		t.chartBox(b, n, &s, size)
	case "text":
		t.richBox(b, n)
	case "heatmap", "treemap", "timeline":
		t.vizBox(b, n, &s, size)
	case "graph":
		t.graphBox(b, n, &s, size)
	case "split":
		children = t.buildSplit(b, n, &s, children)
	case "dialog":
		children = t.dialogBox(b, n, &s, size)
	case "markdown":
		s.Direction = layout.Column
		s.Gap = [2]float32{size * 0.75, size * 0.75}
		children = t.markdownNodes(n, size)
	case "codelines":
		t.codeBox(b, n, &s, size)
		parent.codeLines = b
	case "gauge", "donut":
		b.face = t.face(&Node{}, size*0.85)
		s.Size[1] = layout.Length(160)
		s.MinSize[0] = layout.Length(60)
	case "treerow":
		t.treeRowBox(b, n, size)
	case "image":
		b.picture = t.picture(n.Props.Src)
		ln.Measure = measureImage(b.picture)
	case "canvas":
		ln.Measure = measureCanvas
	case "table":
		s.Direction = layout.Column
		s.Grow = 1
		children = tableNodes(n, t.face(&Node{}, size), t.resp[b.key].cols64)
	case "loglines":
		t.logLines(b, n, &s, size)
		parent.logLines = b
	case "tablerow":
		// One box of one line, its cells drawn in the header's columns
		// (list.go): a table's rows lay out as fast as plain boxes.
		b.face = t.face(n, size)
		if parent != nil && parent.parent != nil {
			b.header = parent.parent.header
		}
		h := b.face.LineHeight
		ln.Measure = func(known [2]float32, _ [2]layout.AvailableSpace) [2]float32 {
			w := known[0]
			if w != w {
				w = 0
			}
			return [2]float32{w, h}
		}
	case "log", "code":
		if n.Type == "log" {
			children = []*Node{{Type: "loglines", Log: n.Log, Props: Props{Size: n.Props.Size}}}
			b.focusable = true
		} else {
			children = []*Node{{Type: "codelines", Code: n.Code, Props: Props{Size: n.Props.Size}}}
			n.Props.Direction = "both"
			b.focusable = true
			s.Padding = layout.Edges{Left: 1, Right: 1, Top: 1, Bottom: 1} // inside its border
		}
		fallthrough
	case "scroll":
		b.scroll = t.scrollFor(key)
		s.Direction = layout.Column
		switch n.Props.Direction {
		case "horizontal":
			s.Direction = layout.Row
			s.Overflow = [2]layout.Overflow{layout.Scroll, layout.Hidden}
		case "both":
			s.Overflow = [2]layout.Overflow{layout.Scroll, layout.Scroll}
		default:
			s.Overflow = [2]layout.Overflow{layout.Hidden, layout.Scroll}
		}
		s.ScrolledMinContent = true
		s.ScrollbarWidth = scrollbarW
		s.Grow = 1
	default: // column, box, and the widgets
		s.Direction = layout.Column
		if c, ok := t.buildForm(b, n, &s, size); ok {
			children = c
		} else if c, ok := t.buildStatus(b, n, &s, size); ok {
			children = c
		} else if c, ok := t.buildWidget(b, n, &s, size); ok && c != nil {
			children = c
		} else {
			t.buildMenuNode(b, n, &s, size)
		}
	}
	applyProps(&s, n.Props)
	t.applyResponsive(b, &s)
	ln.Style = s
	first := len(t.boxes)
	for i, c := range children {
		if c.Type == "dialog" && !t.inLayer { // shown over everything, later
			t.found = append(t.found, c)
			continue
		}
		ln.Children = append(ln.Children, t.build(c, b, path+"/"+strconv.Itoa(i)))
	}
	if b.list != nil {
		t.markItems(b, first)
	}
	return ln
}

func (t *Tree) face(n *Node, size float32) *text.Face {
	if n.Props.Style == "bold" || n.Type == "button" {
		return t.Bold.Face(size)
	}
	if n.Props.Style == "mono" || n.Type == "loglines" {
		return t.Mono.Face(size)
	}
	return t.Regular.Face(size)
}

var aligns = map[string]layout.Align{
	"start": layout.AlignStart, "center": layout.AlignCenter, "end": layout.AlignEnd, "stretch": layout.AlignStretch,
}

var justifies = map[string]layout.Content{
	"start": layout.ContentStart, "center": layout.ContentCenter, "end": layout.ContentEnd,
	"space_between": layout.ContentSpaceBetween, "space_around": layout.ContentSpaceAround,
	"space_evenly": layout.ContentSpaceEvenly,
}

func applyProps(s *layout.Style, p Props) {
	if p.Wrap {
		s.Wrap = true
	}
	dims := []struct {
		d   layout.Dimension
		dst *layout.Dimension
	}{
		{p.Width, &s.Size[0]}, {p.Height, &s.Size[1]}, {p.MinWidth, &s.MinSize[0]}, {p.MinHeight, &s.MinSize[1]},
		{p.MaxWidth, &s.MaxSize[0]}, {p.MaxHeight, &s.MaxSize[1]}, {p.Basis, &s.Basis},
	}
	for _, d := range dims {
		if d.d.Kind != layout.DimAuto {
			*d.dst = d.d
		}
	}
	if p.Grow != nil {
		s.Grow = *p.Grow
	}
	if p.Shrink != nil {
		s.Shrink = *p.Shrink
	}
	if p.Padding != nil {
		s.Padding = *p.Padding
	}
	if p.Margin != nil {
		s.Margin = *p.Margin
	}
	if p.Gap != nil {
		s.Gap = *p.Gap
	}
	if a, ok := aligns[p.Align]; ok {
		s.AlignItems = a
	}
	if a, ok := aligns[p.AlignSelf]; ok {
		s.AlignSelf = a
	}
	if j, ok := justifies[p.Justify]; ok {
		s.JustifyContent = j
	}
	if p.Columns != nil {
		s.Columns = p.Columns
	}
	if p.Rows != nil {
		s.Rows = p.Rows
	}
	s.Column = layout.Placement{Start: p.Column, Span: p.ColumnSpan}
	s.Row = layout.Placement{Start: p.Row, Span: p.RowSpan}
}

// measureText sizes text for layout: wrapped to the width there is, or
// on one line.
func measureText(f *text.Face, s string, nowrap bool) layout.MeasureFunc {
	return func(known [2]float32, avail [2]layout.AvailableSpace) [2]float32 {
		w := known[0]
		if w != w { // NaN: not decided
			switch {
			case nowrap:
				w, _ = f.Measure(s, 0)
			case avail[0].IsDefinite():
				w, _ = f.Measure(s, avail[0].Value())
			case avail[0].IsMinContent():
				w, _ = f.Measure(s, 1)
			default:
				w, _ = f.Measure(s, 0)
			}
			w = float32(math.Ceil(float64(w))) + 1 // rounding mustn't make it wrap
		}
		wrap := w
		if nowrap {
			wrap = 0
		}
		_, h := f.Measure(s, wrap)
		if known[1] == known[1] {
			h = known[1]
		}
		return [2]float32{w, h}
	}
}

// Paint draws what of the tree falls in dst.
func (t *Tree) Paint(dst *image.RGBA) {
	paint.Fill(dst, dst.Bounds(), t.Theme.BG)
	area := dst.Bounds()
	var focused *box
	var scrolls []*box
	for _, b := range t.boxes {
		vis := b.visible().Intersect(area)
		if vis.Empty() {
			continue
		}
		t.paintBox(dst.SubImage(intersect(b.rect, b.clip).Bounds().Intersect(area)).(*image.RGBA), b)
		if b.key == t.focus {
			focused = b
		}
		if b.scroll != nil {
			scrolls = append(scrolls, b)
		}
	}
	for _, b := range scrolls {
		t.paintScrollbar(dst.SubImage(intersect(b.rect, b.clip).Bounds().Intersect(area)).(*image.RGBA), b)
	}
	if focused != nil {
		r := float32(8)
		if focused.n.Props.Radius != nil {
			r = *focused.n.Props.Radius
		}
		ring := dst.SubImage(focused.visible().Intersect(area)).(*image.RGBA)
		paint.Box{Radius: r + 3, Border: t.Theme.Focus, BorderW: 2}.Draw(ring, focused.rect.Inset(-focusRing))
	}
	t.paintDnd(dst)
}

// bar is one scroll bar: its track and thumb, and how far one pixel of
// thumb travel scrolls.
type bar struct {
	track, thumb paint.Rect
	perPx        float32
}

// bars gives a scroll container's bars, where it has more than shows.
func bars(b *box) (v, h *bar) {
	st := b.scroll
	if st.maxY > 0 {
		view := st.view.Y1 - st.view.Y0
		thumb := max(view*view/(view+st.maxY), 24)
		y := st.view.Y0 + (view-thumb)*st.y/st.maxY
		x := b.rect.X1 - scrollbarW
		v = &bar{track: paint.Rect{X0: x, Y0: st.view.Y0, X1: b.rect.X1, Y1: st.view.Y1},
			thumb: paint.Rect{X0: x, Y0: y, X1: b.rect.X1, Y1: y + thumb}, perPx: st.maxY / max(view-thumb, 1)}
	}
	if st.maxX > 0 {
		view := st.view.X1 - st.view.X0
		thumb := max(view*view/(view+st.maxX), 24)
		x := st.view.X0 + (view-thumb)*st.x/st.maxX
		y := b.rect.Y1 - scrollbarW
		h = &bar{track: paint.Rect{X0: st.view.X0, Y0: y, X1: st.view.X1, Y1: b.rect.Y1},
			thumb: paint.Rect{X0: x, Y0: y, X1: x + thumb, Y1: b.rect.Y1}, perPx: st.maxX / max(view-thumb, 1)}
	}
	return v, h
}

// paintScrollbar draws a scroll container's bars; a dragged thumb is
// brighter.
func (t *Tree) paintScrollbar(dst *image.RGBA, b *box) {
	v, h := bars(b)
	thumb := t.Theme.Dim
	if t.drag != nil && t.drag.key == b.key {
		thumb = mix(t.Theme.Dim, t.Theme.FG, 0.6)
	}
	if v != nil {
		paint.Box{Radius: 3, Fill: t.Theme.Line}.Draw(dst, paint.Rect{X0: v.track.X0 + 2, Y0: v.track.Y0 + 2, X1: v.track.X0 + 8, Y1: v.track.Y1 - 2})
		paint.Box{Radius: 3, Fill: thumb}.Draw(dst, paint.Rect{X0: v.thumb.X0 + 2, Y0: v.thumb.Y0 + 2, X1: v.thumb.X0 + 8, Y1: v.thumb.Y1 - 2})
	}
	if h != nil {
		paint.Box{Radius: 3, Fill: t.Theme.Line}.Draw(dst, paint.Rect{X0: h.track.X0 + 2, Y0: h.track.Y0 + 2, X1: h.track.X1 - 2, Y1: h.track.Y0 + 8})
		paint.Box{Radius: 3, Fill: thumb}.Draw(dst, paint.Rect{X0: h.thumb.X0 + 2, Y0: h.thumb.Y0 + 2, X1: h.thumb.X1 - 2, Y1: h.thumb.Y0 + 8})
	}
}

// drag is a scroll bar thumb being dragged.
type drag struct {
	key      string
	vertical bool
	from     float32 // the pointer's position along the bar at the press
	start    float32 // the scroll offset then
	perPx    float32
}

// barAt starts a drag if p is on a scroll bar: on the thumb it follows
// the pointer from there; elsewhere on the track it first centres the
// thumb under the pointer.
func (t *Tree) barAt(p image.Point) (*drag, []image.Rectangle) {
	pt := paint.Rect{X0: float32(p.X), Y0: float32(p.Y)}
	for i := len(t.boxes) - 1; i >= 0; i-- {
		b := t.boxes[i]
		if b.scroll == nil || !intersect(b.rect, b.clip).Contains(p) {
			continue
		}
		v, h := bars(b)
		for _, br := range []*bar{v, h} {
			if br == nil || !br.track.Contains(p) {
				continue
			}
			vertical := br == v
			along, mid, cur := pt.X0, (br.thumb.X0+br.thumb.X1)/2, &b.scroll.x
			if vertical {
				along, mid, cur = pt.Y0, (br.thumb.Y0+br.thumb.Y1)/2, &b.scroll.y
			}
			var dirty []image.Rectangle
			if !br.thumb.Contains(p) {
				d := (along - mid) * br.perPx
				if vertical {
					dirty = t.scrollBy(b, 0, d)
				} else {
					dirty = t.scrollBy(b, d, 0)
				}
			}
			return &drag{key: b.key, vertical: vertical, from: along, start: *cur, perPx: br.perPx}, dirty
		}
		return nil, nil
	}
	return nil, nil
}

// dragTo moves a dragged thumb to follow the pointer.
func (t *Tree) dragTo(p image.Point) []image.Rectangle {
	d := t.drag
	b := t.byKey[d.key]
	if b == nil || b.scroll == nil {
		t.drag = nil
		return nil
	}
	if d.vertical {
		return t.scrollBy(b, 0, d.start+(float32(p.Y)-d.from)*d.perPx-b.scroll.y)
	}
	return t.scrollBy(b, d.start+(float32(p.X)-d.from)*d.perPx-b.scroll.x, 0)
}

func or[T any](p *T, def T) T {
	if p != nil {
		return *p
	}
	return def
}

func (t *Tree) paintBox(dst *image.RGBA, b *box) {
	if b.owner != nil {
		t.paintItem(dst, b)
	}
	n, p, th := b.n, b.n.Props, t.Theme
	pad := b.ln.Style.Padding
	in := paint.Rect{X0: b.rect.X0 + pad.Left, Y0: b.rect.Y0 + pad.Top, X1: b.rect.X1 - pad.Right, Y1: b.rect.Y1 - pad.Bottom}
	hover, press := b.key == t.hover, b.key == t.press
	switch n.Type {
	case "card":
		fill := or(p.BG, th.Panel)
		if b.clickable && hover {
			fill = th.ButtonHover
		}
		paint.Box{Radius: or(p.Radius, 12), Fill: fill, Border: or(p.Border, th.Line), BorderW: or(p.BorderWidth, 1)}.Draw(dst, b.rect)
	case "button":
		fill, fg := or(p.BG, th.Button), or(p.Color, th.FG)
		if p.Primary {
			fill, fg = or(p.BG, th.Accent), or(p.Color, th.BG)
		}
		switch {
		case press:
			fill = mix(fill, color.RGBA{A: 255}, 0.2)
		case hover:
			fill = mix(fill, color.RGBA{255, 255, 255, 255}, 0.1)
		}
		paint.Box{Radius: or(p.Radius, 8), Fill: fill, Border: or(p.Border, th.Line), BorderW: or(p.BorderWidth, 1)}.Draw(dst, b.rect)
		tw := b.face.Advance(n.Text)
		mid := (in.Y0 + in.Y1) / 2
		b.face.Draw(dst, (in.X0+in.X1-tw)/2, mid+(b.face.Ascent-b.face.Descent)/2, n.Text, fg)
	case "label":
		fg := th.FG
		switch p.Style {
		case "dim":
			fg = th.Dim
		case "accent":
			fg = th.Accent
		case "warning":
			fg = th.Warning
		}
		fg = or(p.Color, fg)
		if b.clickable && hover {
			fg = th.Accent
		}
		t.paintPlain(dst, b)
		if p.NoWrap {
			s := fitText(b.face, n.Text, in.X1-in.X0)
			x := in.X0
			switch p.TextAlign {
			case "end":
				x = in.X1 - b.face.Advance(s)
			case "center":
				x = (in.X0 + in.X1 - b.face.Advance(s)) / 2
			}
			b.face.Draw(clipTo(dst, b.rect), x, in.Y0+b.face.Ascent, s, fg)
		} else {
			b.face.DrawBox(dst, in.X0, in.Y0, in.X1, b.rect.Y1, n.Text, fg)
		}
	case "image":
		t.paintImage(dst, b)
	case "canvas":
		t.paintCanvas(dst, b)
	case "tablerow":
		t.paintRow(dst, b, in)
	case "loglines":
		t.paintLog(dst, b)
	case "treerow":
		t.paintTreeRow(dst, b, in)
	case "chart":
		t.paintChart(dst, b)
	case "text":
		t.paintRich(dst, b, in)
	case "heatmap", "treemap", "timeline":
		t.paintViz(dst, b)
	case "graph":
		t.paintGraph(dst, b)
	case "codelines":
		t.paintCode(dst, b)
	case "gauge":
		t.paintGauge(dst, b, in)
	case "donut":
		t.paintDonut(dst, b, in)
	case "textarea":
		t.paintArea(dst, b, in)
	case "input":
		st := b.input
		focused := b.key == t.focus
		border := or(p.Border, th.Line)
		bad := p.Invalid
		if b.parent != nil && b.parent.n.Type == "number" && b.parent.n.Num != nil {
			if _, ok := b.parent.n.Num.valid(string(st.text)); !ok {
				bad = true
			}
		}
		if bad {
			border = t.ANSI(1)
		} else if focused {
			border = th.Accent
		}
		paint.Box{Radius: or(p.Radius, 6), Fill: or(p.BG, th.BG), Border: border, BorderW: or(p.BorderWidth, 1)}.Draw(dst, b.rect)
		area := clipTo(dst, in)
		base := in.Y0 + b.face.Ascent
		if lo, hi := st.selection(); lo != hi {
			x0 := in.X0 - st.scrollX + b.face.Advance(string(st.text[:lo]))
			x1 := in.X0 - st.scrollX + b.face.Advance(string(st.text[:hi]))
			sel := mix(th.BG, th.Accent, 0.4)
			if !focused {
				sel = mix(th.BG, th.Dim, 0.35)
			}
			paint.Fill(area, paint.Rect{X0: x0, Y0: in.Y0, X1: x1, Y1: in.Y1}.Bounds(), sel)
		}
		if len(st.text) == 0 && p.Placeholder != "" {
			b.face.Draw(area, in.X0, base, p.Placeholder, th.Dim)
		} else {
			b.face.Draw(area, in.X0-st.scrollX, base, string(st.text), or(p.Color, th.FG))
		}
		if focused {
			x := in.X0 - st.scrollX + b.face.Advance(string(st.text[:st.cursor]))
			paint.Fill(area, paint.Rect{X0: x, Y0: in.Y0, X1: x + 2, Y1: in.Y1}.Bounds(), th.Accent)
		}
	default:
		if !t.paintForm(dst, b, in) && !t.paintLayers(dst, b) && !t.paintStatus(dst, b, in) && !t.paintWidget(dst, b, in) && !t.paintMenu(dst, b, in) {
			t.paintPlain(dst, b)
		}
	}
}

// inputInner is the part of an input that shows text.
func inputInner(b *box) paint.Rect {
	pad := b.ln.Style.Padding
	return paint.Rect{X0: b.rect.X0 + pad.Left, Y0: b.rect.Y0 + pad.Top, X1: b.rect.X1 - pad.Right, Y1: b.rect.Y1 - pad.Bottom}
}

// keepCursorShown scrolls an input's text sideways until its cursor shows.
func (t *Tree) keepCursorShown(b *box) {
	st := b.input
	if st.multi {
		t.keepAreaCursorShown(b)
		return
	}
	in := inputInner(b)
	w := in.X1 - in.X0 - 2
	cx := b.face.Advance(string(st.text[:st.cursor]))
	switch {
	case cx-st.scrollX > w:
		st.scrollX = cx - w
	case cx < st.scrollX:
		st.scrollX = cx
	}
	st.scrollX = max(0, min(st.scrollX, b.face.Advance(string(st.text))-w))
}

// selection is the selected part of an input's text, [lo, hi).
func (st *inputState) selection() (lo, hi int) {
	return min(st.cursor, st.anchor), max(st.cursor, st.anchor)
}

// edit changes the focused input's text; it gives what to paint again,
// and on_change, if the text changed. Shift with a movement key selects;
// typing, Backspace and Delete replace the selection.
func (t *Tree) edit(b *box, k input.Key) (dirty []image.Rectangle, call func(), handled bool) {
	st := b.input
	text, cur, anchor := st.text, st.cursor, st.anchor
	lo, hi := st.selection()
	ctrl, alt, shift := k.Mods&input.Ctrl != 0, k.Mods&input.Alt != 0, k.Mods&input.Shift != 0
	word := func(dir int) int { // the cursor's place after a word move
		i := cur
		if dir < 0 {
			for i > 0 && isSpace(text[i-1]) {
				i--
			}
			for i > 0 && !isSpace(text[i-1]) {
				i--
			}
			return i
		}
		for i < len(text) && isSpace(text[i]) {
			i++
		}
		for i < len(text) && !isSpace(text[i]) {
			i++
		}
		return i
	}
	cut := func(from, to int) {
		text = append(append([]rune{}, text[:from]...), text[to:]...)
		cur = from
	}
	move := -1 // where a movement key takes the cursor
	if k.Code != input.KeyUp && k.Code != input.KeyDown && k.Code != input.KeyPageUp && k.Code != input.KeyPageDown {
		st.goalX = -1
	}
	switch {
	case st.multi && k.Code == input.KeyEnter && !ctrl && !alt:
		cut(lo, hi)
		text = append(append(append([]rune{}, text[:cur]...), '\n'), text[cur:]...)
		cur++
	case st.multi && !ctrl && (k.Code == input.KeyUp || k.Code == input.KeyDown || k.Code == input.KeyHome ||
		k.Code == input.KeyEnd || k.Code == input.KeyPageUp || k.Code == input.KeyPageDown):
		move = t.areaMove(b, k)
	case k.Code == input.KeyChar && !ctrl && !alt:
		cut(lo, hi)
		text = append(append(append([]rune{}, text[:cur]...), k.Rune), text[cur:]...)
		cur++
	case k.Code == input.KeyChar && ctrl && k.Rune == 'a', k.Code == input.KeyHome:
		move = 0
	case k.Code == input.KeyChar && ctrl && k.Rune == 'e', k.Code == input.KeyEnd:
		move = len(text)
	case k.Code == input.KeyChar && ctrl && k.Rune == 'u':
		cut(0, cur)
	case k.Code == input.KeyChar && ctrl && k.Rune == 'k':
		text = text[:cur:cur]
	case k.Code == input.KeyChar && ctrl && k.Rune == 'w', k.Code == input.KeyBackspace && (ctrl || alt):
		cut(word(-1), cur)
	case (k.Code == input.KeyBackspace || k.Code == input.KeyDelete) && lo != hi:
		cut(lo, hi)
	case k.Code == input.KeyBackspace:
		if cur > 0 {
			cut(cur-1, cur)
		}
	case k.Code == input.KeyDelete:
		if cur < len(text) {
			cut(cur, cur+1)
		}
	case k.Code == input.KeyLeft && (ctrl || alt):
		move = word(-1)
	case k.Code == input.KeyRight && (ctrl || alt):
		move = word(1)
	case k.Code == input.KeyLeft:
		move = max(cur-1, 0)
		if lo != hi && !shift {
			move = lo
		}
	case k.Code == input.KeyRight:
		move = min(cur+1, len(text))
		if lo != hi && !shift {
			move = hi
		}
	case k.Code == input.KeyEnter:
		if f := b.n.OnSubmit; f != nil {
			v := string(text)
			return nil, func() { f(v) }, true
		}
		return nil, nil, true
	default:
		return nil, nil, false
	}
	if move >= 0 {
		cur = move
		if !shift {
			anchor = cur
		}
		return t.setText(b, text, cur, anchor), nil, true
	}
	return t.setText(b, text, cur, cur), t.changed(b, text), true
}

func (t *Tree) setText(b *box, text []rune, cur, anchor int) []image.Rectangle {
	st := b.input
	st.text, st.cursor, st.anchor = text, cur, anchor
	t.keepCursorShown(b)
	return t.restate(b.key)
}

// Selection is the text selected in the focused input, if any.
func (t *Tree) Selection() string {
	b := t.byKey[t.focus]
	if b != nil && b.codeLines != nil {
		return t.codeText(b)
	}
	if b != nil && b.logLines != nil {
		return t.logText(b)
	}
	if b == nil || b.input == nil {
		return ""
	}
	lo, hi := b.input.selection()
	return string(b.input.text[lo:hi])
}

// Cut removes the focused input's selection, giving it and on_change.
func (t *Tree) Cut() (sel string, dirty []image.Rectangle, call func()) {
	b := t.byKey[t.focus]
	if b == nil || b.input == nil {
		return "", nil, nil
	}
	st := b.input
	lo, hi := st.selection()
	if lo == hi {
		return "", nil, nil
	}
	sel = string(st.text[lo:hi])
	text := append(append([]rune{}, st.text[:lo]...), st.text[hi:]...)
	return sel, t.setText(b, text, lo, lo), t.changed(b, text)
}

// changed is on_change for text, if it differs from what the app has.
func (t *Tree) changed(b *box, text []rune) func() {
	f := b.n.OnChange
	v := string(text)
	if f == nil || b.input.value != nil && *b.input.value == v {
		return nil
	}
	return func() { f(v) }
}

// Paste puts text into the focused input (newlines become spaces, but
// in a textarea).
func (t *Tree) Paste(s string) (dirty []image.Rectangle, call func()) {
	b := t.byKey[t.focus]
	if b == nil || b.input == nil {
		return nil, nil
	}
	ins := []rune(strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ", "\t", " ").Replace(s))
	st := b.input
	if st.multi {
		ins = []rune(strings.NewReplacer("\r\n", "\n", "\r", "\n", "\t", "    ").Replace(s))
	}
	lo, hi := st.selection()
	text := append(append(append([]rune{}, st.text[:lo]...), ins...), st.text[hi:]...)
	return t.setText(b, text, lo+len(ins), lo+len(ins)), t.changed(b, text)
}

// placeCursor puts an input's cursor at the character boundary nearest
// x; with extend, the selection's anchor stays where it was.
func (t *Tree) placeCursor(b *box, x float32, extend bool) {
	st := b.input
	rel := x - inputInner(b).X0 + st.scrollX
	best, bestD := 0, float32(math.MaxFloat32)
	for i := 0; i <= len(st.text); i++ {
		d := b.face.Advance(string(st.text[:i])) - rel
		if d < 0 {
			d = -d
		}
		if d < bestD {
			best, bestD = i, d
		}
	}
	st.cursor = best
	if !extend {
		st.anchor = best
	}
	t.keepCursorShown(b)
}

// fitText is s, or as much of it as fits in w with "…" after.
func fitText(f *text.Face, s string, w float32) string {
	if f.Advance(s) <= w+1 { // a label sized to its text, give or take rounding
		return s
	}
	if w <= 0 {
		return ""
	}
	r := []rune(s)
	lo, hi := 0, len(r) // the most runes that fit with the ellipsis: lo
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if f.Advance(string(r[:mid])+"…") <= w {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	if lo == 0 {
		return ""
	}
	return strings.TrimRight(string(r[:lo]), " ") + "…"
}

// paintPlain draws a container's background and border, if it has any.
func (t *Tree) paintPlain(dst *image.RGBA, b *box) {
	p := b.n.Props
	if p.BG == nil && p.Border == nil {
		return
	}
	bw := or(p.BorderWidth, 0)
	if p.Border != nil && p.BorderWidth == nil {
		bw = 1
	}
	paint.Box{Radius: or(p.Radius, 0), Fill: or(p.BG, color.RGBA{}), Border: or(p.Border, color.RGBA{}), BorderW: bw}.Draw(dst, b.rect)
}

func clipTo(dst *image.RGBA, r paint.Rect) *image.RGBA {
	return dst.SubImage(r.Bounds().Intersect(dst.Bounds())).(*image.RGBA)
}

func mix(a, b color.RGBA, t float32) color.RGBA {
	l := func(x, y uint8) uint8 { return uint8(float32(x) + (float32(y)-float32(x))*t + 0.5) }
	return color.RGBA{l(a.R, b.R), l(a.G, b.G), l(a.B, b.B), a.A}
}

// restate gives the rectangles of the boxes with keys ks, after a change
// of hover, press or focus, and updates their signatures.
func (t *Tree) restate(ks ...string) []image.Rectangle {
	var rs []image.Rectangle
	for _, k := range ks {
		if b := t.byKey[k]; b != nil {
			if b.list != nil && b.list.sel >= 0 && b.list.sel < len(b.items) {
				// Its selection's colour follows its focus.
				rs = append(rs, t.restate(b.items[b.list.sel].key)...)
			}
			b.sig = t.signature(b)
			if r := b.visible(); !r.Empty() {
				rs = append(rs, r)
			}
		}
	}
	return rs
}

// hit is the topmost clickable box at p.
func (t *Tree) hit(p image.Point) *box {
	stop := t.layerFrom()
	if t.inPopup(p) {
		stop = t.popupFrom
	}
	if t.inMenu(p) {
		stop = t.menu.roots[0]
	}
	for i := len(t.boxes) - 1; i >= stop; i-- {
		b := t.boxes[i]
		if b.focusable && b.rect.Contains(p) && b.clip.Contains(p) {
			return b
		}
		if b.n.Type == "dialog" && b.rect.Contains(p) { // not through to the scrim
			return nil
		}
	}
	return nil
}

// scrollAt is the innermost scroll container at p that can move by dx,
// dy.
func (t *Tree) scrollAt(p image.Point, dx, dy float32) *box {
	for i := len(t.boxes) - 1; i >= t.layerFrom(); i-- {
		b := t.boxes[i]
		if b.scroll == nil || !intersect(b.scroll.view, b.clip).Contains(p) {
			continue
		}
		st := b.scroll
		if dy < 0 && st.y > 0 || dy > 0 && st.y < st.maxY || dx < 0 && st.x > 0 || dx > 0 && st.x < st.maxX {
			return b
		}
	}
	return nil
}

// scrollBy moves b's content and gives what to paint again.
func (t *Tree) scrollBy(b *box, dx, dy float32) []image.Rectangle {
	if b == nil {
		return nil
	}
	st := b.scroll
	st.x = min(max(st.x+dx, 0), st.maxX)
	st.y = min(max(st.y+dy, 0), st.maxY)
	st.atEnd = st.y >= st.maxY-0.5
	return t.reposition()
}

// reposition places the boxes again after a scroll, without laying out.
func (t *Tree) reposition() []image.Rectangle {
	old := make(map[string]*box, len(t.byKey))
	for k, b := range t.byKey {
		c := *b
		old[k] = &c
	}
	t.place()
	for _, b := range t.boxes {
		b.sig = t.signature(b)
	}
	return t.diff(old)
}

// reveal scrolls b's scroll containers until it shows, innermost first.
func (t *Tree) reveal(b *box) []image.Rectangle {
	moved := false
	for a := b.parent; a != nil; a = a.parent {
		if a.scroll == nil {
			continue
		}
		st, v := a.scroll, a.scroll.view
		const margin = 8
		switch {
		case b.rect.Y0 < v.Y0:
			st.y -= v.Y0 - b.rect.Y0 + margin
		case b.rect.Y1 > v.Y1:
			st.y += min(b.rect.Y1-v.Y1+margin, b.rect.Y0-v.Y0)
		default:
			continue
		}
		st.y = min(max(st.y, 0), st.maxY)
		st.atEnd = st.y >= st.maxY-0.5
		moved = true
		t.place()
	}
	if !moved {
		return nil
	}
	return t.reposition()
}

// pageTarget is the scroll container keys page: the focused node's, the
// one under the pointer, or the first.
func (t *Tree) pageTarget() *box {
	if b := t.byKey[t.focus]; b != nil {
		for a := b.parent; a != nil; a = a.parent {
			if a.scroll != nil {
				return a
			}
		}
	}
	var first *box
	for i := len(t.boxes) - 1; i >= 0; i-- {
		if b := t.boxes[i]; b.scroll != nil {
			if intersect(b.scroll.view, b.clip).Contains(t.pointer) {
				return b
			}
			first = b
		}
	}
	return first
}

// Pointer handles a mouse event at p (in pixels). It gives what to paint
// again, and the handler to call, if the event was a click.
func (t *Tree) Pointer(kind input.MouseKind, button input.Button, p image.Point) (dirty []image.Rectangle, click func()) {
	t.pointer = p
	switch kind {
	case input.ScrollUp, input.ScrollDown, input.ScrollLeft, input.ScrollRight:
		step := t.FontSize() * 3.6
		var dx, dy float32
		switch kind {
		case input.ScrollUp:
			dy = -step
		case input.ScrollDown:
			dy = step
		case input.ScrollLeft:
			dx = -step
		case input.ScrollRight:
			dx = step
		}
		if ab := t.hit(p); ab != nil && ab.input != nil && ab.input.multi && dy != 0 {
			return t.scrollArea(ab, dy), nil
		}
		if gb := t.graphAt(p); gb != nil {
			at := paint.Point{X: float32(p.X), Y: float32(p.Y)}
			switch kind {
			case input.ScrollUp:
				return t.graphZoom(gb, 1.15, at), nil
			case input.ScrollDown:
				return t.graphZoom(gb, 1/1.15, at), nil
			}
			st := t.graphView(gb)
			st.panX -= dx
			st.fit = false
			return t.restate(gb.key), nil
		}
		return t.scrollBy(t.scrollAt(p, dx, dy), dx, dy), nil
	}
	if t.dnd != nil {
		switch kind {
		case input.MouseDrag:
			if dirty, ok := t.dndMove(p); ok {
				return dirty, nil
			}
		case input.MouseUp:
			if dirty, call, was := t.dndRelease(); was {
				return dirty, call
			}
		}
	}
	if t.slideKey != "" {
		if sb := t.byKey[t.slideKey]; sb != nil {
			switch kind {
			case input.MouseDrag:
				return t.restate(sb.key), t.slide(sb, float32(p.X))
			case input.MouseUp:
				t.slideKey = ""
				return t.restate(sb.key), nil
			}
		} else {
			t.slideKey = ""
		}
	}
	if t.sdrag != nil {
		switch kind {
		case input.MouseDrag:
			if sb := t.byKey[t.sdrag.key]; sb != nil {
				return t.dragSplit(sb, p), nil
			}
		case input.MouseUp:
			t.sdrag = nil
			return t.splitHoverAt(p), nil
		}
	}
	if t.gdrag != nil {
		switch kind {
		case input.MouseDrag:
			return t.graphDragTo(p), nil
		case input.MouseUp:
			return t.graphRelease()
		}
	}
	if t.drag != nil {
		switch kind {
		case input.MouseDrag:
			return t.dragTo(p), nil
		case input.MouseUp:
			key := t.drag.key
			t.drag = nil
			return t.restate(key), nil
		}
	}
	if kind == input.MouseDown {
		t.hideTip()
		if t.menu != nil && !t.inMenu(p) {
			owner := t.menu.owner
			t.closeMenu()
			if hb := t.hit(p); hb != nil && hb.key == owner && button == input.ButtonLeft {
				t.press = "" // the click that closes it doesn't open it again
				return nil, nil
			}
		}
		if button == input.ButtonRight && !t.inMenu(p) {
			if cb := t.contextAt(p); cb != nil {
				at := paint.Rect{X0: float32(p.X), Y0: float32(p.Y), X1: float32(p.X), Y1: float32(p.Y)}
				if cb.focusable {
					t.focus = cb.key
				}
				t.openMenu(cb, true, at, false)
				return nil, nil
			}
		}
	}
	if kind == input.MouseMoved {
		t.tipHover(p)
	}
	if ck, ok := canvasKind(kind, button); ok {
		handled, call := t.canvasPointer(ck, p)
		if handled {
			return nil, call
		}
		if call != nil { // a move: and the rest, as for any
			defer func() { click = chain(click, call) }()
		}
	}
	if kind == input.MouseDown && button == input.ButtonLeft {
		if d, dirty := t.barAt(p); d != nil {
			t.drag = d
			return append(dirty, t.restate(d.key)...), nil
		}
		if hb := t.hit(p); hb != nil && hb.n.Type == "slider" {
			dirty := t.restate(t.focus, hb.key)
			t.focus, t.slideKey = hb.key, hb.key
			return append(dirty, t.restate(hb.key)...), t.slide(hb, float32(p.X))
		}
		if sb := t.dividerAt(p); sb != nil && !t.inPopup(p) {
			t.sdrag = &splitDrag{key: sb.key}
			return t.splitHoverAt(p), nil
		}
		if gb := t.graphAt(p); gb != nil && t.open == "" {
			dirty := t.restate(t.focus, gb.key)
			t.focus = gb.key
			t.graphPress(gb, p)
			return dirty, nil
		}
	}
	if kind == input.MouseDown && button == input.ButtonLeft {
		t.dndPress(p)
	}
	if kind == input.MouseMoved || kind == input.MouseDrag || kind == input.MouseDown {
		dirty = append(dirty, t.chartHover(p)...)
		dirty = append(dirty, t.richHover(p)...)
		dirty = append(dirty, t.graphHover(p)...)
		dirty = append(dirty, t.splitHoverAt(p)...)
	}
	if kind == input.MouseUp && button == input.ButtonLeft && t.press == "" {
		if pick := t.vizPick(p); pick != nil {
			return dirty, pick
		}
		if rb, r := t.richAt(p); rb != nil {
			f, target := rb.n.OnLink, r.Link
			return dirty, func() { f(target) }
		}
	}
	b := t.hit(p)
	key := ""
	if b != nil {
		key = b.key
	}
	if key != t.hover {
		dirty = append(dirty, t.restate(t.hover, key)...)
		t.hover = key
		if t.menu != nil && (kind == input.MouseMoved || kind == input.MouseDrag) {
			t.menuHover(b)
		}
	}
	if kind == input.MouseDown && t.open != "" && !t.inPopup(p) && (b == nil || b.key != t.open) {
		t.open = ""
		t.refresh()
		b = t.hit(p)
		key = ""
		if b != nil {
			key = b.key
		}
	}
	switch {
	case kind == input.MouseDown && button == input.ButtonLeft:
		if fb := t.byKey[t.focus]; b == nil && fb != nil && fb.n.OnInput != nil {
			// A click away from a terminal taking keys gives them back.
			dirty = append(dirty, t.restate(t.focus)...)
			t.focus = ""
		}
		if b != nil {
			dirty = append(dirty, t.restate(t.press, t.focus, key)...)
			t.press, t.focus = key, key
			if b.input != nil && b.input.multi {
				t.placeAreaCursor(b, p, false)
			} else if b.input != nil {
				t.placeCursor(b, float32(p.X), false)
			}
			if b.codeLines != nil {
				dirty = append(dirty, t.codePress(b, p, false)...)
			}
			if b.logLines != nil {
				dirty = append(dirty, t.logPress(b, p, false)...)
			}
			if b.list != nil {
				d, sel := t.listPress(b, p)
				dirty, click = append(dirty, d...), sel
				if b.tree != nil {
					if toggle := t.treePress(b, p); toggle != nil {
						click = chain(sel, toggle)
					}
				}
			}
			dirty = append(dirty, t.restate(key)...)
		}
	case kind == input.MouseDrag:
		if pb := t.byKey[t.press]; pb != nil && pb.input != nil && pb.input.multi {
			t.placeAreaCursor(pb, p, true)
			dirty = append(dirty, t.restate(pb.key)...)
		} else if pb := t.byKey[t.press]; pb != nil && pb.input != nil {
			t.placeCursor(pb, float32(p.X), true)
			dirty = append(dirty, t.restate(pb.key)...)
		}
		if pb := t.byKey[t.press]; pb != nil && pb.codeLines != nil {
			dirty = append(dirty, t.codePress(pb, p, true)...)
		}
		if pb := t.byKey[t.press]; pb != nil && pb.logLines != nil && pb.logLines.log != nil && pb.logLines.log.pressed {
			dirty = append(dirty, t.logPress(pb, p, true)...)
		}
	case kind == input.MouseUp:
		if pb := t.byKey[t.press]; pb != nil && pb.codeLines != nil && pb.codeLines.code != nil {
			pb.codeLines.code.pressed = false
		}
		if pb := t.byKey[t.press]; pb != nil && pb.logLines != nil && pb.logLines.log != nil {
			pb.logLines.log.pressed = false
		}
		if t.press != "" {
			pressed := t.press
			t.press = ""
			dirty = append(dirty, t.restate(pressed)...)
			if pressed == key && b != nil && b.clickable {
				click = b.n.OnClick
			}
		}
	}
	return dirty, click
}

// Key handles a key: Tab and Shift+Tab move focus, Enter and space
// click the focused node. handled says whether it was the tree's.
func (t *Tree) Key(k input.Key) (dirty []image.Rectangle, click func(), handled bool) {
	if k.Release {
		return nil, nil, false
	}
	t.hideTip()
	if dirty, ok := t.dndKey(k); ok {
		return dirty, nil, true
	}
	if dirty, call, ok := t.menuKey(k); ok {
		return dirty, call, true
	}
	if t.contextKey(k) {
		return nil, nil, true
	}
	if b := t.byKey[t.focus]; b != nil && b.input != nil {
		if dirty, call, ok := t.edit(b, k); ok {
			return dirty, call, true
		}
	}
	if b := t.byKey[t.focus]; b != nil && b.n.Type == "graph" {
		if dirty, call, ok := t.graphKey(b, k); ok {
			return dirty, call, true
		}
	}
	if b := t.byKey[t.focus]; b != nil && b.tree != nil {
		if dirty, call, ok := t.treeKey(b, k); ok {
			return dirty, call, true
		}
	}
	if b := t.byKey[t.focus]; b != nil && b.list != nil {
		if dirty, call, ok := t.listKey(b, k); ok {
			return dirty, call, true
		}
	}
	if b := t.byKey[t.focus]; b != nil {
		if dirty, call, ok := t.widgetKey(b, k); ok {
			return dirty, call, true
		}
	}
	if k.Code == input.KeyEsc && t.open != "" {
		return nil, t.selectClick(t.open), true
	}
	if call, ok := t.dialogKey(k); ok {
		return nil, call, true
	}
	switch {
	case k.Code == input.KeyTab || k.Code == input.KeyBackTab:
		var order []string
		at := -1
		for _, b := range t.boxes[t.layerFrom():] {
			if b.focusable && b.n.Type != "scrim" && b.n.Type != "toast" {
				if b.key == t.focus {
					at = len(order)
				}
				order = append(order, b.key)
			}
		}
		if len(order) == 0 {
			return nil, nil, true
		}
		next := 0
		switch {
		case k.Code == input.KeyTab:
			next = (at + 1) % len(order)
		case at <= 0:
			next = len(order) - 1
		default:
			next = at - 1
		}
		old := t.focus
		t.focus = order[next]
		dirty = t.restate(old, t.focus)
		return append(dirty, t.reveal(t.byKey[t.focus])...), nil, true
	case k.Code == input.KeyPageUp || k.Code == input.KeyPageDown || k.Code == input.KeyHome || k.Code == input.KeyEnd:
		b := t.pageTarget()
		if b == nil {
			return nil, nil, false
		}
		st := b.scroll
		page := (st.view.Y1 - st.view.Y0) * 0.9
		dy := map[input.KeyCode]float32{input.KeyPageUp: -page, input.KeyPageDown: page,
			input.KeyHome: -st.y, input.KeyEnd: st.maxY - st.y}[k.Code]
		return t.scrollBy(b, 0, dy), nil, true
	case k.Code == input.KeyEnter || k.Code == input.KeyChar && k.Rune == ' ' && k.Mods == 0:
		if b := t.byKey[t.focus]; b != nil && b.n.OnClick != nil {
			return nil, b.n.OnClick, true
		}
	}
	return nil, nil, false
}

// Focused is the id of the focused node, if it has one.
func (t *Tree) Focused() string {
	if b := t.byKey[t.focus]; b != nil {
		return b.n.ID
	}
	return ""
}

// Find is the node with id, from the tree last Set.
func (t *Tree) Find(id string) *Node {
	if b := t.byKey["#"+id]; b != nil {
		return b.n
	}
	return nil
}

// Rect is where the node with id was laid out.
func (t *Tree) Rect(id string) (paint.Rect, bool) {
	if b := t.byKey["#"+id]; b != nil {
		return b.rect, true
	}
	return paint.Rect{}, false
}

// chain calls each of fs that isn't nil, in order.
func chain(fs ...func()) func() {
	return func() {
		for _, f := range fs {
			if f != nil {
				f()
			}
		}
	}
}

func isSpace(r rune) bool { return r == ' ' || r == '\n' || r == '\t' }
