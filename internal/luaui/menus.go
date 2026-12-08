package luaui

// ui.menu{"File", items = {...}}, ui.menubar{menu, menu, ...},
// context_menu = {...} and tooltip = "..." on any node.
//
// An item is {"Open", key = "ctrl+o", on_click = fn}, with disabled,
// checked, and items for a submenu; "-" is a separator; {command =
// "Save"} takes a command's name, key and run from ui.run's commands.
// The keys of a menubar's or menu button's items work while it shows
// (as commands' do); a context menu's are only shown.

import (
	"fmt"

	lua "github.com/undefinedopcode/gopher-lua"

	"github.com/undefinedopcode/atlantis-ui/internal/ui"
)

// menuItems reads a list of items; bind adds their keys to the app's
// for this render.
func (a *App) menuItems(v lua.LValue, where string, bind bool) ([]ui.MenuItem, error) {
	list, ok := v.(*lua.LTable)
	if !ok {
		return nil, fmt.Errorf("%s: want a list of items: {\"Open\", key = ..., on_click = ...}, \"-\", ...", where)
	}
	var cmds []command
	var out []ui.MenuItem
	for i := 1; i <= list.MaxN(); i++ {
		w := fmt.Sprintf("%s[%d]", where, i)
		switch e := list.RawGetInt(i).(type) {
		case lua.LString:
			if e == "-" {
				out = append(out, ui.MenuItem{Separator: true})
			} else {
				out = append(out, ui.MenuItem{Text: string(e), Disabled: true})
			}
		case *lua.LTable:
			it := ui.MenuItem{Text: lua.LVAsString(e.RawGetInt(1))}
			if s, ok := e.RawGetString("text").(lua.LString); ok {
				it.Text = string(s)
			}
			it.Key = lua.LVAsString(e.RawGetString("key"))
			it.Disabled = lua.LVAsBool(e.RawGetString("disabled"))
			it.Checked = lua.LVAsBool(e.RawGetString("checked"))
			if name, ok := e.RawGetString("command").(lua.LString); ok {
				if cmds == nil {
					var err error
					if cmds, err = a.commandList(); err != nil {
						return nil, err
					}
				}
				found := false
				for _, c := range cmds {
					if c.name == string(name) {
						if it.Text == "" {
							it.Text = c.name
						}
						if it.Key == "" {
							it.Key = c.key
						}
						it.OnClick = a.callback(c.run)
						found = true
						break
					}
				}
				if !found {
					return nil, fmt.Errorf("%s: no command %q in ui.run's commands", w, string(name))
				}
			}
			if f, ok := e.RawGetString("on_click").(*lua.LFunction); ok {
				it.OnClick = a.callback(f)
			}
			if sub := e.RawGetString("items"); sub != lua.LNil {
				items, err := a.menuItems(sub, w+".items", bind)
				if err != nil {
					return nil, err
				}
				it.Items = items
			}
			if it.Text == "" {
				return nil, fmt.Errorf("%s: an item without text", w)
			}
			if bind && it.Key != "" && it.OnClick != nil && !it.Disabled && len(it.Items) == 0 {
				if _, taken := a.menuKeys[it.Key]; !taken {
					a.menuKeys[it.Key] = it.OnClick
				}
			}
			out = append(out, it)
		default:
			return nil, fmt.Errorf("%s: an item is a table, or \"-\"", w)
		}
	}
	return out, nil
}

// menuShortcut runs the shown menu item bound to name, if there is one.
func (a *App) menuShortcut(name string) bool {
	f := a.menuKeys[name]
	if f == nil || a.tree.MenuOpen() {
		return false
	}
	if a.tree.Typing() && !isChord(name) {
		return false
	}
	f()
	return true
}
