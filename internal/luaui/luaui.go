// Package luaui runs a UI written in Lua, on atlantis's gopher-lua (Lua
// 5.1 as Rex has it). A script describes its UI with the ui module and
// hands a render function to ui.run; render is called again after every
// handler and timer, and the tree repaints what changed.
//
//	local ui = require("ui")
//	local n = 0
//	ui.run{render = function()
//	  return ui.column{padding = 24, gap = 12,
//	    ui.label{"Clicked " .. n .. " times"},
//	    ui.button{"Click", on_click = function() n = n + 1 end},
//	  }
//	end}
package luaui

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"
	"path/filepath"
	"strings"
	"sync"
	"time"

	lua "github.com/undefinedopcode/gopher-lua"

	"github.com/undefinedopcode/atlantis-ui/internal/host"
	"github.com/undefinedopcode/atlantis-ui/internal/input"
	"github.com/undefinedopcode/atlantis-ui/internal/layout"
	"github.com/undefinedopcode/atlantis-ui/internal/surface"
	"github.com/undefinedopcode/atlantis-ui/internal/ui"
)

// Options adjust how a script runs.
type Options struct {
	// Unsafe opens io and all of os; otherwise os has only time, clock,
	// date, difftime and getenv.
	Unsafe bool
	// Log takes print, io.write to stdout, and errors (nil: discarded):
	// the terminal is the UI's.
	Log io.Writer
	// NoAtlantis leaves out the atlantis module; AtlantisCmd is the
	// command it runs ("": atlantis).
	NoAtlantis  bool
	AtlantisCmd string
	// DefaultTheme keeps the built-in colours rather than the terminal's.
	DefaultTheme bool
	// Args are what followed the script on the command line: the script's
	// arg table (arg[0] is the script), and files the log module may
	// follow without Unsafe.
	Args []string
	// StateDir is where store keeps scripts' values ("": atlui in
	// $XDG_STATE_HOME, or ~/.local/state).
	StateDir string
	// Approvals is the file the user's "always" answers are kept in
	// ("": allowed.json in the config folder's atlui).
	Approvals string
	// Watch says the script reloads when saved (atlui --watch): its
	// error screen says so.
	Watch bool
}

// App is a loaded script, ready for host.Run.
type App struct {
	palette     ui.Palette
	scriptTheme *lua.LTable // ui.run's theme, applied over the terminal's
	termTheme   bool
	dir         string // the script's
	L           *lua.LState
	tree        *ui.Tree
	opts        Options
	render      *lua.LFunction
	onKey       *lua.LFunction
	h           *host.Host
	geo         surface.Geometry
	timers      []func()  // started when the host is
	clock       *simClock // Snapshot's, while it runs timers
	// Canvases: when the app started (their time), when each was last
	// drawn (by key), their metatables, and whether a frame is coming.
	started            time.Time
	lastDraw           map[string]float64
	terms              map[string]*termSource // terminal nodes' sources
	menuKeys           map[string]func()      // shown menus' items' keys, this render
	onDirty            func(image.Rectangle)  // without a host: told what changed (tests)
	onFiles            *lua.LFunction         // ui.run's: files dropped on the pane
	dropped            []string               // files dropped: readable, as if named on the command line
	canvasMT, spriteMT *lua.LTable
	frameSoon          bool
	toasts             []*toast
	path               string // the script's
	perms              perms
	loaded             bool     // its top has run
	afterAnswer        []func() // ui.after timers that fired while asking
	approvalsFile      string
	store              *store
	kept               []*kept
	commands           lua.LValue // ui.run's: a list, or a function giving one
	pal                *palette   // the command palette, while it shows
	atl                *atlantisMod
	// post runs a function on the UI loop, from any goroutine (the
	// host's Post, once it runs).
	post     func(func())
	mu       sync.Mutex
	pending  []func() // delivered before post was set
	inflight sync.WaitGroup
	stops    []func() // background work to end at Close (log follows)
	logSoon  bool     // a render after new log lines is on its way (mu)
	errMsg   string   // the last error, shown in place of the UI
}

