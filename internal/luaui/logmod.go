package luaui

// The log module: logs to show in ui.log, kept on the Go side however
// long they grow.
//
//	local log = require("log")
//	local l = log.new{max = 100000}  -- the newest lines kept
//	l:follow(path)       -- as tail -F; nil and why if it may not
//	l:run{"journalctl", "-f"}   -- a command's output (as exec.allow lists)
//	l:append("a line", ...)
//	l:clear()  l:stop()
//	l:count()            -- lines kept; l:count("ERROR"): those with it in
//	                     -- (l:count("error", true): in any case)
//	l:tail(n)            -- the last n lines, as a table
//	l:status()           -- "following", "waiting: ...", "exited", ...
//	ui.log{source = l, filter = "...", highlight = "...", follow = true,
//	       numbers = true, marks = {{"ERROR", "warning"}, ...}}
//
// A file named on atlui's command line after the script may be followed;
// another only with --unsafe.

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	lua "github.com/undefinedopcode/gopher-lua"

	"github.com/undefinedopcode/atlantis-ui/internal/logbuf"
	"github.com/undefinedopcode/atlantis-ui/internal/ui"
)

const logType = "atlui.log"

// logSource is a log module buffer as Lua holds it.
type logSource struct {
	b      *logbuf.Buffer
	mu     sync.Mutex
	status string
	stop   context.CancelFunc
	snap   logbuf.Lines // the last Snapshot, reused while Version holds
}

func (s *logSource) setStatus(st string) {
	s.mu.Lock()
	s.status = st
	s.mu.Unlock()
}

func (s *logSource) lines() logbuf.Lines {
	if v := s.b.Version(); s.snap.Lines == nil || v != s.snap.Version {
		s.snap = s.b.Snapshot()
	}
	return s.snap
}

// may is whether path may be followed: --unsafe, or named on the
// command line.
func (a *App) may(path string) bool {
	if a.opts.Unsafe {
		return true
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return false
	}
	for _, arg := range append(append([]string{}, a.opts.Args...), a.dropped...) {
		if x, err := filepath.Abs(arg); err == nil && x == abs {
			return true
		}
	}
	return false
}

// logChanged renders again soon after lines come: at most every 50 ms.
func (a *App) logChanged() {
	a.mu.Lock()
	if a.logSoon {
		a.mu.Unlock()
		return
	}
	a.logSoon = true
	a.mu.Unlock()
	time.AfterFunc(50*time.Millisecond, func() {
		a.deliver(func() {
			a.mu.Lock()
			a.logSoon = false
			a.mu.Unlock()
			if a.L != nil {
				a.rerender()
			}
		})
	})
}

