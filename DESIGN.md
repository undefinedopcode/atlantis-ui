# atlantis-graphics — design sketch

A scriptable UI engine that draws pixel UIs inside atlantis / Rex panes
with the Kitty graphics protocol. A UI is a Lua script; the engine is a Go
program that runs in a pane like any other.

Status: a first working engine: `atlui app.lua` runs Lua UIs in a pane.

| package | what | from |
|---|---|---|
| `internal/kitty` | inline, compressed, chunked image commands | the spike |
| `internal/surface` | framebuffer, cell-aligned tiles, dirty tracking | the spike |
| `internal/input` | keys (legacy and Kitty), SGR mouse, paste, focus, replies | puddle `internal/term` |
| `internal/host` | terminal setup and restore, event loop, frame pacing | new |
| `internal/layout` | flexbox and grid (a Taffy port) | zeropoint `internal/layout` at 674f154 |
| `internal/paint` | fills, antialiased rounded boxes with borders | new |
| `internal/text` | OpenType glyphs, subpixel cache, kerning, wrapping, fontconfig fallback | new (x/image) |
| `internal/ui` | retained tree: layout, text measuring, paint, hover/press/focus, dirty rects; scroll, input, list, table, image; themes from the palette | puddle's node types |
| `internal/luaui` | the `ui` and `atlantis` Lua modules, render loop, timers, guards | atlantis's gopher-lua |

`cmd/atlui` runs scripts (`examples/`); `cmd/demo` is the core without Lua (`-png FILE` renders a frame without a
terminal); `cmd/spike` is the first measurement.

## Goals

- Pixel UIs (dashboards, launchers, pickers, small tools) in any pane of
  atlantis or Rex, local or remote, with no change to servers or clients.
- Scripts in the same Lua that `atlantis do` / `rex do` run, so what a
  script can do there it can do here, and the two can share code.
- Redraw on events, cheaply: send only what changed.
- Look like the terminal it runs in (its palette, its cell grid).

## Non-goals

- A browser. No HTML/CSS, no arbitrary layout engine.
- 60 fps animation. Kitty frames through a multiplexer are too slow for
  it (see Rex feedback on Kitty frame rates); animate sparingly.
- Running inside the server. Clients draw; the server only carries bytes.

## Shape

```
atlui app.lua                 one process in one pane
 ├─ host (Go)                 pty setup, event loop, frame scheduling
 ├─ Lua VM (atlantis's gopher-lua fork)
 │    app.lua: state, render(state) -> tree, handlers
 ├─ tree diff                 old tree vs new -> changed nodes
 ├─ layout                    flex-style boxes, in pixels, snapped to cells
 ├─ raster                    RGBA framebuffer; x/image/vector, opentype
 ├─ tiler                     framebuffer -> tiles -> dirty tiles
 ├─ kitty encoder             zlib, base64, chunked APC; t=d only
 └─ input decoder             kitty keyboard, SGR mouse, focus, resize, paste
```

Lua is for logic and structure; every pixel is drawn in Go, so the speed
of gopher-lua's interpreter doesn't matter.

## Lua API (first cut)

Retained-mode tree rebuilt by a pure `render`, React-style:

```lua
local ui = require("ui")

local state = { count = 0, items = {} }

function render(s)
  return ui.column{ gap = 8, padding = 12,
    ui.text{ "Clicked " .. s.count .. " times", size = 16 },
    ui.button{ "Click", on_click = function() s.count = s.count + 1 end },
    ui.list{ items = s.items, on_select = function(i) ... end },
  }
end

ui.run{ state = state, render = render }
```

- After any handler runs, `render` is called again and the new tree is
  diffed against the last one. Only changed nodes are laid out and
  redrawn again.
- Widgets for v1: `box`, `row`, `column`, `text`, `button`, `list`,
  `input`, `image`, `scroll`.
