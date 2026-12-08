package ui

import "testing"

func TestWrapRunes(t *testing.T) {
	tr := tree()
	f := tr.Regular.Face(18)
	text := []rune("one two three four\nfive")
	w := f.Advance("one two thr")
	lines := wrapRunes(f, text, w)
	var got []string
	for _, l := range lines {
		got = append(got, string(text[l.start:l.end]))
	}
	want := []string{"one two ", "three four", "five"}
	if len(got) != len(want) {
		t.Fatalf("%q", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("%q, want %q", got, want)
		}
	}
	// A word longer than a line breaks inside it.
	long := []rune("abcdefghijklmnop")
	if ls := wrapRunes(f, long, f.Advance("abcde")); len(ls) < 3 {
		t.Fatalf("a long word made %d lines", len(ls))
	}
	if l := lineOf(lines, 8); l != 1 { // the start of "three": the second line
		t.Fatalf("cursor 8 on line %d", l)
	}
}

func TestNum(t *testing.T) {
	n := &Num{Min: 0.25, Max: 8, Step: 0.25, HasMin: true, HasMax: true}
	if v := n.snap(1.1); v != 1 {
		t.Fatalf("snap 1.1: %v", v)
	}
	if v := n.snap(9); v != 8 {
		t.Fatalf("snap 9: %v", v)
	}
	if n.format(2) != "2.00" {
		t.Fatalf("format: %q", n.format(2))
	}
	if _, ok := n.valid("9"); ok {
		t.Fatal("9 is past max")
	}
	if _, ok := n.valid("x"); ok {
		t.Fatal("x isn't a number")
	}
}
