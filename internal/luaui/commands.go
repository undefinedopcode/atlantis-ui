package luaui

import (
	"fmt"
	"sort"
	"strings"
	"unicode"

	lua "github.com/undefinedopcode/gopher-lua"

	"github.com/undefinedopcode/atlantis-ui/internal/input"
	"github.com/undefinedopcode/atlantis-ui/internal/layout"
	"github.com/undefinedopcode/atlantis-ui/internal/ui"
)

// Commands: ui.run{commands = {{"Name", key = "ctrl+s", run = fn,
// detail = "..."}, ...}} (or a function giving them, asked each time).
// Each one's key runs it (keys with ctrl or alt even while typing in an
// input), and the palette (ctrl+k, or ctrl+shift+p; ui.palette() too)
// finds them by name.

type command struct {
	name, key, detail string
	run               *lua.LFunction
}

type palette struct {
	query   string
	sel     int
	matches []command
}

var paletteKeys = []string{"ctrl+k", "ctrl+P"}

// commandList is the script's commands now.
func (a *App) commandList() ([]command, error) {
	v := a.commands
	if f, ok := v.(*lua.LFunction); ok {
		out := a.call(f, 1)
		if out == nil {
			return nil, nil
		}
		v = out[0]
	}
	list, ok := v.(*lua.LTable)
	if !ok {
		return nil, nil
	}
	var cmds []command
	for i := 1; i <= list.MaxN(); i++ {
		t, ok := list.RawGetInt(i).(*lua.LTable)
		if !ok {
			return nil, fmt.Errorf("commands: each is {\"name\", key = ..., run = fn}")
		}
		c := command{name: lua.LVAsString(t.RawGetInt(1)), detail: lua.LVAsString(t.RawGetString("detail"))}
		if s := t.RawGetString("name"); s != lua.LNil {
			c.name = lua.LVAsString(s)
		}
		c.run, _ = t.RawGetString("run").(*lua.LFunction)
		if c.name == "" || c.run == nil {
			return nil, fmt.Errorf("commands: command %d wants a name and run = fn", i)
		}
		if k := t.RawGetString("key"); k != lua.LNil {
			key, err := normalKey(lua.LVAsString(k))
			if err != nil {
				return nil, fmt.Errorf("commands: %s: %w", c.name, err)
			}
			c.key = key
		}
		cmds = append(cmds, c)
	}
	return cmds, nil
}

// normalKey writes a key as KeyName does: "Ctrl+Shift+P" is "ctrl+P".
func normalKey(spec string) (string, error) {
	parts := strings.Split(spec, "+")
	if strings.HasSuffix(spec, "++") || spec == "+" { // the plus key itself
		parts = append(parts[:len(parts)-2], "+")
	}
	var ctrl, alt, super, shift bool
	for _, m := range parts[:len(parts)-1] {
		switch strings.ToLower(strings.TrimSpace(m)) {
		case "ctrl", "control", "c":
			ctrl = true
		case "alt", "option", "meta", "m":
			alt = true
		case "super", "cmd", "command", "win":
			super = true
		case "shift", "s":
			shift = true
		default:
			return "", fmt.Errorf("key %q: no modifier %q", spec, m)
		}
	}
	k := parts[len(parts)-1]
	if r := []rune(k); len(r) == 1 && unicode.IsLetter(r[0]) {
		if shift {
			k, shift = string(unicode.ToUpper(r[0])), false
		} else if !shift && (ctrl || alt || super) {
			k = strings.ToLower(k)
		}
	} else if len([]rune(k)) > 1 {
		k = strings.ToLower(k)
	}
	var b strings.Builder
	if ctrl {
		b.WriteString("ctrl+")
	}
	if alt {
		b.WriteString("alt+")
	}
	if super {
		b.WriteString("super+")
	}
	if shift && len([]rune(k)) > 1 {
		b.WriteString("shift+")
	}
	b.WriteString(k)
	return b.String(), nil
}

// prettyKey is a key as the palette shows it: "Ctrl+Shift+P".
func prettyKey(k string) string {
	parts := strings.Split(k, "+")
	if strings.HasSuffix(k, "++") {
		parts = append(parts[:len(parts)-2], "+")
	}
	last := parts[len(parts)-1]
	if r := []rune(last); len(r) == 1 && unicode.IsUpper(r[0]) {
		parts = append(parts[:len(parts)-1], "shift", last)
	}
	for i, p := range parts {
		if len(p) > 1 {
			parts[i] = strings.ToUpper(p[:1]) + p[1:]
		} else {
			parts[i] = strings.ToUpper(p)
		}
	}
	return strings.Join(parts, "+")
}

// fuzzy scores name for query: its letters in order, more for runs and
// word starts; -1 if they aren't all there.
func fuzzy(query, name string) int {
	q := []rune(strings.ToLower(query))
	n := []rune(strings.ToLower(name))
	if len(q) == 0 {
		return 0
	}
	score, qi, last := 0, 0, -2
	for i := 0; i < len(n) && qi < len(q); i++ {
		if n[i] != q[qi] {
			continue
		}
		s := 1
		if i == last+1 {
			s += 5
		}
		if i == 0 || !unicode.IsLetter(n[i-1]) && !unicode.IsDigit(n[i-1]) {
			s += 8
		}
		if i == 0 {
			s += 4
		}
		score += s
		last = i
		qi++
	}
	if qi < len(q) {
		return -1
	}
	return score*10 - len(n)
}

