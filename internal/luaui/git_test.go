package luaui

import (
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/undefinedopcode/atlantis-graphics/internal/input"
)

// TestGitExample runs examples/git.lua on a small repository made here:
// the permission screen, then, allowed, its changes, commits and diffs.
func TestGitExample(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	repo := t.TempDir()
	sh := func(args ...string) {
		c := exec.Command(args[0], args[1:]...)
		c.Dir = repo
		c.Env = append(os.Environ(), "GIT_AUTHOR_NAME=Ada", "GIT_AUTHOR_EMAIL=a@example.com",
			"GIT_COMMITTER_NAME=Ada", "GIT_COMMITTER_EMAIL=a@example.com")
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", args, out)
		}
	}
	sh("git", "init", "-q", "-b", "main")
	os.WriteFile(filepath.Join(repo, "main.go"), []byte("package main\n\nfunc main() {\n\tprintln(\"hi\")\n}\n"), 0o644)
	sh("git", "add", ".")
	sh("git", "commit", "-q", "-m", "Say hi")
	os.WriteFile(filepath.Join(repo, "main.go"), []byte("package main\n\nfunc main() {\n\tprintln(\"hello\")\n}\n"), 0o644)
	os.WriteFile(filepath.Join(repo, "notes.txt"), []byte("todo\n"), 0o644)

	src, _ := filepath.Abs("../../examples/git.lua")
	a, err := Load(src, Options{Args: []string{repo}, Approvals: filepath.Join(t.TempDir(), "a.json")})
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	a.tree.Resize(1100, 700, 18)
	a.rerender()
	shot := func(name string) {
		if dir := os.Getenv("ATLUI_SHOTS"); dir != "" {
			img := image.NewRGBA(image.Rect(0, 0, 1100, 700))
			a.Paint(img)
			f, _ := os.Create(filepath.Join(dir, name+".png"))
			png.Encode(f, img)
			f.Close()
		}
	}
	if !a.tree.HasText("git status --porcelain=v1 --branch") {
		t.Fatal("no permission screen")
	}
	a.answer(true, false)
	click := func(id string, dy float32) {
		r, ok := a.tree.Rect(id)
		if !ok {
			t.Fatalf("no %s", id)
		}
		p := image.Pt(int(r.X0)+30, int(r.Y0+dy))
		if _, c := a.tree.Pointer(input.MouseDown, input.ButtonLeft, p); c != nil {
			c()
		}
		if _, c := a.tree.Pointer(input.MouseUp, input.ButtonLeft, p); c != nil {
			c()
		}
	}
	click("refresh", 10)
	flush(a)
	if !a.tree.HasText("main.go") || !a.tree.HasText("Say hi") || !a.tree.HasText("main") {
		t.Fatal("no status or log")
	}
	click("files", 45) // the first row, under the header
	flush(a)
	shot("git-diff")
	if !a.tree.HasText(`println("hello")`) {
		t.Fatal("no diff")
	}
}
