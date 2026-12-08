package luaui

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	lua "github.com/undefinedopcode/gopher-lua"
)

// require("store"): a script's own values, kept between runs.
//
//	store.get(key [, default])  a copy of what was set, or default
//	store.set(key, value)       nil removes it; numbers, strings,
//	                            booleans and tables of them
//	store.keys()                the keys, sorted
//	store.clear()               everything gone
//	store.keep(key, defaults)   a table kept as it changes: read from
//	                            key (its fields over defaults'), and
//	                            saved there whenever a handler or timer
//	                            has changed it, however deep
//	store.file                  where they're kept
//
// The file is the script's (by its path), in $XDG_STATE_HOME/atlui (or
// ~/.local/state/atlui): one JSON object. Changes are written a moment
// after they're made and when the UI ends, whole and at once (a file
// written beside it, then renamed), so a crash leaves the last good one.
// Two copies of a script running at once: the last to write wins.

const (
	maxStore   = 4 << 20 // bytes, as JSON
	storeDelay = 400 * time.Millisecond
)

// kept is a table store.keep gave, and how it was last saved.
type kept struct {
	key  string
	t    *lua.LTable
	last string
}

type store struct {
	mu    sync.Mutex
	path  string
	vals  map[string]any // as json.Unmarshal gives them
	sizes map[string]int // each's entrySize
	total int
	dirty bool
	timer *time.Timer
	err   error // the last write's
	log   func(error)
}

func stateDir() string {
	dir := os.Getenv("XDG_STATE_HOME")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		dir = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(dir, "atlui")
}

// storeFile is where script's values are kept: named after it, and its
// path's hash, as two scripts may share a name.
func storeFile(dir, script string) string {
	abs, err := filepath.Abs(script)
	if err != nil {
		abs = script
	}
	if r, err := filepath.EvalSymlinks(abs); err == nil {
		abs = r
	}
	h := sha256.Sum256([]byte(abs))
	name := strings.TrimSuffix(filepath.Base(abs), filepath.Ext(abs))
	clean := strings.Map(func(r rune) rune {
		if r == '-' || r == '_' || r == '.' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' {
			return r
		}
		return '_'
	}, name)
	return filepath.Join(dir, clean+"-"+hex.EncodeToString(h[:6])+".json")
}

func openStore(path string, log func(error)) *store {
	s := &store{path: path, vals: map[string]any{}, sizes: map[string]int{}, log: log}
	defer func() {
		for k, v := range s.vals {
			s.sizes[k] = entrySize(k, v)
			s.total += s.sizes[k]
		}
	}()
	b, err := os.ReadFile(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		log(fmt.Errorf("store: %w", err))
	default:
		if err := json.Unmarshal(b, &s.vals); err != nil {
			// Kept aside rather than written over.
			bad := path + ".bad"
			os.Rename(path, bad)
			log(fmt.Errorf("store: %s isn't JSON (%v): moved to %s", path, err, bad))
			s.vals = map[string]any{}
		}
	}
	return s
}

// changed notes a change, to be written in a moment.
func (s *store) changed() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.dirty = true
	if s.timer == nil {
		s.timer = time.AfterFunc(storeDelay, func() { s.flush() })
	}
}

// flush writes the values if they changed.
func (s *store) flush() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.timer = nil
	if !s.dirty {
		return
	}
	s.dirty = false
	b, err := json.MarshalIndent(s.vals, "", "  ")
	if err == nil {
		err = writeWhole(s.path, b)
	}
	if err != nil && (s.err == nil || s.err.Error() != err.Error()) {
		s.log(fmt.Errorf("store: %w", err))
	}
	s.err = err
}

// close writes what's left; nothing after.
func (s *store) close() {
	s.mu.Lock()
	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
	s.mu.Unlock()
	s.flush()
}

// writeWhole replaces path with b: written beside it, then renamed.
func writeWhole(path string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(tmp, 0o600)
	}
	if err == nil {
		err = os.Rename(tmp, path)
	}
	if err != nil {
		os.Remove(tmp)
	}
	return err
}

// entrySize is a value's room in the file, roughly, as JSON.
func entrySize(key string, v any) int {
	b, _ := json.Marshal(v)
	return len(key) + len(b) + 8
}