func (a *App) openPalette() {
	cmds, err := a.commandList()
	if err != nil {
		a.fail(err)
		return
	}
	if len(cmds) == 0 {
		return
	}
	a.pal = &palette{}
	a.filter(cmds)
	a.rerender()
}

func (a *App) filter(cmds []command) {
	p := a.pal
	type scored struct {
		c     command
		score int
	}
	var out []scored
	for _, c := range cmds {
		if s := fuzzy(p.query, c.name); s >= 0 {
			out = append(out, scored{c, s})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].score > out[j].score })
	p.matches = p.matches[:0]
	for _, s := range out {
		p.matches = append(p.matches, s.c)
	}
	p.sel = min(p.sel, max(len(p.matches)-1, 0))
}

func (a *App) closePalette() {
	a.pal = nil
	a.rerender()
}

func (a *App) runCommand(c command) {
	a.pal = nil
	a.call(c.run, 0)
	a.rerender()
}

// paletteNode is the palette, as a dialog.
func (a *App) paletteNode() *ui.Node {
	p := a.pal
	th := a.tree.Theme
	pad := func(l, r, t, b float32) *layout.Edges { return &layout.Edges{Left: l, Right: r, Top: t, Bottom: b} }
	gap := func(g float32) *[2]float32 { return &[2]float32{g, g} }
	sel := th.Button
	rows := &ui.Node{Type: "column", Props: ui.Props{Gap: gap(2)}}
	for i, c := range p.matches {
		c := c
		row := &ui.Node{Type: "row", ID: fmt.Sprintf("__palette.%d", i), OnClick: func() { a.runCommand(c) },
			Props: ui.Props{Padding: pad(10, 10, 7, 7), Gap: gap(12), Align: "center", Radius: ptr(float32(6))}}
		if i == p.sel {
			row.Props.BG = &sel
		}
		name := &ui.Node{Type: "column", Props: ui.Props{Grow: ptr(float32(1)), MinWidth: layout.Length(0)},
			Children: []*ui.Node{{Type: "label", Text: c.name, Props: ui.Props{NoWrap: true}}}}
		if c.detail != "" {
			name.Children = append(name.Children, &ui.Node{Type: "label", Text: c.detail, Props: ui.Props{Style: "dim", NoWrap: true}})
		}
		row.Children = append(row.Children, name)
		if c.key != "" {
			row.Children = append(row.Children, &ui.Node{Type: "label", Text: prettyKey(c.key), Props: ui.Props{Style: "dim", NoWrap: true}})
		}
		rows.Children = append(rows.Children, row)
	}
	if len(p.matches) == 0 {
		rows.Children = append(rows.Children, &ui.Node{Type: "label", Text: "No command matches.",
			Props: ui.Props{Style: "dim", Padding: pad(10, 10, 8, 8)}})
	}
	q := p.query
	input := &ui.Node{Type: "input", ID: "__palette", Props: ui.Props{Value: &q, Placeholder: "Run a command…"},
		OnChange: func(s string) {
			p.query, p.sel = s, 0
			if cmds, err := a.commandList(); err == nil {
				a.filter(cmds)
			}
			a.rerender()
		},
		OnSubmit: func(string) {
			if p.sel < len(p.matches) {
				a.runCommand(p.matches[p.sel])
			}
		}}
	return &ui.Node{Type: "dialog", ID: "__palette.dialog", OnClose: a.closePalette,
		Props: ui.Props{Placement: "top", Width: layout.Length(min(560, a.tree.Width()-40)),
			Padding: pad(10, 10, 10, 10), Gap: gap(8)},
		Children: []*ui.Node{input, {Type: "scroll", ID: "__palette.list", Props: ui.Props{MaxHeight: layout.Length(360)},
			Children: []*ui.Node{rows}}}}
}

func ptr[T any](v T) *T { return &v }

// paletteKey handles a key while the palette shows: up and down choose.
func (a *App) paletteKey(k input.Key) bool {
	p := a.pal
	step := 0
	switch k.Code {
	case input.KeyUp:
		step = -1
	case input.KeyDown:
		step = 1
	case input.KeyPageUp:
		step = -8
	case input.KeyPageDown:
		step = 8
	default:
		return false
	}
	if n := len(p.matches); n > 0 {
		p.sel = min(max(p.sel+step, 0), n-1)
		a.rerender()
		for _, r := range a.tree.RevealID(fmt.Sprintf("__palette.%d", p.sel)) {
			if a.h != nil {
				a.h.Invalidate(r)
			}
		}
	}
	return true
}

// shortcut runs the command whose key is name, if one is: while typing,
// only keys with ctrl, alt or super.
func (a *App) shortcut(name string) bool {
	if a.commands == nil || name == "" {
		return false
	}
	if a.tree.Typing() && !isChord(name) {
		return false
	}
	cmds, err := a.commandList()
	if err != nil {
		a.fail(err)
		return true
	}
	for _, c := range cmds {
		if c.key == name {
			a.call(c.run, 0)
			a.rerender()
			return true
		}
	}
	for _, k := range paletteKeys {
		if name == k && len(cmds) > 0 {
			if a.pal != nil { // the same key closes it
				a.closePalette()
			} else {
				a.openPalette()
			}
			return true
		}
	}
	return false
}

// isChord is whether a key is held with ctrl, alt or super: a shortcut
// even while typing.
func isChord(name string) bool {
	return strings.HasPrefix(name, "ctrl+") || strings.HasPrefix(name, "alt+") || strings.HasPrefix(name, "super+")
}
