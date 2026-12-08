# Building a tool with atlui

A short way through: from nothing to a tool you keep in a pane. The
[README](README.md) has every node, prop and module; this says how they
fit together.

## Start

```sh
atlui new deploys                  # deploys.lua, from the app template
atlui new load --kind dashboard    # tiles and a chart on a timer
atlui new pods --kind tool         # a command's output as a table
atlui --watch deploys.lua
```

Each template runs as it is, with made-up data, and says in comments
where yours goes. Nothing is written over: pick another name, or delete
the file first. `--watch` loads it again each time you save, in the same
pane; what it keeps in `store` stays.

`atlui new` writes `deploys_test.lua` beside it too. Grow it as the app
grows, and run `atlui test`: it clicks, types and waits without a
terminal, and checks what shows.

```lua
test("filters", function()
  local app = test.open("deploys.lua")
  app:click("search"); app:type("api")
  app:wait(2000)                      -- its timers run, at once
  test.ok(app:has("api-gateway"))
  test.ok(not app:has("billing"), "filtered out")
end)
```

Give the nodes a test touches an `id`; the README has every call.

## How an app goes

```lua
local ui = require("ui")

local count = 0                        -- state: plain Lua variables

ui.run{
  render = function()                  -- the state, as nodes
    return ui.column{padding = 16, gap = 8,
      ui.label{"Pressed " .. count .. " times"},
      ui.button{"Press", id = "press", on_click = function() count = count + 1 end},
    }
  end,
}
```

- **State** is yours: locals, tables.
- **render()** builds the whole UI from it, every time. atlui works out
  what changed and repaints only that, so don't try to be clever.
- **Handlers** (`on_click`, `on_change`, `on_select`, commands, `ui.every`
  and `ui.after` timers, `on_key`) change the state; render runs again
  after each.
- **ids** name the nodes that keep something of their own between
  renders: inputs (the cursor), lists and scrolls (where they are),
  splits (the divider), graphs (pan and zoom). Give those an `id`, unique
  on the screen.

## Layout

Rows and columns, flex-box style: `gap`, `padding`, `align`, `justify`,
`grow`, `width`/`height` (pixels, `"50%"`), `min_width` and friends.
`grid` for tiles (`columns = 3`, or `{"1fr", 200}`); `scroll` when it may
not fit; `split` for panes the user resizes; `card` for a titled panel;
`spacer` to push things apart.

Panes come in every size, and split panes in every shape, so let the
layout follow the room it gets:

- `ui.row{stack = 700, ...}`: a column while it's narrower than 700 px
- `hide_below = 600` on anything: gone while its parent is narrower
- `ui.grid{min_column = 200, ...}`: as many columns as fit
- `ui.table{hide_below = {[3] = 640}}`: a column that goes when narrow

Look at it small: `atlui --png small.png --png-size 50x20 app.lua`. Add
`--png-wait 2s` to see it after its timers have run (on a simulated
clock) and what they started has come back; a script error exits 1.

## Drawing your own

When no widget fits (a game board, a diagram of your own, something
silly that moves), draw it:

```lua
local ship = ui.sprite{".#.", "###", "#.#", palette = {["#"] = "accent"}}
local x = 0

ui.canvas{id = "space", grow = 1, animate = true,
  draw = function(c)
    x = (x + 60 * c.dt) % c.width          -- move by time, not by frames
    c:clear("#05060a")
    c:circle(c.width - 40, 40, 20, {fill = "#ffd27a"})
    c:sprite(ship, x, c.height / 2, {scale = 6, center = true})
  end,
  on_press = function(px, py) x = px end}
```

`draw` is called whenever the canvas is laid out and, with `animate`,
every frame, so keep the state outside it and move things by `c.dt`.
`examples/aquarium.lua` has sprites with frames, paths, alpha and the
pointer.

## Data

- **Files**: `require("fs")` lists and reads, under paths named on the
  command line (`atlui app.lua ~/logs`, `arg[1]`).
- **Logs**: `require("log")` follows a file as `tail -F` does, kept out of
  Lua, as many lines as you like; show it with `ui.log{source = l}`.
