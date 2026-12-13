package luaui

// atlui test: scripts that drive an app without a terminal and check
// what it shows.
//
//	local test = require("test")
//	test("adds one", function()
//	  local app = test.open("counter.lua")   -- beside this file; {args, size, atlantis_cmd, allow}
//	  app:click("add")                       -- by id, or {text = "Add"}; ("x", "right")
//	  app:hover("add")                       -- the pointer onto it (menus, tooltips)
//	  app:type("milk"); app:key("enter")     -- into the focused node
//	  app:wait(1000)                         -- ms on a simulated clock: timers, then background calls
//	  test.eq(app:text("count"), "Clicked 1 times")
//	  test.ok(app:has("milk"), "milk is listed")
//	end)
//
// Each test gets a fresh app, its own store and no remembered approvals.
// A script that fails while driven fails the test, with its error.

import (
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	lua "github.com/undefinedopcode/gopher-lua"

	"github.com/undefinedopcode/atlantis-ui/internal/input"
	"github.com/undefinedopcode/atlantis-ui/internal/paint"
	"github.com/undefinedopcode/atlantis-ui/internal/surface"
	"github.com/undefinedopcode/atlantis-ui/internal/ui"
)

// TestResult is how a test file went.
type TestResult struct {
	Passed, Failed int
}

// testHost is the terminal for a driven app: mouse events are in pixels,
// and what's copied is kept.
type testHost struct {
	copied string
	quit   bool
}

func (h *testHost) Invalidate(image.Rectangle)      {}
func (h *testHost) InvalidateAll()                  {}
func (h *testHost) Point(m input.Mouse) image.Point { return image.Pt(m.X, m.Y) }
func (h *testHost) Copy(s string)                   { h.copied = s }
func (h *testHost) Quit()                           { h.quit = true }

const testAppType = "atlui.testapp"

type testApp struct {
	a    *App
	h    *testHost
	tmp  string
	name string
}

