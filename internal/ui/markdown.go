package ui

import (
	"strconv"
	"strings"
	"unicode"

	"github.com/undefinedopcode/atlantis-graphics/internal/layout"
)

// Markdown, as most READMEs write it: ATX headings, paragraphs, fenced
// code (coloured by its language), lists (nested, numbered, task
// boxes), block quotes, tables, rules, and inline code, emphasis,
// strikethrough and links. It becomes the other nodes: rich text, code
// views, grids.

// markdownNodes are a markdown node's blocks.
func (t *Tree) markdownNodes(n *Node, size float32) []*Node {
	lines := strings.Split(strings.ReplaceAll(n.Text, "\r\n", "\n"), "\n")
	return t.mdBlocks(lines, size, n.OnLink)
}

func (t *Tree) mdBlocks(lines []string, size float32, onLink func(string)) []*Node {
	var out []*Node
	para := []string{}
	flush := func() {
		if len(para) > 0 {
			out = append(out, t.mdText(strings.Join(para, " "), size, onLink, ""))
			para = para[:0]
		}
	}
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		trim := strings.TrimSpace(line)
		indent := len(line) - len(strings.TrimLeft(line, " \t"))
		switch {
		case trim == "":
			flush()
		case strings.HasPrefix(trim, "```") || strings.HasPrefix(trim, "~~~"):
			flush()
			fence := trim[:3]
			lang := strings.TrimSpace(trim[3:])
			var code []string
			for i++; i < len(lines) && !strings.HasPrefix(strings.TrimSpace(lines[i]), fence); i++ {
				code = append(code, strings.TrimPrefix(lines[i], strings.Repeat(" ", indent)))
			}
			out = append(out, t.mdCode(strings.Join(code, "\n"), lang, size))
		case strings.HasPrefix(trim, "#") && headingLevel(trim) > 0:
			flush()
			lvl := headingLevel(trim)
			text := strings.TrimSpace(strings.TrimRight(strings.TrimSpace(trim[lvl:]), "#"))
			scale := []float32{1.75, 1.4, 1.18, 1.05, 1, 0.95}[lvl-1]
			h := t.mdText(text, size*scale, onLink, "bold")
			if lvl <= 2 { // a rule under the big ones
				out = append(out, &Node{Type: "column", Props: Props{Gap: &[2]float32{6, 6}}, Children: []*Node{h,
					{Type: "box", Props: Props{Height: layout.Length(1), BG: &t.Theme.Line}}}})
			} else {
				out = append(out, h)
			}
		case isRule(trim):
			flush()
			out = append(out, &Node{Type: "box", Props: Props{Height: layout.Length(1), BG: &t.Theme.Line,
				Margin: &layout.Edges{Top: size * 0.3, Bottom: size * 0.3}}})
		case strings.HasPrefix(trim, ">"):
			flush()
			var quote []string
			for ; i < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i]), ">"); i++ {
				q := strings.TrimPrefix(strings.TrimSpace(lines[i]), ">")
				quote = append(quote, strings.TrimPrefix(q, " "))
			}
			i--
			kids := t.mdBlocks(quote, size, onLink)
			for _, k := range kids {
				if k.Type == "text" {
					k.Props.Style = "dim"
				}
			}
			out = append(out, &Node{Type: "row", Props: Props{Gap: &[2]float32{12, 12}}, Children: []*Node{
				{Type: "box", Props: Props{Width: layout.Length(3), BG: &t.Theme.Line, Radius: ptr(float32(1.5))}},
				{Type: "column", Props: Props{Gap: &[2]float32{size * 0.6, size * 0.6}, Grow: ptr(float32(1)), Shrink: ptr(float32(1)), MinWidth: layout.Length(0)}, Children: kids},
			}})
		case listMarker(trim) != "":
			flush()
			var block []string
			for ; i < len(lines); i++ {
				l := lines[i]
				lt := strings.TrimSpace(l)
				li := len(l) - len(strings.TrimLeft(l, " \t"))
				if lt == "" {
					// A blank line ends the list unless an item, or its
					// text, goes on after it.
					if i+1 < len(lines) {
						nl := lines[i+1]
						ni := len(nl) - len(strings.TrimLeft(nl, " \t"))
						if strings.TrimSpace(nl) != "" && (ni > indent || listMarker(strings.TrimSpace(nl)) != "" && ni >= indent) {
							block = append(block, "")
							continue
						}
					}
					break
				}
				if li < indent {
					break
				}
				block = append(block, l)
			}
			i--
			out = append(out, t.mdList(block, indent, size, onLink))
		case strings.HasPrefix(trim, "|") && i+1 < len(lines) && isTableRule(lines[i+1]):
			flush()
			var rows [][]string
			head := tableCells(trim)
			aligns := tableAligns(lines[i+1])
			for i += 2; i < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i]), "|"); i++ {
				rows = append(rows, tableCells(strings.TrimSpace(lines[i])))
			}
			i--
			out = append(out, t.mdTable(head, rows, aligns, size, onLink))
		default:
			para = append(para, trim)
		}
	}
	flush()
	return out
}

