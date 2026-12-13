---
name: atlui
description: Build terminal apps with atlui - dashboards, tools, viewers, forms and monitors written as Lua scripts and drawn as pixel UIs in a terminal pane (Kitty graphics), made for atlantis and Rex. Use when asked to make, change or debug an atlui script (a .lua file that does require("ui")), or for a UI, dashboard or tool to keep open in a terminal pane or an atlantis split.
---

# atlui: apps in a terminal pane, in Lua

atlui runs a Lua script as a UI drawn in pixels in the terminal pane it's
started in: layout, inputs, tables, charts, graphs, logs, dialogs. It's
made for atlantis (and Rex) panes, and works in other terminals with
Kitty graphics. This guide is for atlui {{VERSION}}.

Next to this file:

- `reference.md`: every node, prop and module. Look a widget up there
  before using it; don't guess props.
- `guide.md`: how the parts fit together.
- `examples/`: working apps. Read the closest one before writing:

  | for | read |
  |---|---|
  | an app's frame: splits, dialogs, commands, palette, kept layout | `app.lua` |
  | tiles and charts on a timer | `dashboard.lua`, `status.lua`, `charts.lua` |
  | a command's output (exec.allow), with diffs | `git.lua` |
  | following log files | `logs.lua` |
  | forms and validation | `form.lua` |
  | tables, sorting, filtering | `processes.lua`, `table.lua` |
  | graphs, heatmaps, treemaps, timelines | `graph.lua`, `viz.lua` |
  | files and folders, code, markdown | `tree.lua`, `code.lua`, `markdown.lua` |
  | atlantis sessions and terminals | `sessions.lua` |
  | menus, a menubar, context menus, tooltips | `menus.lua` |
  | drag and drop: a board, a list put in order, dropped files | `board.lua` |
  | the small widgets | `widgets.lua` |
  | drawing your own: shapes, sprites, animation, the pointer | `aquarium.lua` |
  | several servers and sessions at once, a canvas scene of live state | `claudes.lua` |
  | following many files at once, a timeline drawn on a canvas, fixtures in tests | `claudework.lua`, `claudework_test.lua` |
  | the smallest app, and its tests | `counter.lua`, `counter_test.lua`, `todo_test.lua` |

## How to work

1. **Start from a template**: `atlui new NAME --kind app|dashboard|tool`
   writes `NAME.lua`, which runs as it is, with made-up data and
   comments saying where real data goes, and `NAME_test.lua`. It won't
   write over a file.
2. **Write it** (the model is below).
3. **Look at it, every time you change it**: you can't see the pane, so
   paint a frame and view the PNG.

   ```sh
   atlui --png /tmp/app.png --png-size 100x30 --png-wait 2s app.lua
   ```

   - `--png-size` is in cells; a cell is 9x18 px here, so 100x30 is
     900x540 px. Check a small pane (`50x20`) and a wide one (`160x45`)
     as well when the layout should adapt.
   - `--png-wait 2s` runs the app's timers first (`ui.after`,
     `ui.every`) on a simulated clock, and waits for background calls:
     without it you see the first frame, before anything loaded. Rates
     measured against real time (CPU %) look wrong in it; that's the
     clock, not the app.
   - A script error exits 1 with the error and its line (the PNG shows
     it too). `print` output goes to `--log FILE`, never the screen.
   - A script with `exec.allow` or `http.allow` shows the permission
     screen until the user has answered it once (see below): that's what
     the PNG will show, and it's correct.
4. **Test what it does**: add to `NAME_test.lua` as you add behaviour,
   and run `atlui test NAME_test.lua` (exits 1 on a failure):

   ```lua
   local test = require("test")
   test("adds one", function()
     local app = test.open("NAME.lua", {allow = true})  -- allow: exec/http run for real
     app:click("add")                                   -- by id; or {text = "Add"}
     app:type("milk"); app:key("enter")
     app:wait(1000)                                     -- simulated ms: timers fire at once
     test.eq(app:text("count"), "1 item")
     test.ok(app:has("milk"), "listed")
   end)
   ```

   Give what tests touch an `id`. `app:text(id)` is a label's text or an
   input's value; `app:has(text)` looks everywhere (dialogs and toasts
   too). Other calls: reference.md, "Developing".