// Load runs the script at path. It must call ui.run.
func Load(path string, o Options) (*App, error) {
	if o.Log == nil {
		o.Log = io.Discard
	}
	a := &App{tree: ui.New(), opts: o, termTheme: !o.DefaultTheme, started: time.Now(), lastDraw: map[string]float64{}, terms: map[string]*termSource{}}
	a.tree.Refresh = func() { // a select opened or closed: render again
		if a.L != nil {
			a.rerender()
		}
	}
	a.tree.After = func(d time.Duration, f func()) { // a tooltip's wait
		if a.h != nil || a.clock != nil {
			a.after(d, f)
		}
	}
	L := lua.NewState(lua.Options{SkipOpenLibs: true})
	a.L = L
	libs := []struct {
		name string
		open lua.LGFunction
	}{
		{lua.LoadLibName, lua.OpenPackage}, {lua.BaseLibName, lua.OpenBase}, {lua.TabLibName, lua.OpenTable},
		{lua.StringLibName, lua.OpenString}, {lua.MathLibName, lua.OpenMath}, {lua.CoroutineLibName, lua.OpenCoroutine},
		{lua.OsLibName, lua.OpenOs},
	}
	if o.Unsafe {
		libs = append(libs, struct {
			name string
			open lua.LGFunction
		}{lua.IoLibName, lua.OpenIo})
	}
	for _, lib := range libs {
		L.Push(L.NewFunction(lib.open))
		L.Push(lua.LString(lib.name))
		L.Call(1, 0)
	}
	a.guard()
	dir := filepath.Dir(path)
	a.dir = dir
	pkg := L.GetGlobal("package").(*lua.LTable)
	pkg.RawSetString("path", lua.LString(filepath.Join(dir, "?.lua")+";"+filepath.Join(dir, "?", "init.lua")))
	L.PreloadModule("ui", a.module)
	L.PreloadModule("proc", a.procModule)
	L.PreloadModule("log", a.logModule)
	L.PreloadModule("fs", a.fsModule)
	L.PreloadModule("json", a.jsonModule)
	L.PreloadModule("exec", a.execModule)
	L.PreloadModule("http", a.httpModule)
	L.PreloadModule("store", a.storeModule)
	a.path, a.approvalsFile = path, o.Approvals
	if !o.NoAtlantis {
		L.PreloadModule("atlantis", a.atlantisModule)
	}

	argt := L.NewTable()
	argt.RawSetInt(0, lua.LString(path))
	for i, s := range o.Args {
		argt.RawSetInt(i+1, lua.LString(s))
	}
	L.SetGlobal("arg", argt)
	if err := L.DoFile(path); err != nil {
		L.Close()
		return nil, err
	}
	if a.render == nil {
		L.Close()
		return nil, errors.New("the script didn't call ui.run")
	}
	a.loaded = true
	a.settlePerms()
	return a, nil
}

// guard keeps a script off the terminal: print and io.write go to the
// log, stdin can't be read, and os.exit quits the UI.
func (a *App) guard() {
	L := a.L
	L.SetGlobal("print", L.NewFunction(func(L *lua.LState) int {
		var parts []string
		for i := 1; i <= L.GetTop(); i++ {
			parts = append(parts, L.ToStringMeta(L.Get(i)).String())
		}
		fmt.Fprintln(a.opts.Log, strings.Join(parts, "\t"))
		return 0
	}))
	osT := L.GetGlobal("os").(*lua.LTable)
	osT.RawSetString("exit", L.NewFunction(func(L *lua.LState) int { a.quit(); return 0 }))
	if !a.opts.Unsafe {
		keep := map[string]bool{"time": true, "clock": true, "date": true, "difftime": true, "getenv": true, "exit": true}
		var drop []lua.LValue
		osT.ForEach(func(k, _ lua.LValue) {
			if !keep[lua.LVAsString(k)] {
				drop = append(drop, k)
			}
		})
		for _, k := range drop {
			osT.RawSet(k, lua.LNil)
		}
		return
	}
	ioT := L.GetGlobal("io").(*lua.LTable)
	refuse := L.NewFunction(func(L *lua.LState) int {
		L.RaiseError("stdin is the UI's input")
		return 0
	})
	ioT.RawSetString("read", refuse)
	ioT.RawSetString("lines", refuse)
	ioT.RawSetString("stdin", lua.LNil)
	ioT.RawSetString("write", L.NewFunction(func(L *lua.LState) int {
		for i := 1; i <= L.GetTop(); i++ {
			io.WriteString(a.opts.Log, L.ToStringMeta(L.Get(i)).String())
		}
		return 0
	}))
}

func (a *App) quit() {
	if a.h != nil {
		a.h.Quit()
	}
}

