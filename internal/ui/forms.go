package ui

import (
	"image"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/undefinedopcode/atlantis-graphics/internal/input"
	"github.com/undefinedopcode/atlantis-graphics/internal/layout"
	"github.com/undefinedopcode/atlantis-graphics/internal/paint"
)

// Form fields: number (a text field with steppers), slider, date (a
// field opening a month's calendar), radio (one of several), and field
// (a label, a control, and a hint or an error under it).

// Num is a number field's or slider's value and bounds.
type Num struct {
	Value, Min, Max, Step float64
	HasMin, HasMax        bool
}

func (n *Num) clamp(v float64) float64 {
	if n.HasMin {
		v = math.Max(v, n.Min)
	}
	if n.HasMax {
		v = math.Min(v, n.Max)
	}
	return v
}

// snap rounds v to a whole number of steps from Min (or 0).
func (n *Num) snap(v float64) float64 {
	if n.Step <= 0 {
		return v
	}
	base := 0.0
	if n.HasMin {
		base = n.Min
	}
	v = base + math.Round((v-base)/n.Step)*n.Step
	return n.clamp(roundTo(v, n.decimals()))
}

// decimals is how many places its step has.
func (n *Num) decimals() int {
	s := strconv.FormatFloat(n.Step, 'f', -1, 64)
	if i := strings.IndexByte(s, '.'); i >= 0 {
		return len(s) - i - 1
	}
	return 0
}

func roundTo(v float64, d int) float64 {
	p := math.Pow(10, float64(d))
	return math.Round(v*p) / p
}

func (n *Num) format(v float64) string {
	return strconv.FormatFloat(roundTo(v, n.decimals()), 'f', n.decimals(), 64)
}

// valid is whether s is a number within the bounds.
func (n *Num) valid(s string) (float64, bool) {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return v, n.clamp(v) == v
}

