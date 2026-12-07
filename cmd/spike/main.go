// spike measures pixel UI updates through Kitty graphics in a pane: a
// framebuffer cut into tiles of whole cells, a box moved with the arrow
// keys, and only the tiles that changed sent again.
//
//	spike                 interactive: arrows/hjkl move, space animates,
//	                      f full frames or tiles, r resend all, q quits
//	spike --bench 300     animate 300 frames as fast as they go, then
//	                      print what they cost
//
// The time a frame takes is how long encoding it and handing it to the
// pty took. The server takes output without waiting for clients, so how
// fast a client draws can only be seen, not measured, from here.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
	"golang.org/x/term"

	"github.com/undefinedopcode/atlantis-graphics/internal/kitty"
)

type rect struct{ x0, y0, x1, y1 int }

func (r rect) overlaps(o rect) bool { return r.x0 < o.x1 && o.x0 < r.x1 && r.y0 < o.y1 && o.y0 < r.y1 }

func (r rect) union(o rect) rect {
	return rect{min(r.x0, o.x0), min(r.y0, o.y0), max(r.x1, o.x1), max(r.y1, o.y1)}
}

type tile struct {
	id       uint32
	col, row int  // cell of its top left
	px       rect // pixels it covers
	pix      []byte
	dirty    bool
}

type spike struct {
	cols, rows int // the image area, in cells (the last row is the status line)
	cw, ch     int // a cell in pixels
	w, h       int // the image area in pixels
	tilePx     int
	full       bool
	format     kitty.Format
	tiles      []*tile
	box        rect
	vx, vy     int
	animating  bool

	frame bytes.Buffer
	enc   kitty.Encoder

	// stats
	frames, tilesSent, bytesSent int
	encodeDur, writeDur          time.Duration
	last                         string
	fpsStart                     time.Time
	fpsFrames                    int
	fps                          float64
}

func main() {
	tilePx := flag.Int("tile", 256, "tile size in pixels (rounded to whole cells)")
	full := flag.Bool("full", false, "send the whole frame on every change")
	rgb := flag.Bool("rgb", false, "send RGB (f=24) rather than RGBA")
	bench := flag.Int("bench", 0, "animate this many frames, then print stats and quit")
	flag.Parse()

	fd := int(os.Stdin.Fd())
	old, err := term.MakeRaw(fd)
	if err != nil {
		fmt.Fprintln(os.Stderr, "spike: needs a terminal:", err)
		os.Exit(1)
	}
	s := &spike{tilePx: *tilePx, full: *full, format: kitty.RGBA, vx: 7, vy: 5}
	if *rgb {
		s.format = kitty.RGB
	}
	s.enc.W = &s.frame
	os.Stdout.WriteString("\x1b[?1049h\x1b[?25l\x1b[?1004h\x1b[2J")
	restore := func() {
		os.Stdout.WriteString(kitty.DeleteAll)
		os.Stdout.WriteString("\x1b[?1004l\x1b[?25h\x1b[?1049l")
		term.Restore(fd, old)
	}
	if err := s.resize(); err != nil {
		restore()
		fmt.Fprintln(os.Stderr, "spike:", err)
		os.Exit(1)
	}
	s.box = rect{s.cw * 2, s.ch * 2, s.cw*2 + 160, s.ch*2 + 100}
	s.markAll()
	s.draw()

	if *bench > 0 {
		s.frames, s.tilesSent, s.bytesSent, s.encodeDur, s.writeDur = 0, 0, 0, 0, 0
		start := time.Now()
		s.animating = true
		for i := 0; i < *bench; i++ {
			s.step()
			s.draw()
		}
		total := time.Since(start)
		restore()
		s.report(total)
		return
	}

	keys := make(chan []byte)
	go func() {
		buf := make([]byte, 256)
		for {
			n, err := os.Stdin.Read(buf)
			if err != nil {
				close(keys)
				return
			}
			keys <- append([]byte(nil), buf[:n]...)
		}
	}()
	winch := make(chan os.Signal, 1)
	signal.Notify(winch, syscall.SIGWINCH)
	tick := time.NewTicker(16 * time.Millisecond)
	defer tick.Stop()

	for {
		select {
		case k, ok := <-keys:
			if !ok || !s.key(k) {
				restore()
				return
			}
			s.draw()
		case <-winch:
			if err := s.resize(); err == nil {
				os.Stdout.WriteString("\x1b[2J")
				s.markAll()
				s.draw()
			}
		case <-tick.C:
			if s.animating {
				s.step()
				s.draw()
			}
		}
	}
}

