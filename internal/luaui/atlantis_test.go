package luaui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fake is an atlantis command that answers as the real one would, and
// writes each argv it gets to a file.
const fake = `#!/bin/sh
echo "$*" >> "$(dirname "$0")/argv"
case "$1 $2 $3" in
"api call session.list") echo '{"sessions":[{"label":"work","session_id":"session:1"}]}' ;;
"api call session.list_blocks") echo '{"blocks":[{"block_id":"block:9","label":"shell"}]}' ;;
"api call boom") echo "atlantis api call: no such method" >&2; exit 1 ;;
"api call echo") echo "$4" ;;
esac
case "$1" in
capture) printf 'one\ntwo\n' ;;
events) echo '{"type":"block_exited","payload":{"block_id":"block:9","exit_code":3}}'
        echo 'not json'
        echo '{"type":"title_changed","payload":{"title":"vim"}}'
        sleep 5 ;;
esac
`

func fakeAtlantis(t *testing.T) (cmd, argv string) {
	dir := t.TempDir()
	cmd = filepath.Join(dir, "atlantis")
	os.WriteFile(cmd, []byte(fake), 0o755)
	return cmd, filepath.Join(dir, "argv")
}

func TestAtlantisCalls(t *testing.T) {
	cmd, argvFile := fakeAtlantis(t)
	a := load(t, `
local ui = require("ui")
local atl = require("atlantis")
local s = atl.sessions()
local b = atl.blocks("work")
local e = atl.call("echo", {label = "x", list = {1, 2}, n = 1.5})
local none, err = atl.call("boom")
local text = atl.capture("shell", {session = "work"})
local sent = atl.send("shell", "ls\n")
local out = atl.run{"split", "--label", "logs", "--", "tail", "-f", "x y"}
ui.run(function()
  return ui.column{
    ui.label{s[1].label .. " " .. s[1].session_id, id = "s"},
    ui.label{b.blocks[1].block_id, id = "b"},
    ui.label{e.label .. e.list[2] .. e.n, id = "e"},
    ui.label{tostring(none) .. " / " .. err, id = "err"},
    ui.label{text, id = "cap"},
    ui.label{tostring(sent) .. " " .. type(out), id = "sent"},
  }
end)`, Options{AtlantisCmd: cmd})
	for id, want := range map[string]string{
		"s":    "work session:1",
		"b":    "block:9",
		"e":    "x21.5",
		"err":  "nil / atlantis api call: no such method",
		"cap":  "one\ntwo\n",
		"sent": "true string",
	} {
		if got := a.tree.Find(id).Text; got != want {
			t.Errorf("%s: %q, want %q", id, got, want)
		}
	}
	argv, _ := os.ReadFile(argvFile)
	for _, want := range []string{
		"api call session.list_blocks -s work",
		"capture -b shell --trim -s work",
		"send -b shell ls\n",
		"split --label logs -- tail -f x y",
	} {
		if !strings.Contains(string(argv), want) {
			t.Errorf("no %q in\n%s", want, argv)
		}
	}
}

func TestAtlantisEvents(t *testing.T) {
	cmd, _ := fakeAtlantis(t)
	a := load(t, `
local ui = require("ui")
local atl = require("atlantis")
local seen = {}
atl.on("block_exited", function(p, typ) table.insert(seen, typ .. ":" .. p.exit_code) end)
atl.on("*", function(p, typ) table.insert(seen, "any:" .. typ) end)
ui.run(function() return ui.label{table.concat(seen, ","), id = "seen"} end)`, Options{AtlantisCmd: cmd})
	ch := make(chan func(), 8)
	a.post = func(f func()) { ch <- f }
	a.atl.listen()
	for range 2 {
		select {
		case f := <-ch:
			f()
		case <-time.After(5 * time.Second):
			t.Fatal("no event")
		}
	}
	if got := a.tree.Find("seen").Text; got != "block_exited:3,any:block_exited,any:title_changed" {
		t.Fatalf("seen %q", got)
	}
	a.Close()
	if err := a.atl.events.Wait(); err == nil {
		t.Fatal("the events command outlived the app")
	}
}

func TestNoAtlantis(t *testing.T) {
	a := load(t, `
local ui = require("ui")
local ok = pcall(require, "atlantis")
ui.run(function() return ui.label{tostring(ok), id = "ok"} end)`, Options{NoAtlantis: true})
	if a.tree.Find("ok").Text != "false" {
		t.Fatal("the atlantis module is there with NoAtlantis")
	}
}

func TestAtlantisAsync(t *testing.T) {
	cmd, _ := fakeAtlantis(t)
	a := load(t, `
local ui = require("ui")
local atl = require("atlantis")
local got, sent = "waiting", nil
local r = atl.sessions(function(list, err) got = list[1].label end)
atl.call("boom", function(v, err) sent = err end)
assert(r == nil, "an async call returned something")
ui.run(function()
  return ui.column{ui.label{got, id = "got"}, ui.label{tostring(sent), id = "err"}}
end)`, Options{AtlantisCmd: cmd})
	if got := a.tree.Find("got").Text; got != "waiting" {
		t.Fatalf("answered before the loop ran: %q", got)
	}
	ch := make(chan func(), 8)
	// Before the loop runs, results wait; then they go to it.
	time.Sleep(300 * time.Millisecond)
	a.mu.Lock()
	a.post = func(f func()) { ch <- f }
	pending := a.pending
	a.pending = nil
	a.mu.Unlock()
	for _, f := range pending {
		f()
	}
	deadline := time.After(5 * time.Second)
	for a.tree.Find("got").Text == "waiting" || a.tree.Find("err").Text == "nil" {
		select {
		case f := <-ch:
			f()
		case <-deadline:
			t.Fatalf("no answer: %q %q", a.tree.Find("got").Text, a.tree.Find("err").Text)
		}
	}
	if a.tree.Find("got").Text != "work" || a.tree.Find("err").Text != "atlantis api call: no such method" {
		t.Fatalf("%q %q", a.tree.Find("got").Text, a.tree.Find("err").Text)
	}
}

func TestPaneCLI(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"atlantis", "rex"} {
		os.WriteFile(filepath.Join(dir, n), []byte("#!/bin/sh\n"), 0o755)
	}
	only := t.TempDir()
	os.WriteFile(filepath.Join(only, "rex"), []byte("#!/bin/sh\n"), 0o755)
	for _, c := range []struct {
		env  map[string]string
		want string
	}{
		{nil, "atlantis"},
		{map[string]string{"REX_BIN_DIR": dir}, filepath.Join(dir, "atlantis")},
		{map[string]string{"REX_BIN_DIR": dir, "REX_SERVER": "unix:///x"}, filepath.Join(dir, "rex")},
		{map[string]string{"REX_BIN_DIR": only}, filepath.Join(only, "rex")},
		{map[string]string{"REX_BIN_DIR": t.TempDir()}, "atlantis"},
	} {
		if got := paneCLI(func(k string) string { return c.env[k] }); got != c.want {
			t.Errorf("%v: %s, want %s", c.env, got, c.want)
		}
	}
}
