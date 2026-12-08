// Package input parses what a terminal sends (keys, mouse, paste, focus,
// replies) into events.
//
// Ported from puddle (github.com/undefinedopcode/puddle, internal/term),
// with focus reports, cell-size replies, and APC and OSC strings added.
//
// Events follow crossterm's conventions (which the first puddle server
// used), so the desktop logic reads the same: an uppercase letter carries
// Shift, Ctrl+A arrives as 'a' with Ctrl, Shift+Tab is BackTab.
package input

import (
	"fmt"
	"unicode"
)

// Event is one of [Key], [Mouse], [Paste], [Resize], [KeyboardEnhanced],
// [Focus], [SchemeChanged], [CellSize] or [OSC].
type Event interface{ isEvent() }

// Mods are modifier keys held during an event.
type Mods uint8

const (
	Shift Mods = 1 << iota
	Alt
	Ctrl
	Super
)

// KeyCode identifies a key; printable keys are KeyChar with a Rune.
type KeyCode uint8

const (
	KeyChar KeyCode = iota
	KeyEnter
	KeyTab
	KeyBackTab
	KeyBackspace
	KeyEsc
	KeyUp
	KeyDown
	KeyLeft
	KeyRight
	KeyHome
	KeyEnd
	KeyPageUp
	KeyPageDown
	KeyInsert
	KeyDelete
	KeyF
	KeyMenu
)

// Key is a key press (or, with Release, a release, which only terminals
// reporting key events send).
type Key struct {
	Code KeyCode
	// Rune is the character for KeyChar.
	Rune rune
	// F is the function key number for KeyF.
	F       int
	Mods    Mods
	Release bool
}

// Char is a printable key; uppercase letters carry Shift, as crossterm
// reports them.
func Char(r rune) Key {
	k := Key{Code: KeyChar, Rune: r}
	if unicode.IsUpper(r) {
		k.Mods = Shift
	}
	return k
}

// MouseKind is what the mouse did.
type MouseKind uint8

const (
	MouseDown MouseKind = iota
	MouseUp
	MouseDrag
	MouseMoved
	ScrollUp
	ScrollDown
	ScrollLeft
	ScrollRight
)

type Button uint8

const (
	ButtonLeft Button = iota
	ButtonMiddle
	ButtonRight
)

// Mouse is a mouse event at cell (X, Y), counting from 0.
type Mouse struct {
	Kind   MouseKind
	Button Button
	X, Y   int
	Mods   Mods
}

// Paste is bracketed-paste text.
type Paste struct{ Text string }

// Resize is the terminal's new size.
type Resize struct{ W, H int }

// KeyboardEnhanced says the terminal answered the kitty keyboard
// protocol query, so it can be asked to disambiguate keys.
type KeyboardEnhanced struct{}

// ModeReport is the terminal's answer to DECRQM (CSI ? mode $ p): Value
// 0 is a mode it doesn't know; 1 or 3 set; 2 or 4 reset.
type ModeReport struct{ Mode, Value int }

// Focus is a focus report (mode 1004): the pane gained or lost focus.
type Focus struct{ In bool }

// SchemeChanged is the terminal saying its colours turned dark or light
// (mode 2031: CSI ? 997 ; 1 n is dark, 2 light).
type SchemeChanged struct{ Dark bool }

// CellSize is the reply to CSI 16 t: a cell's size in pixels.
type CellSize struct{ W, H int }

// OSC is an operating system command the terminal sent (a reply to a
// colour query, say): its body, without ESC ] and the terminator.
type OSC struct{ Body string }

func (Focus) isEvent()            {}
func (SchemeChanged) isEvent()    {}
func (CellSize) isEvent()         {}
func (OSC) isEvent()              {}
func (Key) isEvent()              {}
func (Mouse) isEvent()            {}
func (Paste) isEvent()            {}
func (Resize) isEvent()           {}
func (KeyboardEnhanced) isEvent() {}
func (ModeReport) isEvent()       {}

var keyNames = map[KeyCode]string{
	KeyEnter: "Enter", KeyTab: "Tab", KeyBackTab: "BackTab", KeyBackspace: "Backspace", KeyEsc: "Esc",
	KeyUp: "Up", KeyDown: "Down", KeyLeft: "Left", KeyRight: "Right", KeyHome: "Home", KeyEnd: "End",
	KeyPageUp: "PageUp", KeyPageDown: "PageDown", KeyInsert: "Insert", KeyDelete: "Delete", KeyMenu: "Menu",
}

func (k Key) String() string {
	s := ""
	for _, m := range []struct {
		m    Mods
		name string
	}{{Ctrl, "Ctrl+"}, {Alt, "Alt+"}, {Super, "Super+"}, {Shift, "Shift+"}} {
		if k.Mods&m.m != 0 {
			s += m.name
		}
	}
	switch k.Code {
	case KeyChar:
		return s + string(k.Rune)
	case KeyF:
		return fmt.Sprintf("%sF%d", s, k.F)
	}
	return s + keyNames[k.Code]
}