func (a *App) module(L *lua.LState) int {
	m := L.NewTable()
	for _, typ := range types {
		typ := typ
		m.RawSetString(typ, L.NewFunction(func(L *lua.LState) int {
			var t *lua.LTable
			switch v := L.Get(1).(type) {
			case *lua.LTable:
				t = v
			case lua.LString:
				t = L.NewTable()
				t.RawSetInt(1, v)
			case *lua.LNilType:
				t = L.NewTable()
			default:
				L.ArgError(1, "want a table (or the text)")
			}
			t.RawSetString("type", lua.LString(typ))
			L.Push(t)
			return 1
		}))
	}
	fn := func(f lua.LGFunction) *lua.LFunction { return L.NewFunction(f) }
	m.RawSetString("sprite", fn(a.spriteFn))
	m.RawSetString("run", fn(func(L *lua.LState) int {
		switch v := L.Get(1).(type) {
		case *lua.LFunction:
			a.render = v
		case *lua.LTable:
			a.render, _ = v.RawGetString("render").(*lua.LFunction)
			a.onKey, _ = v.RawGetString("on_key").(*lua.LFunction)
			a.onFiles, _ = v.RawGetString("on_files").(*lua.LFunction)
			if c := v.RawGetString("commands"); c != lua.LNil {
				a.commands = c
			}
			if th, ok := v.RawGetString("theme").(*lua.LTable); ok {
				a.scriptTheme = th
				if err := a.theme(th); err != nil {
					L.RaiseError("ui.run: theme: %s", err)
				}
			}
		}
		if a.render == nil {
			L.ArgError(1, "want a render function, or {render = fn, on_key = fn, theme = {...}}")
		}
		return 0
	}))
	m.RawSetString("quit", fn(func(L *lua.LState) int { a.quit(); return 0 }))
	m.RawSetString("every", fn(func(L *lua.LState) int { return a.timer(L, true) }))
	m.RawSetString("after", fn(func(L *lua.LState) int { return a.timer(L, false) }))
	m.RawSetString("toast", fn(a.toastFn))
	m.RawSetString("palette", fn(func(L *lua.LState) int { a.openPalette(); return 0 }))
	m.RawSetString("size", fn(func(L *lua.LState) int {
		t := L.NewTable()
		if g := a.geo; g.Cols > 0 {
			px := g.Px()
			for k, v := range map[string]int{"cols": g.Cols, "rows": g.Rows, "width": px.X, "height": px.Y,
				"cell_width": g.CellW, "cell_height": g.CellH} {
				t.RawSetString(k, lua.LNumber(v))
			}
		}
		L.Push(t)
		return 1
	}))
	m.RawSetString("focused", fn(func(L *lua.LState) int { L.Push(lua.LString(a.tree.Focused())); return 1 }))
	L.Push(m)
	return 1
}

func (a *App) theme(t *lua.LTable) (err error) {
	th := &a.tree.Theme
	t.ForEach(func(k, v lua.LValue) {
		key := lua.LVAsString(k)
		if key == "terminal" {
			a.termTheme = lua.LVAsBool(v)
			return
		}
		if key == "font_scale" {
			th.FontScale = float32(lua.LVAsNumber(v))
			return
		}
		c, e := parseHex(lua.LVAsString(v))
		if e != nil {
			err = fmt.Errorf("%s: %w", key, e)
			return
		}
		dst := map[string]*color.RGBA{"bg": &th.BG, "panel": &th.Panel, "line": &th.Line, "fg": &th.FG, "dim": &th.Dim,
			"accent": &th.Accent, "warning": &th.Warning, "button": &th.Button, "focus": &th.Focus}[key]
		if dst == nil {
			err = fmt.Errorf("no theme colour %q", key)
			return
		}
		*dst = c
	})
	return err
}

// applyPalette makes the theme the terminal's, with the script's own
// colours over it.
func (a *App) applyPalette() {
	scale := a.tree.Theme.FontScale
	a.tree.Theme = ui.ThemeFrom(ui.DefaultTheme(), a.palette)
	a.tree.Palette = &a.palette
	a.tree.Theme.FontScale = scale
	if a.scriptTheme != nil {
		a.theme(a.scriptTheme)
	}
}

