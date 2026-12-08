package luaui

// ui.terminal{block = "dev", session = ..., server = ..., every = 1000,
// input = true, ...}: another terminal of the pane's server (atlantis or
// Rex), shown live in its colours: its scrollback and screen, read
// every `every` ms (atlantis capture --format vt) and shown as a log
// (filter, highlight, numbers, marks, selection and copying; following
// its end unless follow = false). With input = true, keys typed while it
// has focus go to it (atlantis send and send-key), ctrl+c among them
// unless lines are selected; Tab too, so a click elsewhere takes focus
// away, and ctrl+q still quits.

import (
	"fmt"
	"hash/maphash"
	"strings"
	"sync"
	"time"

	"github.com/undefinedopcode/atlantis-ui/internal/ui"
	lua "github.com/undefinedopcode/gopher-lua"
)

const (
	termEvery    = time.Second
	termMinEvery = 100 * time.Millisecond
)

// termSource is one terminal being read, for the nodes showing it.
type termSource struct {
	args  []string // the flags naming it: -b, and -s, -S, -C as given
	every time.Duration

	mu      sync.Mutex
	lines   []string
	version uint64
	sum     uint64
	err     string
	used    bool // by a node in the last render

	stop chan struct{}
	poke chan struct{}
	keys chan termKey
}

type termKey struct{ name, text string }

var termSeed = maphash.MakeSeed()

// termNode makes a terminal node a log of what the terminal shows.
func (a *App) termNode(n *ui.Node, t *lua.LTable, where string) error {
	block := lua.LVAsString(t.RawGetString("block"))
	if block == "" {
		return fmt.Errorf("%s: block names the terminal to show (an id, a short id, or a label)", where)
	}
	n.Type = "log"
	if err := a.logNode(n, t, where); err != nil {
		return err
	}
	l := n.Log
	l.ANSI = true
	m := a.atlantis()
	if m == nil {
		l.Lines, l.ANSI = []string{"The atlantis module is off (--no-atlantis): no terminal to show."}, false
		return nil
	}
	args := append([]string{"-b", block}, m.flags(t)...)
	every := termEvery
	if v, ok := t.RawGetString("every").(lua.LNumber); ok {
		every = max(time.Duration(float64(v)*float64(time.Millisecond)), termMinEvery)
	}
	key := strings.Join(args, "\x00")
	s := a.terms[key]
	if s == nil {
		s = &termSource{args: args, every: every, stop: make(chan struct{}), poke: make(chan struct{}, 1), keys: make(chan termKey, 256)}
		a.terms[key] = s
		go a.pollTerm(m, s)
		go a.typeTerm(m, s)
	}
	s.mu.Lock()
	s.used, s.every = true, every
	l.Lines, l.Version = s.lines, s.version
	if s.err != "" {
		l.Lines = append(append([]string{}, s.lines...), "\x1b[2m"+s.err+"\x1b[0m")
		l.Version = s.version<<1 | 1
	}
	s.mu.Unlock()
	if lua.LVAsBool(t.RawGetString("input")) {
		n.OnInput = func(name, text string) {
			select {
			case s.keys <- termKey{name, text}:
			default: // typed faster than it can be sent: dropped
			}
		}
	}
	return nil
}

// pollTerm reads the terminal every s.every, until stopped, and renders
// again when what it shows changed.
func (a *App) pollTerm(m *atlantisMod, s *termSource) {
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-s.stop:
			return
		case <-s.poke:
		case <-timer.C:
		}
		out, err := m.exec(append([]string{"capture", "--format", "vt"}, s.args...))
		changed := false
		s.mu.Lock()
		if err != nil {
			msg := "can't read the terminal: " + err.Error()
			changed = s.err != msg
			s.err = msg
		} else {
			sum := maphash.Bytes(termSeed, out)
			if sum != s.sum || s.err != "" {
				s.sum, s.err, changed = sum, "", true
				s.lines = termLines(string(out))
				s.version++
			}
		}
		every := s.every
		s.mu.Unlock()
		if changed {
			a.logChanged()
		}
		if !timer.Stop() {
			select {
			case <-timer.C:
			default:
			}
		}
		timer.Reset(every)
	}
}

// termLines splits a capture into lines, leaving out the screen's blank
// ones at its end.
func termLines(s string) []string {
	lines := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimSuffix(l, "\r")
	}
	for len(lines) > 0 && strings.TrimSpace(ui.StripANSI(lines[len(lines)-1])) == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// typeTerm sends the keys typed at the terminal's node, in order: text
// together, named keys one by one; and has it read again soon after.
func (a *App) typeTerm(m *atlantisMod, s *termSource) {
	for {
		var k termKey
		select {
		case <-s.stop:
			return
		case k = <-s.keys:
		}
		if k.text != "" {
			text := k.text
			for more := true; more; { // what else was typed meanwhile
				select {
				case n := <-s.keys:
					if n.text == "" {
						m.exec(append([]string{"send"}, append(append([]string{}, s.args...), "--", text)...))
						text = ""
						m.exec(append([]string{"send-key"}, append(append([]string{}, s.args...), termKeyName(n.name))...))
						more = false
					} else {
						text += n.text
					}
				default:
					more = false
				}
			}
			if text != "" {
				m.exec(append([]string{"send"}, append(append([]string{}, s.args...), "--", text)...))
			}
		} else {
			m.exec(append([]string{"send-key"}, append(append([]string{}, s.args...), termKeyName(k.name))...))
		}
		go func() {
			time.Sleep(60 * time.Millisecond) // for the program to answer
			select {
			case s.poke <- struct{}{}:
			default:
			}
		}()
	}
}

// termKeyName is a key as atlantis send-key names it.
func termKeyName(name string) string {
	return strings.Replace(name, "backtab", "shift+tab", 1)
}

// sweepTerms stops reading the terminals no node showed in the last
// render.
func (a *App) sweepTerms() {
	for k, s := range a.terms {
		s.mu.Lock()
		used := s.used
		s.used = false
		s.mu.Unlock()
		if !used {
			close(s.stop)
			delete(a.terms, k)
		}
	}
}

func (a *App) closeTerms() {
	for k, s := range a.terms {
		close(s.stop)
		delete(a.terms, k)
	}
}
