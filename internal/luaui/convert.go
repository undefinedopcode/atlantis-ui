package luaui

import (
	"fmt"
	"image/color"
	"math"
	"path/filepath"
	"strconv"
	"strings"

	lua "github.com/undefinedopcode/gopher-lua"

	"github.com/undefinedopcode/atlantis-ui/internal/layout"
	"github.com/undefinedopcode/atlantis-ui/internal/ui"
)

// types are the node types ui.<type>{...} makes.
var types = []string{"column", "row", "grid", "card", "label", "button", "spacer", "box", "scroll", "input", "list", "table", "image", "log",
	"checkbox", "switch", "progress", "sparkline", "tabs", "select", "tree", "chart", "gauge", "donut", "code", "text", "markdown", "heatmap", "treemap", "timeline", "badge", "stat", "graph", "split", "dialog", "textarea", "number", "slider", "date", "radio", "field", "canvas", "terminal", "menu", "menubar"}

// textTypes take a string as their first item: their text.
var textTypes = map[string]bool{"checkbox": true, "switch": true, "gauge": true, "donut": true, "code": true, "markdown": true, "label": true, "dialog": true, "field": true, "badge": true, "stat": true, "button": true, "card": true, "menubutton": true}

// node converts what render returned into a ui.Node. A string is a
// label; nil and false are left out of their parent.
func (a *App) node(v lua.LValue, path string) (*ui.Node, error) {
	switch v := v.(type) {
	case lua.LString:
		return &ui.Node{Type: "label", Text: string(v)}, nil
	case *lua.LTable:
		return a.tableNode(v, path)
	}
	return nil, fmt.Errorf("%s: a %s is not a node", path, v.Type())
}