// resize takes the pane's size, falling back to 8×16 cells when the
// terminal doesn't give pixels, and cuts the image area into tiles.
func (s *spike) resize() error {
	ws, err := unix.IoctlGetWinsize(int(os.Stdout.Fd()), unix.TIOCGWINSZ)
	if err != nil {
		return err
	}
	if ws.Col == 0 || ws.Row < 2 {
		return fmt.Errorf("pane too small (%dx%d)", ws.Col, ws.Row)
	}
	s.cols, s.rows = int(ws.Col), int(ws.Row)-1
	s.cw, s.ch = 8, 16
	if ws.Xpixel > 0 && ws.Ypixel > 0 {
		s.cw, s.ch = int(ws.Xpixel)/int(ws.Col), int(ws.Ypixel)/int(ws.Row)
	}
	s.w, s.h = s.cols*s.cw, s.rows*s.ch
	os.Stdout.WriteString(kitty.DeleteAll)

	tc, tr := max(1, s.tilePx/s.cw), max(1, s.tilePx/s.ch)
	s.tiles = s.tiles[:0]
	id := uint32(1)
	for row := 0; row < s.rows; row += tr {
		for col := 0; col < s.cols; col += tc {
			px := rect{col * s.cw, row * s.ch, min(col+tc, s.cols) * s.cw, min(row+tr, s.rows) * s.ch}
			s.tiles = append(s.tiles, &tile{id: id, col: col, row: row, px: px})
			id++
		}
	}
	return nil
}

func (s *spike) markAll() {
	for _, t := range s.tiles {
		t.dirty = true
	}
}

func (s *spike) moveBox(dx, dy int) {
	b := rect{s.box.x0 + dx, s.box.y0 + dy, s.box.x1 + dx, s.box.y1 + dy}
	if b.x0 < 0 {
		b.x1, b.x0 = b.x1-b.x0, 0
	}
	if b.y0 < 0 {
		b.y1, b.y0 = b.y1-b.y0, 0
	}
	if b.x1 > s.w {
		b.x0, b.x1 = b.x0-(b.x1-s.w), s.w
	}
	if b.y1 > s.h {
		b.y0, b.y1 = b.y0-(b.y1-s.h), s.h
	}
	changed := s.box.union(b)
	s.box = b
	for _, t := range s.tiles {
		if s.full || t.px.overlaps(changed) {
			t.dirty = true
		}
	}
}

func (s *spike) step() {
	if s.box.x0+s.vx < 0 || s.box.x1+s.vx > s.w {
		s.vx = -s.vx
	}
	if s.box.y0+s.vy < 0 || s.box.y1+s.vy > s.h {
		s.vy = -s.vy
	}
	s.moveBox(s.vx, s.vy)
}

// key handles input; false quits.
func (s *spike) key(k []byte) bool {
	const step = 16
	for len(k) > 0 {
		switch {
		case bytes.HasPrefix(k, []byte("\x1b[A")), k[0] == 'k':
			s.moveBox(0, -step)
		case bytes.HasPrefix(k, []byte("\x1b[B")), k[0] == 'j':
			s.moveBox(0, step)
		case bytes.HasPrefix(k, []byte("\x1b[C")), k[0] == 'l':
			s.moveBox(step, 0)
		case bytes.HasPrefix(k, []byte("\x1b[D")), k[0] == 'h':
			s.moveBox(-step, 0)
		case bytes.HasPrefix(k, []byte("\x1b[I")), k[0] == 'r', k[0] == 0x0c:
			// focus in, r, ctrl+L: images may have been dropped; send all
			s.markAll()
		case k[0] == ' ':
			s.animating = !s.animating
		case k[0] == 'f':
			s.full = !s.full
			s.markAll()
		case k[0] == 'q', k[0] == 0x03:
			return false
		}
		if k[0] == 0x1b && len(k) >= 3 && k[1] == '[' {
			k = k[3:]
		} else {
			k = k[1:]
		}
	}
	return true
}

