package luaui

import (
	"image"
	"sort"
	"time"

	"github.com/undefinedopcode/atlantis-ui/internal/surface"
)

// simClock runs timers without a terminal, for SnapshotAfter: time moves
// from one timer to the next at once, up to an end.
type simClock struct {
	now time.Duration
	seq int
	due []simTimer
}

type simTimer struct {
	at  time.Duration
	seq int // the order they were set, among those due together
	fn  func()
}

// after runs fn on the UI loop d from now: on the host's clock, or the
// simulated one.
func (a *App) after(d time.Duration, fn func()) {
	if c := a.clock; c != nil {
		c.seq++
		c.due = append(c.due, simTimer{at: c.now + d, seq: c.seq, fn: fn})
		return
	}
	a.h.After(d, func() {
		if a.L != nil { // not closed meanwhile (a --watch reload)
			fn()
		}
	})
}

// settle runs what background calls delivered (and what that starts),
// giving each round a few seconds.
func (a *App) settle() {
	for range 4 {
		done := make(chan struct{})
		go func() { a.inflight.Wait(); close(done) }()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
		}
		a.mu.Lock()
		pending := a.pending
		a.pending = nil
		a.mu.Unlock()
		if len(pending) == 0 {
			return
		}
		for _, f := range pending {
			f()
		}
	}
}

// maxSimFires bounds a SnapshotAfter, against timers of a millisecond.
const maxSimFires = 10000

// SnapshotAfter renders the UI at g as it is wait after it starts: its
// timers (ui.after, ui.every, toasts) run on a simulated clock, which
// moves straight to each, and background calls are waited for after
// each. A script still asking for exec.allow shows that screen.
func (a *App) SnapshotAfter(g surface.Geometry, wait time.Duration) *image.RGBA {
	a.startSim(g)
	defer func() { a.clock = nil }()
	a.advance(wait)
	img := image.NewRGBA(image.Rectangle{Max: g.Px()})
	a.tree.Paint(img)
	return img
}

// startSim lays the UI out at g and starts it on a simulated clock: its
// timers run only as advance moves the clock on.
func (a *App) startSim(g surface.Geometry) {
	a.geo = g
	px := g.Px()
	a.tree.Resize(px.X, px.Y, g.CellH)
	a.clock = &simClock{}
	a.rerender()
	a.settle()
	starts := a.timers
	a.timers = nil
	for _, start := range starts {
		start()
	}
}

// advance moves the simulated clock on by d, running the timers due by
// then, in order, and waiting for background calls after each.
func (a *App) advance(d time.Duration) {
	c := a.clock
	end := c.now + d
	for fires := 0; fires < maxSimFires; fires++ {
		sort.SliceStable(c.due, func(i, j int) bool {
			if c.due[i].at != c.due[j].at {
				return c.due[i].at < c.due[j].at
			}
			return c.due[i].seq < c.due[j].seq
		})
		if len(c.due) == 0 || c.due[0].at > end || a.L == nil {
			break
		}
		t := c.due[0]
		c.due = c.due[1:]
		c.now = t.at
		t.fn()
		a.settle()
	}
	c.now = end
}
