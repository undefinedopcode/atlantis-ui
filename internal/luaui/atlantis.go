package luaui

// The atlantis module: the multiplexer the UI runs in, through its
// command line (`atlantis api call`, `atlantis events --json`, and its
// other commands), so it reaches whatever server and sign-in the command
// does. Unless given others, the command is the pane's server's
// ($REX_BIN_DIR's rex or atlantis, which take the same arguments here) and
// the server $REX_SERVER, the pane's.
//
//	local atl = require("atlantis")
//	atl.call("session.list")            -- any API method: result, or nil, err
//	atl.run{"split", "--label", "logs", "--", "tail", "-f", "log"}
//	atl.sessions(); atl.blocks(session); atl.capture(block); atl.send(block, text)
//	atl.on("*", function(payload, type) ... end)   -- events, then a render
//	atl.sessions(function(list, err) ... end)  -- any of them, in the background

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	lua "github.com/undefinedopcode/gopher-lua"
)

// atlantisTimeout bounds one command.
const atlantisTimeout = 15 * time.Second

type atlantisMod struct {
	a        *App
	cmd      string
	server   string // $REX_SERVER: the pane's server
	handlers map[string][]*lua.LFunction
	events   *exec.Cmd
	started  bool
}

// atlantis is the pane's server's command line, made once (nil with
// --no-atlantis): for the module, and terminal nodes.
func (a *App) atlantis() *atlantisMod {
	if a.opts.NoAtlantis {
		return nil
	}
	if a.atl == nil {
		m := &atlantisMod{a: a, cmd: a.opts.AtlantisCmd, server: os.Getenv("REX_SERVER"), handlers: map[string][]*lua.LFunction{}}
		if m.cmd == "" {
			m.cmd = paneCLI(os.Getenv)
		}
		a.atl = m
	}
	return a.atl
}

func (a *App) atlantisModule(L *lua.LState) int {
	m := a.atlantis()
	t := L.NewTable()
	set := func(name string, f lua.LGFunction) { t.RawSetString(name, L.NewFunction(f)) }

	set("call", func(L *lua.LState) int {
		cb := m.callback(L)
		method := L.CheckString(1)
		args := []string{"api", "call", method}
		if v := L.Get(2); v != lua.LNil {
			js, err := json.Marshal(fromLua(v))
			if err != nil {
				L.ArgError(2, err.Error())
			}
			args = append(args, string(js))
		}
		args = append(args, m.flags(L.OptTable(3, nil))...)
		return m.do(L, cb, args, jsonResult)
	})
	set("run", func(L *lua.LState) int {
		cb := m.callback(L)
		var args []string
		lt := L.CheckTable(1)
		for i := 1; i <= lt.MaxN(); i++ {
			args = append(args, lua.LVAsString(lt.RawGetInt(i)))
		}
		return m.do(L, cb, args, textResult)
	})
	set("sessions", func(L *lua.LState) int {
		cb := m.callback(L)
		return m.do(L, cb, []string{"api", "call", "session.list"}, func(L *lua.LState, out []byte, err error) []lua.LValue {
			var r struct {
				Sessions json.RawMessage `json:"sessions"`
			}
			if err == nil {
				err = json.Unmarshal(out, &r)
			}
			return jsonResult(L, r.Sessions, err)
		})
	})
	set("blocks", func(L *lua.LState) int {
		cb := m.callback(L)
		args := []string{"api", "call", "session.list_blocks"}
		if s := L.OptString(1, ""); s != "" {
			args = append(args, "-s", s)
		}
		return m.do(L, cb, args, jsonResult)
	})
	set("capture", func(L *lua.LState) int {
		cb := m.callback(L)
		args := []string{"capture", "-b", L.CheckString(1), "--trim"}
		args = append(args, m.flags(L.OptTable(2, nil))...)
		return m.do(L, cb, args, textResult)
	})
	set("send", func(L *lua.LState) int {
		cb := m.callback(L)
		args := append([]string{"send", "-b", L.CheckString(1), L.CheckString(2)}, m.flags(L.OptTable(3, nil))...)
		return m.do(L, cb, args, okResult)
	})
	set("send_key", func(L *lua.LState) int {
		cb := m.callback(L)
		args := []string{"send-key", "-b", L.CheckString(1)}
		for i := 2; i <= L.GetTop(); i++ {
			args = append(args, L.CheckString(i))
		}
		return m.do(L, cb, args, okResult)
	})
	set("on", func(L *lua.LState) int {
		typ, f := L.CheckString(1), L.CheckFunction(2)
		m.handlers[typ] = append(m.handlers[typ], f)
		if a.post != nil {
			m.listen()
		}
		return 0
	})
	here := L.NewTable()
	here.RawSetString("session", lua.LString(os.Getenv("REX_SESSION")))
	here.RawSetString("block", lua.LString(os.Getenv("REX_BLOCK")))
	t.RawSetString("here", here)
	L.Push(t)
	return 1
}

