package ui

import (
	"testing"
)

func kinds(lang, line string) map[string]SpanKind {
	out := map[string]SpanKind{}
	for _, s := range newHighlighter(lang).line(line) {
		out[line[s.Start:s.End]] = s.Kind
	}
	return out
}

func TestHighlight(t *testing.T) {
	cases := []struct {
		lang, line string
		want       map[string]SpanKind
	}{
		{"go", `func main() { fmt.Println("hi", 42) } // done`, map[string]SpanKind{
			"func": SpanKeyword, "main": SpanCall, "Println": SpanCall, `"hi"`: SpanString, "42": SpanNumber, "// done": SpanComment}},
		{"lua", `local x = "a" -- note`, map[string]SpanKind{"local": SpanKeyword, `"a"`: SpanString, "-- note": SpanComment}},
		{"python", `def f(x): return x + 1  # one`, map[string]SpanKind{"def": SpanKeyword, "f": SpanCall, "return": SpanKeyword, "1": SpanNumber, "# one": SpanComment}},
		{"json", `{"name": "atlui", "n": 3, "ok": true}`, map[string]SpanKind{`"name"`: SpanKeyword, `"atlui"`: SpanString, "3": SpanNumber, "true": SpanKeyword}},
		{"sh", `echo "x" # c`, map[string]SpanKind{"echo": SpanKeyword, `"x"`: SpanString, "# c": SpanComment}},
	}
	for _, c := range cases {
		got := kinds(c.lang, c.line)
		for text, k := range c.want {
			if got[text] != k {
				t.Errorf("%s %q: %q is %v, want %v (all: %v)", c.lang, c.line, text, got[text], k, got)
			}
		}
	}
	// A block comment carried across lines.
	h := newHighlighter("go")
	h.line("x := 1 /* starts")
	if s := h.line("still in it"); len(s) != 1 || s[0].Kind != SpanComment {
		t.Fatalf("%v", s)
	}
	if s := h.line("ends */ y"); s[0].Kind != SpanComment || s[0].End != len("ends */") {
		t.Fatalf("%v", s)
	}
}

func TestDiff(t *testing.T) {
	var c codeCache
	c.update(&Code{Language: "diff", Text: "diff --git a/x.go b/x.go\n--- a/x.go\n+++ b/x.go\n@@ -10,3 +10,4 @@\n a\n-b\n+c\n+d\n e\n"})
	want := []struct {
		kind     byte
		old, new int
	}{{'h', 0, 0}, {'h', 0, 0}, {'h', 0, 0}, {'@', 0, 0}, {' ', 10, 10}, {'-', 11, 0}, {'+', 0, 11}, {'+', 0, 12}, {' ', 12, 13}}
	for i, w := range want {
		if c.diff[i] != w.kind || c.old[i] != w.old || c.new[i] != w.new {
			t.Errorf("line %d %q: %c %d %d, want %c %d %d", i, c.lines[i], c.diff[i], c.old[i], c.new[i], w.kind, w.old, w.new)
		}
	}
}
