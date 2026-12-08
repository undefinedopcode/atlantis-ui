package luaui

import (
	"time"

	lua "github.com/undefinedopcode/gopher-lua"

	"github.com/undefinedopcode/atlantis-ui/internal/ui"
)

// toast is one of ui.toast's messages, while it shows.
type toast struct {
	ui.Toast
	gone bool
}

// maxToasts is how many show at once; older ones go first.
const maxToasts = 5

// toastFn is ui.toast(text, {title, kind, duration}): a message in the
// corner for duration ms (4000; 0 keeps it until pressed), returning a
// handle with close().
func (a *App) toastFn(L *lua.LState) int {
	ts := &toast{Toast: ui.Toast{Text: L.CheckString(1)}}
	ms := 4000.0
	if o, ok := L.Get(2).(*lua.LTable); ok {
		ts.Title = lua.LVAsString(o.RawGetString("title"))
		ts.Kind = lua.LVAsString(o.RawGetString("kind"))
		if d, ok := o.RawGetString("duration").(lua.LNumber); ok {
			ms = float64(d)
		}
	} else if L.GetTop() >= 2 && L.Get(2) != lua.LNil {
		L.ArgError(2, "want options: {title = ..., kind = ..., duration = ms}")
	}
	closeIt := func() {
		if ts.gone {
			return
		}
		ts.gone = true
		for i, x := range a.toasts {
			if x == ts {
				a.toasts = append(a.toasts[:i], a.toasts[i+1:]...)
				break
			}
		}
	}
	ts.OnClose = func() { closeIt(); a.rerender() }
	a.toasts = append(a.toasts, ts)
	if len(a.toasts) > maxToasts {
		a.toasts[0].gone = true
		a.toasts = a.toasts[1:]
	}
	if ms > 0 {
		expire := func() {
			if !ts.gone {
				ts.OnClose()
			}
		}
		d := time.Duration(ms * float64(time.Millisecond))
		if a.h != nil || a.clock != nil {
			a.after(d, expire)
		} else {
			a.timers = append(a.timers, func() { a.after(d, expire) })
		}
	}
	// Shown by the render after the handler that made it.
	handle := L.NewTable()
	handle.RawSetString("close", L.NewFunction(func(L *lua.LState) int { ts.OnClose(); return 0 }))
	L.Push(handle)
	return 1
}

// toastList is the toasts for the tree.
func (a *App) toastList() []ui.Toast {
	out := make([]ui.Toast, len(a.toasts))
	for i, ts := range a.toasts {
		out[i] = ts.Toast
	}
	return out
}