func (a *App) tableNode(t *lua.LTable, path string) (*ui.Node, error) {
	typ, ok := t.RawGetString("type").(lua.LString)
	if !ok {
		return nil, fmt.Errorf("%s: a table without a type (make nodes with ui.column{...}, ui.label{...}, …)", path)
	}
	n := &ui.Node{Type: string(typ)}
	where := path + "." + n.Type
	if s, ok := t.RawGetString("id").(lua.LString); ok {
		n.ID = string(s)
		where = path + "#" + n.ID
	}
	if s, ok := t.RawGetString("text").(lua.LString); ok {
		n.Text = string(s)
	}
	if f, ok := t.RawGetString("on_click").(*lua.LFunction); ok {
		n.OnClick = a.callback(f)
	}
	if f, ok := t.RawGetString("on_change").(*lua.LFunction); ok {
		n.OnChange = a.textCallback(f)
	}
	if f, ok := t.RawGetString("on_submit").(*lua.LFunction); ok {
		n.OnSubmit = a.textCallback(f)
	}
	if f, ok := t.RawGetString("on_select").(*lua.LFunction); ok {
		n.OnSelect = a.indexCallback(f)
	}
	if f, ok := t.RawGetString("on_activate").(*lua.LFunction); ok {
		n.OnActivate = a.indexCallback(f)
	}
	if f, ok := t.RawGetString("on_close").(*lua.LFunction); ok {
		n.OnClose = a.callback(f)
	}
	if f, ok := t.RawGetString("on_resize").(*lua.LFunction); ok {
		n.OnResize = func(r float32) { a.call(f, 0, lua.LNumber(r)) }
	}
	if f, ok := t.RawGetString("on_sort").(*lua.LFunction); ok {
		n.OnSort = a.indexCallback(f)
	}
	if f, ok := t.RawGetString("on_change").(*lua.LFunction); ok && (n.Type == "checkbox" || n.Type == "switch") {
		n.OnChange = nil // on_change(checked), on a click
		n.OnClick = func() {
			a.call(f, 0, lua.LBool(!n.Props.Checked))
			a.rerender()
		}
	}
	if n.Type == "chart" || n.Type == "donut" {
		if err := a.chartNode(n, t, where); err != nil {
			return nil, err
		}
	}
	if n.Type == "gauge" {
		if c, ok := t.RawGetString("center").(lua.LString); ok {
			n.Items = []string{string(c)}
		} else {
			v, _ := t.RawGetString("value").(lua.LNumber)
			n.Items = []string{fmt.Sprintf("%.0f%%", float64(v)*100)}
		}
	}
	if n.Type == "split" && len(n.Children) > 2 {
		return nil, fmt.Errorf("%s: a split holds two children, not %d", where, len(n.Children))
	}
	if n.Type == "number" || n.Type == "slider" {
		if err := a.numNode(n, t, where); err != nil {
			return nil, err
		}
	}
	if n.Type == "graph" {
		if err := a.graphNode(n, t, where); err != nil {
			return nil, err
		}
	}
	if n.Type == "canvas" {
		if err := a.canvasNode(n, t, where); err != nil {
			return nil, err
		}
	}
	if n.Type == "terminal" {
		if err := a.termNode(n, t, where); err != nil {
			return nil, err
		}
	}
	if n.Type == "menu" {
		n.Type = "menubutton"
		items, err := a.menuItems(t.RawGetString("items"), where+".items", true)
		if err != nil {
			return nil, err
		}
		n.Menu = items
	}
	a.dndNode(n, t)
	if cm := t.RawGetString("context_menu"); cm != lua.LNil {
		items, err := a.menuItems(cm, where+".context_menu", false)
		if err != nil {
			return nil, err
		}
		n.ContextMenu = items
	}
	if n.Type == "badge" || n.Type == "stat" {
		n.Props.Kind = lua.LVAsString(t.RawGetString("kind"))
	}
	if n.Type == "stat" {
		st := &ui.Stat{Delta: lua.LVAsString(t.RawGetString("delta")), Good: lua.LVAsString(t.RawGetString("good"))}
		if v := t.RawGetString("value"); v != lua.LNil {
			st.Value = lua.LVAsString(v)
		}
		if st.Good != "" && st.Good != "up" && st.Good != "down" {
			return nil, fmt.Errorf("%s: good is \"up\" or \"down\", not %q", where, st.Good)
		}
		n.Stat = st
	}
	if n.Type == "heatmap" || n.Type == "treemap" || n.Type == "timeline" {
		if err := a.vizNode(n, t, where); err != nil {
			return nil, err
		}
	}
	if n.Type == "tree" {
		if err := a.treeNode(n, t, where); err != nil {
			return nil, err
		}
	} else if items, ok := t.RawGetString("items").(*lua.LTable); ok && n.Type != "menubutton" {
		n.Items = cells(items)
	}
	if vs, ok := t.RawGetString("values").(*lua.LTable); ok {
		for i := 1; i <= vs.MaxN(); i++ {
			f, _ := vs.RawGetInt(i).(lua.LNumber)
			n.Values = append(n.Values, float64(f))
		}
	}
	lo, okLo := t.RawGetString("min").(lua.LNumber)
	hi, okHi := t.RawGetString("max").(lua.LNumber)
	if okLo || okHi {
		r := [2]float32{float32(lo), float32(hi)}
		if !okLo || !okHi { // the other end from the values
			var vlo, vhi float64
			for i, v := range n.Values {
				if i == 0 || v < vlo {
					vlo = v
				}
				if i == 0 || v > vhi {
					vhi = v
				}
			}
			if !okLo {
				r[0] = float32(min(vlo, float64(hi)))
			} else {
				r[1] = float32(max(vhi, float64(lo)))
			}
		}
		n.Props.Range = &r
	}
	if n.Type == "log" && typ != "terminal" { // a terminal made its log already
		if err := a.logNode(n, t, where); err != nil {
			return nil, err
		}
	}
	if n.Type == "table" {
		n.Header = cells(t.RawGetString("header"))
		if rows, ok := t.RawGetString("rows").(*lua.LTable); ok {
			for i := 1; i <= rows.MaxN(); i++ {
				n.Rows = append(n.Rows, cells(rows.RawGetInt(i)))
			}
		}
	}

	items := []lua.LValue{}
	for i := 1; i <= t.MaxN(); i++ {
		items = append(items, t.RawGetInt(i))
	}
	if c, ok := t.RawGetString("children").(*lua.LTable); ok {
		for i := 1; i <= c.MaxN(); i++ {
			items = append(items, c.RawGetInt(i))
		}
	}
	if f, ok := t.RawGetString("on_link").(*lua.LFunction); ok {
		n.OnLink = func(target string) {
			a.call(f, 0, lua.LString(target))
			a.rerender()
		}
	}
	if n.Type == "text" { // its items are runs, not children
		for _, v := range items {
			r, err := a.run(v, where)
			if err != nil {
				return nil, err
			}
			if r != nil {
				n.Runs = append(n.Runs, *r)
			}
		}
		items = nil
	}
	for i, v := range items {
		if v == lua.LNil || v == lua.LFalse {
			continue
		}
		if s, ok := v.(lua.LString); ok && i == 0 && textTypes[n.Type] && n.Text == "" {
			n.Text = string(s)
			continue
		}
		c, err := a.node(v, where)
		if err != nil {
			return nil, err
		}
		n.Children = append(n.Children, c)
	}
	if n.Type == "code" {
		first, _ := t.RawGetString("first").(lua.LNumber)
		n.Code = &ui.Code{Text: n.Text, Language: lua.LVAsString(t.RawGetString("language")),
			Numbers: lua.LVAsBool(t.RawGetString("numbers")), First: int(first)}
		if n.Code.Language == "" {
			if name, ok := t.RawGetString("name").(lua.LString); ok { // the language from a file name
				n.Code.Language = ui.LanguageOf(string(name))
			}
		}
		n.Text = ""
	}

	var err error
	t.ForEach(func(k, v lua.LValue) {
		if err != nil {
			return
		}
		if key, ok := k.(lua.LString); ok {
			if n.Type == "table" && (key == "rows" || key == "header") {
				return
			}
			if e := a.prop(&n.Props, string(key), v); e != nil {
				err = fmt.Errorf("%s: %s: %w", where, key, e)
			}
		}
	})
	if typ == "terminal" && t.RawGetString("follow") == lua.LNil {
		n.Props.Follow = true // at the end, as a terminal shows it
	}
	if n.Type == "list" && len(n.Children) == 0 { // items: a label each
		for _, s := range n.Items {
			n.Children = append(n.Children, &ui.Node{Type: "label", Text: s,
				Props: ui.Props{NoWrap: true, Padding: &layout.Edges{Left: 8, Right: 8, Top: 5, Bottom: 5}}})
		}
	}
	return n, err
}