func (a *App) storeModule(L *lua.LState) int {
	if a.store == nil {
		dir := a.opts.StateDir
		if dir == "" {
			dir = stateDir()
		}
		if dir == "" {
			L.RaiseError("store: no state folder ($XDG_STATE_HOME or a home)")
		}
		a.store = openStore(storeFile(dir, a.path), func(err error) { fmt.Fprintln(a.opts.Log, "atlui:", err) })
	}
	s := a.store
	m := L.NewTable()
	m.RawSetString("file", lua.LString(s.path))
	m.RawSetString("get", L.NewFunction(func(L *lua.LState) int {
		key := L.CheckString(1)
		s.mu.Lock()
		v, ok := s.vals[key]
		s.mu.Unlock()
		if !ok {
			L.Push(L.Get(2))
			return 1
		}
		L.Push(jsonToLua(L, v, lua.LNil))
		return 1
	}))
	m.RawSetString("set", L.NewFunction(func(L *lua.LState) int {
		key := L.CheckString(1)
		var v any
		if x := L.Get(2); x != lua.LNil {
			j, err := luaToJSON(x, nil, 0)
			if err != nil {
				L.ArgError(2, "store.set: "+err.Error())
			}
			// As it will read back: through JSON.
			b, err := json.Marshal(j)
			if err != nil {
				L.ArgError(2, "store.set: "+err.Error())
			}
			json.Unmarshal(b, &v)
		}
		size := 0
		if v != nil {
			size = entrySize(key, v)
		}
		s.mu.Lock()
		if n := s.total - s.sizes[key] + size; n > maxStore {
			s.mu.Unlock()
			L.RaiseError("store.set(%q): the store would be %d KB, past its %d KB", key, n>>10, maxStore>>10)
		}
		s.total += size - s.sizes[key]
		if v == nil {
			delete(s.vals, key)
			delete(s.sizes, key)
		} else {
			s.vals[key], s.sizes[key] = v, size
		}
		s.mu.Unlock()
		s.changed()
		return 0
	}))
	m.RawSetString("keep", L.NewFunction(func(L *lua.LState) int {
		key := L.CheckString(1)
		t := L.NewTable()
		if d, ok := L.Get(2).(*lua.LTable); ok {
			d.ForEach(func(k, v lua.LValue) { t.RawSet(k, v) })
		}
		s.mu.Lock()
		v, ok := s.vals[key]
		s.mu.Unlock()
		if obj, isObj := v.(map[string]any); ok && isObj {
			for k, x := range obj {
				t.RawSetString(k, jsonToLua(L, x, lua.LNil))
			}
		}
		k := &kept{key: key, t: t}
		if j, err := luaToJSON(t, nil, 0); err == nil {
			b, _ := json.Marshal(j)
			k.last = string(b)
		}
		for i, o := range a.kept {
			if o.key == key { // kept again: this one now
				a.kept = append(a.kept[:i], a.kept[i+1:]...)
				break
			}
		}
		a.kept = append(a.kept, k)
		L.Push(t)
		return 1
	}))
	m.RawSetString("keys", L.NewFunction(func(L *lua.LState) int {
		s.mu.Lock()
		keys := make([]string, 0, len(s.vals))
		for k := range s.vals {
			keys = append(keys, k)
		}
		s.mu.Unlock()
		sort.Strings(keys)
		t := L.NewTable()
		for i, k := range keys {
			t.RawSetInt(i+1, lua.LString(k))
		}
		L.Push(t)
		return 1
	}))
	m.RawSetString("clear", L.NewFunction(func(L *lua.LState) int {
		s.mu.Lock()
		s.vals, s.sizes, s.total = map[string]any{}, map[string]int{}, 0
		s.mu.Unlock()
		s.changed()
		return 0
	}))
	L.Push(m)
	return 1
}

// saveKept saves the tables store.keep gave that changed since.
func (a *App) saveKept() {
	if a.store == nil {
		return
	}
	s := a.store
	for _, k := range a.kept {
		j, err := luaToJSON(k.t, nil, 0)
		if err != nil {
			continue // a value JSON can't hold: noted once, below
		}
		b, err := json.Marshal(j)
		if err != nil || string(b) == k.last {
			continue
		}
		var v any
		json.Unmarshal(b, &v)
		size := entrySize(k.key, v)
		s.mu.Lock()
		if s.total-s.sizes[k.key]+size > maxStore {
			s.mu.Unlock()
			if k.last != "too big" {
				s.log(fmt.Errorf("store: %q is too big to keep (%d KB)", k.key, size>>10))
			}
			k.last = "too big"
			continue
		}
		s.total += size - s.sizes[k.key]
		s.vals[k.key], s.sizes[k.key] = v, size
		s.mu.Unlock()
		k.last = string(b)
		s.changed()
	}
}