// timer starts fn after ms milliseconds, again every ms if repeat. It
// gives a handle whose stop() ends it.
func (a *App) timer(L *lua.LState, repeat bool) int {
	ms := L.CheckNumber(1)
	f := L.CheckFunction(2)
	if ms < 1 {
		ms = 1
	}
	d := time.Duration(float64(ms) * float64(time.Millisecond))
	stopped := false
	var start func()
	start = func() {
		a.after(d, func() {
			if stopped {
				return
			}
			if a.perms.state == permAsking { // the script waits for the answer
				if repeat {
					start()
				} else {
					a.afterAnswer = append(a.afterAnswer, a.callback(f))
				}
				return
			}
			a.callback(f)()
			if repeat && !stopped {
				start()
			}
		})
	}
	if a.h != nil || a.clock != nil {
		start()
	} else {
		a.timers = append(a.timers, start)
	}
	handle := L.NewTable()
	handle.RawSetString("stop", L.NewFunction(func(L *lua.LState) int { stopped = true; return 0 }))
	L.Push(handle)
	return 1
}

// callback wraps a Lua handler: calling it runs f, then renders again.
func (a *App) callback(f *lua.LFunction, args ...lua.LValue) func() {
	return func() {
		a.call(f, 0, args...)
		a.rerender()
	}
}

// deliver runs f on the UI loop, from any goroutine: posted to the host,
// or, before it runs, kept until it does.
func (a *App) deliver(f func()) {
	a.mu.Lock()
	post := a.post
	if post == nil {
		a.pending = append(a.pending, f)
	}
	a.mu.Unlock()
	if post != nil {
		post(func() {
			if a.L != nil { // not closed meanwhile (a --watch reload)
				f()
			}
		})
	}
}

// indexCallback wraps a Lua handler that takes an item's place,
// counting from 1.
func (a *App) indexCallback(f *lua.LFunction) func(int) {
	return func(i int) {
		a.call(f, 0, lua.LNumber(i+1))
		a.rerender()
	}
}

// textCallback wraps a Lua handler that takes a string.
func (a *App) textCallback(f *lua.LFunction) func(string) {
	return func(s string) {
		a.call(f, 0, lua.LString(s))
		a.rerender()
	}
}

// call runs f, keeping its error to show. It gives f's results.
func (a *App) call(f *lua.LFunction, nret int, args ...lua.LValue) []lua.LValue {
	L := a.L
	L.Push(f)
	for _, v := range args {
		L.Push(v)
	}
	if err := L.PCall(len(args), nret, nil); err != nil {
		a.fail(err)
		return nil
	}
	out := make([]lua.LValue, nret)
	for i := nret - 1; i >= 0; i-- {
		out[i] = L.Get(-1)
		L.Pop(1)
	}
	return out
}

func (a *App) fail(err error) {
	a.errMsg = err.Error()
	fmt.Fprintln(a.opts.Log, "error:", a.errMsg)
}

// rerender calls render and puts its tree up, or the error if it fails.
func (a *App) rerender() {
	var root *ui.Node
	if a.perms.state == permAsking {
		a.tree.Toasts, a.tree.Dialogs = nil, nil
		for _, r := range a.tree.Set(a.gateNode()) {
			a.invalidate(r)
		}
		return
	}
	a.saveKept()
	a.menuKeys = map[string]func(){}
	if a.errMsg == "" {
		out := a.call(a.render, 1)
		if out != nil {
			n, err := a.node(out[0], "render()")
			if err != nil {
				a.fail(err)
			} else {
				root = n
			}
		}
	}
	if a.errMsg != "" {
		root = &ui.Node{Type: "column", Props: ui.Props{Padding: &layout.Edges{Left: 24, Right: 24, Top: 24, Bottom: 24}}, Children: []*ui.Node{
			{Type: "card", Text: "The script failed", Children: []*ui.Node{
				{Type: "label", Text: a.errMsg, Props: ui.Props{Style: "warning"}},
				{Type: "label", Text: a.failHint(), Props: ui.Props{Style: "dim"}},
			}},
		}}
	}
	a.tree.Toasts = a.toastList()
	a.tree.Dialogs = nil
	if a.pal != nil && a.errMsg == "" {
		a.tree.Dialogs = []*ui.Node{a.paletteNode()}
	}
	failed := a.errMsg != ""
	dirty := a.tree.Set(root)
	a.sweepTerms()
	for _, r := range dirty {
		a.invalidate(r)
	}
	if !failed && a.errMsg != "" { // a canvas's draw failed: show it
		a.rerender()
		return
	}
	a.animate()
}

