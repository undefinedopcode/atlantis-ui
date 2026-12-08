package luaui

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os/exec"
	"strings"
	"time"

	lua "github.com/undefinedopcode/gopher-lua"
)

// require("exec"): exec.allow{"git status --porcelain", "git log -n * ..."}
// at the script's top declares what it may run; exec.run({"git",
// "status", "--porcelain"}, {dir = ..., input = ..., timeout = ms}, cb)
// runs one, without a shell, giving {ok, code, stdout, stderr, error}:
// now, or with cb, in the background (cb(result) on the UI loop, then a
// render).
//
// require("http"): http.allow{"https://api.github.com/"} likewise; then
// http.get(url, {headers = {...}, timeout = ms}, cb) and
// http.request({url = ..., method = ..., headers = ..., body = ...}, cb),
// in the background, give cb({ok, status, body, headers}, err).

const maxOutput = 16 << 20

// declare reads an allow list; it belongs at the script's top.
func (a *App) declare(L *lua.LState, what string, add func(string) error) {
	if a.loaded {
		L.RaiseError("%s.allow belongs at the script's top, before ui.run's first render", what)
	}
	t := L.CheckTable(1)
	for i := 1; i <= t.MaxN(); i++ {
		s, ok := t.RawGetInt(i).(lua.LString)
		if !ok {
			L.ArgError(1, what+".allow takes strings")
		}
		if err := add(string(s)); err != nil {
			L.RaiseError("%s.allow: %s", what, err)
		}
	}
}

func (a *App) execModule(L *lua.LState) int {
	m := L.NewTable()
	m.RawSetString("allow", L.NewFunction(func(L *lua.LState) int {
		a.declare(L, "exec", func(s string) error {
			c, err := parseCommand(s)
			if err == nil {
				a.perms.commands = append(a.perms.commands, c)
			}
			return err
		})
		return 0
	}))
	m.RawSetString("run", L.NewFunction(func(L *lua.LState) int {
		t := L.CheckTable(1)
		var argv []string
		for i := 1; i <= t.MaxN(); i++ {
			argv = append(argv, lua.LVAsString(t.RawGetInt(i)))
		}
		if len(argv) == 0 {
			L.ArgError(1, "want a command: {\"git\", \"status\"}")
		}
		var opts *lua.LTable
		var cb *lua.LFunction
		for i := 2; i <= L.GetTop(); i++ {
			switch v := L.Get(i).(type) {
			case *lua.LTable:
				opts = v
			case *lua.LFunction:
				cb = v
			}
		}
		dir, input := "", ""
		timeout := 10 * time.Second
		if cb != nil {
			timeout = time.Minute
		}
		if opts != nil {
			dir = expandHome(lua.LVAsString(opts.RawGetString("dir")))
			input = lua.LVAsString(opts.RawGetString("input"))
			if ms, ok := opts.RawGetString("timeout").(lua.LNumber); ok && ms > 0 {
				timeout = time.Duration(float64(ms) * float64(time.Millisecond))
			}
		}
		fail := func(err error) int {
			r := L.NewTable()
			r.RawSetString("ok", lua.LFalse)
			r.RawSetString("error", lua.LString(err.Error()))
			if cb != nil {
				a.deliver(func() { a.call(cb, 0, r); a.rerender() })
				return 0
			}
			L.Push(r)
			return 1
		}
		if err := a.mayRun(argv); err != nil {
			return fail(err)
		}
		if dir != "" && !a.mayRead(dir) {
			return fail(fmt.Errorf("not allowed: dir %s isn't under a path named on the command line", dir))
		}
		if cb == nil {
			L.Push(a.runProgram(argv, dir, input, timeout).toLua(L))
			return 1
		}
		a.inflight.Add(1)
		go func() {
			defer a.inflight.Done()
			res := a.runProgram(argv, dir, input, timeout)
			a.deliver(func() {
				a.call(cb, 0, res.toLua(a.L))
				a.rerender()
			})
		}()
		return 0
	}))
	L.Push(m)
	return 1
}

type cmdResult struct {
	code           int
	stdout, stderr string
	err            error
}

func (r cmdResult) toLua(L *lua.LState) *lua.LTable {
	t := L.NewTable()
	t.RawSetString("ok", lua.LBool(r.err == nil && r.code == 0))
	t.RawSetString("code", lua.LNumber(r.code))
	t.RawSetString("stdout", lua.LString(r.stdout))
	t.RawSetString("stderr", lua.LString(r.stderr))
	if r.err != nil {
		t.RawSetString("error", lua.LString(r.err.Error()))
	} else if r.code != 0 {
		t.RawSetString("error", lua.LString(fmt.Sprintf("exited with %d", r.code)))
	}
	return t
}

// capped keeps the first maxOutput bytes written to it.
type capped struct{ bytes.Buffer }

