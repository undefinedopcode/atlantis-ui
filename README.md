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
go build -o bin/atlui ./cmd/atlui     # needs ../atlantis checked out (its Lua)
bin/atlui examples/dashboard.lua
bin/atlui --png shot.png examples/counter.lua   # a frame, without a terminal
```

`render` is called again after every handler, timer (`ui.every`,
`ui.after`) and unhandled key (`on_key`); only what changed is repainted
and sent. Nodes are `column`, `row`, `grid`, `card`, `label`, `button`,
`spacer`, `box`, `scroll` (wheel, PageUp/PageDown/Home/End, `follow`)
and `input` (`value`, `placeholder`, `on_change`, `on_submit`; Shift
or a drag selects, ctrl+c copies a selection with OSC 52 and ctrl+x
cuts it), with
puddle's layout fields in pixels. Tab moves focus, Enter clicks, ctrl+c
quits.

Scripts get Lua 5.1 without `io` and with `os` cut to time and date;
`--unsafe` opens both. `print` goes to `--log FILE`.

`require("atlantis")` reaches the server the pane belongs to, through
the `atlantis` command (`--atlantis-cmd` or `$ATLUI_ATLANTIS` for
another; `--no-atlantis` to leave it out): `call(method, args)` for any
API method, `run{...}` for any subcommand, `sessions()`, `blocks(s)`,
`capture(b)`, `send(b, text)`, `send_key(b, keys...)`, `here`, and
`on(type, fn)` for events. Each runs synchronously, or, given a
callback as its last argument, in the background:
`atl.sessions(function(list, err) ... end)`. `examples/sessions.lua` is a session browser.

See [DESIGN.md](DESIGN.md).