// Resize implements host.App.
func (a *App) Resize(h *host.Host, g surface.Geometry) {
	first := a.h == nil
	a.h, a.geo = h, g
	px := g.Px()
	a.tree.Resize(px.X, px.Y, g.CellH)
	if first {
		a.mu.Lock()
		a.post = h.Post
		pending := a.pending
		a.pending = nil
		a.mu.Unlock()
		for _, f := range pending {
			f()
		}
		if a.atl != nil {
			a.atl.listen()
		}
		for _, start := range a.timers {
			start()
		}
		a.timers = nil
	}
	a.rerender()
	h.InvalidateAll()
}

// Host is what Event needs of the terminal: a host.Host, or a test's.
type Host interface {
	Invalidate(r image.Rectangle)
	InvalidateAll()
	Point(m input.Mouse) image.Point
	Copy(s string)
	Quit()
}

// Event implements host.App.
func (a *App) Event(h *host.Host, ev input.Event) { a.event(h, ev) }

func (a *App) event(h Host, ev input.Event) {
	switch e := ev.(type) {
	case input.Mouse:
		dirty, click := a.tree.Pointer(e.Kind, e.Button, h.Point(e))
		for _, r := range dirty {
			h.Invalidate(r)
		}
		if click != nil {
			click()
		}
	case input.OSC:
		if a.termTheme && a.palette.Set(e.Body) {
			a.applyPalette()
			a.rerender()
			h.InvalidateAll()
		}
	case input.Paste:
		if f := a.tree.FocusedInput(); f != nil && e.Text != "" {
			f("paste", e.Text)
			return
		}
		if a.errMsg == "" && a.perms.state != permAsking && a.dropFiles(e.Text) {
			return
		}
		dirty, call := a.tree.Paste(e.Text)
		for _, r := range dirty {
			h.Invalidate(r)
		}
		if call != nil {
			call()
		}
	case input.Key:
		if e.Release {
			return
		}
		name := KeyName(e)
		if name == "ctrl+c" || name == "ctrl+x" {
			// With text selected, copy (and cut) rather than quit.
			if sel := a.tree.Selection(); sel != "" {
				h.Copy(sel)
				if name == "ctrl+x" {
					_, dirty, call := a.tree.Cut()
					for _, r := range dirty {
						h.Invalidate(r)
					}
					if call != nil {
						call()
					}
				}
				return
			}
		}
		if name == "esc" && a.tree.Dragging() {
			dirty, _ := a.tree.CancelDrag()
			for _, r := range dirty {
				h.Invalidate(r)
			}
			return
		}
		if name == "ctrl+q" {
			h.Quit()
			return
		}
		// A terminal node taking input has the keys while it's focused.
		if f := a.tree.FocusedInput(); f != nil && a.errMsg == "" && a.perms.state != permAsking && a.pal == nil {
			text := ""
			if e.Code == input.KeyChar && e.Mods&(input.Ctrl|input.Alt|input.Super) == 0 {
				text = string(e.Rune)
			}
			f(name, text)
			return
		}
		if name == "ctrl+c" {
			h.Quit()
			return
		}
		if a.errMsg != "" {
			if name == "r" && a.render != nil {
				a.errMsg = ""
				a.rerender()
			}
			return
		}
		if a.perms.state == permAsking { // only the gate's buttons
			dirty, click, _ := a.tree.Key(e)
			for _, r := range dirty {
				h.Invalidate(r)
			}
			if click != nil {
				click()
			}
			return
		}
		if a.pal != nil && a.paletteKey(e) {
			return
		}
		if a.menuShortcut(name) || !a.tree.MenuOpen() && a.shortcut(name) {
			return
		}
		dirty, click, handled := a.tree.Key(e)
		for _, r := range dirty {
			h.Invalidate(r)
		}
		if click != nil {
			click()
		}
		if !handled && a.onKey != nil {
			a.call(a.onKey, 0, lua.LString(name))
			a.rerender()
		}
	}
}

// Paint implements host.App.
func (a *App) Paint(dst *image.RGBA) { a.tree.Paint(dst) }

