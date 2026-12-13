# atlantis-ui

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

With [Homebrew](https://brew.sh), on macOS or Linux:

```sh
brew tap undefinedopcode/atlantis-ui
brew trust --formula undefinedopcode/atlantis-ui/atlantis-ui
brew install atlantis-ui          # atlui; the examples in $(brew --prefix)/share/atlantis-ui
```

Or with Go, `go install github.com/undefinedopcode/atlantis-ui/cmd/atlui@latest`,
or from a clone:

```sh
make                  # bin/atlui
make install          # ~/.local/bin/atlui (PREFIX=... for elsewhere)
bin/atlui examples/dashboard.lua
bin/atlui --png shot.png examples/counter.lua   # a frame, without a terminal
bin/atlui --png shot.png --png-size 60x24 examples/status.lua   # a small pane
bin/atlui new mytool --kind app     # a script to start from: app, dashboard or tool
bin/atlui --png shot.png --png-wait 2s examples/processes.lua  # after its timers ran
bin/atlui --watch mytool.lua        # loads it again each time it's saved
bin/atlui test examples             # run *_test.lua: apps driven without a terminal
```

For coding agents (Claude Code, and Codex, OpenCode and Pi through
`~/.agents/skills`), `atlui skill install` adds a skill on building atlui
apps: how to work (start from a template, check each change with
`--png` and `atlui test`, show it in an atlantis split with
`--watch`), the sandbox, Lua 5.1's catches, and the atlantis and Rex
parts, with this reference, the guide and the
examples beside it. `--project` puts it in the repository's
`.claude/skills` instead; `atlui skill status` and `uninstall` too. It
matches the atlui that installed it: install it again after an upgrade.

[GUIDE.md](GUIDE.md) walks through building a tool; what follows is the
reference.

`render` is called again after every handler, timer (`ui.every`,
`ui.after`) and unhandled key (`on_key`); only what changed is repainted
and sent. `ui.toast(text, {title, kind, duration})` shows a message in
the bottom-right corner for `duration` ms (4000; 0 keeps it until
pressed); a press closes it, and it returns a handle with `close()`.
`ui.run{commands = {{"Name", key = "ctrl+s", detail = "...", run =
fn}, ...}}` (or a function giving the list) gives the app commands: each
`key` runs its command (while typing in an input, only keys with ctrl,
alt or super), and ctrl+k or ctrl+shift+p (or `ui.palette()`) opens a
palette that finds them by name. `ui.quit()` ends the app, and
`ui.focused()` is the id of what has focus (`""` for none: a key
handler can leave typing alone). Rows and columns take `wrap = true`.
Tab moves focus, Enter clicks, ctrl+c quits. Layout fields
are puddle's, in pixels.

Layout can follow the room a node gets (in a split pane as much as in
a small one), in pixels: `stack = 700` lays a row out as a column while
it's narrower; `hide_below = 600` leaves a node out while its parent's
content is narrower; a grid's `min_column = 200` gives it as many
equal columns as fit at that width (no more than it has children); a
table's `hide_below = {[3] = 640, ...}` leaves out each column while
the table is narrower than its width.
`ui.size()` gives the pane's size, for anything else. Nodes:

- `column`, `row`, `grid`, `box`, `card`, `spacer`, `label`, `button`;
  a `nowrap` label too long for its box ends in "…", and `text_align`
  (`start`, `center`, `end`) places its text
- `scroll`: wheel, a draggable bar, PageUp/PageDown/Home/End, `follow`
- `input`: `value`, `placeholder`, `on_change`, `on_submit`; Shift or a
  drag selects, ctrl+c copies a selection (OSC 52), ctrl+x cuts it
- `list`: items to select (child nodes, or `items = {"strings"}`) (click, arrows, Page and Home/End keys) and
  activate (Enter, double click): `selected`, `on_select`, `on_activate`
- `table`: `header = {...}`, `rows = {{...}}`, `columns` tracks (an
  `auto` one as wide as its widest cell),
  `aligns` (each column's `text_align`), and a list's selection. With
  `on_sort`, a click on a header gives its column; `sort` and
  `descending` mark it. Rows are one line each, and stay quick in the
  thousands
- `image`: `src` (PNG, JPEG, GIF, WebP, beside the script), `fit`
  (`contain`, `cover`, `fill`)
- `checkbox`, `switch`: `checked`, `on_change(checked)`
- `select`: a dropdown of `items`, with `selected`, `on_select`,
  `placeholder`; arrows choose while it's closed, Enter opens it, Esc
  or a press elsewhere closes it
- `menu`: a button that opens a menu: `ui.menu{"File", items = {...}}`.
  An item is `{"Open", key = "ctrl+o", on_click = fn}`, with `disabled`,
  `checked` (a tick) and `items` (a submenu, opened by hovering or
  Right); `"-"` is a line between groups; `{command = "Save"}` takes a
  command's name, key and `run` from `ui.run`'s `commands`. An item's
  `key` is shown and works while its menu button shows, as a command's
  does. Open, a menu takes the keys: Up and Down, Right and Left in and
  out of submenus, Enter or space to choose, Esc to close a level, a
  letter to jump to an item starting with it
- `menubar`: a row of `menu`s drawn flat across the top
  (`ui.menubar{ui.menu{"File", ...}, ui.menu{"Edit", ...}}`); with one
  open, moving the pointer, or Left and Right, opens another
- `context_menu = {...items}` on any node: a right press on it (or the
  menu key, or shift+F10, while it or what's in it has focus) opens the
  items at the pointer; their keys are only shown
- `tooltip = "..."` on any node: shown beside it once the pointer has
  rested on it for 0.6 s, until it moves off or presses
- Drag and drop, on any node: `drag = value` (anything: a table, an id)
  makes it draggable, with `drag_kind = "card"` and `drag_label` (the
  chip's text; else its longest text). Pressed and moved a few pixels, it
  follows the pointer and the source dims; Esc puts it back. `on_drop =
  function(value, index, kind)` takes drops of the kinds in `accepts`
  (`"card"` or a list; none: any), `index` being where among its
  children (1 to n+1) the line showed: before that child. `on_reorder =
  function(from, to)` on a container makes its children draggable among
  themselves; move the item from `from` to `to`
  (`table.insert(t, to, table.remove(t, from))`). A press that doesn't
  move still clicks
- Files dropped on the pane: a terminal gives them as their paths, as if
  pasted (Rex uploads them first from another machine). A paste of only
  paths of files that exist, with no input focused, goes to the
  `on_files = function(paths)` of the node under the pointer, or of
  `ui.run{on_files = ...}`; those files may then be read with `fs` and
  `log`. Anything else pastes as it would
- `tabs`: `items`, `selected`, `on_select` (the content is yours to
  show); Left and Right move between them
- `tree`: `items`, each `{text, id = ..., detail = ..., icon = ...,
  color = ..., open = ..., children = {...}}` (`children = true`: some
  not given yet), `selected` (an id), `on_select(id)`,
  `on_activate(id)` (Enter, double click; without it they open and
  close), `on_expand(id, open)`. Right opens or goes in, Left closes or
  goes up; open items and the selection hold by id
- `progress`: `value` from 0 to 1, `color`
- `sparkline`: `values`, `min`, `max` (else the values'), `color`;
  40 pixels high unless `height` says
- `chart`: `kind` (`line`, `area`, `bar`), `series = {{name = ...,
  values = {...}, color = ...}, ...}` (or `values` for one; a missing
  value is a gap), `labels` along the bottom, `stacked`, `unit`, `min`,
  `max`; axes with round numbers, a legend, and the values under the
  pointer. 200 pixels high unless `height` says
- `gauge`: `value` (0 to 1) on an arc, `center` text (else the
  percentage), the node's text under it
- `donut`: `values` with `labels` (or `series`), the node's text in the
  middle, a legend beside it if there's room
- `badge`: a pill of text, `kind = "info"`, `"success"`, `"warning"`,
  `"error"` or neutral (the default), or a `color`; `dot = true` adds a
  dot of its colour
- `stat`: a tile with a title, a big `value`, a `delta` (`"+3%"`)
  coloured by `good = "up"` or `"down"` (green the right way, red the
  wrong), and a sparkline of `values` in the `kind`'s or `color`'s
  colour
- `textarea`: an input over `lines` lines (5), wrapping at words:
  Enter starts a line, ctrl+Enter gives `on_submit`, Up and Down move
  between lines, the wheel scrolls; `value`, `placeholder`, `on_change`
- `number`: a number field with − and + beside it: `value`, `min`,
  `max`, `step` (1); typing, Up and Down (PageUp and PageDown by ten
  steps) or the buttons give `on_change(n)`, and text that isn't a
  number in range shows red
- `slider`: `value` between `min` and `max` (0 and 1) in `step`s (a
  hundredth of the range); drag, click or use the arrows, Page keys,
  Home and End; `on_change(v)`; its value shows on the right with
  `unit`, unless `show_value = false`
- `date`: `value = "YYYY-MM-DD"` shown as a day, opening a month's
  calendar (‹ and › for others, Today); the arrows move it a day or a
  week; `on_change("YYYY-MM-DD")`, `placeholder`
- `radio`: one of `items`, `selected` (from 1), `on_select(i)`;
  `direction = "row"` sets them side by side; the arrows move it
- `field`: a label over its controls, and under them `error` (in red,
  and the controls' borders red too) or else `hint`. `invalid = true`
  turns an input red by itself
- `split`: two children side by side (or `direction = "column"`, one
  above the other) with a divider the pointer drags; `ratio` is the
  first's share at the start (0.5), `min_side` the least either side
  is dragged to (60), `on_resize(ratio)` follows the drags. Where it was
  dragged to is kept while the split (its `id`) stays
- `dialog`: a title and children shown over everything, centred (or
  `placement = "top"`) over a dimmed screen, wherever it is in the
  tree: render it while it should show. While it does, only it takes
  presses, keys and focus (focus goes into it, and back after); Esc or
  a press outside gives `on_close`
- `graph`: `nodes = {{"label", id = ..., detail = ..., kind = ...,
  color = ..., shape = "box" | "pill" | "circle"}, ...}` (or strings),
  `edges = {{"from", "to", label = ..., kind = ..., color = ...,
  dashed = true}, ...}` (nodes only an edge names are added).
  `layout = "layered"` (the default: layers flowing `flow = "right"` or
  `"down"`, crossings kept few, edges curving) or `"force"`;
  `directed = false` drops the arrows. A node's `group = id` frames it
  with the others of that group, labelled from `groups = {{"label", id =
  ..., kind = ..., color = ..., collapsed = true}, ...}` (a group not
  listed is labelled with its id): a layered graph keeps each group's
  nodes side by side in each layer, a forced one pulls them together. A
  collapsed group is one node (its id, for `on_pick`) with their edges;
  `on_group(id)` is given a press on a group's label. Drag the background or use the
  arrows to pan, the wheel or `+`/`-` to zoom, double click or `0` to
  fit; nodes can be dragged. The pointer over a node lights it and its
  neighbours; a press gives `on_pick(id)`, `selected = id` rings one,
  and Enter on it gives `on_activate(id)`
- `heatmap`: `values = {{...}, ...}` (rows of numbers; `nil` for none),
  `row_labels`, `column_labels`, `unit`, `min`/`max` for the colour
  scale, `color` for the hot end
- `treemap`: `items = {{"name", value = n, id = ..., color = ...,
  children = {...}}}`, squarified, two levels shown (a parent with no
  value is its children's sum); `unit` (`"bytes"` shows KB, MB, ...)
- `timeline`: `items = {{"name", start = a, ["end"] = b, row = "lane
  name", color = ...}}`; overlapping items in a row stack. `time = true`
  reads `start`/`end` as Unix seconds and labels the axis with clock
  times; `min`/`max` fix the range
- heatmaps, treemaps and timelines show an item's numbers under the
  pointer, and a press on an item gives `on_pick(id)` (an id is its
  `id`, or its label, with its parents' ids before it as `parent/label`)
- `text`: rich text, wrapped as one paragraph: its items are strings or
  runs `{"words", bold = true, italic = ..., code = ..., strike = ...,
  link = "target", color = ...}`; a press on a link gives
  `on_link(target)`
- `markdown`: a document rendered: headings, paragraphs, lists (nested,
  numbered, `[x]` tasks), tables (with `:--:` alignment), fenced code
  coloured by its language, quotes, rules, inline code, emphasis,
  strikethrough and links (`on_link`). Put it in a `scroll`
- `code`: text in a monospace font, coloured by `language` (`go`, `lua`,
  `python`, `js`, `rust`, `c`, `sh`, `json`, `yaml`, `toml`,
  `markdown`), or by a file `name`'s extension; `language = "diff"`
  tints a unified diff's lines, numbers both sides and colours the code
  in it by its files' languages. `numbers`, `first`; scrolls both ways
  with the gutter kept; a press or drag selects lines, ctrl+c copies
  them, Esc lets go
- `log`: lines in a monospace font, `source` a `log.new()` (or a list of
  strings), only those in view drawn: `filter` and `highlight` (any
  case), `marks = {{"ERROR", "red"}, ...}` (a line's colour, from the
  first text it has), `numbers`, `follow`. A click or drag selects
  lines (shift+Up and shift+Down move the end), which stay selected as
  lines come and go or the filter changes; ctrl+c copies them, Esc lets go.
  `ansi = true` draws the lines' colour escapes (16, 256 and RGB colours;
  bold, dim, underline, reverse, strike) as programs write them; filters,
  marks and copies see the text alone
- `terminal`: another terminal of the pane's server, live, in its
  colours: `block` (an id, short id or label), `session`, `server`;
  its scrollback and screen are read every `every` ms (1000; at least
  100) and shown as an ANSI `log`, so `filter`, `highlight`, `numbers`,
  `marks` and selection work, and it follows its end unless `follow =
  false`. `input = true` sends it the keys typed while it has focus
  (click it; click away to stop), ctrl+c and Tab included (ctrl+q still
  quits); with it, dragging selects and a click only focuses. Needs the
  atlantis module (not `--no-atlantis`)
- `canvas`: the script draws it, in its own pixels from its top left:
  `draw = function(c) ... end` is called with its size once it's laid
  out, and again every frame with `animate = true` (`fps`, 30; at most
  60), only while it shows. `c.width`, `c.height`, `c.time` (seconds
  since atlui started) and `c.dt` (since this canvas was last drawn);
  `c:clear(color)`, `c:rect(x, y, w, h, opts)`, `c:circle(x, y, r,
  opts)`, `c:path({x1, y1, x2, y2, ...}, opts)` (any shape; `closed`),
  where opts are `fill`, `stroke`, `width`, `radius` (a rect's corners)
  and `alpha`, and a shape with neither colour is filled with `fg`;
  `c:line(x1, y1, x2, y2, {color, width})`, `c:text(x, y, text, {color,
  size, bold, mono, align = "center"|"right", valign = "middle"|"bottom"})`,
  `c:measure(text, opts)` (its width and height), `c:sprite(s, x, y,
  {frame, scale, flip, flip_y, angle, center, alpha})`, and `c:push()`,
  `c:translate(x, y)`, `c:rotate(radians)`, `c:scale(sx, sy)`,
  `c:pop()`. `on_press(x, y)`, `on_drag`, `on_release` (a press is
  followed off the canvas too) and `on_move` give the pointer in its
  pixels. It's 200 pixels high unless `height` says. Only what changed
  is repainted and sent
- `ui.sprite{...}` makes a sprite for canvases (not a node): pixel art
  as rows of characters, `"."` and `" "` clear, with `palette =
  {["#"] = "#4a9", o = "fg"}` (colours as nodes take them, fixed when
  it's made), or `frames = {{rows...}, {rows...}}` for several; or
  `src = "sheet.png"` (beside the script) cut into `frame_width` ×
  `frame_height` frames, left to right, then down. Drawn by nearest
  pixel, so pixel art stays sharp at any `scale`. `s.width`, `s.height`,
  `s.frames`. Make sprites once, at the script's top, not in `draw`

Colours are `#rrggbb`, the theme's (`fg`, `dim`, `accent`, `warning`,
…), or the terminal's ANSI ones: `red`, `green`, `yellow`, `blue`,
`magenta`, `cyan`, `bright_red`, ….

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

`require("json")`: `json.decode(text)` gives tables (arrays from 1; a
null in an array is `json.null`, to keep its length; elsewhere nil), or
nil and an error; `json.encode(value, {indent = 2})` gives text (a table
with only keys 1..n is an array, any other an object with its keys in
order; `json.null` is null), or nil and an error.

`require("store")` keeps a script's values between runs:
`store.get(key, default)` (a copy of what was set), `store.set(key,
value)` (`nil` removes it; numbers, strings, booleans and tables of
them, 4 MB in all), `store.keys()`, `store.clear()`, `store.file`. And
`store.keep(key, defaults)` gives a table to use as it is: read from
`key` (its fields over the defaults'), and saved whenever a handler or
timer has changed it, however deep:

```lua
local prefs = require("store").keep("prefs", {tab = 1, sidebar = true, collapsed = {}})
-- later, in any handler:
prefs.tab = 3; prefs.collapsed.core = true
```

Values are saved as JSON, so a table's keys are strings unless it's a
list (1..n): key by names, not scattered numbers. Each script has its
own file (by its path) in `$XDG_STATE_HOME/atlui` (or
`~/.local/state/atlui`), written a moment after a change and when the
UI ends, whole (a new file renamed over the old). A file that isn't
JSON is set aside as `.bad`, not written over. Two copies of a script at
once: the last to write wins.
`examples/app.lua` keeps its layout and recent files, `logs.lua` its
search, `graph.lua` its tab and collapsed groups, `form.lua` a draft.

`require("exec")` runs programs, and `require("http")` fetches URLs,
that the script lists at its top:

```lua
local exec, http = require("exec"), require("http")
exec.allow{"git status --porcelain=v1 --branch", "git show --no-color *", "kubectl get ..."}
http.allow{"https://api.github.com/repos/"}
```

A command's words are matched exactly, except `*`, any one argument that
isn't an option (an option could change what a command does: `git show
--output=FILE` writes a file), and `...` last, any arguments at all.
Programs run without a shell. A URL is allowed if it starts as listed
(scheme, host and port, then the path at a `/`), and so must every
redirect. Before the script's UI shows, a screen lists all of it and
asks: Don't allow, Allow this time, or Always allow, which is kept in
`~/.config/atlui/allowed.json` for that script's path and that list (a
changed list asks again). Until the answer, timers wait, and nothing
runs from the script's top. `--unsafe` allows anything without asking.

- `exec.run({"git", "status"}, {dir = ..., input = ..., timeout = ms},
  cb)` gives `{ok, code, stdout, stderr, error}`; with `cb`, in the
  background (`cb(result)`, then a render), else at once (keep those
  quick: the UI waits). `dir` must be under a path named on the command
  line. Output is kept to 16 MB; the timeout is 10 s, or a minute in the
  background
- `http.get(url, {headers = {...}, timeout = ms}, cb)`, `http.request({url
  = ..., method = ..., headers = ..., body = ...}, cb)`: in the
  background, `cb({ok, status, body, headers}, err)`; headers' names in
  lower case. The timeout is 30 s

`require("proc")` reads the machine's processes and totals (Linux's
`/proc`, or macOS's sysctl and proc_info), as `ps` and `top` do: `proc.list()` (`pid`, `ppid`, `name`,
`command`, `user`, `state`, `threads`, `memory` in bytes, `cpu` in % of
one CPU since the last call, `started`), `proc.system()` (`cpus`, `cpu`,
`memory`, `swap`, `load`, `uptime`), and, with `--unsafe` only,
`proc.signal(pid, "TERM")`. `examples/processes.lua` is a process
monitor.

`require("log")` keeps logs, however long, outside Lua: `log.new{max =
100000}`, then `l:follow(path, {back = bytes})` (as `tail -F`: rotation, truncation, a
file not there yet; it starts `back` bytes from the end, 256 KB), `l:append(...)`, `l:clear()`, `l:count(text)`,
`l:tail(n)`, `l:status()`, `#l`; and `l:run{"journalctl", "-f"}` for
a command `exec.allow` lists (or any, with `--unsafe`). Without `--unsafe` a script follows only files named after it on
the command line, or in folders named there (`atlui logs.lua /var/log/app.log`, its `arg[1]`).
`require("fs")` lists folders, read-only: `fs.list(dir)` (folders
first: `name`, `path`, `dir`, `link`, `size`, `modified`) and
`fs.stat(path)` and `fs.read(path)` (text up to 8 MB), under paths
named after the script, or anywhere with
`--unsafe`. `examples/tree.lua` is a process tree, or, given a folder, a
file browser.

`examples/logs.lua` is a log viewer; `examples/widgets.lua` shows the
smaller widgets, `examples/charts.lua` the charts,
`examples/code.lua` a code browser with diffs, `examples/markdown.lua`
a markdown reader, `examples/form.lua` a form with validation, `examples/git.lua` a repository's changes, diffs and commits (through `exec`), `examples/app.lua` an app's frame (splits, dialogs, commands and the
palette), `examples/graph.lua` graphs (a service map, a pipeline, a
network, and a Go module's packages), `examples/status.lua` stat tiles, badges and toasts, `examples/viz.lua` a heatmap, a treemap of a folder's
disk use and a timeline, `examples/aquarium.lua` an animated canvas
with sprites (click to feed the fish).

`require("atlantis")` reaches the server the pane belongs to
(`$REX_SERVER`), through its command line: `rex` or `atlantis` from
`$REX_BIN_DIR`, which Rex and atlantis set, else `atlantis` on PATH
(`--atlantis-cmd` or `$ATLUI_ATLANTIS` for another; `--no-atlantis` to
leave it out): `call(method, args)` for any
API method, `run{...}` for any subcommand, `sessions()`, `blocks(s)`,
`capture(b)`, `send(b, text)`, `send_key(b, keys...)`, `here`, and
`on(type, fn)` for events. Each runs synchronously, or, given a
callback as its last argument, in the background:
`atl.sessions(function(list, err) ... end)`. `call`, `capture` and
`send` take a table of flags after their arguments, `{session = s,
server = "unix:///run/user/1000/rex/server.sock", client = c}`, to act
in another session, on another server (one atlantis UI can watch Rex's
sessions too) or through one app: `atl.call("session.list", nil,
{server = ep})`. To show a terminal live, use a `ui.terminal` node rather than polling `capture`. `examples/sessions.lua` is a session browser with one.

A UI comes back when the server restarts: atlui reports how to start it
again (OSC 7577, program resume) as `atlui <script's path>`, by name
when the `atlui` on PATH is the one running, else by its path. Flags
may follow the script, as a restart puts them. The server runs it again
only if a rule trusts it, such as, in `~/.config/rex/init.lua`:

```lua
rex.set('resume.trust.atlui', {
  command = { 'atlui', rex.match.under('~/projects/atlantis-ui') },
  flags = {
    ['--theme'] = { 'keep', values = 1 },
    ['--log'] = { 'keep', values = 1 },
    ['--no-atlantis'] = 'keep',
  },
  dir = false,
})
```

A script is code: name only directories of scripts you trust. `--unsafe`
isn't listed, so a run with it doesn't come back. Arguments after the
script are reported too, and a rule whose `command` ends at the script
doesn't match them: `atlui logs.lua app.log` comes back only under a
rule whose `command` also has the file (such as
`rex.match.under('/var/log')` after the script's).

See [DESIGN.md](DESIGN.md).

## Developing

`atlui --watch app.lua` loads the script again, in the same pane, when
it or a `.lua` file beside it is saved (test files aside). What it keeps
in `store` (`store.keep` included) carries over; other state starts
afresh. A save that doesn't load shows the error until the next save.

`atlui test [FILE|DIR...]` runs `*_test.lua` files (the current folder's
with none named), each test with a fresh app, its own `store`, and no
remembered approvals; it exits 1 if any fails. `atlui new` writes one.

```lua
local test = require("test")

test("adds what's typed", function()
  local app = test.open("todo.lua")   -- beside this file
  app:click("draft")                  -- by id, scrolled into view
  app:type("buy milk")
  app:key("enter")                    -- "ctrl+s", "shift+tab", "f5", "space"
  test.ok(app:has("buy milk"), "listed")
  test.eq(app:text("draft"), "")
end)
```

- `test.open(script, {args = {...}, size = "120x40", allow = true,
  atlantis_cmd = "./fake-atlantis"})`: `allow` answers `exec.allow` and
  `http.allow` (the commands run for real); `atlantis_cmd` stands in a
  script for the atlantis command. An `args` path to something beside
  the test file (a fixture) is found there, wherever the tests run from.
- Driving: `app:click(id)` or `app:click{text = "Save"}` (`, "right"`
  for the right button), `app:hover(id)`, `app:type(text)` into what has focus,
  `app:key(name, ...)`, `app:paste(text)`, `app:wait(ms)` (timers run on
  a simulated clock, so `ui.every(1000, ...)` fires three times in
  `app:wait(3500)`, at once; background calls are waited for after each
  step), `app:allow()` for the permission screen.
- Reading: `app:text(id)` (a label's text, an input's value, a log's
  lines), `app:has(text)` (anywhere: nodes, dialogs, toasts),
  `app:all_text()`, `app:shows(id)`, `app:focused()`, `app:copied()`,
  `app:quit()` (asked to), `app:error()`, `app:png(file)`;
  `app:close()` ends it early (each test's app closes at its end).
- Checking: `test.eq(got, want, what)`, `test.ok(v, what)`,
  `test.contains(s, part)`, or Lua's `error`. A script error while it's
  driven fails the test with the error and its line.
- `app:drag(from, to, where)` drags one node onto another (`where`:
  `"top"`, `"bottom"`, `"left"`, `"right"` of it; the middle without);
  `app:drop_files({"a.txt", ...}, onto)` drops files as a terminal would.
- `app:hover(id)` moves the pointer onto a node: submenus open, and a
  tooltip shows after `app:wait(1000)`. `app:click(id, "right")` opens
  a context menu. `app:has` sees open menus and tooltips; menu items are
  clicked by text: `app:click{text = "Save"}`.

## License

MIT: see [LICENSE](LICENSE).