5. **Show it to the user** in a pane beside theirs (atlantis):

   ```sh
   atlantis split --label myapp --focus=false -- atlui --watch /abs/path/app.lua [args]
   ```

   With `--watch` it loads again each time you save the script (or a
   `.lua` file beside it), so keep the split open while you change it;
   what it keeps in `store` carries over. `atlantis capture` shows a
   terminal's text, not atlui's pixels: judge the UI from your PNGs, your
   tests and what the user says. Leave it open until the user says
   they're done with it. Outside atlantis, give the user the command to
   run.

## The model

```lua
local ui = require("ui")
local items, picked = {}, nil            -- state: plain Lua values

local function load()                    -- changes state; a render follows
  items = {"one", "two", "three"}
end

ui.run{
  commands = {{"Reload", key = "r", run = load}},
  render = function()                    -- the whole UI from the state, every time
    return ui.column{padding = 16, gap = 8,
      ui.label{"Items", size = 20, style = "bold"},
      ui.list{id = "items", items = items, selected = picked,
        on_select = function(i) picked = i end},
      picked and ui.label{"Picked " .. items[picked]} or false,
    }
  end,
}
ui.after(0, load)                        -- first load: after the start
```

- **render** builds everything, every time, from state; atlui diffs it
  and repaints only what changed. Keep it quick and free of work: no
  commands, fetches or file reads in it.
- **Handlers** (`on_click`, `on_change`, `on_select`, command `run`s,
  `ui.every`/`ui.after` timers, `on_key`) change state; a render follows
  each, and each background callback.
- **ids**: give one, unique on screen, to anything that keeps its own
  state between renders: inputs, lists, tables, scrolls, splits, graphs,
  code and log views, tabs.
- **Layout** is flex-box in pixels: `column`, `row`, `grid`, `gap`,
  `padding`, `grow`, `align`, `justify`, `width = "50%"`, `min_width`.
  Panes come in all shapes, so let it follow the room: `stack = 700` (a
  row becomes a column when narrower), `hide_below = 600`, a grid's
  `min_column = 200`, a table's `hide_below = {[3] = 640}`.
- **Colours**: theme names (`fg`, `dim`, `accent`, `warning`, ...), ANSI
  names (`red`, `bright_blue`) or `#rrggbb`. The theme follows the
  terminal's colours, live: don't paint your own backgrounds.
- **Drawing your own**: when no widget fits (a board, a scene,
  anything that moves), use `ui.canvas{id = ..., grow = 1, animate =
  true, draw = function(c) ... end, on_press = function(x, y) end}`,
  not stacks of boxes and labels. `c` draws in the canvas's pixels:
  `clear`, `rect`, `circle`, `path`, `line`, `text`, `sprite`, and
  `push`/`translate`/`rotate`/`scale`/`pop`; `c.width`, `c.height`,
  `c.time`, `c.dt`. Sprites are pixel art (`ui.sprite{"..#..", ...,
  palette = {["#"] = "#4a9"}}`, frames too) or a sheet (`src`), made
  once at the top. Keep the scene's state outside `draw`, move things by
  `c.dt`, and check it with `--png-wait` (frames run on the simulated
  clock too). reference.md has every option.
- **On any node**: `tooltip = "..."`, `context_menu = {...}` (a right
  press), `drag = value` with `on_drop` on the target, `on_reorder` on a
  container (its children put in order by dragging), and `on_files` for
  files dropped on the pane. Menus: `ui.menubar`, `ui.menu`. Messages:
  `ui.toast(text, {kind = "error"})`. `ui.quit()` ends the app.