// RunTests runs a test file's tests, writing a line for each to out.
// o is the base for the apps it opens (Unsafe, NoAtlantis, AtlantisCmd).
func RunTests(path string, out io.Writer, o Options) (TestResult, error) {
	var res TestResult
	L := lua.NewState(lua.Options{SkipOpenLibs: true})
	defer L.Close()
	for _, lib := range []struct {
		name string
		open lua.LGFunction
	}{
		{lua.LoadLibName, lua.OpenPackage}, {lua.BaseLibName, lua.OpenBase}, {lua.TabLibName, lua.OpenTable},
		{lua.StringLibName, lua.OpenString}, {lua.MathLibName, lua.OpenMath}, {lua.OsLibName, lua.OpenOs},
	} {
		L.Push(L.NewFunction(lib.open))
		L.Push(lua.LString(lib.name))
		L.Call(1, 0)
	}
	dir := filepath.Dir(path)
	pkg := L.GetGlobal("package").(*lua.LTable)
	pkg.RawSetString("path", lua.LString(filepath.Join(dir, "?.lua")+";"+filepath.Join(dir, "?", "init.lua")))
	L.SetGlobal("print", L.NewFunction(func(L *lua.LState) int {
		var parts []string
		for i := 1; i <= L.GetTop(); i++ {
			parts = append(parts, L.ToStringMeta(L.Get(i)).String())
		}
		fmt.Fprintln(out, "  "+strings.Join(parts, "\t"))
		return 0
	}))

	type test struct {
		name string
		fn   *lua.LFunction
	}
	var tests []test
	var open []*testApp
	closeAll := func() {
		for _, t := range open {
			t.a.Close()
			os.RemoveAll(t.tmp)
		}
		open = nil
	}
	defer closeAll()

	mt := L.NewTypeMetatable(testAppType)
	methods := L.NewTable()
	mt.RawSetString("__index", methods)
	check := func(L *lua.LState) *testApp {
		ud := L.CheckUserData(1)
		t, ok := ud.Value.(*testApp)
		if !ok {
			L.ArgError(1, "an app (test.open)")
		}
		if t.a.L == nil {
			L.RaiseError("%s is closed", t.name)
		}
		return t
	}
	// after has an action's effects show, and fails the test if the script
	// failed.
	after := func(L *lua.LState, t *testApp) {
		t.a.settle()
		t.a.rerender()
		if e := t.a.Err(); e != "" {
			e, _, _ = strings.Cut(e, "\nstack traceback:")
			L.RaiseError("%s failed: %s", t.name, e)
		}
	}
	method := func(name string, f lua.LGFunction) { methods.RawSetString(name, L.NewFunction(f)) }

	method("click", func(L *lua.LState) int {
		t := check(L)
		r, err := t.find(L.Get(2))
		if err != nil {
			L.RaiseError("click: %s", err)
		}
		p := image.Pt(int(r.X0+r.X1)/2, int(r.Y0+r.Y1)/2)
		btn := input.ButtonLeft
		if L.OptString(3, "") == "right" {
			btn = input.ButtonRight
		}
		t.a.event(t.h, input.Mouse{Kind: input.MouseDown, Button: btn, X: p.X, Y: p.Y})
		t.a.event(t.h, input.Mouse{Kind: input.MouseUp, Button: btn, X: p.X, Y: p.Y})
		after(L, t)
		return 0
	})
	method("hover", func(L *lua.LState) int { // the pointer moves onto it
		t := check(L)
		r, err := t.find(L.Get(2))
		if err != nil {
			L.RaiseError("hover: %s", err)
		}
		p := image.Pt(int(r.X0+r.X1)/2, int(r.Y0+r.Y1)/2)
		t.a.event(t.h, input.Mouse{Kind: input.MouseMoved, X: p.X, Y: p.Y})
		after(L, t)
		return 0
	})
	method("drag", func(L *lua.LState) int { // from one node onto another: (from, to, "top"|"bottom"|"left"|"right")
		t := check(L)
		fr, err := t.find(L.Get(2))
		if err != nil {
			L.RaiseError("drag: %s", err)
		}
		start := image.Pt(int(fr.X0+fr.X1)/2, int(fr.Y0+fr.Y1)/2)
		t.a.event(t.h, input.Mouse{Kind: input.MouseDown, Button: input.ButtonLeft, X: start.X, Y: start.Y})
		t.a.event(t.h, input.Mouse{Kind: input.MouseDrag, Button: input.ButtonLeft, X: start.X + 8, Y: start.Y + 8})
		to, err := t.find(L.Get(3))
		if err != nil {
			t.a.event(t.h, input.Mouse{Kind: input.MouseUp, Button: input.ButtonLeft, X: start.X, Y: start.Y})
			L.RaiseError("drag: %s", err)
		}
		end := image.Pt(int(to.X0+to.X1)/2, int(to.Y0+to.Y1)/2)
		switch L.OptString(4, "") {
		case "top":
			end.Y = int(to.Y0) + 2
		case "bottom":
			end.Y = int(to.Y1) - 2
		case "left":
			end.X = int(to.X0) + 2
		case "right":
			end.X = int(to.X1) - 2
		}
		t.a.event(t.h, input.Mouse{Kind: input.MouseDrag, Button: input.ButtonLeft, X: end.X, Y: end.Y})
		t.a.event(t.h, input.Mouse{Kind: input.MouseUp, Button: input.ButtonLeft, X: end.X, Y: end.Y})
		after(L, t)
		return 0
	})
	method("drop_files", func(L *lua.LState) int { // as a terminal gives them: their paths, pasted; (paths, onto)
		t := check(L)
		var quoted []string
		lt := L.CheckTable(2)
		for i := 1; i <= lt.MaxN(); i++ {
			p := lua.LVAsString(lt.RawGetInt(i))
			if !filepath.IsAbs(p) {
				p, _ = filepath.Abs(filepath.Join(dir, p))
			}
			quoted = append(quoted, "'"+strings.ReplaceAll(p, "'", `'\''`)+"'")
		}
		if L.GetTop() >= 3 {
			r, err := t.find(L.Get(3))
			if err != nil {
				L.RaiseError("drop_files: %s", err)
			}
			t.a.event(t.h, input.Mouse{Kind: input.MouseMoved, X: int(r.X0+r.X1) / 2, Y: int(r.Y0+r.Y1) / 2})
		}
		t.a.event(t.h, input.Paste{Text: strings.Join(quoted, " ")})
		after(L, t)
		return 0
	})
	method("type", func(L *lua.LState) int {
		t := check(L)
		for _, r := range L.CheckString(2) {
			if r == '\n' {
				t.a.event(t.h, input.Key{Code: input.KeyEnter})
			} else {
				t.a.event(t.h, input.Char(r))
			}
		}
		after(L, t)
		return 0
	})
	method("key", func(L *lua.LState) int {
		t := check(L)
		for i := 2; i <= L.GetTop(); i++ {
			k, err := ParseKey(L.CheckString(i))
			if err != nil {
				L.ArgError(i, err.Error())
			}
			t.a.event(t.h, k)
		}
		after(L, t)
		return 0
	})
	method("paste", func(L *lua.LState) int {
		t := check(L)
		t.a.event(t.h, input.Paste{Text: L.CheckString(2)})
		after(L, t)
		return 0
	})
	method("wait", func(L *lua.LState) int {
		t := check(L)
		t.a.advance(time.Duration(float64(L.OptNumber(2, 0)) * float64(time.Millisecond)))
		after(L, t)
		return 0
	})
	method("text", func(L *lua.LState) int {
		t := check(L)
		id := L.CheckString(2)
		if s, ok := t.a.tree.InputText(id); ok {
			L.Push(lua.LString(s))
			return 1
		}
		n := t.a.tree.Find(id)
		if n == nil {
			L.Push(lua.LNil)
			return 1
		}
		L.Push(lua.LString(nodeText(n)))
		return 1
	})
	method("has", func(L *lua.LState) int {
		t := check(L)
		want := L.CheckString(2)
		L.Push(lua.LBool(strings.Contains(t.allText(), want)))
		return 1
	})
	method("shows", func(L *lua.LState) int { // the id is laid out
		t := check(L)
		_, ok := t.a.tree.Rect(L.CheckString(2))
		L.Push(lua.LBool(ok))
		return 1
	})
	method("all_text", func(L *lua.LState) int {
		t := check(L)
		L.Push(lua.LString(t.allText()))
		return 1
	})
	method("focused", func(L *lua.LState) int {
		L.Push(lua.LString(check(L).a.tree.Focused()))
		return 1
	})
	method("copied", func(L *lua.LState) int {
		L.Push(lua.LString(check(L).h.copied))
		return 1
	})
	method("quit", func(L *lua.LState) int { // whether the app asked to quit
		L.Push(lua.LBool(check(L).h.quit))
		return 1
	})
	method("error", func(L *lua.LState) int {
		L.Push(lua.LString(check(L).a.Err()))
		return 1
	})
	method("allow", func(L *lua.LState) int { // answers exec.allow's screen: yes, this once
		t := check(L)
		if t.a.perms.state != permAsking {
			L.RaiseError("allow: %s isn't asking", t.name)
		}
		t.a.answer(true, false)
		after(L, t)
		return 0
	})
	method("png", func(L *lua.LState) int {
		t := check(L)
		p := L.CheckString(2)
		if !filepath.IsAbs(p) {
			p = filepath.Join(dir, p)
		}
		img := image.NewRGBA(image.Rectangle{Max: t.a.geo.Px()})
		t.a.tree.Paint(img)
		f, err := os.Create(p)
		if err == nil {
			err = png.Encode(f, img)
			if e := f.Close(); err == nil {
				err = e
			}
		}
		if err != nil {
			L.RaiseError("png: %s", err)
		}
		return 0
	})
	method("close", func(L *lua.LState) int {
		t := check(L)
		t.a.Close()
		return 0
	})

	mod := L.NewTable()
	call := L.NewTable()
	call.RawSetString("__call", L.NewFunction(func(L *lua.LState) int {
		tests = append(tests, test{L.CheckString(2), L.CheckFunction(3)})
		return 0
	}))
	L.SetMetatable(mod, call)
	set := func(name string, f lua.LGFunction) { mod.RawSetString(name, L.NewFunction(f)) }
	set("open", func(L *lua.LState) int {
		script := L.CheckString(1)
		if !filepath.IsAbs(script) {
			script = filepath.Join(dir, script)
		}
		opts := L.OptTable(2, L.NewTable())
		tmp, err := os.MkdirTemp("", "atlui-test-")
		if err != nil {
			L.RaiseError("%s", err)
		}
		ao := o
		ao.StateDir = filepath.Join(tmp, "state")
		ao.Approvals = filepath.Join(tmp, "allowed.json")
		ao.Args = nil
		if args, ok := opts.RawGetString("args").(*lua.LTable); ok {
			for i := 1; i <= args.MaxN(); i++ {
				a := lua.LVAsString(args.RawGetInt(i))
				// A path to something beside the test (a fixture) is
				// found from there, wherever the tests are run from.
				if a != "" && !filepath.IsAbs(a) {
					if _, err := os.Stat(filepath.Join(dir, a)); err == nil {
						a = filepath.Join(dir, a)
					}
				}
				ao.Args = append(ao.Args, a)
			}
		}
		if c := lua.LVAsString(opts.RawGetString("atlantis_cmd")); c != "" {
			if !filepath.IsAbs(c) && strings.Contains(c, "/") {
				c = filepath.Join(dir, c)
			}
			ao.AtlantisCmd = c
		}
		g := surface.Geometry{Cols: 120, Rows: 40, CellW: 9, CellH: 18}
		if s := lua.LVAsString(opts.RawGetString("size")); s != "" {
			if _, err := fmt.Sscanf(s, "%dx%d", &g.Cols, &g.Rows); err != nil || g.Cols < 1 || g.Rows < 1 {
				L.ArgError(2, fmt.Sprintf("size %q: want COLSxROWS, like 80x24", s))
			}
		}
		a, err := Load(script, ao)
		if err != nil {
			os.RemoveAll(tmp)
			L.RaiseError("%s", err)
		}
		t := &testApp{a: a, h: &testHost{}, tmp: tmp, name: filepath.Base(script)}
		open = append(open, t)
		a.startSim(g)
		if lua.LVAsBool(opts.RawGetString("allow")) && a.perms.state == permAsking {
			a.answer(true, false)
		}
		after(L, t)
		ud := L.NewUserData()
		ud.Value = t
		L.SetMetatable(ud, mt)
		L.Push(ud)
		return 1
	})
	set("eq", func(L *lua.LState) int {
		got, want := L.Get(1), L.Get(2)
		if !L.Equal(got, want) && !(got.Type() == want.Type() && got.String() == want.String() && got.Type() != lua.LTTable) {
			msg := fmt.Sprintf("got %s, want %s", show(got), show(want))
			if s := L.OptString(3, ""); s != "" {
				msg = s + ": " + msg
			}
			L.RaiseError("%s", msg)
		}
		return 0
	})
	set("ok", func(L *lua.LState) int {
		if !lua.LVAsBool(L.Get(1)) {
			L.RaiseError("%s", L.OptString(2, "not ok"))
		}
		return 0
	})
	set("contains", func(L *lua.LState) int {
		s, sub := L.CheckString(1), L.CheckString(2)
		if !strings.Contains(s, sub) {
			L.RaiseError("%q isn't in %q", sub, s)
		}
		return 0
	})
	L.PreloadModule("test", func(L *lua.LState) int { L.Push(mod); return 1 })

	if err := L.DoFile(path); err != nil {
		return res, err
	}
	if len(tests) == 0 {
		return res, fmt.Errorf("%s has no tests: test(\"name\", function() ... end)", path)
	}
	name := filepath.Base(path)
	for _, t := range tests {
		start := time.Now()
		L.Push(t.fn)
		err := L.PCall(0, 0, nil)
		closeAll()
		ms := time.Since(start).Milliseconds()
		if err != nil {
			res.Failed++
			fmt.Fprintf(out, "FAIL %s: %s (%dms)\n     %s\n", name, t.name, ms, strings.ReplaceAll(testErr(err), "\n", "\n     "))
		} else {
			res.Passed++
			fmt.Fprintf(out, "ok   %s: %s (%dms)\n", name, t.name, ms)
		}
	}
	return res, nil
}

