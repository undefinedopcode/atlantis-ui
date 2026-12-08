package input

import (
	"bytes"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Parse reads one event from the start of buf. It returns the event (nil
// for sequences that mean nothing to us) and how many bytes it used, or
// n == 0 if buf holds only the start of a sequence. more says whether
// more input is already waiting, which decides whether a lone Escape is
// the Escape key or the start of a sequence.
func Parse(buf []byte, more bool) (ev Event, n int) {
	if len(buf) == 0 {
		return nil, 0
	}
	switch b := buf[0]; {
	case b == 0x1b:
		return parseEsc(buf, more)
	case b == '\r' || b == '\n':
		return Key{Code: KeyEnter}, 1
	case b == '\t':
		return Key{Code: KeyTab}, 1
	case b == 0x7f || b == 0x08:
		return Key{Code: KeyBackspace}, 1
	case b == 0:
		return Key{Code: KeyChar, Rune: ' ', Mods: Ctrl}, 1
	case b >= 0x01 && b <= 0x1a:
		return Key{Code: KeyChar, Rune: rune('a' + b - 1), Mods: Ctrl}, 1
	case b >= 0x1c && b <= 0x1f:
		return Key{Code: KeyChar, Rune: rune('4' + b - 0x1c), Mods: Ctrl}, 1
	}
	if !utf8.FullRune(buf) {
		return nil, 0
	}
	r, size := utf8.DecodeRune(buf)
	return Char(r), size
}

func parseEsc(buf []byte, more bool) (Event, int) {
	if len(buf) == 1 {
		if more {
			return nil, 0
		}
		return Key{Code: KeyEsc}, 1
	}
	switch buf[1] {
	case '[':
		return parseCSI(buf)
	case 'O':
		if len(buf) < 3 {
			return nil, 0
		}
		switch c := buf[2]; c {
		case 'A', 'B', 'C', 'D', 'H', 'F':
			return Key{Code: finalKeys[c]}, 3
		case 'P', 'Q', 'R', 'S':
			return Key{Code: KeyF, F: int(c-'P') + 1}, 3
		}
		return nil, 3
	case 0x1b:
		return Key{Code: KeyEsc}, 1
	case '_', ']', 'P':
		// APC (Kitty graphics replies), OSC (colour replies), DCS: up to
		// ST, or BEL for OSC.
		return parseString(buf)
	}
	// Alt+key: Escape then the key.
	ev, n := Parse(buf[1:], more)
	if n == 0 {
		return nil, 0
	}
	if k, ok := ev.(Key); ok {
		k.Mods |= Alt
		return k, n + 1
	}
	return ev, n + 1
}

// parseString reads an escape string from ESC _, ESC ] or ESC P to ST
// (ESC \\) or, for OSC, BEL. Only OSC bodies are reported.
func parseString(buf []byte) (Event, int) {
	for i := 2; i < len(buf); i++ {
		end := 0
		switch {
		case buf[i] == 0x07 && buf[1] == ']':
			end = i + 1
		case buf[i] == 0x1b && i+1 < len(buf) && buf[i+1] == '\\':
			end = i + 2
		case buf[i] == 0x1b && i+1 == len(buf):
			return nil, 0
		}
		if end == 0 {
			continue
		}
		if buf[1] == ']' {
			return OSC{Body: string(buf[2:i])}, end
		}
		return nil, end
	}
	return nil, 0
}

var finalKeys = map[byte]KeyCode{
	'A': KeyUp, 'B': KeyDown, 'C': KeyRight, 'D': KeyLeft, 'H': KeyHome, 'F': KeyEnd,
}

// tildeKeys are the CSI n ~ keys.
var tildeKeys = map[int]Key{
	1: {Code: KeyHome}, 2: {Code: KeyInsert}, 3: {Code: KeyDelete}, 4: {Code: KeyEnd},
	5: {Code: KeyPageUp}, 6: {Code: KeyPageDown}, 7: {Code: KeyHome}, 8: {Code: KeyEnd},
	11: {Code: KeyF, F: 1}, 12: {Code: KeyF, F: 2}, 13: {Code: KeyF, F: 3}, 14: {Code: KeyF, F: 4},
	15: {Code: KeyF, F: 5}, 17: {Code: KeyF, F: 6}, 18: {Code: KeyF, F: 7}, 19: {Code: KeyF, F: 8},
	20: {Code: KeyF, F: 9}, 21: {Code: KeyF, F: 10}, 23: {Code: KeyF, F: 11}, 24: {Code: KeyF, F: 12},
	29: {Code: KeyMenu},
}

// mods decodes an xterm modifier parameter (1 + bits).
func mods(p int) Mods {
	if p <= 1 {
		return 0
	}
	p--
	var m Mods
	if p&1 != 0 {
		m |= Shift
	}
	if p&2 != 0 {
		m |= Alt
	}
	if p&4 != 0 {
		m |= Ctrl
	}
	if p&8 != 0 {
		m |= Super
	}
	return m
}

var pasteEnd = []byte("\x1b[201~")

func parseCSI(buf []byte) (Event, int) {
	// Find the final byte (0x40-0x7e) after parameter bytes.
	end := -1
	for i := 2; i < len(buf); i++ {
		if buf[i] >= 0x40 && buf[i] <= 0x7e {
			end = i
			break
		}
	}
	if end < 0 {
		return nil, 0
	}
	params := string(buf[2:end])
	final := buf[end]
	n := end + 1

	if params == "200" && final == '~' {
		i := bytes.Index(buf[n:], pasteEnd)
		if i < 0 {
			return nil, 0
		}
		text := strings.ReplaceAll(string(buf[n:n+i]), "\r\n", "\n")
		return Paste{Text: strings.ReplaceAll(text, "\r", "\n")}, n + i + len(pasteEnd)
	}
	if strings.HasPrefix(params, "<") && (final == 'M' || final == 'm') {
		return parseSGRMouse(params[1:], final == 'm'), n
	}
	if strings.HasPrefix(params, "?") {
		if final == 'u' {
			return KeyboardEnhanced{}, n
		}
		if v, ok := strings.CutPrefix(params, "?997;"); ok && final == 'n' {
			return SchemeChanged{Dark: v == "1"}, n
		}
		if v, ok := strings.CutSuffix(params[1:], "$"); ok && final == 'y' { // DECRPM
			if m, val, ok := strings.Cut(v, ";"); ok {
				mi, err1 := strconv.Atoi(m)
				vi, err2 := strconv.Atoi(val)
				if err1 == nil && err2 == nil {
					return ModeReport{Mode: mi, Value: vi}, n
				}
			}
		}
		return nil, n // device attributes and other replies
	}

	nums := strings.Split(params, ";")
	num := func(i int) int {
		if i >= len(nums) {
			return 0
		}
		// Kitty may add ":alternates" or ":event-type" to a field.
		f, _, _ := strings.Cut(nums[i], ":")
		v, _ := strconv.Atoi(f)
		return v
	}
	release := false
	if len(nums) > 1 {
		if _, kind, ok := strings.Cut(nums[1], ":"); ok && kind == "3" {
			release = true
		}
	}

	switch final {
	case 'I', 'O':
		if params == "" {
			return Focus{In: final == 'I'}, n
		}
	case 't':
		if num(0) == 6 && len(nums) == 3 {
			return CellSize{W: num(2), H: num(1)}, n
		}
		return nil, n
	}
	switch final {
	case 'A', 'B', 'C', 'D', 'H', 'F':
		return Key{Code: finalKeys[final], Mods: mods(num(1)), Release: release}, n
	case 'P', 'Q', 'R', 'S':
		return Key{Code: KeyF, F: int(final-'P') + 1, Mods: mods(num(1)), Release: release}, n
	case 'Z':
		return Key{Code: KeyBackTab, Mods: Shift}, n
	case '~':
		k, ok := tildeKeys[num(0)]
		if !ok {
			return nil, n
		}
		k.Mods, k.Release = mods(num(1)), release
		return k, n
	case 'u':
		return kittyKey(num(0), mods(num(1)), release), n
	}
	return nil, n
}

// kittyKey decodes a kitty keyboard protocol CSI u key.
func kittyKey(code int, m Mods, release bool) Event {
	k := Key{Mods: m, Release: release}
	switch code {
	case 27:
		k.Code = KeyEsc
	case 13:
		k.Code = KeyEnter
	case 9:
		k.Code = KeyTab
		if m&Shift != 0 {
			k.Code = KeyBackTab
		}
	case 127, 8:
		k.Code = KeyBackspace
	case 57363:
		k.Code = KeyMenu
	default:
		if code < 32 || code >= 57344 && code <= 63743 {
			return nil // other functional keys (keypad, media, lone modifiers)
		}
		k.Code, k.Rune = KeyChar, rune(code)
		if m&Shift != 0 && k.Rune >= 'a' && k.Rune <= 'z' {
			k.Rune -= 'a' - 'A'
		}
	}
	return k
}

func parseSGRMouse(params string, up bool) Event {
	parts := strings.Split(params, ";")
	if len(parts) != 3 {
		return nil
	}
	cb, err1 := strconv.Atoi(parts[0])
	x, err2 := strconv.Atoi(parts[1])
	y, err3 := strconv.Atoi(parts[2])
	if err1 != nil || err2 != nil || err3 != nil {
		return nil
	}
	m := Mouse{X: x - 1, Y: y - 1}
	if cb&4 != 0 {
		m.Mods |= Shift
	}
	if cb&8 != 0 {
		m.Mods |= Alt
	}
	if cb&16 != 0 {
		m.Mods |= Ctrl
	}
	button := cb & 3
	switch {
	case cb&64 != 0:
		m.Kind = [4]MouseKind{ScrollUp, ScrollDown, ScrollLeft, ScrollRight}[button]
	case cb&32 != 0:
		if button == 3 {
			m.Kind = MouseMoved
		} else {
			m.Kind, m.Button = MouseDrag, Button(button)
		}
	case up:
		m.Kind, m.Button = MouseUp, Button(button)
	default:
		m.Kind, m.Button = MouseDown, Button(button)
	}
	if button == 3 && !(cb&32 != 0) && cb&64 == 0 {
		m.Button = ButtonLeft // X10 release carries no button
	}
	return m
}
