package luaui

// The fs module: directory listings, read-only.
//
//	local fs = require("fs")
//	fs.list(dir)   -- {{name, path, dir, link, size, modified}, ...},
//	               -- folders first; or nil and why
//	fs.stat(path)  -- {name, path, dir, link, size, modified}, or nil, why
//	fs.read(path)  -- the file's text (up to 8 MB; not binary), or nil, why
//
// Only under paths named on atlui's command line after the script, or
// anywhere with --unsafe. modified is seconds since the epoch.

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	lua "github.com/undefinedopcode/gopher-lua"
)

// mayRead is whether path is, or is under, a path named on the command
// line (or anything, with --unsafe).
func (a *App) mayRead(path string) bool {
	if a.opts.Unsafe {
		return true
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return false
	}
	if r, err := filepath.EvalSymlinks(abs); err == nil {
		abs = r
	}
	for _, arg := range append(append([]string{}, a.opts.Args...), a.dropped...) {
		root, err := filepath.Abs(expandHome(arg))
		if err != nil {
			continue
		}
		if r, err := filepath.EvalSymlinks(root); err == nil {
			root = r
		}
		if abs == root || strings.HasPrefix(abs, root+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

func expandHome(p string) string {
	if strings.HasPrefix(p, "~/") || p == "~" {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, strings.TrimPrefix(p, "~"))
		}
	}
	return p
}

func (a *App) fsModule(L *lua.LState) int {
	entry := func(path string, fi os.FileInfo) *lua.LTable {
		t := L.CreateTable(0, 6)
		t.RawSetString("name", lua.LString(fi.Name()))
		t.RawSetString("path", lua.LString(path))
		dir := fi.IsDir()
		if fi.Mode()&os.ModeSymlink != 0 {
			t.RawSetString("link", lua.LTrue)
			if st, err := os.Stat(path); err == nil {
				dir = st.IsDir()
			}
		}
		t.RawSetString("dir", lua.LBool(dir))
		t.RawSetString("size", lua.LNumber(fi.Size()))
		t.RawSetString("modified", lua.LNumber(fi.ModTime().Unix()))
		return t
	}
	refuse := func(L *lua.LState, path string) int {
		L.Push(lua.LNil)
		L.Push(lua.LString(path + ": only paths named on the command line (atlui script.lua DIR...) may be read without --unsafe"))
		return 2
	}
	fail := func(L *lua.LState, err error) int {
		L.Push(lua.LNil)
		L.Push(lua.LString(err.Error()))
		return 2
	}
	m := L.NewTable()
	m.RawSetString("list", L.NewFunction(func(L *lua.LState) int {
		dir := expandHome(L.CheckString(1))
		if !a.mayRead(dir) {
			return refuse(L, dir)
		}
		des, err := os.ReadDir(dir)
		if err != nil {
			return fail(L, err)
		}
		type ent struct {
			t   *lua.LTable
			dir bool
			key string
		}
		var es []ent
		for _, de := range des {
			fi, err := de.Info()
			if err != nil {
				continue
			}
			t := entry(filepath.Join(dir, de.Name()), fi)
			es = append(es, ent{t, t.RawGetString("dir") == lua.LTrue, strings.ToLower(de.Name())})
		}
		sort.SliceStable(es, func(i, j int) bool {
			if es[i].dir != es[j].dir {
				return es[i].dir
			}
			return es[i].key < es[j].key
		})
		out := L.CreateTable(len(es), 0)
		for i, e := range es {
			out.RawSetInt(i+1, e.t)
		}
		L.Push(out)
		return 1
	}))
	m.RawSetString("stat", L.NewFunction(func(L *lua.LState) int {
		path := expandHome(L.CheckString(1))
		if !a.mayRead(path) {
			return refuse(L, path)
		}
		fi, err := os.Lstat(path)
		if err != nil {
			return fail(L, err)
		}
		L.Push(entry(path, fi))
		return 1
	}))
	m.RawSetString("read", L.NewFunction(func(L *lua.LState) int {
		path := expandHome(L.CheckString(1))
		if !a.mayRead(path) {
			return refuse(L, path)
		}
		fi, err := os.Stat(path)
		if err != nil {
			return fail(L, err)
		}
		if fi.IsDir() {
			return fail(L, errors.New(path+" is a folder"))
		}
		if fi.Size() > maxRead {
			return fail(L, fmt.Errorf("%s is %d MB; fs.read takes up to %d", path, fi.Size()>>20, maxRead>>20))
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return fail(L, err)
		}
		if bytes.IndexByte(data[:min(len(data), 8192)], 0) >= 0 {
			return fail(L, errors.New(path+" is binary"))
		}
		L.Push(lua.LString(data))
		return 1
	}))
	L.Push(m)
	return 1
}

// maxRead is the most fs.read reads.
const maxRead = 8 << 20
