package luaui

// The proc module: the machine's processes and totals, as top shows them.
//
//	local proc = require("proc")
//	proc.list()    -- {{pid, ppid, name, command, user, state, threads,
//	               --   memory (bytes), cpu (% of one CPU), started}, ...}
//	proc.system()  -- {cpus, cpu (% of all), memory = {total, available,
//	               --   used}, swap = {total, used}, load = {1, 5, 15}, uptime}
//	proc.signal(pid, "TERM")  -- with --unsafe only: true, or nil and why
//
// CPU use is since the last call (0 at the first); times are seconds
// (started: since the epoch, as os.time). Reading is what ps does, so any
// script may; signals need --unsafe.

import (
	lua "github.com/undefinedopcode/gopher-lua"

	"github.com/undefinedopcode/atlantis-graphics/internal/sysinfo"
)

func (a *App) procModule(L *lua.LState) int {
	var s sysinfo.Sampler
	m := L.NewTable()
	num := func(t *lua.LTable, k string, v float64) { t.RawSetString(k, lua.LNumber(v)) }
	m.RawSetString("list", L.NewFunction(func(L *lua.LState) int {
		ps, err := s.Processes()
		if err != nil {
			L.Push(lua.LNil)
			L.Push(lua.LString(err.Error()))
			return 2
		}
		out := L.CreateTable(len(ps), 0)
		for i, p := range ps {
			t := L.CreateTable(0, 11)
			num(t, "pid", float64(p.PID))
			num(t, "ppid", float64(p.PPID))
			t.RawSetString("name", lua.LString(p.Name))
			t.RawSetString("command", lua.LString(p.Command))
			t.RawSetString("user", lua.LString(p.User))
			t.RawSetString("state", lua.LString(p.State))
			num(t, "threads", float64(p.Threads))
			num(t, "memory", float64(p.Memory))
			num(t, "cpu", p.CPU)
			if !p.Started.IsZero() {
				num(t, "started", float64(p.Started.Unix()))
			}
			out.RawSetInt(i+1, t)
		}
		L.Push(out)
		return 1
	}))
	m.RawSetString("system", L.NewFunction(func(L *lua.LState) int {
		sys, err := s.System()
		if err != nil {
			L.Push(lua.LNil)
			L.Push(lua.LString(err.Error()))
			return 2
		}
		t := L.NewTable()
		num(t, "cpus", float64(sys.CPUs))
		num(t, "cpu", sys.CPU)
		mem := L.NewTable()
		num(mem, "total", float64(sys.MemTotal))
		num(mem, "available", float64(sys.MemAvailable))
		num(mem, "used", float64(sys.MemTotal-sys.MemAvailable))
		t.RawSetString("memory", mem)
		swap := L.NewTable()
		num(swap, "total", float64(sys.SwapTotal))
		num(swap, "used", float64(sys.SwapTotal-sys.SwapFree))
		t.RawSetString("swap", swap)
		load := L.NewTable()
		for i, v := range sys.Load {
			load.RawSetInt(i+1, lua.LNumber(v))
		}
		t.RawSetString("load", load)
		num(t, "uptime", sys.Uptime.Seconds())
		L.Push(t)
		return 1
	}))
	if a.opts.Unsafe {
		m.RawSetString("signal", L.NewFunction(func(L *lua.LState) int {
			if err := sysinfo.Signal(L.CheckInt(1), L.OptString(2, "TERM")); err != nil {
				L.Push(lua.LNil)
				L.Push(lua.LString(err.Error()))
				return 2
			}
			L.Push(lua.LTrue)
			return 1
		}))
	}
	L.Push(m)
	return 1
}