func (t *Tree) buildForm(b *box, n *Node, s *layout.Style, size float32) (children []*Node, ok bool) {
	switch n.Type {
	case "number":
		num := n.Num
		if num == nil {
			num = &Num{Step: 1}
			n.Num = num
		}
		s.Direction = layout.Row
		s.Gap = [2]float32{4, 4}
		s.AlignItems = layout.AlignStretch
		text := num.format(num.Value)
		field := &Node{Type: "input", Props: Props{Value: &text, Invalid: n.Props.Invalid, Size: n.Props.Size,
			Placeholder: n.Props.Placeholder, Grow: ptr(float32(1)), MinWidth: layout.Length(size * 3)}}
		if n.ID != "" {
			field.ID = n.ID + ".field"
		}
		f := n.OnNumber
		field.OnChange = func(s string) {
			if v, ok := num.valid(s); ok && v != num.Value && f != nil {
				f(v)
			}
		}
		stepper := func(label string, dir float64) *Node {
			return &Node{Type: "button", Text: label, Props: Props{Size: n.Props.Size,
				Padding: &layout.Edges{Left: size * 0.55, Right: size * 0.55, Top: size * 0.3, Bottom: size * 0.3}},
				OnClick: func() {
					if v := num.clamp(num.snap(num.Value + dir*num.Step)); v != num.Value && f != nil {
						f(v)
					}
				}}
		}
		return []*Node{field, stepper("−", -1), stepper("+", 1)}, true
	case "slider":
		if n.Num == nil {
			n.Num = &Num{Max: 1, HasMax: true, HasMin: true, Step: 0.01}
		}
		b.face = t.face(n, size*0.9)
		b.focusable = true
		f := b.face
		num := n.Num
		b.ln.Measure = func(known [2]float32, _ [2]layout.AvailableSpace) [2]float32 {
			w := known[0]
			if w != w {
				w = size * 12
			}
			return [2]float32{w, max(f.LineHeight, size*1.3)}
		}
		s.MinSize[0] = layout.Length(size*4 + sliderLabelW(t, b, num))
		return nil, true
	case "date":
		b.face = t.face(n, size)
		f := b.face
		b.ln.Measure = func(known [2]float32, _ [2]layout.AvailableSpace) [2]float32 {
			w := max(f.Advance("Wed 28 Sep 2026"), f.Advance(n.Props.Placeholder)) + f.Advance("▾") + size
			if known[0] == known[0] {
				w = known[0]
			}
			return [2]float32{float32(math.Ceil(float64(w))), f.LineHeight}
		}
		s.Padding = layout.Edges{Left: size * 0.7, Right: size * 0.7, Top: size * 0.45, Bottom: size * 0.45}
		s.AlignSelf = layout.AlignStart
		return nil, true
	case "radio":
		s.Direction = layout.Column
		if n.Props.Direction == "row" || n.Props.Direction == "horizontal" {
			s.Direction = layout.Row
		}
		s.Gap = [2]float32{size * 0.5, size * 0.9}
		if s.Direction == layout.Row {
			s.Gap = [2]float32{size * 1.2, size * 0.5}
		}
		for i, item := range n.Items {
			rb := &Node{Type: "radiobutton", Text: item, Props: Props{Size: n.Props.Size, Color: n.Props.Color,
				Checked: n.Props.Selected != nil && *n.Props.Selected == i}}
			if n.ID != "" {
				rb.ID = n.ID + "." + strconv.Itoa(i)
			}
			if f := n.OnSelect; f != nil {
				rb.OnClick = func() { f(i) }
			}
			children = append(children, rb)
		}
		return children, true
	case "radiobutton":
		b.face = t.face(n, size)
		f := b.face
		mark := markSize("checkbox", f.LineHeight)
		b.ln.Measure = func(known [2]float32, _ [2]layout.AvailableSpace) [2]float32 {
			w, _ := f.Measure(n.Text, 0)
			return [2]float32{mark[0] + size*0.5 + float32(math.Ceil(float64(w))) + 1, max(f.LineHeight, mark[1])}
		}
		s.AlignSelf = layout.AlignStart
		return nil, true
	case "field":
		s.Direction = layout.Column
		s.Gap = [2]float32{size * 0.3, size * 0.3}
		if n.Text != "" {
			children = append(children, &Node{Type: "label", Text: n.Text, Props: Props{Style: "bold", Size: size * 0.92}})
		}
		for _, c := range n.Children {
			if n.Props.Error != "" {
				c.Props.Invalid = true
			}
			children = append(children, c)
		}
		if n.Props.Error != "" {
			red := t.ANSI(1)
			children = append(children, &Node{Type: "label", Text: n.Props.Error, Props: Props{Color: &red, Size: size * 0.88}})
		} else if n.Props.Hint != "" {
			children = append(children, &Node{Type: "label", Text: n.Props.Hint, Props: Props{Style: "dim", Size: size * 0.88}})
		}
		return children, true
	case "day":
		b.face = t.face(n, size*0.92)
		f := b.face
		b.ln.Measure = func(known [2]float32, _ [2]layout.AvailableSpace) [2]float32 {
			return [2]float32{f.Advance("00"), f.LineHeight}
		}
		s.Padding = layout.Edges{Left: size * 0.45, Right: size * 0.45, Top: size * 0.3, Bottom: size * 0.3}
		return nil, true
	case "calendar":
		s.Direction = layout.Column
		s.Gap = [2]float32{6, 6}
		s.Padding = layout.Edges{Left: 8, Right: 8, Top: 8, Bottom: 8}
		return n.Children, true
	}
	return nil, false
}

// sliderLabelW is the room a slider keeps for its value, on its right.
func sliderLabelW(t *Tree, b *box, num *Num) float32 {
	if b.n.Props.HideValue {
		return 0
	}
	u := b.n.Props.Unit
	w := max(b.face.Advance(num.format(num.Min)+u), b.face.Advance(num.format(num.Max)+u), b.face.Advance(num.format(num.Value)+u))
	return w + b.face.Size()*0.8
}