func (a *App) prop(p *ui.Props, k string, v lua.LValue) (err error) {
	num := func() float32 { f, _ := v.(lua.LNumber); return float32(f) }
	fp := func() *float32 { f := num(); return &f }
	switch k {
	case "type", "id", "text", "on_click", "on_change", "on_submit", "on_select", "on_activate", "on_sort", "children",
		"source", "filter", "highlight", "numbers", "marks", "items", "values", "min", "max", "on_expand",
		"series", "labels", "stacked", "unit", "kind", "center", "language", "first", "name", "on_link",
		"row_labels", "column_labels", "time", "on_pick", "delta", "good", "nodes", "edges", "groups", "on_group", "layout", "flow", "directed", "on_close", "on_resize", "step",
		"draw", "animate", "fps", "on_press", "on_release", "on_drag", "on_move",
		"block", "session", "server", "client", "every", "input", "ansi", "context_menu",
		"drag", "drag_kind", "drag_label", "accepts", "on_drop", "on_reorder", "on_files":
	case "tooltip":
		p.Tooltip = lua.LVAsString(v)
	case "width":
		p.Width, err = dimension(v)
	case "height":
		p.Height, err = dimension(v)
	case "min_width":
		p.MinWidth, err = dimension(v)
	case "min_height":
		p.MinHeight, err = dimension(v)
	case "max_width":
		p.MaxWidth, err = dimension(v)
	case "max_height":
		p.MaxHeight, err = dimension(v)
	case "basis":
		p.Basis, err = dimension(v)
	case "stack":
		p.Stack = num()
	case "hide_below":
		if t, ok := v.(*lua.LTable); ok { // a table's, by column
			p.ColumnHideBelow = map[int]float32{}
			t.ForEach(func(k, w lua.LValue) {
				if i, ok := k.(lua.LNumber); ok && i >= 1 {
					p.ColumnHideBelow[int(i)-1] = float32(lua.LVAsNumber(w))
				}
			})
		} else {
			p.HideBelow = num()
		}
	case "min_column":
		p.MinColumn = num()
	case "grow":
		p.Grow = fp()
	case "shrink":
		p.Shrink = fp()
	case "padding":
		p.Padding, err = edges(v)
	case "margin":
		p.Margin, err = edges(v)
	case "gap":
		g := [2]float32{num(), num()}
		if t, ok := v.(*lua.LTable); ok {
			g = [2]float32{float32(lua.LVAsNumber(t.RawGetInt(1))), float32(lua.LVAsNumber(t.RawGetInt(2)))}
		}
		p.Gap = &g
	case "align":
		p.Align = lua.LVAsString(v)
	case "align_self":
		p.AlignSelf = lua.LVAsString(v)
	case "justify":
		p.Justify = lua.LVAsString(v)
	case "columns":
		p.Columns, err = tracks(v)
	case "rows":
		p.Rows, err = tracks(v)
	case "column":
		p.Column = int(num())
	case "row":
		p.Row = int(num())
	case "column_span":
		p.ColumnSpan = int(num())
	case "row_span":
		p.RowSpan = int(num())
	case "bg":
		p.BG, err = a.color(v)
	case "border":
		p.Border, err = a.color(v)
	case "color":
		p.Color, err = a.color(v)
	case "border_width":
		p.BorderWidth = fp()
	case "radius":
		p.Radius = fp()
	case "size":
		p.Size = num()
	case "style":
		p.Style = lua.LVAsString(v)
	case "nowrap":
		p.NoWrap = lua.LVAsBool(v)
	case "text_align":
		p.TextAlign, err = textAlign(v)
	case "aligns":
		for _, s := range cells(v) {
			a, e := textAlign(lua.LString(s))
			if e != nil {
				return e
			}
			p.Aligns = append(p.Aligns, a)
		}
	case "sort":
		if n, ok := v.(lua.LNumber); ok && n >= 1 {
			i := int(n) - 1 // Lua counts from 1
			p.Sort = &i
		}
	case "descending":
		p.Descending = lua.LVAsBool(v)
	case "primary":
		p.Primary = lua.LVAsBool(v)
	case "direction":
		p.Direction = lua.LVAsString(v)
	case "follow":
		p.Follow = lua.LVAsBool(v)
	case "value": // an input's text, or a progress bar's fraction
		s := lua.LVAsString(v)
		p.Value = &s
		p.Progress = num()
	case "checked":
		p.Checked = lua.LVAsBool(v)
	case "dot":
		p.Dot = lua.LVAsBool(v)
	case "placement":
		p.Placement = lua.LVAsString(v)
	case "lines":
		p.Lines = int(num())
	case "error":
		p.Error = lua.LVAsString(v)
	case "hint":
		p.Hint = lua.LVAsString(v)
	case "invalid":
		p.Invalid = lua.LVAsBool(v)
	case "show_value":
		p.HideValue = !lua.LVAsBool(v)
	case "wrap":
		p.Wrap = lua.LVAsBool(v)
	case "ratio":
		p.Ratio = fp()
	case "min_side":
		p.MinSide = fp()
	case "src":
		s := lua.LVAsString(v)
		if s != "" && !filepath.IsAbs(s) {
			s = filepath.Join(a.dir, s) // beside the script
		}
		p.Src = s
	case "fit":
		switch p.Fit = lua.LVAsString(v); p.Fit {
		case "contain", "cover", "fill":
		default:
			err = fmt.Errorf("%q: want contain, cover or fill", p.Fit)
		}
	case "placeholder":
		p.Placeholder = lua.LVAsString(v)
	case "selected":
		if s, ok := v.(lua.LString); ok { // a tree's: an item's id
			id := string(s)
			p.SelectedID = &id
			return nil
		}
		i := -1 // Lua counts from 1; nil or 0 is none
		if n, ok := v.(lua.LNumber); ok && n >= 1 {
			i = int(n) - 1
		}
		p.Selected = &i
	default:
		return fmt.Errorf("unknown field")
	}
	return err
}

