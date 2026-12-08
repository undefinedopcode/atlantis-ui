-- An app's frame: split panes, dialogs, commands with shortcuts, and the
-- command palette.
--
--   atlui examples/app.lua ~/projects/atlantis-graphics
--
-- Drag the dividers. ctrl+k (or ctrl+shift+p) opens the palette; the
-- commands' keys work anywhere: ctrl+b the sidebar, ctrl+o go to a file,
-- ctrl+l line numbers, ctrl+j the details pane, ctrl+r swap the panes.
-- The layout, the open file and recent ones are remembered, for each
-- folder.
local ui = require("ui")
local fs = require("fs")

local root = arg[1]
local listed, picked, text, err = {}, nil, nil, nil
local dialog -- nil, "goto", "about" or "close"
local query, gotoSel = "", 1

-- Kept between runs, for this folder.
local prefs = require("store").keep("layout", {sidebar = true, details = true, numbers = true, swapped = false,
  side = 0.25, main = 0.7})
local here = require("store").keep("folder:" .. (root or ""), {recent = {}})
local recent = here.recent

local function read(dir) listed[dir] = fs.list(dir) or {} end
if root then read(root) end

local function items(dir)
  if not listed[dir] then return true end
  local out = {}
  for _, e in ipairs(listed[dir]) do
    if e.name:sub(1, 1) ~= "." then
      out[#out + 1] = {e.name, id = e.path, icon = e.dir and "▪" or "·",
        color = e.dir and "blue" or nil, children = e.dir and items(e.path) or nil}
    end
  end
  return out
end

local function open(path)
  local st = fs.stat(path)
  if not st or st.dir then return end
  picked = path
  text, err = fs.read(path)
  for i, p in ipairs(recent) do if p == path then table.remove(recent, i) break end end
  table.insert(recent, 1, path)
  recent[9] = nil
  here.open = path
end
if root and here.open then open(here.open) end