// sliderTrack is where a slider's track runs, left to right.
func (t *Tree) sliderTrack(b *box) (x0, x1, y float32) {
	r := b.rect.Inset(0)
	knob := b.face.LineHeight * 0.45
	return r.X0 + knob, r.X1 - knob - sliderLabelW(t, b, b.n.Num), (r.Y0 + r.Y1) / 2
}

// sliderValue is the slider's value at x.
func (t *Tree) sliderValue(b *box, x float32) float64 {
	num := b.n.Num
	x0, x1, _ := t.sliderTrack(b)
	k := float64(min(max((x-x0)/max(x1-x0, 1), 0), 1))
	return num.snap(num.Min + k*(num.Max-num.Min))
}

// slide moves a slider being dragged to x: its on_change, if the value
// moves.
func (t *Tree) slide(b *box, x float32) func() {
	v := t.sliderValue(b, x)
	if v == b.n.Num.Value || b.n.OnNumber == nil {
		return nil
	}
	b.n.Num.Value = v // so a drag doesn't send it again before the render
	f := b.n.OnNumber
	return func() { f(v) }
}

// Dates.

const dateForm = "2006-01-02"

// dateOf is a date field's value, if it has one.
func dateOf(n *Node) (time.Time, bool) {
	if n.Props.Value == nil {
		return time.Time{}, false
	}
	d, err := time.ParseInLocation(dateForm, *n.Props.Value, time.Local)
	return d, err == nil
}

// buildCalendar is a date field's popup: a month, with the field's day
// marked, and its arrows to the months either side.
func (t *Tree) buildCalendar(sb *box) *Node {
	if t.calView == nil {
		t.calView = map[string]time.Time{}
	}
	n := sb.n
	picked, has := dateOf(n)
	view, ok := t.calView[sb.key]
	if !ok {
		view = time.Now()
		if has {
			view = picked
		}
		view = time.Date(view.Year(), view.Month(), 1, 0, 0, 0, 0, time.Local)
		t.calView[sb.key] = view
	}
	key := sb.key
	shift := func(m int) func() {
		return func() {
			t.calView[key] = t.calView[key].AddDate(0, m, 0)
			t.refresh()
		}
	}
	pick := func(d time.Time) func() {
		return func() {
			t.open, t.focus = "", key
			delete(t.calView, key)
			if f := n.OnChange; f != nil {
				f(d.Format(dateForm))
				return
			}
			t.refresh()
		}
	}
	size := t.FontSize()
	small := &layout.Edges{Left: size * 0.5, Right: size * 0.5, Top: size * 0.2, Bottom: size * 0.2}
	head := &Node{Type: "row", Props: Props{Align: "center", Gap: &[2]float32{6, 6}}, Children: []*Node{
		{Type: "button", Text: "‹", OnClick: shift(-1), Props: Props{Padding: small}},
		{Type: "label", Text: view.Format("January 2006"), Props: Props{Style: "bold", Grow: ptr(float32(1)), TextAlign: "center", NoWrap: true}},
		{Type: "button", Text: "›", OnClick: shift(1), Props: Props{Padding: small}},
	}}
	grid := &Node{Type: "grid", Props: Props{Columns: []layout.Track{}, Gap: &[2]float32{2, 2}}}
	for range 7 {
		grid.Props.Columns = append(grid.Props.Columns, layout.Track{Kind: layout.TrackLength, Value: 0, HasMax: true, MaxKind: layout.TrackFr, MaxValue: 1})
	}
	for _, d := range []string{"Mo", "Tu", "We", "Th", "Fr", "Sa", "Su"} {
		grid.Children = append(grid.Children, &Node{Type: "label", Text: d, Props: Props{Style: "dim", TextAlign: "center", NoWrap: true, Size: size * 0.85}})
	}
	// From the Monday on or before the 1st, six weeks.
	start := view.AddDate(0, 0, -((int(view.Weekday()) + 6) % 7))
	today := time.Now()
	same := func(a, b time.Time) bool { return a.Year() == b.Year() && a.YearDay() == b.YearDay() }
	for i := range 42 {
		d := start.AddDate(0, 0, i)
		day := &Node{Type: "day", Text: strconv.Itoa(d.Day()), OnClick: pick(d), Props: Props{
			Checked: has && same(d, picked), Primary: same(d, today)}}
		if d.Month() != view.Month() {
			day.Props.Style = "dim"
		}
		grid.Children = append(grid.Children, day)
	}
	foot := &Node{Type: "row", Props: Props{Justify: "space_between"}, Children: []*Node{
		{Type: "button", Text: "Today", OnClick: pick(today), Props: Props{Padding: small}},
	}}
	return &Node{Type: "calendar", Children: []*Node{head, grid, foot}}
}

