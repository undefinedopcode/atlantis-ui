-- A log viewer: follows a file as tail -F does (rotation and all) and
-- keeps up to 100,000 lines, coloured by level. Type to search: matches
-- are highlighted, or, with "Only matches", the rest hidden.
--
--   atlui examples/logs.lua /var/log/app.log
--
-- A file named after the script may be followed; with --unsafe, any
-- other too. `atlui examples/logs.lua -- --journal` follows journalctl -f,
-- once you agree to it.
-- With nothing named, it shows made-up lines.
--
-- Click a line, or drag over lines, to select them (shift+Up and
-- shift+Down move the end); ctrl+c copies them, Esc lets go.
local ui = require("ui")
local log = require("log")

local l = log.new{max = 100000}
local source, err
if arg[1] == "--journal" then
  source = "journalctl -f"
  require("exec").allow{"journalctl -f -n 1000"} -- asked before it runs
  ui.after(0, function()
    local ok, e = l:run{"journalctl", "-f", "-n", "1000"}
    if not ok then err = e end
  end)
elseif arg[1] then
  source = arg[1]
  local ok, e = l:follow(arg[1])
  if not ok then err = e end
else
  -- Made-up lines from a web server, a few a second.
  source = "a made-up log"
  local paths = {"/", "/api/users", "/api/orders", "/static/app.js", "/login", "/api/search?q=lamp", "/health"}
  local n = 0
  local function line()
    n = n + 1
    local r = math.random()
    local lvl, msg
    if r < 0.04 then
      lvl, msg = "ERROR", ({"database timeout after 5000ms", "upstream 502 from payments", "panic: index out of range"})[math.random(3)]
    elseif r < 0.12 then
      lvl, msg = "WARN", ({"slow query (1.8s)", "retrying request to search", "cache miss storm"})[math.random(3)]
    elseif r < 0.2 then
      lvl, msg = "DEBUG", "pool size " .. math.random(4, 32)
    else
      local code = math.random() < 0.9 and 200 or 404
      lvl, msg = "INFO", string.format("GET %s %d %dms", paths[math.random(#paths)], code, math.random(2, 240))
    end
    return string.format("%s %-5s [req %06d] %s", os.date("%H:%M:%S"), lvl, n, msg)
  end
  for _ = 1, 400 do l:append(line()) end
  ui.every(150, function()
    for _ = 1, math.random(0, 3) do l:append(line()) end
  end)
end

-- The search and the toggles are remembered (for every log).
local view = require("store").keep("view", {query = "", only = false, numbers = false})
local follow = true

local marks = {
  {"ERROR", "red"}, {"FATAL", "red"}, {"panic", "red"},
  {"WARN", "yellow"},
  {"DEBUG", "dim"}, {"TRACE", "dim"},
}

local function pill(text, color)
  return ui.box{padding = {3, 10}, radius = 10, bg = "button",
    ui.label{text, color = color, nowrap = true}}
end

local function toggle(label, on, id, f)
  return ui.button{(on and "✓ " or "") .. label, id = id, primary = on, on_click = f}
end

ui.run{
  render = function()
    local errors, warnings = l:count("ERROR"), l:count("WARN")
    return ui.column{padding = 20, gap = 12,
      ui.row{align = "center", gap = 10,
        ui.label{"Log", size = 24, style = "bold", nowrap = true, shrink = 0},
        ui.label{source, style = "dim", nowrap = true, min_width = 0, shrink = 1},
        ui.spacer{},
        pill(string.format("%d lines", #l), "fg"),
        pill(errors .. " errors", errors > 0 and "red" or "dim"),
        pill(warnings .. " warnings", warnings > 0 and "yellow" or "dim"),
      },
      err and ui.label{err, color = "red"},
      ui.row{gap = 8, align = "center",
        ui.input{id = "search", placeholder = "Search (any case)", value = view.query,
          on_change = function(s) view.query = s end},
        toggle("Only matches", view.only, "only", function() view.only = not view.only end),
        toggle("Follow", follow, "follow", function() follow = not follow end),
        toggle("Numbers", view.numbers, "numbers", function() view.numbers = not view.numbers end),
        ui.button{"Clear", id = "clear", on_click = function() l:clear() end},
      },
      ui.card{grow = 1, padding = 0,
        ui.log{id = "log", source = l, follow = follow, numbers = view.numbers, marks = marks,
          highlight = view.query, filter = view.only and view.query or "", size = 13},
      },
      ui.row{gap = 8,
        ui.label{l:status() ~= "" and l:status() or "live", style = "dim"},
        ui.spacer{},
        ui.label{view.query ~= "" and (l:count(view.query, true) .. " matching") or "", style = "dim"},
      },
    }
  end,
  on_key = function(key)
    if key == "esc" then view.query = "" end
  end,
}
