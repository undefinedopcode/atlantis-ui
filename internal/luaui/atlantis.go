package luaui

// The atlantis module: the multiplexer the UI runs in, through its
// command line (`atlantis api call`, `atlantis events --json`, and its
// other commands), so it reaches whatever server and sign-in the command
// does.
//
//	local atl = require("atlantis")
//	atl.call("session.list")            -- any API method: result, or nil, err
//	atl.run{"split", "--label", "logs", "--", "tail", "-f", "log"}
//	atl.sessions(); atl.blocks(session); atl.capture(block); atl.send(block, text)
//	atl.on("*", function(payload, type) ... end)   -- events, then a render

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"sort"
	"strings"
	"time"

	lua "github.com/yuin/gopher-lua"
)

// atlantisTimeout bounds one command.
const atlantisTimeout = 15 * time.Second

type atlantisMod struct {
	a        *App
	cmd      string
	handlers map[string][]*lua.LFunction
	events   *exec.Cmd
	started  bool
}

func (a *App) atlantisModule(L *lua.LState) int {
	m := &atlantisMod{a: a, cmd: a.opts.AtlantisCmd, handlers: map[string][]*lua.LFunction{}}
	if m.cmd == "" {
		m.cmd = "atlantis"
	}
	a.atl = m
	t := L.NewTable()
	set := func(name string, f lua.LGFunction) { t.RawSetString(name, L.NewFunction(f)) }

	set("call", func(L *lua.LState) int {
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
		out, err := m.exec(args)
		return pushJSON(L, out, err)
	})
	set("run", func(L *lua.LState) int {
		var args []string
		lt := L.CheckTable(1)
		for i := 1; i <= lt.MaxN(); i++ {
			args = append(args, lua.LVAsString(lt.RawGetInt(i)))
		}
		out, err := m.exec(args)
		if err != nil {
			L.Push(lua.LNil)
			L.Push(lua.LString(err.Error()))
			return 2
		}
		L.Push(lua.LString(out))
		return 1
	})
	set("sessions", func(L *lua.LState) int {
		out, err := m.exec([]string{"api", "call", "session.list"})
		if err == nil {
			var r struct {
				Sessions json.RawMessage `json:"sessions"`
			}
			if err = json.Unmarshal(out, &r); err == nil {
				return pushJSON(L, r.Sessions, nil)
			}
		}
		return pushJSON(L, nil, err)
	})
	set("blocks", func(L *lua.LState) int {
		args := []string{"api", "call", "session.list_blocks"}
		if s := L.OptString(1, ""); s != "" {
			args = append(args, "-s", s)
		}
		out, err := m.exec(args)
		return pushJSON(L, out, err)
	})
	set("capture", func(L *lua.LState) int {
		args := []string{"capture", "-b", L.CheckString(1), "--trim"}
		args = append(args, m.flags(L.OptTable(2, nil))...)
		out, err := m.exec(args)
		if err != nil {
			L.Push(lua.LNil)
			L.Push(lua.LString(err.Error()))
			return 2
		}
		L.Push(lua.LString(out))
		return 1
	})
	set("send", func(L *lua.LState) int {
		_, err := m.exec(append([]string{"send", "-b", L.CheckString(1), L.CheckString(2)}, m.flags(L.OptTable(3, nil))...))
		return pushOK(L, err)
	})
	set("send_key", func(L *lua.LState) int {
		args := []string{"send-key", "-b", L.CheckString(1)}
		for i := 2; i <= L.GetTop(); i++ {
			args = append(args, L.CheckString(i))
		}
		_, err := m.exec(args)
		return pushOK(L, err)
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

// flags turns {session = ..., client = ...} into the command's flags.
func (m *atlantisMod) flags(t *lua.LTable) []string {
	if t == nil {
		return nil
	}
	var out []string
	for k, flag := range map[string]string{"session": "-s", "client": "-C", "server": "-S"} {
		if v := t.RawGetString(k); v != lua.LNil {
			out = append(out, flag, lua.LVAsString(v))
		}
	}
	sort.Strings(out) // a stable order, for tests
	return out
}

// exec runs the command and gives its standard output, or an error
// with what it said on standard error.
func (m *atlantisMod) exec(args []string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), atlantisTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, m.cmd, args...)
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
	cmd := exec.Command(m.cmd, "events", "--all", "--json")
	out, err := cmd.StdoutPipe()
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		m.a.fail(fmt.Errorf("atlantis events: %w", err))
		return
	}
	m.events = cmd
	post := m.a.post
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
			post(func() { m.dispatch(ev.Type, ev.Payload) })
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

func pushJSON(L *lua.LState, out []byte, err error) int {
	if err == nil {
		var v any
		if len(bytes.TrimSpace(out)) > 0 {
			err = json.Unmarshal(out, &v)
		}
		if err == nil {
			L.Push(toLua(L, v))
			return 1
		}
	}
	L.Push(lua.LNil)
	L.Push(lua.LString(err.Error()))
	return 2
}

func pushOK(L *lua.LState, err error) int {
	if err != nil {
		L.Push(lua.LFalse)
		L.Push(lua.LString(err.Error()))
		return 2
	}
	L.Push(lua.LTrue)
	return 1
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