// Keys.

func (t *Tree) formKey(b *box, k input.Key) ([]image.Rectangle, func(), bool) {
	n := b.n
	// A number field's text: Up and Down step it.
	if b.input != nil && b.parent != nil && b.parent.n.Type == "number" {
		num, f := b.parent.n.Num, b.parent.n.OnNumber
		dir := 0.0
		switch k.Code {
		case input.KeyUp:
			dir = 1
		case input.KeyDown:
			dir = -1
		case input.KeyPageUp:
			dir = 10
		case input.KeyPageDown:
			dir = -10
		default:
			return nil, nil, false
		}
		if v := num.clamp(num.snap(num.Value + dir*num.Step)); v != num.Value && f != nil {
			return nil, func() { f(v) }, true
		}
		return nil, nil, true
	}
	switch n.Type {
	case "slider":
		num, f := n.Num, n.OnNumber
		v := num.Value
		big := math.Max(num.Step, (num.Max-num.Min)/10)
		switch k.Code {
		case input.KeyLeft, input.KeyDown:
			v -= num.Step
		case input.KeyRight, input.KeyUp:
			v += num.Step
		case input.KeyPageDown:
			v -= big
		case input.KeyPageUp:
			v += big
		case input.KeyHome:
			v = num.Min
		case input.KeyEnd:
			v = num.Max
		default:
			return nil, nil, false
		}
		if v = num.snap(v); v != num.Value && f != nil {
			return nil, func() { f(v) }, true
		}
		return nil, nil, true
	case "date":
		if k.Code == input.KeyEsc && t.open == b.key {
			return nil, t.selectClick(b.key), true
		}
		days := map[input.KeyCode]int{input.KeyLeft: -1, input.KeyRight: 1, input.KeyUp: -7, input.KeyDown: 7}[k.Code]
		if days == 0 {
			return nil, nil, false
		}
		d, ok := dateOf(n)
		if !ok {
			d = time.Now()
		} else {
			d = d.AddDate(0, 0, days)
		}
		if f := n.OnChange; f != nil {
			s := d.Format(dateForm)
			if t.open == b.key { // the calendar follows
				t.calView[b.key] = time.Date(d.Year(), d.Month(), 1, 0, 0, 0, 0, time.Local)
			}
			return nil, func() { f(s) }, true
		}
		return nil, nil, true
	case "radiobutton":
		step := map[input.KeyCode]int{input.KeyLeft: -1, input.KeyUp: -1, input.KeyRight: 1, input.KeyDown: 1}[k.Code]
		if step == 0 {
			return nil, nil, false
		}
		var sibs []*box
		at := -1
		for _, o := range t.boxes {
			if o.parent == b.parent && o.n.Type == "radiobutton" {
				if o == b {
					at = len(sibs)
				}
				sibs = append(sibs, o)
			}
		}
		j := at + step
		if at < 0 || j < 0 || j >= len(sibs) {
			return nil, nil, true
		}
		old := t.focus
		t.focus = sibs[j].key
		return t.restate(old, t.focus), sibs[j].n.OnClick, true
	}
	return nil, nil, false
}

// Painting.