// cells: a table row's values, as text.
func cells(v lua.LValue) []string {
	t, ok := v.(*lua.LTable)
	if !ok {
		return nil
	}
	var out []string
	for i := 1; i <= t.MaxN(); i++ {
		c := t.RawGetInt(i)
		if c == lua.LNil {
			out = append(out, "")
		} else {
			out = append(out, c.String())
		}
	}
	return out
}

// dimension: a number of pixels, "N%" or "auto".
func dimension(v lua.LValue) (layout.Dimension, error) {
	switch v := v.(type) {
	case lua.LNumber:
		return layout.Length(float32(v)), nil
	case lua.LString:
		s := string(v)
		if s == "auto" {
			return layout.Auto, nil
		}
		if p, ok := strings.CutSuffix(s, "%"); ok {
			if f, err := strconv.ParseFloat(p, 32); err == nil {
				return layout.Percent(float32(f) / 100), nil
			}
		}
	}
	return layout.Auto, fmt.Errorf("%s isn't a size (pixels, \"N%%\" or \"auto\")", v)
}

// edges: n, {vertical, horizontal} or {top, right, bottom, left}.
func edges(v lua.LValue) (*layout.Edges, error) {
	switch v := v.(type) {
	case lua.LNumber:
		f := float32(v)
		return &layout.Edges{Left: f, Right: f, Top: f, Bottom: f}, nil
	case *lua.LTable:
		n := func(i int) float32 { return float32(lua.LVAsNumber(v.RawGetInt(i))) }
		switch v.MaxN() {
		case 2:
			return &layout.Edges{Top: n(1), Bottom: n(1), Left: n(2), Right: n(2)}, nil
		case 4:
			return &layout.Edges{Top: n(1), Right: n(2), Bottom: n(3), Left: n(4)}, nil
		}
	}
	return nil, fmt.Errorf("want n, {vertical, horizontal} or {top, right, bottom, left}")
}

// tracks: a count of equal columns, or a list of tracks (pixels, "Nfr",
// "N%", "auto", "min-content", "max-content").
func tracks(v lua.LValue) ([]layout.Track, error) {
	if n, ok := v.(lua.LNumber); ok {
		ts := make([]layout.Track, int(n))
		for i := range ts {
			ts[i] = layout.Track{Kind: layout.TrackFr, Value: 1}
		}
		return ts, nil
	}
	t, ok := v.(*lua.LTable)
	if !ok {
		return nil, fmt.Errorf("want a number or a list of tracks")
	}
	var ts []layout.Track
	for i := 1; i <= t.MaxN(); i++ {
		tr, err := track(t.RawGetInt(i))
		if err != nil {
			return nil, err
		}
		ts = append(ts, tr)
	}
	return ts, nil
}

func track(v lua.LValue) (layout.Track, error) {
	if n, ok := v.(lua.LNumber); ok {
		return layout.Track{Kind: layout.TrackLength, Value: float32(n)}, nil
	}
	s := lua.LVAsString(v)
	switch s {
	case "auto":
		return layout.Track{Kind: layout.TrackAuto}, nil
	case "min-content":
		return layout.Track{Kind: layout.TrackMinContent}, nil
	case "max-content":
		return layout.Track{Kind: layout.TrackMaxContent}, nil
	}
	for suffix, kind := range map[string]layout.TrackKind{"fr": layout.TrackFr, "%": layout.TrackPercent} {
		if p, ok := strings.CutSuffix(s, suffix); ok {
			if f, err := strconv.ParseFloat(p, 32); err == nil {
				if kind == layout.TrackPercent {
					f /= 100
				}
				return layout.Track{Kind: kind, Value: float32(f)}, nil
			}
		}
	}
	return layout.Track{}, fmt.Errorf("%q isn't a track", s)
}

