package input

import (
	"reflect"
	"testing"
)

// all parses every event in s.
func all(s string, more bool) []Event {
	var out []Event
	buf := []byte(s)
	for len(buf) > 0 {
		ev, n := Parse(buf, more)
		if n == 0 {
			out = append(out, strEvent("incomplete"))
			break
		}
		if ev != nil {
			out = append(out, ev)
		}
		buf = buf[n:]
	}
	return out
}

func (s strEvent) isEvent() {}

type strEvent string

func TestParse(t *testing.T) {
	for in, want := range map[string][]Event{
		"aZ":                               {Char('a'), Key{Code: KeyChar, Rune: 'Z', Mods: Shift}},
		"é日":                               {Char('é'), Char('日')},
		"\r\t\x7f":                         {Key{Code: KeyEnter}, Key{Code: KeyTab}, Key{Code: KeyBackspace}},
		"\x01\x17":                         {Key{Code: KeyChar, Rune: 'a', Mods: Ctrl}, Key{Code: KeyChar, Rune: 'w', Mods: Ctrl}},
		"\x1b":                             {Key{Code: KeyEsc}},
		"\x1bx":                            {Key{Code: KeyChar, Rune: 'x', Mods: Alt}},
		"\x1b\r":                           {Key{Code: KeyEnter, Mods: Alt}},
		"\x1b[A\x1bOB":                     {Key{Code: KeyUp}, Key{Code: KeyDown}},
		"\x1b[1;5C":                        {Key{Code: KeyRight, Mods: Ctrl}},
		"\x1b[1;2D":                        {Key{Code: KeyLeft, Mods: Shift}},
		"\x1b[5~\x1b[3;3~":                 {Key{Code: KeyPageUp}, Key{Code: KeyDelete, Mods: Alt}},
		"\x1bOP\x1b[15~\x1b[24;2~":         {Key{Code: KeyF, F: 1}, Key{Code: KeyF, F: 5}, Key{Code: KeyF, F: 12, Mods: Shift}},
		"\x1b[Z":                           {Key{Code: KeyBackTab, Mods: Shift}},
		"\x1b[29~":                         {Key{Code: KeyMenu}},
		"\x1b[<0;10;5M":                    {Mouse{Kind: MouseDown, Button: ButtonLeft, X: 9, Y: 4}},
		"\x1b[<2;1;1m":                     {Mouse{Kind: MouseUp, Button: ButtonRight}},
		"\x1b[<32;3;4M":                    {Mouse{Kind: MouseDrag, X: 2, Y: 3}},
		"\x1b[<35;3;4M":                    {Mouse{Kind: MouseMoved, X: 2, Y: 3}},
		"\x1b[<65;1;1M":                    {Mouse{Kind: ScrollDown}},
		"\x1b[<20;1;1M":                    {Mouse{Kind: MouseDown, Mods: Ctrl | Shift}},
		"\x1b[200~hi\r\nthere\x1b[201~x":   {Paste{Text: "hi\nthere"}, Char('x')},
		"\x1b[105;5u":                      {Key{Code: KeyChar, Rune: 'i', Mods: Ctrl}},
		"\x1b[27u":                         {Key{Code: KeyEsc}},
		"\x1b[9;2u":                        {Key{Code: KeyBackTab, Mods: Shift}},
		"\x1b[97;6u":                       {Key{Code: KeyChar, Rune: 'A', Mods: Ctrl | Shift}},
		"\x1b[13;5u":                       {Key{Code: KeyEnter, Mods: Ctrl}},
		"\x1b[?1u":                         {KeyboardEnhanced{}},
		"\x1b[?62;22c":                     nil,
		"\x1b[57441u":                      nil, // a lone modifier key
		"\x1b[I\x1b[O":                     {Focus{In: true}, Focus{}},
		"\x1b[?997;2n\x1b[?997;1n":         {SchemeChanged{}, SchemeChanged{Dark: true}},
		"\x1b[6;18;9t":                     {CellSize{W: 9, H: 18}},
		"\x1b_Gi=1;OK\x1b\\x":              {Char('x')},
		"\x1b]11;rgb:1e1e/1e1e/2e2e\x1b\\": {OSC{Body: "11;rgb:1e1e/1e1e/2e2e"}},
		"\x1b]4;1;rgb:cc/00/00\x07":        {OSC{Body: "4;1;rgb:cc/00/00"}},
	} {
		if got := all(in, false); !reflect.DeepEqual(got, want) {
			t.Errorf("%q: got %#v, want %#v", in, got, want)
		}
	}
}

func TestIncompleteSequencesWait(t *testing.T) {
	for _, in := range []string{"\x1b[", "\x1b[1;5", "\x1b[<0;1", "\x1b[200~half", "\xe6\x97", "\x1b_Gi=1;OK", "\x1b]11;rgb\x1b"} {
		if _, n := Parse([]byte(in), false); n != 0 {
			t.Errorf("%q: used %d bytes of an incomplete sequence", in, n)
		}
	}
	// A lone Escape waits only while more input is already there.
	if _, n := Parse([]byte("\x1b"), true); n != 0 {
		t.Error("escape with more input waits")
	}
}

func TestKeyNames(t *testing.T) {
	for k, want := range map[Key]string{
		{Code: KeyChar, Rune: 's', Mods: Ctrl}:  "Ctrl+s",
		{Code: KeyF, F: 5, Mods: Shift}:         "Shift+F5",
		{Code: KeyUp, Mods: Ctrl | Alt | Shift}: "Ctrl+Alt+Shift+Up",
		{Code: KeyEnter}:                        "Enter",
	} {
		if got := k.String(); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestModeReport(t *testing.T) {
	ev, n := parseCSI([]byte("\x1b[?1016;2$y"))
	if ev != (ModeReport{Mode: 1016, Value: 2}) || n != 11 {
		t.Fatalf("%#v %d", ev, n)
	}
	if ev, _ := parseCSI([]byte("\x1b[?1016;0$y")); ev != (ModeReport{Mode: 1016, Value: 0}) {
		t.Fatalf("%#v", ev)
	}
}