func (t *Tree) paintForm(dst *image.RGBA, b *box, in paint.Rect) bool {
	n, p, th := b.n, b.n.Props, t.Theme
	hover := b.key == t.hover
	focused := b.key == t.focus
	switch n.Type {
	case "slider":
		num, f := n.Num, b.face
		x0, x1, y := t.sliderTrack(b)
		k := float32(0)
		if num.Max > num.Min {
			k = float32((num.Value - num.Min) / (num.Max - num.Min))
		}
		k = min(max(k, 0), 1)
		on := or(p.Color, th.Accent)
		paint.Box{Radius: 2, Fill: th.Line}.Draw(dst, paint.Rect{X0: x0, Y0: y - 2, X1: x1, Y1: y + 2})
		x := x0 + (x1-x0)*k
		paint.Box{Radius: 2, Fill: on}.Draw(dst, paint.Rect{X0: x0, Y0: y - 2, X1: x, Y1: y + 2})
		r := f.LineHeight * 0.42
		if hover || focused || t.slideKey == b.key {
			paint.Box{Radius: r + 4, Fill: mix(th.BG, on, 0.3)}.Draw(dst, paint.Rect{X0: x - r - 4, Y0: y - r - 4, X1: x + r + 4, Y1: y + r + 4})
		}
		paint.Box{Radius: r, Fill: th.FG, Border: on, BorderW: 2}.Draw(dst, paint.Rect{X0: x - r, Y0: y - r, X1: x + r, Y1: y + r})
		if !p.HideValue {
			s := num.format(num.Value) + p.Unit
			f.Draw(dst, b.rect.X1-f.Advance(s), y-f.LineHeight/2+f.Ascent, s, th.Dim)
		}
	case "date":
		fill := th.Button
		if hover || t.open == b.key {
			fill = th.ButtonHover
		}
		border := fill
		if p.Invalid {
			border = t.ANSI(1)
		}
		paint.Box{Radius: or(p.Radius, 8), Fill: fill, Border: border, BorderW: 1}.Draw(dst, b.rect)
		f := b.face
		label, fg := p.Placeholder, th.Dim
		if d, ok := dateOf(n); ok {
			label, fg = d.Format("Mon 2 Jan 2006"), th.FG
		}
		chev := f.Advance("▾")
		f.Draw(clipTo(dst, in), in.X0, in.Y0+f.Ascent, fitText(f, label, in.X1-in.X0-chev-f.Size()*0.5), fg)
		f.Draw(dst, in.X1-chev, in.Y0+f.Ascent, "▾", th.Dim)
	case "radiobutton":
		f := b.face
		m := markSize("checkbox", f.LineHeight)
		cy := (in.Y0 + in.Y1) / 2
		r := paint.Rect{X0: in.X0, Y0: cy - m[1]/2, X1: in.X0 + m[0], Y1: cy + m[1]/2}
		on := or(p.Color, th.Accent)
		border := th.Line
		if hover {
			border = th.Dim
		}
		if p.Checked {
			border = on
		}
		paint.Box{Radius: m[1] / 2, Fill: th.BG, Border: border, BorderW: 1.5}.Draw(dst, r)
		if p.Checked {
			paint.Box{Radius: m[1] / 2, Fill: on}.Draw(dst, r.Inset(m[1]*0.27))
		}
		f.Draw(clipTo(dst, b.rect), r.X1+f.Size()*0.5, cy-f.LineHeight/2+f.Ascent, n.Text, th.FG)
	case "day":
		f := b.face
		fg := th.FG
		if p.Style == "dim" {
			fg = th.Dim
		}
		fill, border := th.Panel, th.Panel
		if hover {
			fill = th.ButtonHover
		}
		if p.Primary { // today
			border = th.Dim
		}
		if p.Checked {
			fill, border, fg = th.Accent, th.Accent, th.BG
		}
		paint.Box{Radius: 6, Fill: fill, Border: border, BorderW: 1}.Draw(dst, b.rect)
		s := n.Text
		f.Draw(dst, (b.rect.X0+b.rect.X1-f.Advance(s))/2, in.Y0+f.Ascent, s, fg)
	case "calendar":
	default:
		return false
	}
	return true
}
