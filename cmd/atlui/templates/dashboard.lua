-- {{NAME}}: numbers that change, as tiles and a chart, refreshed on a
-- timer.
--
--   atlui {{FILE}}
--
-- render() draws the state; ui.every changes it every so often, and
-- render runs again after. The tiles take as many columns as fit
-- (min_column), so the pane can be any size.
local ui = require("ui")

local history = {} -- the last 60 readings, oldest first
local paused = false

-- One reading: here made up. Replace it with yours: require("proc") for
-- this machine, require("exec") for a command's output, or
-- require("http") for a web API.
local function read()
  local last = history[#history] or {load = 40, queue = 10, errors = 1}
  return {
    load = math.max(0, math.min(100, last.load + math.random(-8, 8))),
    queue = math.max(0, last.queue + math.random(-3, 3)),
    errors = math.max(0, last.errors + math.random(-1, 1)),
  }
end

local function sample()
  if paused then return end
  history[#history + 1] = read()
  if #history > 60 then table.remove(history, 1) end
end
for _ = 1, 60 do sample() end -- a minute's history to start with
ui.every(1000, sample)

local function series(key)
  local out = {}
  for i, r in ipairs(history) do out[i] = r[key] end
  return out
end

local function delta(key)
  local a, b = history[#history - 1], history[#history]
  if not a or a[key] == 0 then return nil end
  return string.format("%+.0f%%", (b[key] - a[key]) / a[key] * 100)
end

ui.run{
  on_key = function(k) if k == "p" then paused = not paused end end,
  render = function()
    local now = history[#history]
    return ui.scroll{
      ui.column{padding = 16, gap = 14,
        ui.row{gap = 10, align = "center",
          ui.label{"{{NAME}}", size = 22, style = "bold", nowrap = true},
          ui.spacer{},
          ui.label{paused and "paused" or "every second", style = "dim", hide_below = 360},
          ui.button{paused and "Resume" or "Pause", id = "pause", on_click = function() paused = not paused end},
        },
        ui.grid{min_column = 180, gap = 12,
          -- (A call ending a table is put in brackets: this Lua would
          -- otherwise spread its result into the table's items too.)
          ui.stat{"Load", value = now.load .. "%", delta = (delta("load")), good = "down", values = (series("load"))},
          ui.stat{"Queue", value = tostring(now.queue), delta = (delta("queue")), good = "down", values = (series("queue")), kind = "info"},
          ui.stat{"Errors", value = tostring(now.errors), delta = (delta("errors")), good = "down", values = (series("errors")), kind = "error"},
        },
        ui.card{"Load, last minute",
          ui.chart{kind = "area", values = series("load"), unit = "%", min = 0, max = 100}},
      },
    }
  end,
}