// color: "#rgb", "#rrggbb", "#rrggbbaa", or a theme colour's name.
func (a *App) color(v lua.LValue) (*color.RGBA, error) {
	s := lua.LVAsString(v)
	th := a.tree.Theme
	named := map[string]color.RGBA{"bg": th.BG, "panel": th.Panel, "line": th.Line, "fg": th.FG, "dim": th.Dim,
		"accent": th.Accent, "warning": th.Warning, "button": th.Button}
	if c, ok := named[s]; ok {
		return &c, nil
	}
	// The terminal's ANSI colours (OSC 4), where it says, else xterm-ish
	// ones; "bright_red" and so on for 9-15.
	base, bright := strings.CutPrefix(s, "bright_")
	for i, name := range ansiNames {
		if name == base {
			if bright {
				i += 8
			}
			if c := a.palette.ANSI[i]; c != nil {
				return c, nil
			}
			c := ui.ANSIDefaults[i]
			return &c, nil
		}
	}
	c, err := parseHex(s)
	return &c, err
}

var ansiNames = []string{"black", "red", "green", "yellow", "blue", "magenta", "cyan", "white"}

func parseHex(s string) (color.RGBA, error) {
	h, ok := strings.CutPrefix(s, "#")
	if ok && len(h) == 3 {
		h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
	}
	if ok && len(h) == 6 {
		h += "ff"
	}
	v, err := strconv.ParseUint(h, 16, 32)
	if !ok || len(h) != 8 || err != nil {
		return color.RGBA{}, fmt.Errorf("%q isn't a colour (#rgb, #rrggbb, #rrggbbaa or a theme colour)", s)
	}
	return color.RGBA{uint8(v >> 24), uint8(v >> 16), uint8(v >> 8), uint8(v)}, nil
}

func textAlign(v lua.LValue) (string, error) {
	switch s := lua.LVAsString(v); s {
	case "start", "center", "end":
		return s, nil
	default:
		return "", fmt.Errorf("%q: want start, center or end", s)
	}
}

// treeNode reads a ui.tree's items and handlers. An item is a table:
// its text (first, or text =), id (else its path of texts), detail,
// icon, color, open, and children (a list, or true for ones not given
// yet).
func (a *App) treeNode(n *ui.Node, t *lua.LTable, where string) error {
	var items func(v lua.LValue, path string) ([]*ui.TreeItem, error)
	items = func(v lua.LValue, path string) ([]*ui.TreeItem, error) {
		list, ok := v.(*lua.LTable)
		if !ok {
			return nil, nil
		}
		var out []*ui.TreeItem
		for i := 1; i <= list.MaxN(); i++ {
			it, ok := list.RawGetInt(i).(*lua.LTable)
			if !ok {
				if s, ok := list.RawGetInt(i).(lua.LString); ok { // a plain string: a leaf
					out = append(out, &ui.TreeItem{ID: path + string(s), Text: string(s)})
					continue
				}
				return nil, fmt.Errorf("%s: tree items are tables or strings", where)
			}
			ti := &ui.TreeItem{Text: lua.LVAsString(it.RawGetInt(1))}
			if s, ok := it.RawGetString("text").(lua.LString); ok {
				ti.Text = string(s)
			}
			ti.ID = path + ti.Text
			if id := it.RawGetString("id"); id != lua.LNil {
				ti.ID = lua.LVAsString(id)
			}
			ti.Detail = lua.LVAsString(it.RawGetString("detail"))
			ti.Icon = lua.LVAsString(it.RawGetString("icon"))
			if c := it.RawGetString("color"); c != lua.LNil {
				col, err := a.color(c)
				if err != nil {
					return nil, fmt.Errorf("%s: %w", where, err)
				}
				ti.Color = col
			}
			if o, ok := it.RawGetString("open").(lua.LBool); ok {
				b := bool(o)
				ti.Open = &b
			}
			switch c := it.RawGetString("children").(type) {
			case lua.LBool:
				ti.More = bool(c)
			case *lua.LTable:
				kids, err := items(c, ti.ID+"/")
				if err != nil {
					return nil, err
				}
				ti.Children = kids
				ti.More = len(kids) == 0
			}
			out = append(out, ti)
		}
		return out, nil
	}
	var err error
	n.TreeItems, err = items(t.RawGetString("items"), "")
	if err != nil {
		return err
	}
	str := func(name string) func(string) {
		f, ok := t.RawGetString(name).(*lua.LFunction)
		if !ok {
			return nil
		}
		return func(id string) {
			a.call(f, 0, lua.LString(id))
			a.rerender()
		}
	}
	n.Tree.OnSelect, n.Tree.OnActivate = str("on_select"), str("on_activate")
	if f, ok := t.RawGetString("on_expand").(*lua.LFunction); ok {
		n.Tree.OnExpand = func(id string, open bool) {
			a.call(f, 0, lua.LString(id), lua.LBool(open))
			a.rerender()
		}
	}
	return nil
}

