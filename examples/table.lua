-- A table with a detail pane, and a plain list: click or Up/Down to
-- select, double-click or Enter to open.
local ui = require("ui")

local planets = {
  {"Mercury", "0.39", "88 d", 0},  {"Venus", "0.72", "225 d", 0},
  {"Earth", "1.00", "365 d", 1},   {"Mars", "1.52", "687 d", 2},
  {"Jupiter", "5.20", "11.9 y", 95}, {"Saturn", "9.58", "29.4 y", 146},
  {"Uranus", "19.2", "84 y", 28},  {"Neptune", "30.1", "165 y", 16},
  {"Ceres", "2.77", "4.6 y", 0},   {"Pluto", "39.5", "248 y", 5},
  {"Haumea", "43.1", "283 y", 2},  {"Makemake", "45.8", "306 y", 1},
  {"Eris", "67.7", "559 y", 1},
}
local picked, opened = 3, nil
local sorts = {"Name", "Distance", "Moons"}
local sortBy = 1

local function sorted()
  local rows = {}
  for i, p in ipairs(planets) do rows[i] = p end
  table.sort(rows, function(a, b)
    if sortBy == 2 then return tonumber(a[2]) < tonumber(b[2]) end
    if sortBy == 3 then return a[4] > b[4] end
    return a[1] < b[1]
  end)
  return rows
end

ui.run{render = function()
  local rows = sorted()
  local p = rows[picked]
  local sortRows = {}
  for i, s in ipairs(sorts) do sortRows[i] = ui.label{s, padding = {6, 10}} end
  return ui.column{padding = 20, gap = 14,
    ui.row{align = "center", gap = 12,
      ui.label{"Solar system", size = 24, style = "bold"},
      ui.spacer{},
      opened and ui.label{"Opened " .. opened, style = "dim"},
    },
    ui.row{gap = 14, grow = 1,
      ui.card{"Sort by", width = 160,
        ui.list{id = "sort", selected = sortBy, on_select = function(i) sortBy = i; picked = 1 end,
          children = sortRows},
      },
      ui.card{grow = 1, padding = 6,
        ui.table{id = "planets", header = {"Body", "AU", "Year", "Moons"},
          columns = {"2fr", "1fr", "1fr", 70}, rows = rows, selected = picked,
          on_select = function(i) picked = i end,
          on_activate = function(i) opened = rows[i][1] end},
      },
      ui.card{p and p[1] or "Nothing selected", width = 240,
        p and ui.label{p[1] .. " is " .. p[2] .. " AU from the Sun, goes round it once every " ..
          p[3] .. ", and has " .. p[4] .. (p[4] == 1 and " moon." or " moons."), style = "dim"},
      },
    },
  }
end}
