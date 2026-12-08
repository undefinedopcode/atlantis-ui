package luaui

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	lua "github.com/undefinedopcode/gopher-lua"
)

func TestCommandPatterns(t *testing.T) {
	cases := []struct {
		pat  string
		argv []string
		ok   bool
	}{
		{"git status --porcelain", []string{"git", "status", "--porcelain"}, true},
		{"git status --porcelain", []string{"git", "status"}, false},
		{"git status --porcelain", []string{"git", "status", "--porcelain", "-z"}, false},
		{"git log -n *", []string{"git", "log", "-n", "20"}, true},
		{"git log -n *", []string{"git", "log", "-n"}, false},
		{"git show *", []string{"git", "show", "--output=/tmp/x"}, false},
		{"git show ...", []string{"git", "show", "--output=/tmp/x"}, true},
		{"kubectl get ...", []string{"kubectl", "get"}, true},
		{"kubectl get ...", []string{"kubectl", "get", "pods", "-A"}, true},
		{"kubectl get ...", []string{"kubectl", "delete", "pods"}, false},
		{`grep "a b" *`, []string{"grep", "a b", "f"}, true},
	}
	for _, c := range cases {
		pat, err := parseCommand(c.pat)
		if err != nil {
			t.Fatal(err)
		}
		if got := matchCommand(pat, c.argv); got != c.ok {
			t.Errorf("%q ~ %q: %v", c.pat, c.argv, got)
		}
	}
	for _, bad := range []string{"", "* x", "a ... b", `a "b`} {
		if _, err := parseCommand(bad); err == nil {
			t.Errorf("%q was taken", bad)
		}
	}
}

func TestURLPrefixes(t *testing.T) {
	p, _ := parsePrefix("https://api.example.com/repos")
	for s, want := range map[string]bool{
		"https://api.example.com/repos":          true,
		"https://api.example.com/repos/x?y=1":    true,
		"https://api.example.com/repos?y=1":      true,
		"https://api.example.com/reposx":         false,
		"http://api.example.com/repos/x":         false,
		"https://api.example.com:8443/repos":     false,
		"https://evil.com/api.example.com/repos": false,
	} {
		u, _ := url.Parse(s)
		if got := matchURL(p, u); got != want {
			t.Errorf("%s: %v", s, got)
		}
	}
	if _, err := parsePrefix("ftp://x/"); err == nil {
		t.Error("ftp was taken")
	}
}

func TestJSON(t *testing.T) {
	a := load(t, `
local json = require("json")
local v = json.decode('{"b": [1, null, "x"], "a": {"n": 1.5, "t": true}}')
assert(v.a.n == 1.5 and v.a.t == true and #v.b == 3 and v.b[2] == json.null and v.b[3] == "x")
out = json.encode({b = {1, 2}, a = "q\"", c = json.null})
pretty = json.encode({x = 1}, {indent = 2})
local loop = {}; loop.me = loop
_, loopErr = json.encode(loop)
_, badErr = json.decode("{")
local ui = require("ui")
ui.run{render = function() return ui.label{"x"} end}`, Options{})
	if got := lua.LVAsString(a.L.GetGlobal("out")); got != `{"a":"q\"","b":[1,2],"c":null}` {
		t.Fatalf("encode: %s", got)
	}
	if got := lua.LVAsString(a.L.GetGlobal("pretty")); got != "{\n  \"x\": 1\n}" {
		t.Fatalf("indent: %q", got)
	}
	if a.L.GetGlobal("loopErr") == lua.LNil || a.L.GetGlobal("badErr") == lua.LNil {
		t.Fatal("a loop or bad JSON gave no error")
	}
}

// flush runs what background work delivered.
func flush(a *App) {
	a.inflight.Wait()
	a.mu.Lock()
	pending := a.pending
	a.pending = nil
	a.mu.Unlock()
	for _, f := range pending {
		f()
	}
}

