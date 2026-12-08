-- {{NAME}}: a list of things and the one picked, with commands.
--
--   atlui {{FILE}}
--
-- How an atlui app goes: state lives in Lua variables; render() turns
-- the state into nodes; handlers (on_click, on_select, commands,
-- timers) change the state, and render runs again after each. Only
-- what changed is repainted. See the README for every node and module.
local ui = require("ui")
local store = require("store")

-- Kept between runs (store.keep saves it whenever a handler changed it).
local prefs = store.keep("prefs", {picked = 1, details = true, split = 0.35})

-- The data: here made up. Replace it with yours: a file (require("fs")),
-- a command (require("exec")), or a web API (require("http")).
local items = {
  {name = "First thing", status = "ok", note = "All is well."},
  {name = "Second thing", status = "warning", note = "Something to look at."},
  {name = "Third thing", status = "error", note = "Something broke."},
}

local function add()
  items[#items + 1] = {name = "Thing " .. (#items + 1), status = "ok", note = "Added just now."}
  prefs.picked = #items
  ui.toast("Added.", {kind = "success", duration = 1500})
end

local function details(it)
  if not it then return ui.label{"Nothing picked.", style = "dim"} end
  return ui.column{gap = 10,
    ui.row{gap = 8, align = "center",
      ui.label{it.name, size = 20, style = "bold"},
      ui.badge{it.status, kind = it.status == "ok" and "success" or it.status, dot = true}},
    ui.label{it.note},
  }
end

ui.run{
  -- Commands: each key works anywhere; ctrl+k finds them by name.
  commands = {
    {"Add a thing", key = "ctrl+n", run = add},
    {"Toggle details", key = "ctrl+j", run = function() prefs.details = not prefs.details end},
    {"Quit", key = "ctrl+q", run = ui.quit},
  },
  render = function()
    local names = {}
    for i, it in ipairs(items) do names[i] = it.name end
    local list = ui.card{padding = 6, grow = 1,
      ui.list{id = "items", items = names, selected = prefs.picked, grow = 1,
        on_select = function(i) prefs.picked = i end}}
    local body = list
    if prefs.details then
      body = ui.split{id = "split", ratio = prefs.split, on_resize = function(r) prefs.split = r end,
        list, ui.card{grow = 1, details(items[prefs.picked])}}
    end
    return ui.column{padding = 16, gap = 12,
      ui.row{gap = 10, align = "center",
        ui.label{"{{NAME}}", size = 22, style = "bold", nowrap = true},
        ui.label{#items .. " things", style = "dim", hide_below = 420},
        ui.spacer{},
        ui.button{"Add", id = "add", primary = true, on_click = add},
        ui.button{"Commands  ctrl+k", id = "palette", on_click = ui.palette, hide_below = 520},
      },
      ui.row{grow = 1, min_height = 0, body},
    }
  end,
}
