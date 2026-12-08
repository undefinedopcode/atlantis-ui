package luaui

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/undefinedopcode/atlantis-graphics/internal/input"
)

func TestViz(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "big"), 0o755)
	os.WriteFile(filepath.Join(dir, "big", "a.bin"), make([]byte, 50000), 0o644)
	os.WriteFile(filepath.Join(dir, "small.txt"), make([]byte, 5000), 0o644)
	src, _ := os.ReadFile("../../examples/viz.lua")
	a := load(t, string(src), Options{Args: []string{dir}})
	a.tree.Resize(1100, 1100, 18)
	a.rerender()

	// Hover a heatmap cell, then the treemap's biggest folder, and press it.
	heat, _ := a.tree.Rect("heat")
	if d, _ := a.tree.Pointer(input.MouseMoved, 0, image.Pt(int(heat.X1)-20, int(heat.Y0)+30)); len(d) == 0 {
		t.Fatal("no hover on the heatmap")
	}
	disk, _ := a.tree.Rect("disk")
	p := image.Pt(int(disk.X0)+30, int(disk.Y0+disk.Y1)/2)
	a.tree.Pointer(input.MouseMoved, 0, p)
	img := image.NewRGBA(image.Rect(0, 0, 1100, 1100))
	a.Paint(img)
	if path := os.Getenv("ATLUI_SHOT"); path != "" {
		f, _ := os.Create(path)
		png.Encode(f, img)
		f.Close()
	}
	a.tree.Pointer(input.MouseDown, input.ButtonLeft, p)
	_, c := a.tree.Pointer(input.MouseUp, input.ButtonLeft, p)
	if c == nil {
		t.Fatal("a treemap press gave nothing")
	}
	c()
	if _, ok := a.tree.Rect("up"); !ok { // only shown inside a folder
		t.Fatal("didn't go into the folder")
	}
}