// seriesColors are what a chart's series without a colour get, in turn.
var seriesColors = []string{"accent", "green", "yellow", "magenta", "cyan", "red", "bright_blue", "bright_green"}

// chartNode reads a chart's or donut's data: series = {{name, values,
// color}, ...}, or values (one series; a donut's: one share each, named
// by labels), labels, kind, stacked, unit.
func (a *App) chartNode(n *ui.Node, t *lua.LTable, where string) error {
	c := &ui.Chart{Kind: "line", Labels: cells(t.RawGetString("labels"))}
	if k, ok := t.RawGetString("kind").(lua.LString); ok {
		switch k {
		case "line", "area", "bar":
			c.Kind = string(k)
		default:
			return fmt.Errorf("%s: kind is line, area or bar, not %q", where, k)
		}
	}
	c.Stacked = lua.LVAsBool(t.RawGetString("stacked"))
	c.Unit = lua.LVAsString(t.RawGetString("unit"))
	if t.RawGetString("unit") == lua.LNil {
		c.Unit = ""
	}
	numbers := func(v lua.LValue) []float64 {
		tb, ok := v.(*lua.LTable)
		if !ok {
			return nil
		}
		out := make([]float64, tb.MaxN())
		for i := range out {
			if f, ok := tb.RawGetInt(i + 1).(lua.LNumber); ok {
				out[i] = float64(f)
			} else {
				out[i] = math.NaN() // a gap
			}
		}
		return out
	}
	colour := func(v lua.LValue, i int) (color.RGBA, error) {
		if v == lua.LNil {
			v = lua.LString(seriesColors[i%len(seriesColors)])
		}
		col, err := a.color(v)
		if err != nil {
			return color.RGBA{}, fmt.Errorf("%s: %w", where, err)
		}
		return *col, nil
	}
	colors, _ := t.RawGetString("colors").(*lua.LTable)
	if ss, ok := t.RawGetString("series").(*lua.LTable); ok {
		for i := 1; i <= ss.MaxN(); i++ {
			st, ok := ss.RawGetInt(i).(*lua.LTable)
			if !ok {
				return fmt.Errorf("%s: series are tables: {name = ..., values = {...}}", where)
			}
			col, err := colour(st.RawGetString("color"), i-1)
			if err != nil {
				return err
			}
			name := lua.LVAsString(st.RawGetString("name"))
			if st.RawGetString("name") == lua.LNil {
				name = ""
			}
			c.Series = append(c.Series, ui.Series{Name: name, Values: numbers(st.RawGetString("values")), Color: col})
		}
	} else if vs := numbers(t.RawGetString("values")); vs != nil {
		if n.Type == "donut" { // one share each
			for i, v := range vs {
				var cv lua.LValue = lua.LNil
				if colors != nil {
					cv = colors.RawGetInt(i + 1)
				}
				col, err := colour(cv, i)
				if err != nil {
					return err
				}
				name := ""
				if i < len(c.Labels) {
					name = c.Labels[i]
				}
				c.Series = append(c.Series, ui.Series{Name: name, Values: []float64{v}, Color: col})
			}
			c.Labels = nil
		} else {
			col, err := colour(t.RawGetString("color"), 0)
			if err != nil {
				return err
			}
			c.Series = []ui.Series{{Values: vs, Color: col}}
		}
	}
	n.Chart = c
	return nil
}

// run reads a rich text run: a string, or {text, bold, italic, code,
// strike, link, color}.
func (a *App) run(v lua.LValue, where string) (*ui.Run, error) {
	switch v := v.(type) {
	case lua.LString:
		return &ui.Run{Text: string(v)}, nil
	case *lua.LTable:
		r := &ui.Run{Text: lua.LVAsString(v.RawGetInt(1))}
		if s, ok := v.RawGetString("text").(lua.LString); ok {
			r.Text = string(s)
		}
		r.Bold = lua.LVAsBool(v.RawGetString("bold"))
		r.Italic = lua.LVAsBool(v.RawGetString("italic"))
		r.Code = lua.LVAsBool(v.RawGetString("code"))
		r.Strike = lua.LVAsBool(v.RawGetString("strike"))
		if l, ok := v.RawGetString("link").(lua.LString); ok {
			r.Link = string(l)
		}
		if c := v.RawGetString("color"); c != lua.LNil {
			col, err := a.color(c)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", where, err)
			}
			r.Color = col
		}
		return r, nil
	case *lua.LNilType, lua.LBool:
		return nil, nil
	}
	return nil, fmt.Errorf("%s: a text's runs are strings or tables", where)
}