// testErr is a failure as a test shows it: the message, with where.
func testErr(err error) string {
	if ae, ok := err.(*lua.ApiError); ok {
		s := ae.Object.String()
		return s
	}
	return err.Error()
}

func show(v lua.LValue) string {
	if s, ok := v.(lua.LString); ok {
		return fmt.Sprintf("%q", string(s))
	}
	return v.String()
}

// find is where a node is: by id, or {text = "..."} for the first node
// whose own text is that (an id is surer).
func (t *testApp) find(v lua.LValue) (r paint.Rect, err error) {
	switch v := v.(type) {
	case lua.LString:
		if _, ok := t.a.tree.Rect(string(v)); !ok {
			return r, fmt.Errorf("no node with id %q", string(v))
		}
		r, ok := t.a.tree.Reveal(string(v))
		if !ok {
			return r, fmt.Errorf("%q is out of view, and scrolling doesn't bring it in", string(v))
		}
		return r, nil
	case *lua.LTable:
		text := lua.LVAsString(v.RawGetString("text"))
		if r, ok := t.a.tree.RectOfText(text); ok {
			return r, nil
		}
		return r, fmt.Errorf("no node shows %q", text)
	}
	return r, fmt.Errorf("want an id, or {text = ...}")
}

// nodeText is what a node shows of its own: a label's text, an input's
// value, a log's lines.
func nodeText(n *ui.Node) string {
	switch {
	case n.Log != nil:
		return strings.Join(n.Log.Lines, "\n")
	case n.Props.Value != nil:
		return *n.Props.Value
	}
	return n.Text
}