- **Remembering** what the user arranged (tabs, filters, divider
  positions): `local prefs = require("store").keep("prefs", {tab = 1})`,
  then use `prefs` as a table; it's saved when it changes.

## Data, and what a script may do

Without `--unsafe` a script is sandboxed; write it to work that way.

- **Commands**: `require("exec")`. Declare every command at the script's
  top; the user agrees to the list once, on a screen atlui shows first:

  ```lua
  local exec = require("exec")
  exec.allow{"kubectl get pods -o json", "kubectl logs *", "git log ..."}
  exec.run({"kubectl", "get", "pods", "-o", "json"}, function(r)
    if r.ok then pods = require("json").decode(r.stdout).items end
  end)
  ```

  Words match exactly; `*` is one argument that isn't an option (`-x`),
  `...` (last) any arguments. There's no shell: no pipes, globs or `~`;
  do the filtering in Lua. Run things from handlers and timers
  (`ui.after(0, ...)`), never the script's top, where they're refused.
  Without a callback `exec.run` blocks the UI: keep that for quick
  commands. A changed list asks the user again.
- **Web**: `require("http")` with `http.allow{"https://api.example.com/"}`
  (prefixes), then `http.get(url, {headers = ...}, function(r, err) end)`.
- **Files**: `require("fs")` (list, stat, read) and `require("log")`
  (`l:follow(path)`, as `tail -F`) work under paths given on the command
  line after the script: `atlui app.lua ~/logs` gives `arg[1]`.
- **JSON**: `require("json")`. **Processes and load**: `require("proc")`
  (Linux and macOS; on macOS other users' command lines show as names).
- **Never** answer the permission screen for the user, write
  `~/.config/atlui/allowed.json`, or reach for `--unsafe` to get around
  the sandbox: say what the script asks for, and let them choose.

## Lua here

- Lua 5.1: `unpack` (not `table.unpack`), no `goto`, no `//`, no integer
  type, `#` unreliable on lists with holes.
- For a child that shouldn't show, use `false`, not `nil`:
  `ui.column{a, cond and b or false, c}`.
- No `io`; `os` has only time and dates.
- Errors in handlers show on screen in place of the UI: fix the cause.

## atlantis and Rex

- Inside atlantis, `$REX_SESSION`, `$REX_BLOCK` and `$REX_SERVER` say
  where the pane is. `require("atlantis")` reaches its server:
  `sessions()`, `blocks(s)`, `capture(b)`, `send(b, text)`,
  `send_key(b, keys...)`, `here`, `on(type, fn)` for events,
  `call(method, args)` for any API method, `run{...}` for any CLI
  subcommand. Each blocks, or with a callback last runs in the
  background: `atl.sessions(function(list, err) ... end)`. A table
  of flags after the arguments reaches past the pane's own server and
  session: `atl.call("session.list", nil, {server = ep})`, `{session =
  s}`, `{client = c}`.
- To show another terminal live, in colour, use
  `ui.terminal{block = "dev", session = s, input = true, grow = 1}`
  (a log underneath: `filter`, `highlight`, `follow`; `every` ms, 1000)
  instead of polling `capture`. With `input = true` a click focuses it
  and keys go to the terminal until a click elsewhere.
- Colour escapes in other text (`exec` output with `--color=always`):
  `ui.log{source = lines, ansi = true}`.
- If an `atlantis` skill is installed, it covers splits, tabs, capture
  and sending keys; use it to place and manage the app's pane.
- A UI can come back when the server restarts: atlui reports how to
  restart it, and the server runs it again only if a rule in
  `~/.config/rex/init.lua` trusts it (reference.md, "A UI comes back").
  That file is the user's: suggest the rule, don't edit it unasked. Runs
  with `--unsafe` never come back.
- Copying (ctrl+c in a log, code or input selection) goes to the
  clipboard through the terminal (OSC 52).

<!-- installed by atlui skill install, {{VERSION}} -->