func ptr[T any](v T) *T { return &v }

func headingLevel(s string) int {
	n := 0
	for n < len(s) && s[n] == '#' {
		n++
	}
	if n == 0 || n > 6 || n < len(s) && s[n] != ' ' {
		return 0
	}
	return n
}

func isRule(s string) bool {
	s = strings.ReplaceAll(s, " ", "")
	if len(s) < 3 {
		return false
	}
	for _, c := range []string{"-", "*", "_"} {
		if strings.Trim(s, c) == "" {
			return true
		}
	}
	return false
}

// listMarker is the marker a list item starts with ("-", "1." ...).
func listMarker(s string) string {
	if len(s) >= 2 && strings.ContainsRune("-*+", rune(s[0])) && s[1] == ' ' {
		return s[:1]
	}
	i := 0
	for i < len(s) && i < 9 && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i > 0 && i+1 < len(s) && (s[i] == '.' || s[i] == ')') && s[i+1] == ' ' {
		return s[:i+1]
	}
	return ""
}

// mdList makes a list from its lines: items at indent, and what's
// indented further under each.
func (t *Tree) mdList(lines []string, indent int, size float32, onLink func(string)) *Node {
	type item struct {
		marker string
		body   []string
	}
	var items []item
	for _, l := range lines {
		lt := strings.TrimSpace(l)
		li := len(l) - len(strings.TrimLeft(l, " \t"))
		if m := listMarker(lt); m != "" && li <= indent+1 {
			items = append(items, item{m, []string{strings.TrimSpace(lt[len(m):])}})
			continue
		}
		if len(items) == 0 {
			continue
		}
		// Under the last item: drop the item's indent (its text's column).
		cut := min(li, indent+2)
		if len(l) >= cut {
			l = l[cut:]
		}
		items[len(items)-1].body = append(items[len(items)-1].body, l)
	}
	list := &Node{Type: "column", Props: Props{Gap: &[2]float32{size * 0.35, size * 0.35}}}
	for k, it := range items {
		bullet := "•"
		if it.marker[0] >= '0' && it.marker[0] <= '9' {
			bullet = it.marker
			if n, err := strconv.Atoi(strings.TrimRight(it.marker, ".)")); err == nil && k > 0 {
				bullet = strconv.Itoa(n) + it.marker[len(it.marker)-1:]
			}
		}
		body := it.body
		var mark *Node
		if first := body[0]; strings.HasPrefix(first, "[ ] ") || strings.HasPrefix(first, "[x] ") || strings.HasPrefix(first, "[X] ") {
			mark = &Node{Type: "checkbox", Props: Props{Checked: first[1] != ' ', Size: size}}
			body = append([]string{first[4:]}, body[1:]...)
		}
		left := &Node{Type: "label", Text: bullet, Props: Props{Style: "dim", Size: size, NoWrap: true,
			MinWidth: layout.Length(size * 1.1)}}
		if mark != nil {
			left = mark
		}
		kids := t.mdBlocks(body, size, onLink)
		list.Children = append(list.Children, &Node{Type: "row", Props: Props{Gap: &[2]float32{size * 0.45, size * 0.45}},
			Children: []*Node{left, {Type: "column", Props: Props{Gap: &[2]float32{size * 0.35, size * 0.35},
				Grow: ptr(float32(1)), Shrink: ptr(float32(1)), MinWidth: layout.Length(0)}, Children: kids}}})
	}
	return list
}

func isTableRule(l string) bool {
	l = strings.TrimSpace(l)
	if !strings.HasPrefix(l, "|") || !strings.Contains(l, "-") {
		return false
	}
	return strings.Trim(l, "|-: ") == ""
}

func tableCells(l string) []string {
	l = strings.TrimSuffix(strings.TrimPrefix(l, "|"), "|")
	var out []string
	for _, c := range strings.Split(l, "|") {
		out = append(out, strings.TrimSpace(c))
	}
	return out
}

func tableAligns(l string) []string {
	var out []string
	for _, c := range tableCells(strings.TrimSpace(l)) {
		switch {
		case strings.HasPrefix(c, ":") && strings.HasSuffix(c, ":"):
			out = append(out, "center")
		case strings.HasSuffix(c, ":"):
			out = append(out, "end")
		default:
			out = append(out, "start")
		}
	}
	return out
}