func (c *capped) Write(p []byte) (int, error) {
	if room := maxOutput - c.Len(); room > 0 {
		c.Buffer.Write(p[:min(len(p), room)])
	}
	return len(p), nil
}

func (a *App) runProgram(argv []string, dir, input string, timeout time.Duration) cmdResult {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Dir = dir
	if input != "" {
		cmd.Stdin = strings.NewReader(input)
	}
	var out, errOut capped
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err := cmd.Run()
	r := cmdResult{stdout: out.String(), stderr: errOut.String()}
	var exit *exec.ExitError
	switch {
	case ctx.Err() == context.DeadlineExceeded:
		r.code, r.err = -1, fmt.Errorf("%s took longer than %s", argv[0], timeout)
	case errors.As(err, &exit):
		r.code = exit.ExitCode()
	case err != nil:
		r.code, r.err = -1, err
	}
	return r
}

func (a *App) httpModule(L *lua.LState) int {
	m := L.NewTable()
	m.RawSetString("allow", L.NewFunction(func(L *lua.LState) int {
		a.declare(L, "http", func(s string) error {
			u, err := parsePrefix(s)
			if err == nil {
				a.perms.urls = append(a.perms.urls, u)
			}
			return err
		})
		return 0
	}))
	m.RawSetString("get", L.NewFunction(func(L *lua.LState) int {
		req := L.NewTable()
		req.RawSetString("url", lua.LString(L.CheckString(1)))
		cb := L.Get(L.GetTop())
		if o, ok := L.Get(2).(*lua.LTable); ok {
			o.ForEach(func(k, v lua.LValue) { req.RawSet(k, v) })
		}
		f, ok := cb.(*lua.LFunction)
		if !ok {
			L.RaiseError("http.get(url, [options], callback): it runs in the background, giving the callback its result")
		}
		return a.request(L, req, f)
	}))
	m.RawSetString("request", L.NewFunction(func(L *lua.LState) int {
		return a.request(L, L.CheckTable(1), L.CheckFunction(2))
	}))
	L.Push(m)
	return 1
}

func (a *App) request(L *lua.LState, t *lua.LTable, cb *lua.LFunction) int {
	deliverErr := func(err error) int {
		a.deliver(func() { a.call(cb, 0, lua.LNil, lua.LString(err.Error())); a.rerender() })
		return 0
	}
	u, err := url.Parse(lua.LVAsString(t.RawGetString("url")))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return deliverErr(fmt.Errorf("http: %q isn't an http or https URL", lua.LVAsString(t.RawGetString("url"))))
	}
	if err := a.mayFetch(u); err != nil {
		return deliverErr(err)
	}
	method := strings.ToUpper(lua.LVAsString(t.RawGetString("method")))
	if method == "" {
		method = "GET"
	}
	var body io.Reader
	if b := t.RawGetString("body"); b != lua.LNil {
		body = strings.NewReader(lua.LVAsString(b))
	}
	timeout := 30 * time.Second
	if ms, ok := t.RawGetString("timeout").(lua.LNumber); ok && ms > 0 {
		timeout = time.Duration(float64(ms) * float64(time.Millisecond))
	}
	req, err := http.NewRequest(method, u.String(), body)
	if err != nil {
		return deliverErr(err)
	}
	req.Header.Set("User-Agent", "atlui")
	if h, ok := t.RawGetString("headers").(*lua.LTable); ok {
		h.ForEach(func(k, v lua.LValue) { req.Header.Set(lua.LVAsString(k), lua.LVAsString(v)) })
	}
	client := &http.Client{Timeout: timeout, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return errors.New("too many redirects")
		}
		return a.mayFetch(r.URL) // checked off the UI loop: perms are settled by now
	}}
	a.inflight.Add(1)
	go func() {
		defer a.inflight.Done()
		resp, err := client.Do(req)
		if err != nil {
			a.deliver(func() { a.call(cb, 0, lua.LNil, lua.LString(err.Error())); a.rerender() })
			return
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(io.LimitReader(resp.Body, maxOutput))
		a.deliver(func() {
			if err != nil {
				a.call(cb, 0, lua.LNil, lua.LString(err.Error()))
				a.rerender()
				return
			}
			L := a.L
			r := L.NewTable()
			r.RawSetString("ok", lua.LBool(resp.StatusCode < 400))
			r.RawSetString("status", lua.LNumber(resp.StatusCode))
			r.RawSetString("body", lua.LString(b))
			hs := L.NewTable()
			for k, v := range resp.Header {
				hs.RawSetString(strings.ToLower(k), lua.LString(strings.Join(v, ", ")))
			}
			r.RawSetString("headers", hs)
			a.call(cb, 0, r)
			a.rerender()
		})
	}()
	return 0
}
