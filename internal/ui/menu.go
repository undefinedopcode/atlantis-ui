package ui

// Menus and tooltips.
//
// A menu button (Node.Menu) opens its items below it; any node's
// ContextMenu opens at the pointer on a right press (or the menu key,
// shift+F10, while it has focus). An item with Items opens a submenu
// beside it, on hover or Right. Menus show over everything, a popup per
// open level, and take the keys while open: Up and Down move, Right and
// Left go in and out, Enter or space chooses, Esc closes a level, a
// letter goes to the next item starting with it. A menu button in a
// menubar hands the open menu to another as the pointer moves over it.
//
// A node's Tooltip shows beside it once the pointer has rested on it a
// moment (Tree.After decides when), until the pointer moves off it or
// presses.

import (
	"image"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/undefinedopcode/atlantis-ui/internal/input"
	"github.com/undefinedopcode/atlantis-ui/internal/layout"
	"github.com/undefinedopcode/atlantis-ui/internal/paint"
)

// MenuItem is one line of a menu.
type MenuItem struct {
	Text string
	// Key is the shortcut shown beside it ("ctrl+s"); the app binds it.
	Key      string
	Disabled bool
	// Checked shows a tick; Separator makes it a line between groups.
	Checked, Separator bool
	// Items make it a submenu.
	Items   []MenuItem
	OnClick func()
}

// MenuOpen is whether a menu shows.
func (t *Tree) MenuOpen() bool { return t.menu != nil }

// TipDelay is how long the pointer rests before a tooltip shows.
const TipDelay = 600 * time.Millisecond

// menuState is the open menu: whose, where, and which submenus show.
type menuState struct {
	owner string // the menu button's key, or the node's whose context menu it is
	ctx   bool
	at    paint.Rect // what it opens from: the button, or the pointer (no size)
	path  []int      // path[i]: the item at level i whose submenu is level i+1
	roots []int      // each level's popup, by box index
}

type menuInfo struct {
	level, index int
	item         *MenuItem
}

// tipState is the tooltip waited for or showing.
type tipState struct {
	key   string
	shown bool
	from  int // its boxes', when shown
}

func (t *Tree) menuItems() []MenuItem {
	m := t.menu
	b := t.byKey[m.owner]
	if b == nil {
		return nil
	}
	if m.ctx {
		return b.n.ContextMenu
	}
	return b.n.Menu
}

// openMenu opens owner's menu (a context menu at p), its first item
// focused if keys opened it.
func (t *Tree) openMenu(owner *box, ctx bool, at paint.Rect, keys bool) {
	t.menu = &menuState{owner: owner.key, ctx: ctx, at: at}
	t.open = ""
	t.hideTip()
	t.refresh()
	if keys {
		t.focusMenuItem(0, 0)
	}
}

// closeMenu closes the menu, focusing its owner if focus was in it.
func (t *Tree) closeMenu() []image.Rectangle {
	m := t.menu
	if m == nil {
		return nil
	}
	t.menu = nil
	if fb := t.byKey[t.focus]; fb == nil || fb.menu != nil {
		if ob := t.byKey[m.owner]; ob != nil && ob.focusable {
			t.focus = m.owner
		} else {
			t.focus = ""
		}
	}
	t.refresh()
	return nil
}

// menuClick is a menu button's own click: it opens or closes.
func (t *Tree) menuClick(key string) func() {
	return func() {
		b := t.byKey[key]
		if b == nil {
			return
		}
		if t.menu != nil && t.menu.owner == key {
			t.closeMenu()
			return
		}
		t.openMenu(b, false, b.rect, false)
	}
}

// buildMenus lays out the open menu's levels over everything.
func (t *Tree) buildMenus() {
	m := t.menu
	if m == nil {
		return
	}
	m.roots = m.roots[:0]
	items := t.menuItems()
	if len(items) == 0 {
		t.menu = nil
		return
	}
	if !m.ctx {
		m.at = t.byKey[m.owner].rect
	}
	for level := 0; ; level++ {
		t.buildMenuLevel(level, items)
		if level >= len(m.path) {
			return
		}
		i := m.path[level]
		if i < 0 || i >= len(items) || len(items[i].Items) == 0 || items[i].Disabled {
			m.path = m.path[:level]
			return
		}
		items = items[i].Items
	}
}