// allText is every node's text, a line each: the UI's, its dialogs' and
// its toasts'.
func (t *testApp) allText() string {
	var b strings.Builder
	var walk func(*ui.Node)
	walk = func(n *ui.Node) {
		if n == nil {
			return
		}
		if s := nodeText(n); s != "" {
			b.WriteString(s)
			b.WriteByte('\n')
		}
		for _, s := range n.Items {
			b.WriteString(s)
			b.WriteByte('\n')
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(t.a.tree.Root())
	for _, d := range t.a.tree.Dialogs {
		walk(d)
	}
	for _, o := range t.a.tree.Overlays() {
		walk(o)
	}
	for _, ts := range t.a.tree.Toasts {
		b.WriteString(strings.TrimSpace(ts.Title + "\n" + ts.Text))
		b.WriteByte('\n')
	}
	return b.String()
}

// ParseKey is the key KeyName names: "a", "A", "ctrl+s", "shift+tab",
// "enter", "f5", "space".
func ParseKey(name string) (input.Key, error) {
	var k input.Key
	rest := name
	for {
		i := strings.Index(rest, "+")
		if i <= 0 || i == len(rest)-1 {
			break
		}
		switch rest[:i] {
		case "ctrl":
			k.Mods |= input.Ctrl
		case "alt":
			k.Mods |= input.Alt
		case "super":
			k.Mods |= input.Super
		case "shift":
			k.Mods |= input.Shift
		default:
			return k, fmt.Errorf("key %q: no modifier %q (ctrl, alt, super, shift)", name, rest[:i])
		}
		rest = rest[i+1:]
	}
	if rest == "space" {
		rest = " "
	}
	if r := []rune(rest); len(r) == 1 {
		c := input.Char(r[0])
		c.Mods |= k.Mods
		return c, nil
	}
	if rest == "tab" && k.Mods&input.Shift != 0 {
		return input.Key{Code: input.KeyBackTab, Mods: k.Mods}, nil
	}
	for code, n := range keyNames {
		if n == rest {
			k.Code = code
			return k, nil
		}
	}
	var f int
	if _, err := fmt.Sscanf(rest, "f%d", &f); err == nil && f > 0 && f <= 24 {
		k.Code, k.F = input.KeyF, f
		return k, nil
	}
	return k, fmt.Errorf("key %q: not a key atlui names (\"enter\", \"ctrl+s\", \"f5\", \"a\")", name)
}
