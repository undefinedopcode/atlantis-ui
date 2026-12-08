// Package host runs a pixel UI in the terminal it was started in: raw
// mode and the alternate screen, input decoded into events, the pane's
// size in pixels, and frames sent as Kitty graphics tiles, repainting
// and sending only what changed.
//
// Everything an App is called with runs on one goroutine, the host's
// loop; other goroutines reach it through Post.
package host

import (
	"encoding/base64"
	"fmt"
	"image"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
	"golang.org/x/term"

	"github.com/undefinedopcode/atlantis-ui/internal/input"
	"github.com/undefinedopcode/atlantis-ui/internal/kitty"
	"github.com/undefinedopcode/atlantis-ui/internal/surface"
)

// App is a UI the host runs.
type App interface {
	// Resize says the pane's size changed (and is the first call). All of
	// the surface will be painted again.
	Resize(h *Host, g surface.Geometry)
	// Event is one thing the user did, or the terminal reported.
	Event(h *Host, ev input.Event)
	// Paint draws into dst, a part of the surface. Its Bounds are in the
	// surface's coordinates, and drawing outside them is clipped.
	Paint(dst *image.RGBA)
}

// Options adjust a host.
type Options struct {
	// TilePx is the tile size (0: surface.TilePx).
	TilePx int
	// MinFrame is the least time between frames (0: 8ms). Changes in
	// between are sent together.
	MinFrame time.Duration
	// In and Out are the terminal (nil: stdin and stdout).
	In, Out *os.File
}

// colourQueries ask for the terminal's foreground, background and 16
// colours; the replies come to the app as input.OSC events. They're asked
// again when the terminal reports a colour-scheme change (atlantis: any
// change; Ghostty, kitty: a turn between light and dark), and when the
// pane gets focus, for changes not reported.
var colourQueries = func() string {
	s := "\x1b]10;?\x1b\\\x1b]11;?\x1b\\"
	for i := range 16 {
		s += fmt.Sprintf("\x1b]4;%d;?\x1b\\", i)
	}
	return s
}()

var (
	enterSeq = "\x1b[?1049h" + // alternate screen
		"\x1b[?25l" + // hide the cursor
		"\x1b[?1000h\x1b[?1002h\x1b[?1003h\x1b[?1006h" + // mouse: buttons, drags, motion, SGR
		"\x1b[?1004h" + // focus reports
		"\x1b[?2031h" + // colour scheme changes
		"\x1b[?2004h" + // bracketed paste
		colourQueries +
		"\x1b[?u\x1b[c" // the kitty keyboard protocol? (answered before device attributes)
	leaveSeq = "\x1b[?1016l\x1b[?2004l\x1b[?2031l\x1b[?1004l" +
		"\x1b[?1006l\x1b[?1003l\x1b[?1002l\x1b[?1000l" +
		"\x1b[?25h\x1b[?1049l"
	// fallback cell size when the terminal gives none.
	fallbackW, fallbackH = 8, 16
)

// Host is a running UI's terminal.
type Host struct {
	in, out *os.File
	opts    Options
	app     App
	surf    *surface.Surface
	restore *term.State

	events chan input.Event
	posts  chan func()
	quit   bool

	enhanced bool
	// pixelMouse: mouse positions come in pixels (mode 1016), not cells.
	pixelMouse bool
	cellKnown  bool // the cell size came from the terminal
	cell       image.Point

	lastFrame time.Time
	frameDue  *time.Timer
	frameC    <-chan time.Time
	last      surface.Stats
	frames    int
}

// Run takes over the terminal, runs app until it calls Quit (or the
// terminal goes away), and gives the terminal back as it was.
func Run(app App, o Options) (err error) {
	if o.In == nil {
		o.In = os.Stdin
	}
	if o.Out == nil {
		o.Out = os.Stdout
	}
	if o.MinFrame == 0 {
		o.MinFrame = 8 * time.Millisecond
	}
	h := &Host{in: o.In, out: o.Out, opts: o, app: app,
		events: make(chan input.Event, 64), posts: make(chan func(), 64)}
	if h.restore, err = term.MakeRaw(int(h.in.Fd())); err != nil {
		return fmt.Errorf("host: needs a terminal: %w", err)
	}
	defer h.leave()
	defer func() {
		if p := recover(); p != nil {
			h.leave()
			panic(p)
		}
	}()
	io.WriteString(h.out, enterSeq)
	// Pixel mouse positions (SGR-Pixels), where the terminal knows the
	// mode: asked first, so a terminal that doesn't isn't misread.
	io.WriteString(h.out, "\x1b[?1016$p")

	g, err := h.geometry()
	if err != nil {
		return err
	}
	if !h.cellKnown {
		io.WriteString(h.out, "\x1b[16t") // a cell's size in pixels, please
	}
	h.surf = surface.New(g, o.TilePx)
	app.Resize(h, g)

	winch := make(chan os.Signal, 1)
	signal.Notify(winch, syscall.SIGWINCH)
	defer signal.Stop(winch)
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGINT)
	defer signal.Stop(stop)
	inputDone := make(chan struct{})
	go func() {
		input.Read(h.in, h.events)
		close(inputDone)
	}()

	for !h.quit {
		h.frame()
		select {
		case ev := <-h.events:
			h.dispatch(ev)
		case fn := <-h.posts:
			fn()
		case <-winch:
			h.resize()
		case <-h.frameC:
			h.frameC = nil
		case <-stop:
			h.quit = true
		case <-inputDone:
			h.quit = true
		}
	}
	return nil
}