func (t *Tree) buildMenuLevel(level int, items []MenuItem) {
	m := t.menu
	size := t.FontSize()
	list := &Node{Type: "scroll"}
	for i := range items {
		it := &items[i]
		if it.Separator {
			list.Children = append(list.Children, &Node{Type: "menusep"})
			continue
		}
		o := &Node{Type: "menuitem", Text: it.Text, Props: Props{Size: size}}
		if !it.Disabled {
			lv, idx := level, i
			o.OnClick = func() { t.chooseMenuItem(lv, idx) }
		}
		o.menuInfo = &menuInfo{level: level, index: i, item: it}
		list.Children = append(list.Children, o)
	}
	popup := &Node{Type: "popup", Children: []*Node{list}, Props: Props{
		MinWidth: layout.Length(160), MaxHeight: layout.Length(max(t.h-16, 40))}}
	from := len(t.boxes)
	m.roots = append(m.roots, from)
	ln := t.build(popup, nil, "menu/"+string(rune('0'+level)))
	layout.Compute(ln, t.w, t.h)
	w, h := ln.Layout.W, ln.Layout.H
	var x, y float32
	if level == 0 {
		at := m.at
		x, y = at.X0, at.Y1+4
		if m.ctx {
			y = at.Y1
		}
		if y+h > t.h-4 { // no room below: above
			if m.ctx {
				y = at.Y0 - h
			} else {
				y = at.Y0 - 4 - h
			}
		}
	} else {
		// Beside the item that opened it: right, or left with no room.
		parent := t.boxes[m.roots[level-1]]
		ib := t.menuItemBox(level-1, m.path[level-1])
		x, y = parent.rect.X1-4, parent.rect.Y0
		if ib != nil {
			y = ib.rect.Y0 - 5
		}
		if x+w > t.w-4 {
			x = parent.rect.X0 - w + 4
		}
	}
	ln.Layout.X = max(4, min(x, t.w-w-4))
	ln.Layout.Y = max(4, min(y, t.h-h-4))
	t.place()
}

// menuItemBox is the item at index on level, laid out.
func (t *Tree) menuItemBox(level, index int) *box {
	for _, b := range t.menuBoxes(level) {
		if b.menu.index == index {
			return b
		}
	}
	return nil
}

// menuBoxes are a level's items, in order.
func (t *Tree) menuBoxes(level int) []*box {
	m := t.menu
	if m == nil || level >= len(m.roots) {
		return nil
	}
	end := len(t.boxes)
	if level+1 < len(m.roots) {
		end = m.roots[level+1]
	}
	var out []*box
	for _, b := range t.boxes[m.roots[level]:end] {
		if b.menu != nil && b.menu.level == level {
			out = append(out, b)
		}
	}
	return out
}

// inMenu is whether p is on an open menu.
func (t *Tree) inMenu(p image.Point) bool {
	if t.menu == nil {
		return false
	}
	for _, r := range t.menu.roots {
		if t.boxes[r].rect.Contains(p) {
			return true
		}
	}
	return false
}

// chooseMenuItem: a submenu opens (keys go into it), or the menu closes
// and the item's OnClick runs.
func (t *Tree) chooseMenuItem(level, index int) {
	b := t.menuItemBox(level, index)
	if b == nil {
		return
	}
	if len(b.menu.item.Items) > 0 {
		t.setMenuPath(level, index)
		t.focusMenuItem(level+1, 0)
		return
	}
	f := b.menu.item.OnClick
	t.closeMenu()
	if f != nil {
		f()
	}
}

// setMenuPath shows index's submenu at level (or, -1, none past it).
func (t *Tree) setMenuPath(level, index int) {
	m := t.menu
	path := append([]int{}, m.path[:min(level, len(m.path))]...)
	if index >= 0 {
		path = append(path, index)
	}
	if equalInts(path, m.path) {
		return
	}
	m.path = path
	t.refresh()
}

func equalInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// focusMenuItem focuses the first item that can be chosen on level from
// position at (counting the level's items).
func (t *Tree) focusMenuItem(level, at int) {
	bs := t.menuBoxes(level)
	for i := at; i < len(bs); i++ {
		if bs[i].focusable {
			t.focus = bs[i].key
			return
		}
	}
}

// menuHover opens the submenu under the pointer, or closes the one past
// the item it's on; over another menu button in the same menubar, that
// one's menu opens instead.
func (t *Tree) menuHover(b *box) {
	m := t.menu
	if m == nil || b == nil {
		return
	}
	if b.menu != nil {
		if len(b.menu.item.Items) > 0 && !b.menu.item.Disabled {
			t.setMenuPath(b.menu.level, b.menu.index)
		} else {
			t.setMenuPath(b.menu.level, -1)
		}
		if t.focus != "" && t.byKey[t.focus] != nil && t.byKey[t.focus].menu != nil {
			t.focus = b.key
		}
		return
	}
	ob := t.byKey[m.owner]
	if !m.ctx && ob != nil && b != ob && len(b.n.Menu) > 0 && b.parent == ob.parent && ob.parent != nil && ob.parent.n.Type == "menubar" {
		keys := t.byKey[t.focus] != nil && t.byKey[t.focus].menu != nil
		t.openMenu(b, false, b.rect, keys)
		if !keys {
			t.focus = b.key
		}
	}
}

// menuKey handles keys while a menu is open; it takes them all but Tab.
func (t *Tree) menuKey(k input.Key) (dirty []image.Rectangle, call func(), handled bool) {
	m := t.menu
	if m == nil {
		return nil, nil, false
	}
	fb := t.byKey[t.focus]
	if fb == nil || fb.menu == nil { // focus on the button: Down, Enter or space go in
		switch {
		case k.Code == input.KeyDown || k.Code == input.KeyEnter || k.Code == input.KeyChar && k.Rune == ' ':
			t.focusMenuItem(0, 0)
			return t.restate(m.owner, t.focus), nil, true
		case k.Code == input.KeyEsc:
			return t.closeMenu(), nil, true
		case k.Code == input.KeyTab || k.Code == input.KeyBackTab:
			t.closeMenu()
			return nil, nil, false
		}
		return nil, nil, true
	}
	level, mi := fb.menu.level, fb.menu
	old := t.focus
	switch {
	case k.Code == input.KeyUp || k.Code == input.KeyDown:
		bs := t.menuBoxes(level)
		step := 1
		if k.Code == input.KeyUp {
			step = -1
		}
		at := 0
		for i, b := range bs {
			if b == fb {
				at = i
			}
		}
		for n := 1; n <= len(bs); n++ {
			c := bs[((at+step*n)%len(bs)+len(bs))%len(bs)]
			if c.focusable {
				t.focus = c.key
				break
			}
		}
		t.setMenuPath(level, -1)
	case k.Code == input.KeyRight:
		if len(mi.item.Items) > 0 && !mi.item.Disabled {
			t.setMenuPath(level, mi.index)
			t.focusMenuItem(level+1, 0)
		} else if ob := t.byKey[m.owner]; !m.ctx && ob != nil && ob.parent != nil && ob.parent.n.Type == "menubar" {
			t.menuBarStep(ob, 1)
		}
	case k.Code == input.KeyLeft:
		if level > 0 {
			t.setMenuPath(level-1, -1)
			if b := t.menuItemBox(level-1, m.path[level-1]); b != nil {
				t.focus = b.key
			}
		} else if ob := t.byKey[m.owner]; !m.ctx && ob != nil && ob.parent != nil && ob.parent.n.Type == "menubar" {
			t.menuBarStep(ob, -1)
		}
	case k.Code == input.KeyEsc:
		if level > 0 {
			t.setMenuPath(level-1, -1)
			if b := t.menuItemBox(level-1, m.path[level-1]); b != nil {
				t.focus = b.key
			}
		} else {
			return t.closeMenu(), nil, true
		}
	case k.Code == input.KeyEnter || k.Code == input.KeyChar && k.Rune == ' ' && k.Mods == 0:
		if fb.n.OnClick != nil {
			return nil, fb.n.OnClick, true
		}
	case k.Code == input.KeyTab || k.Code == input.KeyBackTab:
		t.closeMenu()
		return nil, nil, true
	case k.Code == input.KeyChar && k.Mods&^input.Shift == 0:
		// The next item starting with the letter.
		bs := t.menuBoxes(level)
		at := 0
		for i, b := range bs {
			if b == fb {
				at = i
			}
		}
		want := unicode.ToLower(k.Rune)
		for n := 1; n <= len(bs); n++ {
			c := bs[(at+n)%len(bs)]
			r, _ := utf8.DecodeRuneInString(strings.TrimSpace(c.n.Text))
			if c.focusable && unicode.ToLower(r) == want {
				t.focus = c.key
				break
			}
		}
	}
	if t.menu != nil {
		return t.restate(old, t.focus), nil, true
	}
	return nil, nil, true
}

