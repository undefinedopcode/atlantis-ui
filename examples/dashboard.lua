-- Cards in a grid, updated by a timer; keys handled with on_key.
local ui = require("ui")

local ticks, paused = 0, false
local load = {0.42, 0.63, 0.18, 0.77}
local log = {}

local function note(s)
  table.insert(log, 1, os.date("%H:%M:%S") .. "  " .. s)
  if #log > 6 then table.remove(log) end
end

ui.every(1000, function()
  if paused then return end
  ticks = ticks + 1
  for i, v in ipairs(load) do
    load[i] = math.max(0, math.min(1, v + (math.random() - 0.5) * 0.2))
  end
end)

local function bar(v)
  return ui.box{height = 8, radius = 4, bg = "line",
    ui.box{width = string.format("%d%%", math.floor(v * 100)), grow = 1, radius = 4, bg = v > 0.7 and "warning" or "accent"},
  }
end

local function stat(name, v)
  return ui.card{name,
    ui.label{string.format("%d%%", math.floor(v * 100)), size = 26, style = "bold"},
    bar(v),
  }
end

ui.run{
  render = function()
    local size = ui.size()
    return ui.column{padding = 24, gap = 16,
      ui.row{align = "center", gap = 12,
        ui.label{"Dashboard", size = 24, style = "bold"},
        ui.spacer{},
        ui.label{string.format("%d×%d px · tick %d", size.width or 0, size.height or 0, ticks), style = "dim", nowrap = true},
        ui.button{paused and "Resume" or "Pause", id = "pause", primary = not paused, on_click = function()
          paused = not paused
          note(paused and "paused" or "resumed")
        end},
      },
      ui.grid{columns = 4, gap = 16,
        stat("CPU", load[1]), stat("Memory", load[2]), stat("Disk", load[3]), stat("Network", load[4]),
      },
      ui.card{"Log", grow = 1,
        #log == 0 and ui.label{"Press p to pause, or click the button. ctrl+c quits.", style = "dim"},
        ui.column{gap = 4, children = (function()
          local rows = {}
          for i, line in ipairs(log) do rows[i] = ui.label{line, nowrap = true} end
          return rows
        end)()},
      },
    }
  end,
  on_key = function(key)
    if key == "p" then
      paused = not paused
      note(paused and "paused (key)" or "resumed (key)")
    end
  end,
}