func (h *Host) leave() {
	if h.restore == nil {
		return
	}
	if h.enhanced {
		io.WriteString(h.out, "\x1b[<u")
	}
	io.WriteString(h.out, kitty.DeleteAll+leaveSeq)
	term.Restore(int(h.in.Fd()), h.restore)
	h.restore = nil
}

// geometry reads the pane's size. Without pixels from the pty, the cell
// size is the one the terminal reported (CSI 16 t), or a guess.
func (h *Host) geometry() (surface.Geometry, error) {
	ws, err := unix.IoctlGetWinsize(int(h.out.Fd()), unix.TIOCGWINSZ)
	if err != nil {
		return surface.Geometry{}, fmt.Errorf("host: pane size: %w", err)
	}
	g := surface.Geometry{Cols: max(1, int(ws.Col)), Rows: max(1, int(ws.Row))}
	switch {
	case ws.Xpixel > 0 && ws.Ypixel > 0:
		h.cellKnown = true
		h.cell = image.Pt(int(ws.Xpixel)/g.Cols, int(ws.Ypixel)/g.Rows)
	case h.cell == image.Point{}:
		h.cell = image.Pt(fallbackW, fallbackH)
	}
	g.CellW, g.CellH = h.cell.X, h.cell.Y
	return g, nil
}

func (h *Host) resize() {
	g, err := h.geometry()
	if err != nil || g == h.surf.Geometry() {
		return
	}
	h.surf.Resize(g)
	h.app.Resize(h, g)
}

func (h *Host) dispatch(ev input.Event) {
	switch e := ev.(type) {
	case input.ModeReport:
		if e.Mode == 1016 && e.Value >= 1 && e.Value <= 4 && !h.pixelMouse {
			h.pixelMouse = true
			io.WriteString(h.out, "\x1b[?1016h")
		}
		return
	case input.KeyboardEnhanced:
		if !h.enhanced {
			h.enhanced = true
			io.WriteString(h.out, "\x1b[>1u") // disambiguate keys
		}
		return
	case input.CellSize:
		if !h.cellKnown && e.W > 0 && e.H > 0 {
			h.cellKnown = true
			h.cell = image.Pt(e.W, e.H)
			h.resize()
		}
		return
	case input.Focus:
		if e.In {
			// The client may have dropped the images (switching tabs,
			// reattaching): send them all again.
			h.surf.Resend()
			io.WriteString(h.out, colourQueries)
		}
	case input.SchemeChanged:
		io.WriteString(h.out, colourQueries)
	}
	h.app.Event(h, ev)
}

// frame paints and sends what's dirty, at most once every MinFrame.
func (h *Host) frame() {
	if !h.surf.Pending() {
		return
	}
	if wait := h.opts.MinFrame - time.Since(h.lastFrame); wait > 0 {
		if h.frameC == nil {
			h.frameDue = time.NewTimer(wait)
			h.frameC = h.frameDue.C
		}
		return
	}
	for _, r := range h.surf.Dirty() {
		h.app.Paint(h.surf.Img.SubImage(r).(*image.RGBA))
	}
	h.last, _ = h.surf.Flush(h.out)
	h.lastFrame = time.Now()
	h.frames++
}

// Invalidate says r (in surface pixels) must be painted again.
func (h *Host) Invalidate(r image.Rectangle) { h.surf.Invalidate(r) }

// InvalidateAll says everything must be painted again.
func (h *Host) InvalidateAll() { h.surf.InvalidateAll() }

// Geometry is the pane's size.
func (h *Host) Geometry() surface.Geometry { return h.surf.Geometry() }

// Point is where a mouse event happened, in surface pixels: where the
// terminal reports pixels (mode 1016), that pixel; else the middle of its
// cell.
func (h *Host) Point(m input.Mouse) image.Point {
	g := h.surf.Geometry()
	if h.pixelMouse { // pixels from 0 (as ghostty sends them; the parser took 1 for cells')
		px := g.Px()
		return image.Pt(min(max(m.X+1, 0), px.X-1), min(max(m.Y+1, 0), px.Y-1))
	}
	return image.Pt(m.X*g.CellW+g.CellW/2, m.Y*g.CellH+g.CellH/2)
}

// LastFrame is what the last frame sent, and how many frames there have
// been.
func (h *Host) LastFrame() (surface.Stats, int) { return h.last, h.frames }

// Copy puts s on the clipboard with OSC 52, where the terminal allows it.
func (h *Host) Copy(s string) {
	fmt.Fprintf(h.out, "\x1b]52;c;%s\x07", base64.StdEncoding.EncodeToString([]byte(s)))
}

// Quit ends Run once the current call returns.
func (h *Host) Quit() { h.quit = true }

// Post runs fn on the host's loop. It may be called from any goroutine.
func (h *Host) Post(fn func()) { h.posts <- fn }

// After runs fn on the host's loop after d.
func (h *Host) After(d time.Duration, fn func()) *time.Timer {
	return time.AfterFunc(d, func() { h.Post(fn) })
}