// menuBarStep opens the menu of the next menu button along ob's bar.
func (t *Tree) menuBarStep(ob *box, step int) {
	var bs []*box
	for _, b := range t.boxes {
		if b.parent == ob.parent && len(b.n.Menu) > 0 {
			bs = append(bs, b)
		}
	}
	for i, b := range bs {
		if b == ob {
			next := bs[((i+step)%len(bs)+len(bs))%len(bs)]
			t.openMenu(next, false, next.rect, true)
			return
		}
	}
}

// contextAt is the innermost node at p with a context menu, in the
// layer that takes the pointer.
func (t *Tree) contextAt(p image.Point) *box {
	for i := len(t.boxes) - 1; i >= t.layerFrom(); i-- {
		b := t.boxes[i]
		if len(b.n.ContextMenu) > 0 && b.rect.Contains(p) && b.clip.Contains(p) {
			return b
		}
	}
	return nil
}

// contextKey opens the focused node's context menu (the menu key,
// shift+F10), or its nearest holder's.
func (t *Tree) contextKey(k input.Key) bool {
	if !(k.Code == input.KeyMenu || k.Code == input.KeyF && k.F == 10 && k.Mods&input.Shift != 0) {
		return false
	}
	for b := t.byKey[t.focus]; b != nil; b = b.parent {
		if len(b.n.ContextMenu) > 0 {
			r := b.rect
			t.openMenu(b, true, paint.Rect{X0: r.X0 + 8, Y0: r.Y1, X1: r.X0 + 8, Y1: r.Y1}, true)
			return true
		}
	}
	return false
}

// Tooltips.

// tipAt is the innermost node at p with a tooltip.
func (t *Tree) tipAt(p image.Point) *box {
	if t.inMenu(p) || t.inPopup(p) {
		return nil
	}
	end := len(t.boxes)
	if t.tip.shown && t.tip.from > 0 {
		end = t.tip.from
	}
	for i := end - 1; i >= t.layerFrom(); i-- {
		b := t.boxes[i]
		if b.n.Props.Tooltip != "" && b.rect.Contains(p) && b.clip.Contains(p) {
			return b
		}
	}
	return nil
}

// tipHover waits to show the tooltip of the node under the pointer.
func (t *Tree) tipHover(p image.Point) {
	b := t.tipAt(p)
	key := ""
	if b != nil {
		key = b.key
	}
	if key == t.tip.key {
		return
	}
	t.hideTip()
	t.tip.key = key
	if key == "" || t.After == nil || t.menu != nil {
		return
	}
	t.After(TipDelay, func() {
		if t.tip.key == key && !t.tip.shown && t.byKey[key] != nil && t.menu == nil {
			t.tip.shown = true
			t.refresh()
		}
	})
}

