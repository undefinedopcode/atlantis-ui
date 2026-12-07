# atlantis-graphics

Pixel UIs in terminal panes, scripted in Lua and drawn with the Kitty
graphics protocol. Made for [atlantis](https://github.com/undefinedopcode/atlantis)
and Rex panes; works in any terminal with Kitty graphics.

```lua
local ui = require("ui")
local n = 0
ui.run{render = function()
  return ui.column{padding = 32, gap = 16,
    ui.label{"Clicked " .. n .. " times"},
    ui.button{"Add one", primary = true, on_click = function() n = n + 1 end},
  }
end}
```

```sh
make                  # bin/atlui; needs ../atlantis checked out (its Lua)
make install          # ~/.local/bin/atlui (PREFIX=... for elsewhere)
bin/atlui examples/dashboard.lua
bin/atlui --png shot.png examples/counter.lua   # a frame, without a terminal
```

`render` is called again after every handler, timer (`ui.every`,
`ui.after`) and unhandled key (`on_key`); only what changed is repainted
and sent. Tab moves focus, Enter clicks, ctrl+c quits. Layout fields
are puddle's, in pixels. Nodes:

- `column`, `row`, `grid`, `box`, `card`, `spacer`, `label`, `button`;
  a `nowrap` label too long for its box ends in "…", and `text_align`
  (`start`, `center`, `end`) places its text
- `scroll`: wheel, a draggable bar, PageUp/PageDown/Home/End, `follow`
- `input`: `value`, `placeholder`, `on_change`, `on_submit`; Shift or a
  drag selects, ctrl+c copies a selection (OSC 52), ctrl+x cuts it
- `list`: items to select (click, arrows, Page and Home/End keys) and
  activate (Enter, double click): `selected`, `on_select`, `on_activate`
- `table`: `header = {...}`, `rows = {{...}}`, `columns` tracks,
  `aligns` (each column's `text_align`), and a list's selection. With
  `on_sort`, a click on a header gives its column; `sort` and
  `descending` mark it. Rows are one line each, and stay quick in the
  thousands
- `image`: `src` (PNG, JPEG, GIF, WebP, beside the script), `fit`
  (`contain`, `cover`, `fill`)

Colours follow the terminal's (its OSC 10/11 foreground and background
and OSC 4 palette, where it answers), and change with them: they're
asked again when the terminal reports a colour-scheme change (mode
2031: atlantis reports any change, Ghostty and kitty a turn between
light and dark) and when the pane gets focus. `ui.run{theme = {...}}` overrides
any, `theme = {terminal = false}` or `--theme default` keeps the
built-in dark theme. Characters the font lacks come from a system font
that has them (fontconfig).

Scripts get Lua 5.1 without `io` and with `os` cut to time and date;
`--unsafe` opens both. `print` goes to `--log FILE`.

`require("proc")` reads the machine's processes and totals (Linux's
`/proc`), as `ps` and `top` do: `proc.list()` (`pid`, `ppid`, `name`,
`command`, `user`, `state`, `threads`, `memory` in bytes, `cpu` in % of
one CPU since the last call, `started`), `proc.system()` (`cpus`, `cpu`,
`memory`, `swap`, `load`, `uptime`), and, with `--unsafe` only,
`proc.signal(pid, "TERM")`. `examples/processes.lua` is a process
monitor.

`require("atlantis")` reaches the server the pane belongs to
(`$REX_SERVER`), through its command line: `rex` or `atlantis` from
`$REX_BIN_DIR`, which Rex and atlantis set, else `atlantis` on PATH
(`--atlantis-cmd` or `$ATLUI_ATLANTIS` for another; `--no-atlantis` to
leave it out): `call(method, args)` for any
API method, `run{...}` for any subcommand, `sessions()`, `blocks(s)`,
`capture(b)`, `send(b, text)`, `send_key(b, keys...)`, `here`, and
`on(type, fn)` for events. Each runs synchronously, or, given a
callback as its last argument, in the background:
`atl.sessions(function(list, err) ... end)`. `examples/sessions.lua` is a session browser.

A UI comes back when the server restarts: atlui reports how to start it
again (OSC 7577, program resume) as `atlui <script's path>`, by name
when the `atlui` on PATH is the one running, else by its path. Flags
may follow the script, as a restart puts them. The server runs it again
only if a rule trusts it, such as, in `~/.config/rex/init.lua`:

```lua
rex.set('resume.trust.atlui', {
  command = { 'atlui', rex.match.under('~/projects/atlantis-graphics') },
  flags = {
    ['--theme'] = { 'keep', values = 1 },
    ['--log'] = { 'keep', values = 1 },
    ['--no-atlantis'] = 'keep',
  },
  dir = false,
})
```

A script is code: name only directories of scripts you trust. `--unsafe`
isn't listed, so a run with it doesn't come back.

See [DESIGN.md](DESIGN.md).