// Close ends the Lua state and the event stream. It may be called more
// than once.
func (a *App) Close() {
	if a.store != nil {
		if a.L != nil {
			a.saveKept()
		}
		a.store.close()
	}
	for _, stop := range a.stops {
		stop()
	}
	a.stops = nil
	a.closeTerms()
	if a.atl != nil {
		a.atl.close()
	}
	if a.L != nil {
		a.L.Close()
		a.L = nil
	}
}

var keyNames = map[input.KeyCode]string{
	input.KeyEnter: "enter", input.KeyTab: "tab", input.KeyBackTab: "backtab", input.KeyBackspace: "backspace",
	input.KeyEsc: "esc", input.KeyUp: "up", input.KeyDown: "down", input.KeyLeft: "left", input.KeyRight: "right",
	input.KeyHome: "home", input.KeyEnd: "end", input.KeyPageUp: "pageup", input.KeyPageDown: "pagedown",
	input.KeyInsert: "insert", input.KeyDelete: "delete", input.KeyMenu: "menu",
}

// KeyName is how on_key names a key: modifiers first ("ctrl+", "alt+",
// "super+", and "shift+" for keys that aren't characters), then the
// character ("a", "A", "?") or the key's name ("enter", "up", "f5").
func KeyName(k input.Key) string {
	var b strings.Builder
	if k.Mods&input.Ctrl != 0 {
		b.WriteString("ctrl+")
	}
	if k.Mods&input.Alt != 0 {
		b.WriteString("alt+")
	}
	if k.Mods&input.Super != 0 {
		b.WriteString("super+")
	}
	switch k.Code {
	case input.KeyChar:
		if k.Rune == ' ' {
			b.WriteString("space")
		} else {
			b.WriteRune(k.Rune)
		}
	case input.KeyF:
		if k.Mods&input.Shift != 0 {
			b.WriteString("shift+")
		}
		fmt.Fprintf(&b, "f%d", k.F)
	default:
		if k.Mods&input.Shift != 0 && k.Code != input.KeyBackTab {
			b.WriteString("shift+")
		}
		b.WriteString(keyNames[k.Code])
	}
	return b.String()
}

// Snapshot renders the UI at g without a terminal (timers don't run).
func (a *App) Snapshot(g surface.Geometry) *image.RGBA {
	a.geo = g
	px := g.Px()
	a.tree.Resize(px.X, px.Y, g.CellH)
	a.rerender()
	a.settle()
	img := image.NewRGBA(image.Rectangle{Max: px})
	a.tree.Paint(img)
	return img
}

// Err is the script's error, if it failed after loading ("": none).
func (a *App) Err() string { return a.errMsg }

func (a *App) failHint() string {
	switch {
	case a.render == nil:
		return "Saving the file loads it again; ctrl+c quits."
	case a.opts.Watch:
		return "r tries again, as does saving the file; ctrl+c quits."
	}
	return "r tries again; ctrl+c quits."
}

// Failed is an app that shows err, a script's that didn't load: for
// --watch, until the file is saved again.
func Failed(err error, o Options) *App {
	if o.Log == nil {
		o.Log = io.Discard
	}
	a := &App{tree: ui.New(), opts: o, termTheme: !o.DefaultTheme, started: time.Now(), lastDraw: map[string]float64{},
		terms: map[string]*termSource{}, errMsg: err.Error()}
	fmt.Fprintln(o.Log, "error:", a.errMsg)
	return a
}

// Text is what the node with id shows (its text, or an input's value):
// for tests.
func (a *App) Text(id string) string {
	if s, ok := a.tree.InputText(id); ok {
		return s
	}
	if n := a.tree.Find(id); n != nil {
		return nodeText(n)
	}
	return ""
}

// Click presses the node with id, as a test would: true if it took it.
func (a *App) Click(id string) bool {
	r, ok := a.tree.Reveal(id)
	if !ok {
		return false
	}
	h := &testHost{}
	p := image.Pt(int(r.X0+r.X1)/2, int(r.Y0+r.Y1)/2)
	a.event(h, input.Mouse{Kind: input.MouseDown, Button: input.ButtonLeft, X: p.X, Y: p.Y})
	a.event(h, input.Mouse{Kind: input.MouseUp, Button: input.ButtonLeft, X: p.X, Y: p.Y})
	return true
}

// invalidate says r must be painted again: to the host, or onDirty.
func (a *App) invalidate(r image.Rectangle) {
	switch {
	case a.h != nil:
		a.h.Invalidate(r)
	case a.onDirty != nil:
		a.onDirty(r)
	}
}