// vizNode reads a heatmap's values (rows of numbers, row_labels,
// column_labels), or a treemap's or timeline's items ({label, id, value,
// start, end, row, color, children}), and on_pick.
func (a *App) vizNode(n *ui.Node, t *lua.LTable, where string) error {
	v := &ui.Viz{RowLabels: cells(t.RawGetString("row_labels")), ColLabels: cells(t.RawGetString("column_labels")),
		Unit: lua.LVAsString(t.RawGetString("unit")), Time: lua.LVAsBool(t.RawGetString("time"))}
	for _, name := range seriesColors {
		c, _ := a.color(lua.LString(name))
		v.Palette = append(v.Palette, *c)
	}
	if rows, ok := t.RawGetString("values").(*lua.LTable); ok && n.Type == "heatmap" {
		for i := 1; i <= rows.MaxN(); i++ {
			row, _ := rows.RawGetInt(i).(*lua.LTable)
			var out []float64
			if row != nil {
				for j := 1; j <= row.MaxN(); j++ {
					if f, ok := row.RawGetInt(j).(lua.LNumber); ok {
						out = append(out, float64(f))
					} else {
						out = append(out, math.NaN())
					}
				}
			}
			v.Grid = append(v.Grid, out)
		}
	}
	var items func(lua.LValue, string) ([]*ui.VizItem, error)
	items = func(lv lua.LValue, path string) ([]*ui.VizItem, error) {
		list, ok := lv.(*lua.LTable)
		if !ok {
			return nil, nil
		}
		var out []*ui.VizItem
		for i := 1; i <= list.MaxN(); i++ {
			it, ok := list.RawGetInt(i).(*lua.LTable)
			if !ok {
				return nil, fmt.Errorf("%s: items are tables: {label, value = ...}", where)
			}
			num := func(k string) float64 { f, _ := it.RawGetString(k).(lua.LNumber); return float64(f) }
			vi := &ui.VizItem{Label: lua.LVAsString(it.RawGetInt(1)), Value: num("value"), Start: num("start"), End: num("end"),
				Row: lua.LVAsString(it.RawGetString("row"))}
			if s, ok := it.RawGetString("label").(lua.LString); ok {
				vi.Label = string(s)
			}
			vi.ID = path + vi.Label
			if id := it.RawGetString("id"); id != lua.LNil {
				vi.ID = lua.LVAsString(id)
			}
			if c := it.RawGetString("color"); c != lua.LNil {
				col, err := a.color(c)
				if err != nil {
					return nil, fmt.Errorf("%s: %w", where, err)
				}
				vi.Color = col
			}
			kids, err := items(it.RawGetString("children"), vi.ID+"/")
			if err != nil {
				return nil, err
			}
			vi.Children = kids
			if vi.Value == 0 { // a parent's size: its children's
				for _, k := range kids {
					vi.Value += k.Value
				}
			}
			out = append(out, vi)
		}
		return out, nil
	}
	if f, ok := t.RawGetString("min").(lua.LNumber); ok {
		x := float64(f)
		v.Min = &x
	}
	if f, ok := t.RawGetString("max").(lua.LNumber); ok {
		x := float64(f)
		v.Max = &x
	}
	var err error
	if v.Items, err = items(t.RawGetString("items"), ""); err != nil {
		return err
	}
	n.Viz = v
	if f, ok := t.RawGetString("on_pick").(*lua.LFunction); ok {
		n.OnPick = func(id string) {
			a.call(f, 0, lua.LString(id))
			a.rerender()
		}
	}
	return nil
}

