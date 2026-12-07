// Package logbuf keeps the newest lines of a log, as they come: from a
// file it follows, as tail -F does, from a command's output, or appended.
// It's safe for concurrent use: lines arrive on one goroutine and are
// read on the UI's.
package logbuf

import (
	"bytes"
	"strings"
	"sync"
	"unicode/utf8"
)

// MaxLine is the most bytes kept of one line; the rest is cut.
const MaxLine = 4096

// Buffer is a log's newest lines, up to a maximum.
type Buffer struct {
	mu      sync.Mutex
	ring    []string
	start   int // ring index of the oldest line
	n       int
	max     int
	dropped uint64 // lines gone from the front, so numbers stay as they were
	version uint64
	partial []byte // a line not yet ended
	notify  []func()
}

// New keeps up to max lines (100000 if max <= 0).
func New(max int) *Buffer {
	if max <= 0 {
		max = 100000
	}
	return &Buffer{max: max}
}

// OnChange calls f, on whatever goroutine adds them, after lines are
// added or the buffer is cleared.
func (b *Buffer) OnChange(f func()) {
	b.mu.Lock()
	b.notify = append(b.notify, f)
	b.mu.Unlock()
}

func (b *Buffer) changed() {
	b.version++
	fs := b.notify
	b.mu.Unlock()
	for _, f := range fs {
		f()
	}
	b.mu.Lock()
}

// Append adds whole lines.
func (b *Buffer) Append(lines ...string) {
	if len(lines) == 0 {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, l := range lines {
		b.push(l)
	}
	b.changed()
}

// Write adds text: each line as its newline ends it; one without
// stays until it is.
func (b *Buffer) Write(p []byte) (int, error) {
	n := len(p)
	b.mu.Lock()
	defer b.mu.Unlock()
	added := false
	for len(p) > 0 {
		i := bytes.IndexByte(p, '\n')
		if i < 0 {
			b.partial = append(b.partial, p...)
			if len(b.partial) > MaxLine*4 {
				b.push(string(b.partial))
				b.partial = b.partial[:0]
				added = true
			}
			break
		}
		line := p[:i]
		if len(b.partial) > 0 {
			line = append(b.partial, line...)
		}
		b.push(string(line))
		b.partial = b.partial[:0]
		added = true
		p = p[i+1:]
	}
	if added {
		b.changed()
	}
	return n, nil
}

// Flush adds a line not yet ended (the end of a command's output).
func (b *Buffer) Flush() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.partial) > 0 {
		b.push(string(b.partial))
		b.partial = b.partial[:0]
		b.changed()
	}
}

// push adds a line, tidied: no \r, tabs as spaces, cut at MaxLine, and
// valid UTF-8.
func (b *Buffer) push(l string) {
	l = strings.TrimSuffix(l, "\r")
	if len(l) > MaxLine {
		l = l[:MaxLine]
	}
	if strings.ContainsRune(l, '\t') {
		l = strings.ReplaceAll(l, "\t", "    ")
	}
	if !utf8.ValidString(l) {
		l = strings.ToValidUTF8(l, "�")
	}
	l = stripEscapes(l)
	if b.ring == nil {
		b.ring = make([]string, min(b.max, 1024))
	}
	if b.n < b.max {
		if b.n == len(b.ring) { // grow, oldest first
			grown := make([]string, min(len(b.ring)*2, b.max))
			for i := range b.n {
				grown[i] = b.ring[(b.start+i)%len(b.ring)]
			}
			b.ring, b.start = grown, 0
		}
		b.ring[(b.start+b.n)%len(b.ring)] = l
		b.n++
		return
	}
	b.ring[b.start] = l
	b.start = (b.start + 1) % len(b.ring)
	b.dropped++
}

// stripEscapes takes out terminal escape sequences (colours, mostly),
// which a log written for a terminal has.
func stripEscapes(s string) string {
	if !strings.ContainsRune(s, 0x1b) {
		return s
	}
	var out strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != 0x1b {
			out.WriteByte(s[i])
			continue
		}
		if i+1 < len(s) && s[i+1] == '[' { // CSI: to its final byte
			j := i + 2
			for j < len(s) && (s[j] < 0x40 || s[j] > 0x7e) {
				j++
			}
			i = j
			continue
		}
		if i+1 < len(s) && s[i+1] == ']' { // OSC: to BEL or ST
			j := i + 2
			for j < len(s) && s[j] != 0x07 && !(s[j] == 0x1b && j+1 < len(s) && s[j+1] == '\\') {
				j++
			}
			if j < len(s) && s[j] == 0x1b {
				j++
			}
			i = j
			continue
		}
		i++ // a two-byte escape
	}
	return out.String()
}

// Clear drops every line; numbering goes on from where it was.
func (b *Buffer) Clear() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.dropped += uint64(b.n)
	b.n, b.start = 0, 0
	b.partial = b.partial[:0]
	b.changed()
}

// Snapshot is the lines as they are, to read without holding the lock.
func (b *Buffer) Snapshot() Lines {
	b.mu.Lock()
	defer b.mu.Unlock()
	lines := make([]string, b.n)
	for i := range b.n {
		lines[i] = b.ring[(b.start+i)%len(b.ring)]
	}
	return Lines{Lines: lines, First: b.dropped, Version: b.version}
}

// Version is how many changes there have been.
func (b *Buffer) Version() uint64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.version
}

// Lines are a Buffer's lines at a moment: First is the number of the
// first (counting from 0 since the log began), so a line's number holds
// as older ones go.
type Lines struct {
	Lines   []string
	First   uint64
	Version uint64
}