// paneCLI is the command for the server the pane is in: rex or atlantis
// from $REX_BIN_DIR, which Rex and atlantis both set (either talks to
// either server, for what the module does), else atlantis on PATH.
func paneCLI(getenv func(string) string) string {
	if dir := getenv("REX_BIN_DIR"); dir != "" {
		for _, n := range []string{"rex", "atlantis"} {
			p := filepath.Join(dir, n)
			if fi, err := os.Stat(p); err == nil && fi.Mode().IsRegular() && fi.Mode()&0o111 != 0 {
				return p
			}
		}
	}
	return "atlantis"
}

// args puts the pane's server ($REX_SERVER) first, unless the script
// named one: with several servers, the command's own default may be
// another.
func (m *atlantisMod) args(args []string) []string {
	if m.server == "" || slices.Contains(args, "-S") {
		return args
	}
	return append([]string{"-S", m.server}, args...)
}

// flags turns {session = ..., client = ...} into the command's flags.
func (m *atlantisMod) flags(t *lua.LTable) []string {
	if t == nil {
		return nil
	}
	// In a fixed order, each flag next to its value.
	var out []string
	for _, f := range []struct{ key, flag string }{{"client", "-C"}, {"server", "-S"}, {"session", "-s"}} {
		if v := t.RawGetString(f.key); v != lua.LNil {
			out = append(out, f.flag, lua.LVAsString(v))
		}
	}
	return out
}

// exec runs the command and gives its standard output, or an error
// with what it said on standard error.
func (m *atlantisMod) exec(args []string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), atlantisTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, m.cmd, m.args(args)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("%s", msg)
	}
	return out, nil
}

// listen starts the event stream, once, when there's a handler and a
// loop to deliver to.
func (m *atlantisMod) listen() {
	if m.started || len(m.handlers) == 0 {
		return
	}
	m.started = true
	cmd := exec.Command(m.cmd, m.args([]string{"events", "--all", "--json"})...)
	out, err := cmd.StdoutPipe()
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		m.a.fail(fmt.Errorf("atlantis events: %w", err))
		return
	}
	m.events = cmd
	go func() {
		sc := bufio.NewScanner(out)
		sc.Buffer(make([]byte, 64<<10), 16<<20)
		for sc.Scan() {
			var ev struct {
				Type    string          `json:"type"`
				Payload json.RawMessage `json:"payload"`
			}
			if json.Unmarshal(sc.Bytes(), &ev) != nil {
				continue
			}
			m.a.deliver(func() { m.dispatch(ev.Type, ev.Payload) })
		}
		cmd.Wait()
	}()
}

func (m *atlantisMod) dispatch(typ string, payload json.RawMessage) {
	fs := append(append([]*lua.LFunction{}, m.handlers[typ]...), m.handlers["*"]...)
	if len(fs) == 0 {
		return
	}
	var v any
	json.Unmarshal(payload, &v)
	for _, f := range fs {
		m.a.call(f, 0, toLua(m.a.L, v), lua.LString(typ))
	}
	m.a.rerender()
}