func (a *App) logModule(L *lua.LState) int {
	mt := L.NewTypeMetatable(logType)
	check := func(L *lua.LState) *logSource {
		ud := L.CheckUserData(1)
		s, ok := ud.Value.(*logSource)
		if !ok {
			L.ArgError(1, "want a log")
		}
		return s
	}
	fail := func(L *lua.LState, err string) int {
		L.Push(lua.LNil)
		L.Push(lua.LString(err))
		return 2
	}
	// start runs f in the background in place of what the log was doing.
	start := func(s *logSource, f func(ctx context.Context)) {
		if s.stop != nil {
			s.stop()
		}
		ctx, cancel := context.WithCancel(context.Background())
		s.stop = cancel
		a.stops = append(a.stops, cancel)
		go f(ctx)
	}
	methods := map[string]lua.LGFunction{
		"append": func(L *lua.LState) int {
			s := check(L)
			var ls []string
			for i := 2; i <= L.GetTop(); i++ {
				ls = append(ls, strings.Split(L.CheckString(i), "\n")...)
			}
			s.b.Append(ls...)
			return 0
		},
		"follow": func(L *lua.LState) int {
			s := check(L)
			path := L.CheckString(2)
			if strings.HasPrefix(path, "~/") {
				if home, err := os.UserHomeDir(); err == nil {
					path = filepath.Join(home, path[2:])
				}
			}
			if !a.may(path) {
				return fail(L, path+": only files named on the command line (atlui script.lua FILE...) may be followed without --unsafe")
			}
			back := int64(256 << 10)
			if o, ok := L.Get(3).(*lua.LTable); ok {
				if v, ok := o.RawGetString("back").(lua.LNumber); ok {
					back = int64(v)
				}
			}
			s.setStatus("opening")
			// A snapshot (--png) waits for the first read, or for the file.
			a.inflight.Add(1)
			var once sync.Once
			start(s, func(ctx context.Context) {
				defer once.Do(a.inflight.Done)
				logbuf.Follow(ctx, s.b, path, back, func(st string) {
					s.setStatus(st)
					a.deliver(func() { // shown at once (and in a snapshot)
						if a.L != nil {
							a.rerender()
						}
					})
					once.Do(a.inflight.Done)
				})
			})
			L.Push(lua.LTrue)
			return 1
		},
		"clear": func(L *lua.LState) int { check(L).b.Clear(); return 0 },
		"stop": func(L *lua.LState) int {
			s := check(L)
			if s.stop != nil {
				s.stop()
				s.stop = nil
				s.setStatus("stopped")
			}
			return 0
		},
		"count": func(L *lua.LState) int {
			s := check(L)
			l := s.lines()
			n := len(l.Lines)
			if m := L.OptString(2, ""); m != "" {
				fold := L.OptBool(3, false)
				if fold {
					m = strings.ToLower(m)
				}
				n = 0
				for _, line := range l.Lines {
					if fold && ui.ContainsFold(line, m) || !fold && strings.Contains(line, m) {
						n++
					}
				}
			}
			L.Push(lua.LNumber(n))
			return 1
		},
		"tail": func(L *lua.LState) int {
			s := check(L)
			l := s.lines().Lines
			n := min(L.OptInt(2, 10), len(l))
			t := L.CreateTable(n, 0)
			for i, line := range l[len(l)-n:] {
				t.RawSetInt(i+1, lua.LString(line))
			}
			L.Push(t)
			return 1
		},
		"status": func(L *lua.LState) int {
			s := check(L)
			s.mu.Lock()
			defer s.mu.Unlock()
			L.Push(lua.LString(s.status))
			return 1
		},
	}
	{
		methods["run"] = func(L *lua.LState) int {
			s := check(L)
			t := L.CheckTable(2)
			var argv []string
			for i := 1; i <= t.MaxN(); i++ {
				argv = append(argv, lua.LVAsString(t.RawGetInt(i)))
			}
			if len(argv) == 0 {
				return fail(L, "run: no command")
			}
			if err := a.mayRun(argv); err != nil {
				return fail(L, "run: "+err.Error())
			}
			s.setStatus("running " + argv[0])
			start(s, func(ctx context.Context) {
				err := logbuf.Run(ctx, s.b, "", argv)
				switch {
				case ctx.Err() != nil:
				case err != nil:
					s.setStatus(err.Error())
				default:
					s.setStatus("exited")
				}
				a.logChanged()
			})
			L.Push(lua.LTrue)
			return 1
		}
	}
	L.SetField(mt, "__index", L.SetFuncs(L.NewTable(), methods))
	L.SetField(mt, "__len", L.NewFunction(func(L *lua.LState) int {
		L.Push(lua.LNumber(len(check(L).lines().Lines)))
		return 1
	}))

	m := L.NewTable()
	m.RawSetString("new", L.NewFunction(func(L *lua.LState) int {
		max := 0
		if o, ok := L.Get(1).(*lua.LTable); ok {
			if v, ok := o.RawGetString("max").(lua.LNumber); ok {
				max = int(v)
			}
		}
		s := &logSource{b: logbuf.New(max)}
		s.b.OnChange(a.logChanged)
		ud := L.NewUserData()
		ud.Value = s
		L.SetMetatable(ud, mt)
		L.Push(ud)
		return 1
	}))
	L.Push(m)
	return 1
}

// logNode reads a ui.log's fields.
func (a *App) logNode(n *ui.Node, t *lua.LTable, where string) error {
	l := &ui.Log{}
	n.Log = l
	switch v := t.RawGetString("source").(type) {
	case *lua.LUserData:
		s, ok := v.Value.(*logSource)
		if !ok {
			return fmt.Errorf("%s: source isn't a log (log.new())", where)
		}
		snap := s.lines()
		l.Lines, l.First, l.Version = snap.Lines, snap.First, snap.Version
	case *lua.LTable: // a plain list of lines
		for i := 1; i <= v.MaxN(); i++ {
			l.Lines = append(l.Lines, lua.LVAsString(v.RawGetInt(i)))
		}
		l.Version = uint64(len(l.Lines)) // changes are seen by count only
	case *lua.LNilType:
	default:
		return fmt.Errorf("%s: source is a log or a list of lines", where)
	}
	l.Filter = lua.LVAsString(t.RawGetString("filter"))
	l.Highlight = lua.LVAsString(t.RawGetString("highlight"))
	l.Numbers = lua.LVAsBool(t.RawGetString("numbers"))
	l.ANSI = lua.LVAsBool(t.RawGetString("ansi"))
	if ms, ok := t.RawGetString("marks").(*lua.LTable); ok {
		for i := 1; i <= ms.MaxN(); i++ {
			m, ok := ms.RawGetInt(i).(*lua.LTable)
			if !ok {
				return fmt.Errorf("%s: marks are {text, colour} pairs", where)
			}
			c, err := a.color(m.RawGetInt(2))
			if err != nil {
				return fmt.Errorf("%s: marks: %w", where, err)
			}
			l.Marks = append(l.Marks, ui.LogMark{Match: lua.LVAsString(m.RawGetInt(1)), Color: *c})
		}
	}
	return nil
}