-- Every file under root, for "Go to file" (read as far as it's cheap).
local function allFiles()
  local out, budget = {}, 3000
  local function walk(dir, depth)
    for _, e in ipairs(fs.list(dir) or {}) do
      budget = budget - 1
      if budget < 0 then return end
      if e.name:sub(1, 1) ~= "." then
        if e.dir then
          if depth < 6 then walk(e.path, depth + 1) end
        else
          out[#out + 1] = e.path:sub(#root + 2)
        end
      end
    end
  end
  if root then walk(root, 0) end
  return out
end
local files

local function matches()
  local out = {}
  local q = query:lower()
  for _, f in ipairs(files or {}) do
    if q == "" or f:lower():find(q, 1, true) then
      out[#out + 1] = f
      if #out == 200 then break end
    end
  end
  return out
end

local commands = {
  {"Go to file…", key = "ctrl+o", run = function()
    files = files or allFiles()
    dialog, query, gotoSel = "goto", "", 1
  end},
  {"Toggle sidebar", key = "ctrl+b", run = function() prefs.sidebar = not prefs.sidebar end},
  {"Toggle details pane", key = "ctrl+j", run = function() prefs.details = not prefs.details end},
  {"Toggle line numbers", key = "ctrl+l", run = function() prefs.numbers = not prefs.numbers end},
  {"Swap panes", key = "ctrl+r", detail = "the file below its details, or above", run = function() prefs.swapped = not prefs.swapped end},
  {"Close file", key = "ctrl+w", run = function()
    if picked then dialog = "close" else ui.toast("No file is open.", {kind = "warning"}) end
  end},
  {"About", detail = "what this example shows", run = function() dialog = "about" end},
  {"Quit", key = "ctrl+q", run = ui.quit},
}

local function gotoDialog()
  local found = matches()
  gotoSel = math.min(gotoSel, math.max(#found, 1))
  local function pick(f)
    dialog = nil
    open(root .. "/" .. f)
  end
  return ui.dialog{"Go to file", id = "goto", placement = "top", width = 560, on_close = function() dialog = nil end,
    ui.input{id = "goto-q", value = query, placeholder = "Part of a path",
      on_change = function(s) query, gotoSel = s, 1 end,
      on_submit = function() if found[gotoSel] then pick(found[gotoSel]) end end},
    ui.list{id = "goto-list", items = found, selected = gotoSel, height = 300,
      on_select = function(i) gotoSel = i end, on_activate = function(i) pick(found[i]) end},
    ui.label{#found .. (#found == 200 and "+" or "") .. " files · Enter opens · Esc closes", style = "dim"},
  }
end

local function aboutDialog()
  return ui.dialog{"About this example", id = "about", on_close = function() dialog = nil end,
    ui.label{"Split panes keep where you drag their dividers. Dialogs show over everything; " ..
      "while one is open only it takes keys and clicks, and Esc or a click outside closes it."},
    ui.label{"Commands have keys, and ctrl+k finds them by name.", style = "dim"},
    ui.row{justify = "end", ui.button{"Close", id = "about-ok", primary = true, on_click = function() dialog = nil end}},
  }
end

local function closeDialog()
  return ui.dialog{"Close " .. picked:match("[^/]*$") .. "?", id = "close", on_close = function() dialog = nil end,
    ui.label{"It isn't changed: this only takes it out of view.", style = "dim"},
    ui.row{gap = 8, justify = "end",
      ui.button{"Cancel", id = "close-no", on_click = function() dialog = nil end},
      ui.button{"Close it", id = "close-yes", primary = true, on_click = function()
        dialog, picked, text, here.open = nil, nil, nil, nil
        ui.toast("Closed.", {duration = 1500})
      end},
    },
  }
end

local function filePane()
  if not picked then
    return ui.column{grow = 1, padding = 16, gap = 8,
      ui.label{root and "Open a file from the tree, or ctrl+o." or "Name a folder: atlui examples/app.lua DIR", style = "dim"},
      ui.label{"ctrl+k shows every command.", style = "dim"}}
  end
  return ui.column{grow = 1, gap = 8, padding = {0, 0, 0, 4},
    ui.label{picked:sub(#root + 2), style = "bold", nowrap = true, min_width = 0},
    err and ui.label{err, color = "red"} or ui.code{text, id = "code", name = picked, numbers = prefs.numbers, grow = 1},
  }
end

local function detailsPane()
  local st = picked and fs.stat(picked)
  local rows = {}
  for i, p in ipairs(recent) do
    if i > 8 then break end
    rows[#rows + 1] = ui.button{p:sub(#root + 2), id = "recent" .. i, on_click = function() open(p) end}
  end
  return ui.column{grow = 1, gap = 10, padding = {8, 4},
    ui.row{gap = 8, align = "center",
      ui.label{"Details", style = "bold"},
      st and ui.badge{string.format("%.1f KB", st.size / 1024)} or false,
      st and ui.badge{os.date("%Y-%m-%d %H:%M", st.modified), kind = "info"} or false,
    },
    #rows > 0 and ui.label{"Recent", style = "dim"} or false,
    ui.row{gap = 6, wrap = true, unpack(rows)},
  }
end

ui.run{
  commands = commands,
  -- Up and Down in Go to file's query move through what it found.
  on_key = function(k)
    if dialog == "goto" and (k == "up" or k == "down") then
      gotoSel = math.max(1, gotoSel + (k == "up" and -1 or 1))
    end
  end,
  render = function()
    local main = filePane()
    if prefs.details then
      local a, b = main, detailsPane()
      if prefs.swapped then a, b = b, a end
      main = ui.split{id = "main-split", direction = "column", ratio = prefs.main,
        on_resize = function(r) prefs.main = r end, a, b}
    end
    local body = main
    if prefs.sidebar then
      body = ui.split{id = "side-split", ratio = prefs.side, on_resize = function(r) prefs.side = r end,
        ui.card{padding = 6, grow = 1,
          ui.tree{id = "files", items = root and items(root) or {}, selected = picked, on_select = open,
            on_expand = function(id, isOpen) if isOpen and not listed[id] then read(id) end end}},
        main}
    end
    return ui.column{padding = 16, gap = 12,
      ui.row{align = "center", gap = 10,
        ui.label{"Browser", size = 22, style = "bold", nowrap = true, shrink = 0},
        ui.label{root or "", style = "dim", nowrap = true, min_width = 0, shrink = 1},
        ui.spacer{},
        ui.button{"Commands  ctrl+k", id = "palette", on_click = ui.palette},
      },
      ui.row{grow = 1, min_height = 0, body},
      dialog == "goto" and gotoDialog() or false,
      dialog == "about" and aboutDialog() or false,
      dialog == "close" and picked and closeDialog() or false,
    }
  end,
}
