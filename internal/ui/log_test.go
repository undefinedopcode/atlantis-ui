package ui

import (
	"fmt"
	"image"
	"testing"
	"time"

	"github.com/undefinedopcode/atlantis-graphics/internal/input"
)

func logTree(l *Log, follow bool) *Node {
	return &Node{Type: "column", Children: []*Node{
		{Type: "log", ID: "log", Log: l, Props: Props{Follow: follow}},
	}}
}

func lines(from, n int) []string {
	var out []string
	for i := from; i < from+n; i++ {
		lvl := "INFO"
		if i%10 == 0 {
			lvl = "ERROR"
		}
		out = append(out, fmt.Sprintf("%s request %d served", lvl, i))
	}
	return out
}

func TestLogFilter(t *testing.T) {
	tr := tree()
	l := &Log{Lines: lines(0, 100), Version: 1, Filter: "error"}
	tr.Set(logTree(l, false))
	if n := tr.Shown("log"); n != 10 {
		t.Fatalf("%d shown", n)
	}
	// More lines, the oldest 50 gone: only the new are filtered again.
	l2 := &Log{Lines: lines(50, 100), First: 50, Version: 2, Filter: "error"}
	tr.Set(logTree(l2, false))
	c := tr.logs["#log/lines"]
	if n := tr.Shown("log"); n != 10 {
		t.Fatalf("%d shown after more", n)
	}
	if s, num := c.line(0); s != "ERROR request 50 served" || num != 50 {
		t.Fatalf("first shown %q (%d)", s, num)
	}
	tr.Set(logTree(&Log{Lines: l2.Lines, First: 50, Version: 2}, false))
	if n := tr.Shown("log"); n != 100 {
		t.Fatalf("%d shown unfiltered", n)
	}
}

func TestLogFollow(t *testing.T) {
	tr := tree()
	tr.Set(logTree(&Log{Lines: lines(0, 10), Version: 1}, true))
	st := tr.scrolls["#log"]
	if st.maxY != 0 {
		t.Fatalf("10 lines scroll by %v", st.maxY)
	}
	tr.Set(logTree(&Log{Lines: lines(0, 1000), Version: 2}, true))
	if st.maxY == 0 || st.y != st.maxY {
		t.Fatalf("at %v of %v: not following", st.y, st.maxY)
	}
	// Scrolled up, it stays as more come.
	tr.scrollBy(tr.byKey["#log"], 0, -500)
	y := st.y
	tr.Set(logTree(&Log{Lines: lines(0, 1100), Version: 3}, true))
	if st.y != y {
		t.Fatalf("moved from %v to %v", y, st.y)
	}
}

func TestLogBig(t *testing.T) {
	tr := tree()
	big := lines(0, 100000)
	start := time.Now()
	tr.Set(logTree(&Log{Lines: big, Version: 1, Filter: "error", Highlight: "request", Numbers: true,
		Marks: []LogMark{{Match: "ERROR", Color: tr.Theme.Warning}}}, true))
	img := image.NewRGBA(image.Rect(0, 0, int(tr.w), int(tr.h)))
	tr.Paint(img)
	if d := time.Since(start); d > 200*time.Millisecond {
		t.Errorf("100000 lines took %v", d)
	}
	if n := tr.Shown("log"); n != 10000 {
		t.Fatalf("%d shown", n)
	}
	t.Logf("100000 lines filtered, laid out and drawn in %v", time.Since(start))
}

func TestLogSelect(t *testing.T) {
	tr := tree()
	tr.Set(logTree(&Log{Lines: lines(0, 100), Version: 1}, false))
	lb := tr.byKey["#log"].logLines
	at := func(i int) image.Point {
		h := lb.face.LineHeight
		return image.Pt(int(lb.rect.X0)+20, int(lb.rect.Y0+lb.ln.Style.Padding.Top+(float32(i)+0.5)*h))
	}
	tr.Pointer(input.MouseDown, input.ButtonLeft, at(2))
	tr.Pointer(input.MouseDrag, input.ButtonLeft, at(4))
	tr.Pointer(input.MouseUp, input.ButtonLeft, at(4))
	want := "INFO request 2 served\nINFO request 3 served\nINFO request 4 served\n"
	if got := tr.Selection(); got != want {
		t.Fatalf("selected %q", got)
	}
	// Shift+Down takes one more.
	tr.Key(input.Key{Code: input.KeyDown, Mods: input.Shift})
	if got := tr.Selection(); got != want+"INFO request 5 served\n" {
		t.Fatalf("after shift+down %q", got)
	}
	// The oldest lines go and a filter comes: the selection keeps its
	// lines, as far as they show.
	tr.Set(logTree(&Log{Lines: lines(1, 100), First: 1, Version: 2, Filter: "request 3"}, false))
	if got := tr.Selection(); got != "INFO request 3 served\n" {
		t.Fatalf("after a filter %q", got)
	}
	tr.Key(input.Key{Code: input.KeyEsc})
	if got := tr.Selection(); got != "" {
		t.Fatalf("after Esc %q", got)
	}
}