- `ui.timer(ms, fn)` and `ui.every(ms, fn)` for refreshes.
- `ui.theme` comes from the terminal's palette (OSC 4/10/11 queries) and
  can be overridden. The queries go again on a colour-scheme report
  (mode 2031: from atlantis on any change, from Ghostty and kitty when
  the colours turn light or dark) and on focus-in (for changes other
  terminals don't report), and a reply that changes nothing redraws
  nothing.
- `atlantis` module: list sessions, split, send, capture, events. With
  it, a UI can drive the multiplexer it runs in. It runs the `atlantis`
  command rather than linking `pkg/client`, which would bring in
  atlantis's Tailscale node; Rex's own `rex.*` Lua API lives in atlantis's
  `pkg/config`, tied to its script runner, and could be exported later.

## Lua runtime

`github.com/undefinedopcode/gopher-lua`, atlantis's fork of gopher-lua,
the one atlantis itself imports, so scripts behave exactly as they do in
`atlantis do` (Lua 5.1 semantics as Rex has them). Sandboxing follows
`pkg/config/luasafe.go`. `io` and `os` can be turned on with a flag.

## Rendering and transport

- **Size**: cells from TIOCGWINSZ. Pixels from `ws_xpixel`/`ws_ypixel`, or
  `CSI 16 t` if those are 0. The framebuffer is cols×cellW by rows×cellH.
- **Screen**: the alternate screen, cursor hidden, synchronized output
  (mode 2026) around each frame. Never `ESC[2J`: some Rex clients free
  image data on it.
- **Tiles**: the framebuffer is cut into tiles of whole cells, about
  256 px a side. Each tile is its own image id with one placement, using
  `C=1` so the cursor doesn't move and `q=2` so the terminal sends no
  replies. A redraw sends only the tiles that changed, as `a=T` with the
  same id (this replaces the image). If animation frame edits (`a=f` with
  x/y) prove faster on PuddleJumper and Rex, they can be used instead.
- **Encoding**: always `t=d,f=32,o=z`, in chunks of 4096 bytes with
  `m=1`. Never file or shared memory: the pane may be shown on another
  machine (see "atlantis dependency" below).
- **Limits**: no more than ~2 MB of encoded data per frame. Each image
  stays far below the 10 MB that Rex clients drop.
- **Recovery**: on focus-in (mode 1004), on resize, and on a manual
  ctrl+L, send every tile again. Images can disappear when clients switch
  tabs or reattach.

## Input

- Kitty keyboard protocol (flags 1|2|8) for full key events. Without it,
  fall back to legacy input.
- Mouse: SGR (1006) plus SGR-pixels (1016), with all-motion tracking
  (1003). Positions arrive only at cell centres through atlantis
  (`pkg/term/input.go` encodes them that way), so hit-testing works on
  cells, and drag widgets move in whole-cell steps.
- Bracketed paste (2004) for `input` widgets.
- Focus in/out (1004) drives the recovery described above.

## Text

v1: one opentype font (bundled, or set in config), rasterised with
`golang.org/x/image/font/opentype`, plus a glyph cache. No shaping. If
complex scripts are needed later, move to `go-text/typesetting`.

Fallback: a rune the font lacks is drawn from the first fallback font
loaded so far that has it, or else the one fontconfig picks for it
(`fc-match sans-serif:charset=…`, once per rune; collections read by
index). Colour emoji fonts (CBDT) can't be read by x/image, so emoji come
from monochrome fonts or not at all.

## atlantis dependency

atlantis now decodes PNGs on the server and turns file, temporary-file
and shared-memory transfers into inline data, as Rex's server does
(`atlantis/pkg/term/kitty.go`). Every image reaches every client and is
kept in snapshots, so it survives a reattach. The engine still sends
inline data (`t=d`), since it is the one form every server and client
handles. When the engine and the client run on the same machine, a
temporary file (`t=t`) might be faster, but atlantis turns it back into
inline data anyway.

Two limits to design around: a terminal keeps at most 128 MiB of images
per screen, in atlantis as in Rex's server (measured against Rex 1.0.2;
libghostty's own default is 10 MB), and Rex's iPad client refuses
snapshots over 64 MB.

## Risks and open questions

- Speed on Rex's Mac and iOS apps; reported Kitty frame rates there are
  well below Ghostty's. A first spike should measure dirty-tile updates on
  PuddleJumper and on Rex before any widget work.
- Which is cheaper on clients: replacing a whole tile image, or editing
  part of a frame?
- When more than one client views a pane, cell size is taken from one
  owner. On other clients the image is scaled.
- Hi-DPI: whether clients report device pixels or logical pixels.
- atlantis answers OSC 10/11 from the colours the viewing client sent
  (PuddleJumper sends its pane's scheme, and again when it changes), and
  without any with its default dark pair. With several clients viewing,
  the block's owner's colours win (as its size does). A client that
  sends no theme gets a dark UI even on a light terminal.
- Mouse reports are per cell (SGR 1006). SGR-pixel reports (1016) would
  make drags and cursor placement exact, where clients send them.
- Image memory: the tiles hold one pane's pixels as RGBA, decoded on the
  server. A 4K pane is 33 MB, well inside the 128 MiB a screen keeps, but
  it is in every snapshot, and an 8K one (133 MB) is over the limit.

## Plan

1. Spike: Go program that sends a framebuffer in tiles and moves a box
   with the arrow keys. Measure on PuddleJumper and Rex, both local and
   remote.
2. Host, input decoder, Kitty encoder, tiler.
3. Lua bindings, tree diff, layout, the v1 widgets.
4. Theme from the palette; the `atlantis` module.
5. Examples: a session picker, a process monitor, a log viewer (done:
   `sessions.lua`, `processes.lua`, `logs.lua`).

Big content stays on the Go side and is drawn only where it shows: a
table row is one box drawing its cells in the header's columns, and a
log is one box as tall as its lines, painting those in view, its filter
run again only on new lines. 900 table rows build and lay out in about
16 ms; 100,000 log lines filter, lay out and paint in about 5.