// hideTip takes the tooltip away (it's waited for again only after the
// pointer leaves the node).
func (t *Tree) hideTip() {
	if t.tip.shown {
		t.tip.shown = false
		t.refresh()
	}
}

// buildTip lays out the tooltip showing: below its node, or above with
// no room there.
func (t *Tree) buildTip() {
	t.tip.from = 0
	if !t.tip.shown {
		return
	}
	b := t.byKey[t.tip.key]
	if b == nil || b.n.Props.Tooltip == "" {
		t.tip = tipState{}
		return
	}
	size := t.FontSize() * 0.9
	n := &Node{Type: "tooltip", Children: []*Node{{Type: "label", Text: b.n.Props.Tooltip, Props: Props{Size: size}}},
		Props: Props{MaxWidth: layout.Length(min(360, t.w-16))}}
	t.tip.from = len(t.boxes)
	ln := t.build(n, nil, "tooltip")
	layout.Compute(ln, t.w, t.h)
	w, h := ln.Layout.W, ln.Layout.H
	x := min(max(float32(t.pointer.X)-w/2, (b.rect.X0+b.rect.X1)/2-w/2), t.w-w-4)
	if b.rect.X1-b.rect.X0 > 2*w { // a wide node: by the pointer
		x = min(float32(t.pointer.X)-w/2, t.w-w-4)
	}
	y := b.rect.Y1 + 6
	if y+h > t.h-4 {
		y = b.rect.Y0 - 6 - h
	}
	ln.Layout.X, ln.Layout.Y = max(4, x), max(4, y)
	t.place()
}

// paintMenu draws the menu and tooltip types; it reports whether b was
// one.
func (t *Tree) paintMenu(dst *image.RGBA, b *box, in paint.Rect) bool {
	n, th := b.n, t.Theme
	switch n.Type {
	case "menubutton":
		hover, press := b.key == t.hover, b.key == t.press
		open := t.menu != nil && t.menu.owner == b.key
		flat := b.parent != nil && b.parent.n.Type == "menubar"
		fill := or(n.Props.BG, th.Button)
		switch {
		case open:
			fill = th.ButtonHover
		case press:
			fill = mix(fill, th.BG, 0.3)
		case hover:
			fill = th.ButtonHover
		}
		if flat {
			if open || hover {
				paint.Box{Radius: 6, Fill: fill}.Draw(dst, b.rect)
			}
		} else {
			paint.Box{Radius: or(n.Props.Radius, 8), Fill: fill, Border: or(n.Props.Border, th.Line), BorderW: 1}.Draw(dst, b.rect)
		}
		f := b.face
		mid := (in.Y0 + in.Y1) / 2
		fg := or(n.Props.Color, th.FG)
		f.Draw(dst, in.X0, mid+(f.Ascent-f.Descent)/2, n.Text, fg)
		if !flat {
			f.Draw(dst, in.X1-f.Advance("▾"), mid+(f.Ascent-f.Descent)/2, "▾", th.Dim)
		}
	case "menuitem":
		mi := b.menu
		it := mi.item
		open := t.menu != nil && mi.level < len(t.menu.path) && t.menu.path[mi.level] == mi.index
		if !it.Disabled && (b.key == t.hover || b.key == t.focus || open) {
			paint.Box{Radius: 6, Fill: th.ButtonHover}.Draw(dst, b.rect)
		}
		f := b.face
		fg, dim := th.FG, th.Dim
		if it.Disabled {
			fg, dim = mix(th.Panel, th.Dim, 0.7), mix(th.Panel, th.Dim, 0.5)
		}
		y := in.Y0 + f.Ascent
		check := f.Advance("✓") + f.Size()*0.5
		if it.Checked {
			f.Draw(dst, in.X0, y, "✓", th.Accent)
		}
		right := in.X1
		if len(it.Items) > 0 {
			right -= f.Advance("›")
			f.Draw(dst, right, y, "›", dim)
			right -= f.Size() * 0.6
		} else if it.Key != "" {
			k := keyLabel(it.Key)
			right -= f.Advance(k)
			f.Draw(dst, right, y, k, dim)
			right -= f.Size()
		}
		f.Draw(clipTo(dst, paint.Rect{X0: in.X0, Y0: b.rect.Y0, X1: right, Y1: b.rect.Y1}), in.X0+check, y, n.Text, fg)
	case "menusep":
		y := (b.rect.Y0 + b.rect.Y1) / 2
		paint.FillRect(dst, paint.Rect{X0: b.rect.X0 + 6, Y0: y, X1: b.rect.X1 - 6, Y1: y + 1}, th.Line)
	case "tooltip":
		paint.Box{Radius: 6, Fill: mix(th.Panel, th.FG, 0.08), Border: th.Line, BorderW: 1}.Draw(dst, b.rect)
	case "menubar":
		paint.FillRect(dst, b.rect, or(n.Props.BG, th.Panel))
		paint.FillRect(dst, paint.Rect{X0: b.rect.X0, Y0: b.rect.Y1 - 1, X1: b.rect.X1, Y1: b.rect.Y1}, th.Line)
	default:
		return false
	}
	return true
}

