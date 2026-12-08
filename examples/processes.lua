-- A process monitor: the machine's totals, and its processes in a table
-- that refreshes every two seconds. Click a header to sort by it (again
-- to reverse), type to filter, select a process to see it. With --unsafe
-- it can also stop one (proc.signal); without, it only looks.
local ui = require("ui")
local proc = require("proc")

local procs, sys, err = {}, nil, nil
local sortBy, descending = 4, true -- CPU, busiest first
local filter = ""
local pickedPID = nil
local paused = false
local note = nil

-- Columns: header, the value sorted by, the text shown, track, alignment.
local function mb(bytes) return string.format("%.1f MB", bytes / 1048576) end
local columns = {
  {"PID", function(p) return p.pid end, function(p) return tostring(p.pid) end, 70, "end"},
  {"Name", function(p) return p.name:lower() end, function(p) return p.name end, "2fr", "start"},
  {"User", function(p) return p.user end, function(p) return p.user end, "1fr", "start"},
  {"CPU", function(p) return p.cpu end, function(p) return string.format("%.1f%%", p.cpu) end, 70, "end"},
  {"Memory", function(p) return p.memory end, function(p) return mb(p.memory) end, 90, "end"},
  {"Threads", function(p) return p.threads end, function(p) return tostring(p.threads) end, 70, "end"},
  {"State", function(p) return p.state end, function(p) return p.state end, 50, "center"},
}

local function refresh()
  local list, e = proc.list()
  sys = proc.system()
  if not list then err = e; return end
  procs, err = list, nil
end
refresh()
ui.after(300, refresh) -- CPU use is measured between readings
ui.every(2000, function() if not paused then refresh() end end)

-- The processes shown: filtered, then sorted (by PID within a tie, so
-- rows don't swap places between refreshes).
local function shown()
  local f = filter:lower()
  local rows = {}
  for _, p in ipairs(procs) do
    if f == "" or p.name:lower():find(f, 1, true) or p.command:lower():find(f, 1, true)
        or p.user:lower():find(f, 1, true) or tostring(p.pid) == f then
      rows[#rows + 1] = p
    end
  end
  local key = columns[sortBy][2]
  table.sort(rows, function(a, b)
    local x, y = key(a), key(b)
    if x == y then return a.pid < b.pid end
    if descending then return x > y end
    return x < y
  end)
  return rows
end

local function bar(v)
  v = math.max(0, math.min(1, v))
  return ui.box{height = 6, radius = 3, bg = "line",
    ui.box{width = string.format("%d%%", math.floor(v * 100 + 0.5)), grow = 1, radius = 3,
      bg = v > 0.8 and "warning" or "accent"},
  }
end

local function stat(name, value, detail, fraction)
  return ui.card{padding = {10, 14}, gap = 4,
    ui.label{name, style = "dim", nowrap = true},
    ui.label{value, size = 20, style = "bold", nowrap = true},
    fraction and bar(fraction) or ui.label{detail or "", style = "dim", nowrap = true},
  }
end

local function duration(s)
  local d, h, m = math.floor(s / 86400), math.floor(s % 86400 / 3600), math.floor(s % 3600 / 60)
  if d > 0 then return string.format("%dd %dh", d, h) end
  return string.format("%dh %dm", h, m)
end

local function summary()
  if not sys then return ui.label{err or "", style = "warning"} end
  local mem = sys.memory
  return ui.grid{min_column = 180, gap = 12, -- as many as fit
    stat("CPU · " .. sys.cpus .. " cores", string.format("%.0f%%", sys.cpu), nil, sys.cpu / 100),
    stat("Memory", string.format("%.1f of %.1f GB", mem.used / 2^30, mem.total / 2^30), nil, mem.used / mem.total),
    stat("Load", string.format("%.2f  %.2f  %.2f", sys.load[1], sys.load[2], sys.load[3]), "1, 5 and 15 min"),
    stat("Processes", tostring(#procs), "up " .. duration(sys.uptime)),
  }
end

local function signal(p, name)
  local ok, e = proc.signal(p.pid, name)
  note = ok and string.format("Sent %s to %d (%s)", name, p.pid, p.name) or e
  refresh()
end

local function details(p)
  if not p then
    return ui.card{"Nothing selected", width = 300, hide_below = 760, -- only with room
      ui.label{"Select a process to see it.", style = "dim"}}
  end
  local started = p.started and os.date("%Y-%m-%d %H:%M:%S", p.started) or "?"
  return ui.card{p.name, width = 300, gap = 10, hide_below = 760,
    ui.label{p.command, style = "dim"},
    ui.grid{columns = {80, "1fr"}, gap = {8, 4},
      ui.label{"PID", style = "dim"}, ui.label{tostring(p.pid)},
      ui.label{"Parent", style = "dim"}, ui.label{tostring(p.ppid)},
      ui.label{"User", style = "dim"}, ui.label{p.user},
      ui.label{"Started", style = "dim"}, ui.label{started},
      ui.label{"CPU", style = "dim"}, ui.label{string.format("%.1f%%", p.cpu)},
      ui.label{"Memory", style = "dim"}, ui.label{mb(p.memory)},
      ui.label{"Threads", style = "dim"}, ui.label{tostring(p.threads)},
    },
    proc.signal and ui.row{gap = 8,
      ui.button{"Stop (TERM)", id = "term", on_click = function() signal(p, "TERM") end},
      ui.button{"Kill", id = "kill", on_click = function() signal(p, "KILL") end},
    } or ui.label{"Run with --unsafe to stop processes.", style = "dim"},
    note and ui.label{note, style = "accent"},
  }
end

ui.run{
  render = function()
    local rows = shown()
    local cells, picked, pickedRow = {}, nil, nil
    for i, p in ipairs(rows) do
      local r = {}
      for c, col in ipairs(columns) do r[c] = col[3](p) end
      cells[i] = r
      if p.pid == pickedPID then picked, pickedRow = p, i end
    end
    local header, tracks, aligns = {}, {}, {}
    for c, col in ipairs(columns) do header[c], tracks[c], aligns[c] = col[1], col[4], col[5] end
    return ui.column{padding = 20, gap = 14,
      ui.row{align = "center", gap = 12,
        ui.label{"Processes", size = 24, style = "bold"},
        ui.spacer{},
        ui.label{paused and "paused" or "every 2 s", style = "dim"},
        ui.button{paused and "Resume" or "Pause", id = "pause", on_click = function() paused = not paused end},
      },
      summary(),
      ui.row{gap = 14, grow = 1,
        ui.column{gap = 10, grow = 1,
          ui.input{id = "filter", placeholder = "Filter by name, command, user or PID",
            on_change = function(s) filter = s end},
          ui.card{grow = 1, padding = 6,
            ui.table{id = "procs", header = header, columns = tracks, aligns = aligns, rows = cells,
              hide_below = {[3] = 640, [6] = 560, [1] = 460}, -- User, Threads, then PID go when narrow
              sort = sortBy, descending = descending,
              on_sort = function(c)
                if c == sortBy then descending = not descending
                else sortBy, descending = c, (c == 4 or c == 5 or c == 6) end
              end,
              selected = pickedRow or 0,
              on_select = function(i) pickedPID = rows[i] and rows[i].pid; note = nil end},
          },
        },
        details(picked),
      },
    }
  end,
  on_key = function(key)
    if key == "p" and ui.focused() ~= "filter" then paused = not paused end
  end,
}