func (t *Tree) mdTable(head []string, rows [][]string, aligns []string, size float32, onLink func(string)) *Node {
	cols := len(head)
	g := &Node{Type: "grid", Props: Props{Gap: &[2]float32{size * 1.2, size * 0.5}}}
	for i := 0; i < cols; i++ {
		g.Props.Columns = append(g.Props.Columns, layout.Track{Kind: layout.TrackAuto})
	}
	cell := func(s string, bold bool, i int) *Node {
		style := ""
		if bold {
			style = "bold"
		}
		c := t.mdText(s, size, onLink, style)
		if i < len(aligns) && aligns[i] != "start" { // placed in its column by a row
			return &Node{Type: "row", Props: Props{Justify: aligns[i]}, Children: []*Node{c}}
		}
		return c
	}
	for i, h := range head {
		g.Children = append(g.Children, cell(h, true, i))
	}
	for _, r := range rows {
		for i := 0; i < cols; i++ {
			s := ""
			if i < len(r) {
				s = r[i]
			}
			g.Children = append(g.Children, cell(s, false, i))
		}
	}
	return &Node{Type: "box", Props: Props{Padding: &layout.Edges{Left: 12, Right: 12, Top: 8, Bottom: 8},
		Border: &t.Theme.Line, BorderWidth: ptr(float32(1)), Radius: ptr(float32(6)), AlignSelf: "start"},
		Children: []*Node{g}}
}

func (t *Tree) mdCode(code, lang string, size float32) *Node {
	if lang == "" {
		lang = "plain"
	}
	n := strings.Count(code, "\n") + 1
	lh := t.Mono.Face(size * 0.92).LineHeight
	return &Node{Type: "code", Code: &Code{Text: code, Language: strings.Fields(lang)[0]},
		Props: Props{Size: size * 0.92, Height: layout.Length(float32(n)*lh + 18 + scrollbarW)}}
}

// mdText is a paragraph's rich text.
func (t *Tree) mdText(s string, size float32, onLink func(string), style string) *Node {
	runs := inlineRuns(s)
	if style == "bold" {
		for i := range runs {
			runs[i].Bold = true
		}
	}
	return &Node{Type: "text", Runs: runs, OnLink: onLink, Props: Props{Size: size}}
}

// inlineRuns reads markdown's inline marks: `code`, **bold**, *italic*
// (or _), ~~strike~~, [links](to) and <https://autolinks>.
func inlineRuns(s string) []Run {
	var out []Run
	var cur Run
	var buf strings.Builder
	emit := func() {
		if buf.Len() > 0 {
			r := cur
			r.Text = buf.String()
			out = append(out, r)
			buf.Reset()
		}
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '\\' && i+1 < len(s) && strings.IndexByte("\\`*_[]()#+-.!~<>|", s[i+1]) >= 0:
			buf.WriteByte(s[i+1])
			i++
		case c == '`':
			j := strings.IndexByte(s[i+1:], '`')
			if j < 0 {
				buf.WriteByte(c)
				continue
			}
			emit()
			r := cur
			r.Code, r.Text = true, s[i+1:i+1+j]
			out = append(out, r)
			i += 1 + j
		case strings.HasPrefix(s[i:], "**") || strings.HasPrefix(s[i:], "__"):
			emit()
			cur.Bold = !cur.Bold
			i++
		case strings.HasPrefix(s[i:], "~~"):
			emit()
			cur.Strike = !cur.Strike
			i++
		case (c == '*' || c == '_') && emphasisEdge(s, i, cur.Italic):
			emit()
			cur.Italic = !cur.Italic
		case c == '[':
			close := strings.Index(s[i:], "](")
			end := -1
			if close > 0 {
				end = strings.IndexByte(s[i+close:], ')')
			}
			if close <= 0 || end < 0 {
				buf.WriteByte(c)
				continue
			}
			emit()
			label := s[i+1 : i+close]
			target := s[i+close+2 : i+close+end]
			for _, r := range inlineRuns(label) {
				r.Link = target
				r.Bold, r.Italic = r.Bold || cur.Bold, r.Italic || cur.Italic
				out = append(out, r)
			}
			i += close + end
		case c == '<' && (strings.HasPrefix(s[i:], "<http://") || strings.HasPrefix(s[i:], "<https://")):
			j := strings.IndexByte(s[i:], '>')
			if j < 0 {
				buf.WriteByte(c)
				continue
			}
			emit()
			u := s[i+1 : i+j]
			out = append(out, Run{Text: u, Link: u})
			i += j
		default:
			buf.WriteByte(c)
		}
	}
	emit()
	return out
}

// emphasisEdge is whether the * or _ at i opens (or, if open, closes)
// emphasis: not inside a word for _, and next to text.
func emphasisEdge(s string, i int, open bool) bool {
	prev, next := ' ', ' '
	if i > 0 {
		prev = rune(s[i-1])
	}
	if i+1 < len(s) {
		next = rune(s[i+1])
	}
	word := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }
	if s[i] == '_' && word(prev) && word(next) {
		return false
	}
	if open {
		return prev != ' '
	}
	return next != ' ' && next != rune(s[i])
}
