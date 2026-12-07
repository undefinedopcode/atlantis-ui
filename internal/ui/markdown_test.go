package ui

import (
	"image"
	"strings"
	"testing"

	"github.com/undefinedopcode/atlantis-graphics/internal/input"
)

func TestInlineRuns(t *testing.T) {
	runs := inlineRuns("a **b** *c* `d*e` [f g](x.md) snake_case ~~h~~ <https://i>")
	var got []string
	for _, r := range runs {
		s := r.Text
		if r.Bold {
			s = "B(" + s + ")"
		}
		if r.Italic {
			s = "I(" + s + ")"
		}
		if r.Code {
			s = "C(" + s + ")"
		}
		if r.Strike {
			s = "S(" + s + ")"
		}
		if r.Link != "" {
			s = "L(" + s + "->" + r.Link + ")"
		}
		got = append(got, s)
	}
	want := "a |B(b)| |I(c)| |C(d*e)| |L(f g->x.md)| snake_case |S(h)| |L(https://i->https://i)"
	if strings.Join(got, "|") != want {
		t.Fatalf("\n got %s\nwant %s", strings.Join(got, "|"), want)
	}
}

func TestMarkdown(t *testing.T) {
	src := "# Title\n\nSome *text* with [a link](next.md).\n\n- one\n- two\n  1. inner\n- [x] done\n\n| A | B |\n|---|--:|\n| 1 | 2 |\n\n```lua\nlocal x = 1\n```\n\n> quoted\n"
	var followed string
	tr := tree()
	tr.Set(&Node{Type: "column", Children: []*Node{{Type: "markdown", ID: "md", Text: src, OnLink: func(s string) { followed = s }}}})
	count := map[string]int{}
	var link *box
	for _, b := range tr.boxes {
		count[b.n.Type]++
		if b.n.Type == "text" {
			for _, r := range b.n.Runs {
				if r.Link == "next.md" {
					link = b
				}
			}
		}
	}
	if count["code"] != 1 || count["checkbox"] != 1 || count["grid"] != 1 || count["text"] < 9 {
		t.Fatalf("blocks %v", count)
	}
	// Press the link: its target comes back.
	img := image.NewRGBA(image.Rect(0, 0, int(tr.w), int(tr.h)))
	tr.Paint(img)
	pieces, _, _ := tr.layoutRich(link.n, link.rect.X1-link.rect.X0+0.5)
	for _, p := range pieces {
		if p.run.Link != "" {
			pt := image.Pt(int(link.rect.X0+p.x+p.w/2), int(link.rect.Y0+p.y+5))
			tr.Pointer(input.MouseDown, input.ButtonLeft, pt)
			_, c := tr.Pointer(input.MouseUp, input.ButtonLeft, pt)
			if c == nil {
				t.Fatal("a link didn't click")
			}
			c()
			break
		}
	}
	if followed != "next.md" {
		t.Fatalf("followed %q", followed)
	}
}

func TestRichWrap(t *testing.T) {
	tr := tree()
	n := &Node{Type: "text", Runs: []Run{{Text: "one two three "}, {Text: "four", Bold: true}, {Text: " five six"}}}
	_, w1, h1 := tr.layoutRich(n, 0)
	_, w2, h2 := tr.layoutRich(n, w1/2)
	if h2 <= h1 || w2 > w1/2+1 {
		t.Fatalf("one line %vx%v, wrapped %vx%v", w1, h1, w2, h2)
	}
}
