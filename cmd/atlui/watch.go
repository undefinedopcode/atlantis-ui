package main

// atlui --watch app.lua: the script loads again, in the same pane, when
// it or another .lua file beside it is saved. What it keeps in store
// carries over (ui.keep included); its other state starts afresh.

import (
	"fmt"
	"image"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/undefinedopcode/atlantis-ui/internal/host"
	"github.com/undefinedopcode/atlantis-ui/internal/input"
	"github.com/undefinedopcode/atlantis-ui/internal/luaui"
	"github.com/undefinedopcode/atlantis-ui/internal/surface"
)

const watchEvery = 250 * time.Millisecond

type watcher struct {
	path string
	opts luaui.Options
	app  *luaui.App
	h    *host.Host
	g    surface.Geometry
	stop chan struct{}
	// load makes an app (luaui.Load; a test's otherwise).
	load func(path string, o luaui.Options) (*luaui.App, error)
}

func newWatcher(path string, o luaui.Options) *watcher {
	o.Watch = true
	if o.Log == nil {
		o.Log = io.Discard
	}
	w := &watcher{path: path, opts: o, stop: make(chan struct{}), load: luaui.Load}
	w.app = w.open()
	return w
}

// open loads the script, or an app showing why it didn't.
func (w *watcher) open() *luaui.App {
	a, err := w.load(w.path, w.opts)
	if err != nil {
		return luaui.Failed(err, w.opts)
	}
	return a
}

// Resize implements host.App; the first starts watching.
func (w *watcher) Resize(h *host.Host, g surface.Geometry) {
	if w.h == nil {
		go w.poll(h, stamp(w.path))
	}
	w.h, w.g = h, g
	w.app.Resize(h, g)
}

func (w *watcher) Event(h *host.Host, ev input.Event) { w.app.Event(h, ev) }

func (w *watcher) Paint(dst *image.RGBA) { w.app.Paint(dst) }

// reload closes the app (so what it keeps is saved) and loads the script
// again, laid out at the pane's size.
func (w *watcher) reload() {
	w.app.Close()
	w.app = w.open()
	fmt.Fprintf(w.opts.Log, "reloaded %s at %s\n", w.path, time.Now().Format("15:04:05"))
	if w.h != nil {
		w.app.Resize(w.h, w.g)
	}
}

func (w *watcher) Close() {
	close(w.stop)
	w.app.Close()
}

// poll looks at the files every watchEvery, and reloads once a change
// has held still for one look (an editor's save may be several writes).
func (w *watcher) poll(h *host.Host, last string) {
	t := time.NewTicker(watchEvery)
	defer t.Stop()
	seen := last
	for {
		select {
		case <-w.stop:
			return
		case <-t.C:
		}
		s := stamp(w.path)
		if s != seen { // changing: look again
			seen = s
			continue
		}
		if s != last {
			last = s
			h.Post(w.reload)
		}
	}
}

// stamp is the .lua files beside path, with their sizes and times: when
// it changes, one of them did.
func stamp(path string) string {
	files, _ := filepath.Glob(filepath.Join(filepath.Dir(path), "*.lua"))
	if !strings.HasSuffix(path, ".lua") {
		files = append(files, path)
	}
	sort.Strings(files)
	var b strings.Builder
	for _, f := range files {
		if strings.HasSuffix(f, "_test.lua") {
			continue
		}
		if fi, err := os.Stat(f); err == nil {
			fmt.Fprintf(&b, "%s %d %d\n", f, fi.Size(), fi.ModTime().UnixNano())
		}
	}
	return b.String()
}