// keyLabel is a shortcut as a menu shows it: "ctrl+shift+s" as
// "Ctrl+Shift+S".
func keyLabel(k string) string {
	parts := strings.Split(k, "+")
	for i, p := range parts {
		if p == "" {
			parts[i] = "+"
			continue
		}
		r, size := utf8.DecodeRuneInString(p)
		parts[i] = string(unicode.ToUpper(r)) + p[size:]
	}
	return strings.Join(parts, "+")
}

// buildMenuNode sets up the menu types; it reports whether n was one.
func (t *Tree) buildMenuNode(b *box, n *Node, s *layout.Style, size float32) bool {
	switch n.Type {
	case "menubutton":
		b.face = t.face(n, size)
		f := b.face
		flat := b.parent != nil && b.parent.n.Type == "menubar"
		b.ln.Measure = func(known [2]float32, _ [2]layout.AvailableSpace) [2]float32 {
			w := f.Advance(n.Text)
			if !flat {
				w += f.Advance("▾") + size*0.6
			}
			return [2]float32{w + 1, f.LineHeight}
		}
		pad := size
		if flat {
			pad = size * 0.7
		}
		s.Padding = layout.Edges{Left: pad, Right: pad, Top: size * 0.4, Bottom: size * 0.4}
		s.AlignSelf = layout.AlignStart
	case "menubar":
		s.Direction = layout.Row
		s.Gap = [2]float32{2, 2}
		s.Padding = layout.Edges{Left: 6, Right: 6, Top: 3, Bottom: 4}
		s.AlignItems = layout.AlignCenter
	case "menuitem":
		b.face = t.face(n, size)
		f := b.face
		it := n.menuInfo.item
		b.ln.Measure = func(known [2]float32, _ [2]layout.AvailableSpace) [2]float32 {
			w := f.Advance("✓") + f.Size()*0.5 + f.Advance(n.Text)
			if len(it.Items) > 0 {
				w += f.Size()*1.6 + f.Advance("›")
			} else if it.Key != "" {
				w += f.Size()*2 + f.Advance(keyLabel(it.Key))
			}
			return [2]float32{w + 1, f.LineHeight}
		}
		s.Padding = layout.Edges{Left: size * 0.6, Right: size * 0.7, Top: size * 0.3, Bottom: size * 0.3}
	case "menusep":
		s.Size[1] = layout.Length(9)
	case "tooltip":
		s.Direction = layout.Column
		s.Padding = layout.Edges{Left: 9, Right: 9, Top: 5, Bottom: 6}
	default:
		return false
	}
	return true
}

// Overlays are the open menu's levels and the tooltip showing, as built:
// for tests, which look for their text.
func (t *Tree) Overlays() []*Node {
	var out []*Node
	if t.menu != nil {
		for _, r := range t.menu.roots {
			out = append(out, t.boxes[r].n)
		}
	}
	if t.tip.shown && t.tip.from > 0 {
		out = append(out, t.boxes[t.tip.from].n)
	}
	return out
}