- **Commands**: `require("exec")`. List what you run at the top, and the
  user agrees to it once:

  ```lua
  local exec = require("exec")
  exec.allow{"kubectl get pods -o json", "kubectl logs *"}

  exec.run({"kubectl", "get", "pods", "-o", "json"}, function(r)
    if r.ok then pods = require("json").decode(r.stdout).items end
  end)
  ```

  Without a callback it runs at once and the UI waits: keep that for
  quick things. `*` is one argument that isn't an option, `...` anything.
- **Web APIs**: `require("http")`, the same way: `http.allow{"https://api.example.com/"}`,
  then `http.get(url, {headers = ...}, function(r, err) ... end)`.
- **JSON**: `require("json")`: `decode`, `encode`.
- **This machine**: `require("proc")`: processes, CPU, memory, load.
- **The terminal server**: `require("atlantis")`: sessions, terminals,
  what's on them, sending keys. To show a terminal itself, live and in
  colour, there's a node: `ui.terminal{block = "dev", input = true}`
  (a build, a dev server, a REPL beside your dashboard; with `input`,
  click it to type into it).

Start background work from a handler or `ui.after(0, ...)`, not from the
script's top: while the user is still being asked about `exec.allow`,
the top's calls are refused, and timers wait for the answer.

## Remembering

```lua
local prefs = require("store").keep("prefs", {tab = 1, filter = ""})
-- use prefs.tab and prefs.filter as any table; changes are saved
```

For what the user arranged: tabs, filters, divider positions
(`on_resize`), what was open. Key tables by names: a table with numbers
here and there comes back with string keys.

## Commands and keys

```lua
ui.run{
  commands = {
    {"Refresh", key = "r", run = refresh},
    {"New…", key = "ctrl+n", run = function() dialog = "new" end},
  },
  render = ...,
}
```

Each command's key works anywhere (in an input, only keys with ctrl, alt
or super); ctrl+k finds any of them by name.

Menus put them where people look for them. A menubar's items can name
commands, so a key, a menu item and the palette all do the same thing:

```lua
ui.menubar{
  ui.menu{"File", items = {{command = "New…"}, "-", {"Quit", key = "ctrl+q", on_click = ui.quit}}},
  ui.menu{"View", items = {{"Wrap lines", checked = wrap, on_click = function() wrap = not wrap end}}},
}
```

Right-clicking a row is quicker than finding its buttons: give it
`context_menu = {{"Rename", on_click = ...}, "-", {"Delete", on_click = ...}}`.
Icon buttons want `tooltip = "What it does"`.

## Dragging

A list someone puts in order needs one handler:

```lua
ui.column{children = rows, on_reorder = function(from, to)
  table.insert(items, to, table.remove(items, from))
end}
```

Between places, say what's dragged and who takes it:

```lua
ui.box{drag = {col = c, i = i}, drag_kind = "card", ui.label{text}}
ui.column{accepts = "card", children = cards, on_drop = function(from, at)
  -- move columns[from.col].cards[from.i] to position `at` here
end}
```

Files dragged onto the pane arrive as their paths:
`ui.run{on_files = function(paths) ... end}`, or `on_files` on the node
they should land on. `examples/board.lua` does all three. `ui.dialog{...}` in the
tree shows over everything; `ui.toast(text, {kind = ...})` says
something briefly.

## Keeping it beside your work

In atlantis, open it in a split next to what you're doing:

```sh
atlantis split --label deploys --focus=false -- atlui ~/tools/deploys.lua
```

It comes back when the server restarts, once a rule trusts it (README,
"A UI comes back").

## Lua as it is here

- Lua 5.1: `unpack`, not `table.unpack`; no `goto`, no integer division.
- No `io`, and `os` only for time and dates, unless `--unsafe`: use the
  modules above.
- For a node that isn't there, use `false`: `ui.column{a, cond and b or
  false, c}`. A `nil` in the middle of a list may cut it short (Lua
  doesn't promise where a list with holes ends); `false` is left out
  cleanly.
- `print` goes to `--log FILE`, not the screen (the screen is the UI's).