// graphNode reads a graph's nodes ({"label", id, detail, kind, color,
// shape}, or a string), edges ({"from", "to", label, kind, color,
// dashed}), layout, flow, on_pick and on_activate. Nodes only named by
// an edge are added.
func (a *App) graphNode(n *ui.Node, t *lua.LTable, where string) error {
	g := &ui.Graph{Layout: lua.LVAsString(t.RawGetString("layout")), Flow: lua.LVAsString(t.RawGetString("flow")),
		Undirected: t.RawGetString("directed") == lua.LFalse}
	switch g.Layout {
	case "", "layered", "force":
	default:
		return fmt.Errorf("%s: layout is \"layered\" or \"force\", not %q", where, g.Layout)
	}
	switch g.Flow {
	case "", "right", "down":
	default:
		return fmt.Errorf("%s: flow is \"right\" or \"down\", not %q", where, g.Flow)
	}
	seen := map[string]bool{}
	str := func(it *lua.LTable, k string) string {
		if v := it.RawGetString(k); v != lua.LNil {
			return lua.LVAsString(v)
		}
		return ""
	}
	if list, ok := t.RawGetString("nodes").(*lua.LTable); ok {
		for i := 1; i <= list.MaxN(); i++ {
			var gn ui.GraphNode
			switch v := list.RawGetInt(i).(type) {
			case lua.LString:
				gn.Label = string(v)
			case *lua.LTable:
				gn.Label = lua.LVAsString(v.RawGetInt(1))
				if s := str(v, "label"); s != "" {
					gn.Label = s
				}
				gn.ID, gn.Detail, gn.Kind, gn.Shape = str(v, "id"), str(v, "detail"), str(v, "kind"), str(v, "shape")
				gn.Group = str(v, "group")
				switch gn.Shape {
				case "", "box", "pill", "circle":
				default:
					return fmt.Errorf("%s: node %d: shape is box, pill or circle, not %q", where, i, gn.Shape)
				}
				if c := v.RawGetString("color"); c != lua.LNil {
					col, err := a.color(c)
					if err != nil {
						return fmt.Errorf("%s: node %d: %w", where, i, err)
					}
					gn.Color = col
				}
			default:
				return fmt.Errorf("%s: nodes are strings or {label, id = ...}", where)
			}
			if gn.ID == "" {
				gn.ID = gn.Label
			}
			if !seen[gn.ID] {
				seen[gn.ID] = true
				g.Nodes = append(g.Nodes, gn)
			}
		}
	}
	if list, ok := t.RawGetString("edges").(*lua.LTable); ok {
		for i := 1; i <= list.MaxN(); i++ {
			v, ok := list.RawGetInt(i).(*lua.LTable)
			if !ok {
				return fmt.Errorf("%s: edges are {\"from\", \"to\", label = ...}", where)
			}
			e := ui.GraphEdge{From: lua.LVAsString(v.RawGetInt(1)), To: lua.LVAsString(v.RawGetInt(2)),
				Label: str(v, "label"), Kind: str(v, "kind"), Dashed: lua.LVAsBool(v.RawGetString("dashed"))}
			if e.From == "" || e.To == "" {
				return fmt.Errorf("%s: edge %d wants two node ids", where, i)
			}
			if c := v.RawGetString("color"); c != lua.LNil {
				col, err := a.color(c)
				if err != nil {
					return fmt.Errorf("%s: edge %d: %w", where, i, err)
				}
				e.Color = col
			}
			for _, id := range []string{e.From, e.To} {
				if !seen[id] {
					seen[id] = true
					g.Nodes = append(g.Nodes, ui.GraphNode{ID: id, Label: id})
				}
			}
			g.Edges = append(g.Edges, e)
		}
	}
	if list, ok := t.RawGetString("groups").(*lua.LTable); ok {
		for i := 1; i <= list.MaxN(); i++ {
			v, ok := list.RawGetInt(i).(*lua.LTable)
			if !ok {
				return fmt.Errorf("%s: groups are {\"label\", id = ..., kind = ..., collapsed = ...}", where)
			}
			gr := ui.GraphGroup{Label: lua.LVAsString(v.RawGetInt(1)), ID: str(v, "id"), Kind: str(v, "kind"),
				Collapsed: lua.LVAsBool(v.RawGetString("collapsed"))}
			if gr.ID == "" {
				gr.ID = gr.Label
			}
			if gr.ID == "" {
				return fmt.Errorf("%s: group %d wants a label or an id", where, i)
			}
			if c := v.RawGetString("color"); c != lua.LNil {
				col, err := a.color(c)
				if err != nil {
					return fmt.Errorf("%s: group %d: %w", where, i, err)
				}
				gr.Color = col
			}
			g.Groups = append(g.Groups, gr)
		}
	}
	if f, ok := t.RawGetString("on_group").(*lua.LFunction); ok {
		g.OnGroup = func(id string) { a.call(f, 0, lua.LString(id)); a.rerender() }
	}
	n.Graph = g
	n.OnActivate = nil // not a list's
	if f, ok := t.RawGetString("on_pick").(*lua.LFunction); ok {
		n.OnPick = func(id string) { a.call(f, 0, lua.LString(id)); a.rerender() }
	}
	if f, ok := t.RawGetString("on_activate").(*lua.LFunction); ok {
		g.OnActivate = func(id string) { a.call(f, 0, lua.LString(id)); a.rerender() }
	}
	return nil
}

// numNode reads a number field's or slider's value, min, max, step, unit
// and on_change(value).
func (a *App) numNode(n *ui.Node, t *lua.LTable, where string) error {
	num := &ui.Num{Step: 1}
	if n.Type == "slider" {
		num.Max, num.HasMin, num.HasMax = 1, true, true
	}
	if v, ok := t.RawGetString("min").(lua.LNumber); ok {
		num.Min, num.HasMin = float64(v), true
	}
	if v, ok := t.RawGetString("max").(lua.LNumber); ok {
		num.Max, num.HasMax = float64(v), true
	}
	if n.Type == "slider" {
		if num.Max <= num.Min {
			return fmt.Errorf("%s: a slider's max is more than its min", where)
		}
		num.Step = (num.Max - num.Min) / 100
	}
	if v, ok := t.RawGetString("step").(lua.LNumber); ok {
		if v <= 0 {
			return fmt.Errorf("%s: step is more than 0", where)
		}
		num.Step = float64(v)
	}
	switch v := t.RawGetString("value").(type) {
	case lua.LNumber:
		num.Value = float64(v)
	case lua.LString:
		f, err := strconv.ParseFloat(string(v), 64)
		if err != nil {
			return fmt.Errorf("%s: value %q isn't a number", where, string(v))
		}
		num.Value = f
	}
	n.Num = num
	n.Props.Unit = lua.LVAsString(t.RawGetString("unit"))
	n.OnChange = nil
	if f, ok := t.RawGetString("on_change").(*lua.LFunction); ok {
		n.OnNumber = func(v float64) { a.call(f, 0, lua.LNumber(v)); a.rerender() }
	}
	return nil
}
