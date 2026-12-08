package luaui

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
	"sort"

	lua "github.com/undefinedopcode/gopher-lua"
)

// require("json"): decode(text) gives tables (arrays from 1; null is
// nil, or json.null in arrays, to keep their length), encode(value,
// {indent = 2}) gives text: a table with only keys 1..n is an array,
// any other an object (its keys in order), json.null is null.

func (a *App) jsonModule(L *lua.LState) int {
	m := L.NewTable()
	null := L.NewUserData()
	null.Value = "json.null"
	m.RawSetString("null", null)
	m.RawSetString("decode", L.NewFunction(func(L *lua.LState) int {
		s := L.CheckString(1)
		d := json.NewDecoder(bytes.NewReader([]byte(s)))
		var v any
		if err := d.Decode(&v); err != nil {
			L.Push(lua.LNil)
			L.Push(lua.LString("json: " + err.Error()))
			return 2
		}
		L.Push(jsonToLua(L, v, null))
		return 1
	}))
	m.RawSetString("encode", L.NewFunction(func(L *lua.LState) int {
		v, err := luaToJSON(L.Get(1), null, 0)
		if err != nil {
			L.Push(lua.LNil)
			L.Push(lua.LString("json: " + err.Error()))
			return 2
		}
		indent := ""
		switch o := L.Get(2).(type) {
		case lua.LNumber:
			indent = spaces(int(o))
		case *lua.LTable:
			if n, ok := o.RawGetString("indent").(lua.LNumber); ok {
				indent = spaces(int(n))
			}
		}
		var b bytes.Buffer
		enc := json.NewEncoder(&b)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", indent)
		if err := enc.Encode(v); err != nil {
			L.Push(lua.LNil)
			L.Push(lua.LString("json: " + err.Error()))
			return 2
		}
		L.Push(lua.LString(bytes.TrimRight(b.Bytes(), "\n")))
		return 1
	}))
	L.Push(m)
	return 1
}

func spaces(n int) string {
	if n <= 0 {
		return ""
	}
	return string(bytes.Repeat([]byte(" "), min(n, 8)))
}

func jsonToLua(L *lua.LState, v any, null lua.LValue) lua.LValue {
	switch v := v.(type) {
	case []any:
		t := L.NewTable()
		for i, e := range v {
			x := jsonToLua(L, e, null)
			if x == lua.LNil {
				x = null // a hole would cut the array short
			}
			t.RawSetInt(i+1, x)
		}
		return t
	case map[string]any:
		t := L.NewTable()
		for k, e := range v {
			t.RawSetString(k, jsonToLua(L, e, null))
		}
		return t
	}
	return toLua(L, v)
}

// ordered is an object whose keys encode in order.
type ordered struct {
	keys []string
	vals map[string]any
}

func (o ordered) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, k := range o.keys {
		if i > 0 {
			b.WriteByte(',')
		}
		kj, _ := json.Marshal(k)
		b.Write(kj)
		b.WriteByte(':')
		vj, err := json.Marshal(o.vals[k])
		if err != nil {
			return nil, err
		}
		b.Write(vj)
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

func luaToJSON(v lua.LValue, null lua.LValue, depth int) (any, error) {
	if depth > 100 {
		return nil, errors.New("nested too deep (a table in itself?)")
	}
	switch v := v.(type) {
	case *lua.LNilType:
		return nil, nil
	case lua.LBool:
		return bool(v), nil
	case lua.LNumber:
		f := float64(v)
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return nil, errors.New("NaN and infinities have no JSON")
		}
		if f == math.Trunc(f) && math.Abs(f) < 1<<53 {
			return int64(f), nil
		}
		return f, nil
	case lua.LString:
		return string(v), nil
	case *lua.LUserData:
		if v == null {
			return nil, nil
		}
	case *lua.LTable:
		n := v.MaxN()
		keys := 0
		v.ForEach(func(lua.LValue, lua.LValue) { keys++ })
		if n > 0 && keys == n {
			arr := make([]any, n)
			for i := range arr {
				e, err := luaToJSON(v.RawGetInt(i+1), null, depth+1)
				if err != nil {
					return nil, err
				}
				arr[i] = e
			}
			return arr, nil
		}
		o := ordered{vals: map[string]any{}}
		var err error
		v.ForEach(func(k, e lua.LValue) {
			if err != nil {
				return
			}
			var x any
			x, err = luaToJSON(e, null, depth+1)
			key := lua.LVAsString(k)
			o.keys = append(o.keys, key)
			o.vals[key] = x
		})
		if err != nil {
			return nil, err
		}
		sort.Strings(o.keys)
		return o, nil
	}
	return nil, errors.New("can't encode a " + v.Type().String())
}
