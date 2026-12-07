-- A tree view of one of two things:
--
--   atlui examples/tree.lua            -- processes, by parent
--   atlui examples/tree.lua ~/projects  -- files, a folder read as it opens
--
-- Right opens, Left closes (or goes up), Enter or a double click on a
-- file or process shows it beside the tree.
local ui = require("ui")
local proc = require("proc")
local fs = require("fs")

local root = arg[1]
local selected, shown, err = nil, nil, nil

local function size(n)
  if n < 1024 then return n .. " B" end
  for _, unit in ipairs{"KB", "MB", "GB", "TB"} do
    n = n / 1024
    if n < 1024 then return string.format("%.1f %s", n, unit) end
  end
end

-- Files: each folder's entries, read when it's first opened.
local listed = {} -- path -> entries
local function fileItems(dir)
  local entries = listed[dir]
  if not entries then return true end -- not read yet: it can still open
  local items = {}
  for _, e in ipairs(entries) do
    items[#items + 1] = {e.name, id = e.path,
      icon = e.dir and "▪" or "·", color = e.link and "cyan" or (e.dir and "blue" or nil),
      detail = not e.dir and size(e.size) or nil,
      children = e.dir and fileItems(e.path) or nil}
  end
  return items
end
local function read(dir)
  local entries, e = fs.list(dir)
  listed[dir] = entries or {}
  err = e
end

-- Processes: a tree by parent PID, read every three seconds.
local procs, byPID = {}, {}
local function readProcs()
  procs = proc.list() or {}
  byPID = {}
  for _, p in ipairs(procs) do byPID[p.pid] = p end
end
local function procItems()
  local kids = {}
  for _, p in ipairs(procs) do
    local parent = byPID[p.ppid] and p.ppid or 0
    kids[parent] = kids[parent] or {}
    table.insert(kids[parent], p)
  end
  local function items(pid)
    local out = {}
    for _, p in ipairs(kids[pid] or {}) do
      out[#out + 1] = {p.name, id = tostring(p.pid),
        detail = p.cpu >= 0.5 and string.format("%.1f%%", p.cpu) or nil,
        color = p.user == "root" and "dim" or nil,
        open = pid == 0 or nil,
        children = kids[p.pid] and items(p.pid) or nil}
    end
    return out
  end
  return items(0)
end

if root then
  read(root)
else
  readProcs()
  ui.every(3000, readProcs)
end

local function details()
  if not shown then
    return ui.card{"Nothing open", width = 320,
      ui.label{root and "Enter or a double click on a file shows it here." or
        "Enter or a double click on a process shows it here.", style = "dim"}}
  end
  if root then
    local st = fs.stat(shown)
    if not st then return ui.card{"Gone", width = 320, ui.label{shown, style = "dim"}} end
    return ui.card{st.name, width = 320, gap = 8,
      ui.label{st.path, style = "dim"},
      ui.label{st.dir and "Folder" or size(st.size)},
      ui.label{"Modified " .. os.date("%Y-%m-%d %H:%M", st.modified), style = "dim"}}
  end
  local p = byPID[tonumber(shown)]
  if not p then return ui.card{"Ended", width = 320, ui.label{"Process " .. shown .. " has ended.", style = "dim"}} end
  return ui.card{p.name, width = 320, gap = 8,
    ui.label{p.command, style = "dim"},
    ui.label{string.format("PID %d, parent %d, %s", p.pid, p.ppid, p.user)},
    ui.label{string.format("%.1f%% CPU, %.1f MB, %d threads", p.cpu, p.memory / 1048576, p.threads)}}
end

ui.run{
  render = function()
    return ui.column{padding = 20, gap = 12,
      ui.row{align = "center", gap = 10,
        ui.label{root and "Files" or "Process tree", size = 24, style = "bold", nowrap = true, shrink = 0},
        ui.label{root or string.format("%d processes", #procs), style = "dim", nowrap = true, min_width = 0, shrink = 1},
      },
      err and ui.label{err, color = "red"},
      ui.row{gap = 14, grow = 1,
        ui.card{grow = 1, padding = 6,
          ui.tree{id = "tree", items = root and fileItems(root) or procItems(), selected = selected,
            on_select = function(id) selected = id end,
            on_expand = function(id, open)
              if root and open and not listed[id] then read(id) end
            end,
            on_activate = function(id) shown = id end},
        },
        details(),
      },
    }
  end,
}
