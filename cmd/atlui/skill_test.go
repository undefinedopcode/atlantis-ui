package main

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/undefinedopcode/atlantis-ui/internal/luaui"
	"github.com/undefinedopcode/atlantis-ui/internal/surface"
)

func TestSkillInstall(t *testing.T) {
	root := t.TempDir()
	run := func(args ...string) (string, error) {
		var out bytes.Buffer
		err := runSkill(append(args, "--dir", root), &out)
		return out.String(), err
	}
	d := filepath.Join(root, "atlui")
	if out, _ := run("status"); !strings.Contains(out, "missing") {
		t.Fatalf("status: %q", out)
	}
	if _, err := run("install"); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"SKILL.md", "reference.md", "guide.md", "examples/dashboard.lua", "examples/git.lua"} {
		if _, err := os.Stat(filepath.Join(d, f)); err != nil {
			t.Fatal(err)
		}
	}
	b, _ := os.ReadFile(filepath.Join(d, "SKILL.md"))
	if strings.Contains(string(b), "{{VERSION}}") || !strings.HasPrefix(string(b), "---\nname: atlui\n") {
		t.Fatalf("SKILL.md: %.80q", b)
	}
	if out, _ := run("status"); !strings.Contains(out, "current") {
		t.Fatalf("status after install: %q", out)
	}
	// Changed: outdated, and installed over.
	os.WriteFile(filepath.Join(d, "guide.md"), []byte("old"), 0o644)
	if out, _ := run("status"); !strings.Contains(out, "outdated") {
		t.Fatalf("status after a change: %q", out)
	}
	if _, err := run("install"); err != nil {
		t.Fatal(err)
	}
	if _, err := run("uninstall"); err != nil || isDir(d) {
		t.Fatalf("uninstall: %v, still there: %v", err, isDir(d))
	}
	// Someone else's skill of that name is left alone.
	os.MkdirAll(d, 0o755)
	os.WriteFile(filepath.Join(d, "SKILL.md"), []byte("---\nname: atlui\n---\nmine"), 0o644)
	if _, err := run("install"); err == nil {
		t.Fatal("installed over a foreign skill")
	}
	if _, err := run("uninstall"); err == nil {
		t.Fatal("removed a foreign skill")
	}
	if b, _ := os.ReadFile(filepath.Join(d, "SKILL.md")); !strings.HasSuffix(string(b), "mine") {
		t.Fatal("the foreign skill changed")
	}
	if _, err := run("install", "--force"); err != nil {
		t.Fatal(err)
	}
}

// The skill's Lua examples run.
func TestSkillExamplesRun(t *testing.T) {
	b, err := os.ReadFile("../../skill/SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	blocks := regexp.MustCompile("(?s)```lua\n(.*?)```").FindAllStringSubmatch(string(b), -1)
	ran := 0
	for _, m := range blocks {
		if !strings.Contains(m[1], "ui.run{") {
			continue // a fragment
		}
		p := filepath.Join(t.TempDir(), "app.lua")
		os.WriteFile(p, []byte(m[1]), 0o644)
		app, err := luaui.Load(p, luaui.Options{NoAtlantis: true, StateDir: t.TempDir()})
		if err != nil {
			t.Fatal(err)
		}
		app.SnapshotAfter(surface.Geometry{Cols: 80, Rows: 24, CellW: 9, CellH: 18}, 1e9)
		if e := app.Err(); e != "" {
			t.Fatalf("%s\n%s", e, m[1])
		}
		app.Close()
		ran++
	}
	if ran == 0 {
		t.Fatal("no example ran")
	}
}

// The examples' tests pass, as atlui test runs them.
func TestExampleTests(t *testing.T) {
	var out strings.Builder
	if err := runTests([]string{"--no-atlantis", "../../examples"}, &out); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
}
