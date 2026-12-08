package luaui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testedApp = `local ui = require("ui")
local exec = require("exec")
exec.allow{"echo *"}
local ticks, out = 0, ""
ui.every(1000, function() ticks = ticks + 1 end)
ui.run(function()
  return ui.column{
    ui.label{"ticks " .. ticks, id = "ticks"},
    ui.button{"Run", id = "run", on_click = function()
      exec.run({"echo", "hi"}, function(r) out = r.stdout end)
    end},
    ui.label{out, id = "out"},
    ui.button{"Boom", id = "boom", on_click = function() error("kaboom") end},
    ui.button{"Toast", id = "toast", on_click = function() ui.toast("saved!", {title = "Done"}) end},
    ui.input{id = "name", value = ""},
  }
end)
`

const appTests = `local test = require("test")
test("timers run on the clock", function()
  local app = test.open("timers.lua", {allow = true})
  test.eq(app:text("ticks"), "ticks 0")
  app:wait(3500)
  test.eq(app:text("ticks"), "ticks 3")
end)
test("background calls finish", function()
  local app = test.open("timers.lua", {allow = true})
  app:click("run")
  test.eq(app:text("out"), "hi\n")
end)
test("asks first", function()
  local app = test.open("timers.lua")
  test.ok(app:has("echo"), "the gate lists the command")
  app:allow()
  test.eq(app:text("ticks"), "ticks 0")
end)
test("toasts and keys", function()
  local app = test.open("timers.lua", {allow = true})
  app:click("toast")
  test.ok(app:has("saved!"))
  app:wait(5000)
  test.ok(not app:has("saved!"), "the toast went")
  app:click("name"); app:type("ab"); app:key("backspace", "shift+tab")
  test.eq(app:text("name"), "a")
  test.eq(app:focused(), "toast")
end)
test("a failing script fails the test", function()
  local app = test.open("timers.lua", {allow = true})
  app:click("boom")
end)
test("a failing check", function()
  test.eq(1 + 1, 3, "maths")
end)
`

func TestRunTests(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "timers.lua"), []byte(testedApp), 0o644)
	path := filepath.Join(dir, "timers_test.lua")
	os.WriteFile(path, []byte(appTests), 0o644)
	var out strings.Builder
	r, err := RunTests(path, &out, Options{NoAtlantis: true})
	if err != nil {
		t.Fatal(err)
	}
	if r.Passed != 4 || r.Failed != 2 {
		t.Fatalf("%+v\n%s", r, out.String())
	}
	for _, want := range []string{
		"ok   timers_test.lua: timers run on the clock",
		"FAIL timers_test.lua: a failing script fails the test",
		"timers.lua failed: " + filepath.Join(dir, "timers.lua") + ":13: kaboom\n",
		"maths: got 2, want 3",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("no %q in\n%s", want, out.String())
		}
	}
	if strings.Contains(out.String(), "stack traceback") {
		t.Errorf("a traceback in\n%s", out.String())
	}
}

func TestRunTestsNone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x_test.lua")
	os.WriteFile(path, []byte("local x = 1"), 0o644)
	if _, err := RunTests(path, &strings.Builder{}, Options{}); err == nil || !strings.Contains(err.Error(), "no tests") {
		t.Fatalf("err %v", err)
	}
}

func TestParseKey(t *testing.T) {
	for _, name := range []string{"a", "A", "ctrl+s", "ctrl+shift+up", "enter", "f5", "space", "backtab", "alt+x", "esc"} {
		k, err := ParseKey(name)
		if err != nil {
			t.Fatal(err)
		}
		if got := KeyName(k); got != name && !(name == "backtab" && got == "backtab") {
			t.Errorf("%q came back %q", name, got)
		}
	}
	if _, err := ParseKey("hyper+x"); err == nil {
		t.Error("hyper+x parsed")
	}
}