func (m *atlantisMod) close() {
	if m.events != nil && m.events.Process != nil {
		m.events.Process.Kill()
	}
}

// A result turns a command's output into what a function returns: the
// value, or nil (false for ok) and the error.
type result func(L *lua.LState, out []byte, err error) []lua.LValue

func jsonResult(L *lua.LState, out []byte, err error) []lua.LValue {
	if err == nil {
		var v any
		if len(bytes.TrimSpace(out)) > 0 {
			err = json.Unmarshal(out, &v)
		}
		if err == nil {
			return []lua.LValue{toLua(L, v)}
		}
	}
	return []lua.LValue{lua.LNil, lua.LString(err.Error())}
}

func textResult(L *lua.LState, out []byte, err error) []lua.LValue {
	if err != nil {
		return []lua.LValue{lua.LNil, lua.LString(err.Error())}
	}
	return []lua.LValue{lua.LString(out)}
}

func okResult(L *lua.LState, out []byte, err error) []lua.LValue {
	if err != nil {
		return []lua.LValue{lua.LFalse, lua.LString(err.Error())}
	}
	return []lua.LValue{lua.LTrue}
}

// callback takes a function given as the last argument, which makes the
// call asynchronous.
func (m *atlantisMod) callback(L *lua.LState) *lua.LFunction {
	top := L.GetTop()
	if f, ok := L.Get(top).(*lua.LFunction); ok && top > 0 {
		L.SetTop(top - 1)
		return f
	}
	return nil
}

// do runs the command: without a callback, now, returning its result;
// with one, in the background, calling it with the result on the UI loop
// and rendering after.
func (m *atlantisMod) do(L *lua.LState, cb *lua.LFunction, args []string, res result) int {
	if cb == nil {
		out, err := m.exec(args)
		vals := res(L, out, err)
		for _, v := range vals {
			L.Push(v)
		}
		return len(vals)
	}
	m.a.inflight.Add(1)
	go func() {
		defer m.a.inflight.Done()
		out, err := m.exec(args)
		m.a.deliver(func() {
			m.a.call(cb, 0, res(m.a.L, out, err)...)
			m.a.rerender()
		})
	}()
	return 0
}

// toLua converts decoded JSON: objects and arrays to tables (arrays from
// 1), null to nil.
func toLua(L *lua.LState, v any) lua.LValue {
	switch v := v.(type) {
	case nil:
		return lua.LNil
	case bool:
		return lua.LBool(v)
	case float64:
		return lua.LNumber(v)
	case string:
		return lua.LString(v)
	case []any:
		t := L.NewTable()
		for i, e := range v {
			t.RawSetInt(i+1, toLua(L, e))
		}
		return t
	case map[string]any:
		t := L.NewTable()
		for k, e := range v {
			t.RawSetString(k, toLua(L, e))
		}
		return t
	}
	return lua.LNil
}

// fromLua converts a Lua value for JSON: a table with only 1..n keys is
// an array, any other an object.
func fromLua(v lua.LValue) any {
	switch v := v.(type) {
	case lua.LBool:
		return bool(v)
	case lua.LNumber:
		f := float64(v)
		if f == math.Trunc(f) && math.Abs(f) < 1<<53 {
			return int64(f)
		}
		return f
	case lua.LString:
		return string(v)
	case *lua.LTable:
		n := v.MaxN()
		keys := 0
		v.ForEach(func(lua.LValue, lua.LValue) { keys++ })
		if n > 0 && keys == n {
			arr := make([]any, n)
			for i := range arr {
				arr[i] = fromLua(v.RawGetInt(i + 1))
			}
			return arr
		}
		obj := map[string]any{}
		v.ForEach(func(k, e lua.LValue) { obj[lua.LVAsString(k)] = fromLua(e) })
		return obj
	}
	return nil
}