func TestGateAndExec(t *testing.T) {
	approvals := filepath.Join(t.TempDir(), "allowed.json")
	dir := t.TempDir()
	script := filepath.Join(dir, "s.lua")
	src := `
local exec = require("exec")
local ui = require("ui")
exec.allow{"echo hi *", "sh -c ..."}
early = exec.run({"echo", "hi", "now"})
ui.run{render = function()
  rendered = true
  return ui.label{"app"}
end}`
	os.WriteFile(script, []byte(src), 0o644)
	open := func() *App {
		a, err := Load(script, Options{Approvals: approvals})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(a.Close)
		a.tree.Resize(900, 700, 18)
		a.rerender()
		return a
	}
	a := open()
	if !a.tree.HasText("s.lua asks to") || !a.tree.HasText("echo hi *") {
		t.Fatal("no gate")
	}
	if a.L.GetGlobal("rendered") != lua.LNil {
		t.Fatal("the script rendered before the answer")
	}
	if e := a.L.GetGlobal("early").(*lua.LTable); e.RawGetString("ok") != lua.LFalse {
		t.Fatal("a command ran before the answer")
	}
	a.answer(true, true)
	if a.L.GetGlobal("rendered") != lua.LTrue {
		t.Fatal("no render after Allow")
	}
	a.L.DoString(`r1 = require("exec").run({"echo", "hi", "there"})
r2 = require("exec").run({"echo", "bye"})
r3 = require("exec").run({"sh", "-c", "echo err >&2; exit 3"})
require("exec").run({"echo", "hi", "later"}, function(r) r4 = r end)`)
	flush(a)
	get := func(name, key string) string {
		return a.L.GetGlobal(name).(*lua.LTable).RawGetString(key).String()
	}
	if get("r1", "stdout") != "hi there\n" || get("r1", "ok") != "true" {
		t.Fatalf("r1: %q", get("r1", "stdout"))
	}
	if get("r2", "ok") != "false" || get("r2", "error") == "" {
		t.Fatal("echo bye ran")
	}
	if get("r3", "code") != "3" || get("r3", "stderr") != "err\n" {
		t.Fatalf("r3: %s %q", get("r3", "code"), get("r3", "stderr"))
	}
	if get("r4", "stdout") != "hi later\n" {
		t.Fatal("the background run gave nothing")
	}

	// Remembered: the same list doesn't ask again; another does.
	if b := open(); b.perms.state != permAllowed {
		t.Fatal("always wasn't kept")
	}
	os.WriteFile(script, []byte(src+"\n-- changed\n"), 0o644)
	if b := open(); b.perms.state != permAllowed {
		t.Fatal("a change outside the list asked again")
	}
	os.WriteFile(script, []byte(`local exec = require("exec")
exec.allow{"echo hi *", "sh -c ...", "rm ..."}
local ui = require("ui")
ui.run{render = function() return ui.label{"app"} end}`), 0o644)
	if b := open(); b.perms.state != permAsking {
		t.Fatal("a longer list didn't ask")
	}
}

func TestHTTP(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/hello":
			w.Header().Set("X-Test", "yes")
			fmt.Fprint(w, `{"hello": "world"}`)
		case "/api/away":
			http.Redirect(w, r, "/elsewhere", http.StatusFound)
		default:
			fmt.Fprint(w, "secret")
		}
	}))
	defer srv.Close()
	a := load(t, fmt.Sprintf(`
local http = require("http")
local json = require("json")
http.allow{%q}
local ui = require("ui")
ui.run{render = function() return ui.label{"x"} end}`, srv.URL+"/api/"), Options{Approvals: filepath.Join(t.TempDir(), "a.json")})
	a.answer(true, false)
	a.L.DoString(fmt.Sprintf(`
local http, json = require("http"), require("json")
http.get(%q, function(r, err) ok1 = r and json.decode(r.body).hello; hdr = r and r.headers["x-test"] end)
http.get(%q, function(r, err) err2 = err end)
http.get(%q, function(r, err) err3 = err end)`, srv.URL+"/api/hello", srv.URL+"/elsewhere", srv.URL+"/api/away"))
	flush(a)
	if lua.LVAsString(a.L.GetGlobal("ok1")) != "world" || lua.LVAsString(a.L.GetGlobal("hdr")) != "yes" {
		t.Fatalf("get: %v %v", a.L.GetGlobal("ok1"), a.L.GetGlobal("hdr"))
	}
	if a.L.GetGlobal("err2") == lua.LNil {
		t.Fatal("a URL outside the list was fetched")
	}
	if a.L.GetGlobal("err3") == lua.LNil {
		t.Fatal("a redirect outside the list was followed")
	}
}