// paint fills a tile's pixels: a gradient with a grid every 32 px, and
// the box.
func (s *spike) paint(t *tile) {
	bpp := 4
	if s.format == kitty.RGB {
		bpp = 3
	}
	w, h := t.px.x1-t.px.x0, t.px.y1-t.px.y0
	if len(t.pix) != w*h*bpp {
		t.pix = make([]byte, w*h*bpp)
	}
	i := 0
	for y := t.px.y0; y < t.px.y1; y++ {
		for x := t.px.x0; x < t.px.x1; x++ {
			r, g, b := byte(20+x*60/max(1, s.w)), byte(24+y*60/max(1, s.h)), byte(48)
			if x%32 == 0 || y%32 == 0 {
				r, g, b = r+30, g+30, b+30
			}
			if x >= s.box.x0 && x < s.box.x1 && y >= s.box.y0 && y < s.box.y1 {
				r, g, b = 230, 120, 40
				if x-s.box.x0 < 3 || s.box.x1-x <= 3 || y-s.box.y0 < 3 || s.box.y1-y <= 3 {
					r, g, b = 255, 230, 200
				}
			}
			t.pix[i], t.pix[i+1], t.pix[i+2] = r, g, b
			if bpp == 4 {
				t.pix[i+3] = 255
			}
			i += bpp
		}
	}
}

// draw sends the dirty tiles and the status line as one synchronized
// frame.
func (s *spike) draw() {
	start := time.Now()
	s.frame.Reset()
	s.frame.WriteString("\x1b[?2026h")
	sent := 0
	for _, t := range s.tiles {
		if !t.dirty {
			continue
		}
		s.paint(t)
		fmt.Fprintf(&s.frame, "\x1b[%d;%dH", t.row+1, t.col+1)
		s.enc.Place(t.id, s.format, t.px.x1-t.px.x0, t.px.y1-t.px.y0, t.pix)
		t.dirty = false
		sent++
	}
	imageBytes := s.frame.Len()
	encoded := time.Since(start)

	now := time.Now()
	if s.fpsStart.IsZero() {
		s.fpsStart = now
	}
	s.fpsFrames++
	if d := now.Sub(s.fpsStart); d >= time.Second {
		s.fps = float64(s.fpsFrames) / d.Seconds()
		s.fpsStart, s.fpsFrames = now, 0
	}
	mode := "tiles"
	if s.full {
		mode = "full"
	}
	status := fmt.Sprintf(" %s  %dx%d px  cell %dx%d  %d tiles  last: %d sent, %.1f KB, enc %.1f ms, write %s  %.0f fps  %s",
		mode, s.w, s.h, s.cw, s.ch, len(s.tiles), sent, float64(imageBytes)/1024,
		float64(encoded.Microseconds())/1000, s.last, s.fps,
		"[arrows space f r q]")
	if len(status) > s.cols {
		status = status[:s.cols]
	}
	fmt.Fprintf(&s.frame, "\x1b[%d;1H\x1b[7m%s%s\x1b[0m", s.rows+1, status, strings.Repeat(" ", s.cols-len(status)))
	s.frame.WriteString("\x1b[?2026l")

	wstart := time.Now()
	os.Stdout.Write(s.frame.Bytes())
	wrote := time.Since(wstart)
	s.last = fmt.Sprintf("%.1f ms", float64(wrote.Microseconds())/1000)

	s.frames++
	s.tilesSent += sent
	s.bytesSent += imageBytes
	s.encodeDur += encoded
	s.writeDur += wrote
}

func (s *spike) report(total time.Duration) {
	mode := "tiles"
	if s.full {
		mode = "full"
	}
	f := float64(s.frames)
	fmt.Printf("mode %s, %s, area %dx%d px (cell %dx%d), %d tiles of ~%d px\n",
		mode, map[kitty.Format]string{kitty.RGBA: "RGBA", kitty.RGB: "RGB"}[s.format],
		s.w, s.h, s.cw, s.ch, len(s.tiles), s.tilePx)
	fmt.Printf("frames %d in %.2f s: %.1f fps\n", s.frames, total.Seconds(), f/total.Seconds())
	fmt.Printf("per frame: %.1f tiles, %.1f KB, encode %.2f ms, write %.2f ms\n",
		float64(s.tilesSent)/f, float64(s.bytesSent)/f/1024,
		float64(s.encodeDur.Microseconds())/f/1000, float64(s.writeDur.Microseconds())/f/1000)
	fmt.Printf("throughput: %.1f MB/s\n", float64(s.bytesSent)/total.Seconds()/(1<<20))
}
