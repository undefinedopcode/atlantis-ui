-- Charts: lines, stacked areas, bars, gauges and a donut, from this
-- machine where it can (CPU, memory, load) and made-up numbers where it
-- can't. Move the pointer over a chart to read its values.
local ui = require("ui")
local proc = require("proc")

local history = 60 -- points kept: two minutes at one a second
local cpu, mem, load = {}, {}, {}
local times = {}
local sys = proc.system()
proc.list() -- CPU use is measured between readings

local function sample()
  sys = proc.system() or sys
  local function push(t, v)
    t[#t + 1] = v
    if #t > history then table.remove(t, 1) end
  end
  push(cpu, sys.cpu)
  push(mem, sys.memory.used / 2^30)
  push(load, sys.load[1])
  push(times, os.date("%H:%M:%S"))
end
sample()
ui.every(1000, sample)

-- Made up: requests by status over a week, and where disk space went.
local days = {"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"}
local ok2xx = {4200, 5100, 4800, 5300, 6100, 2900, 2400}
local err4xx = {310, 280, 420, 390, 450, 160, 140}
local err5xx = {20, 45, 12, 80, 30, 5, 9}
local disk = {values = {182, 96, 54, 31, 22}, labels = {"Video", "Projects", "Photos", "Mail", "Other"}}

local function card(title, ...)
  return ui.card{title, gap = 8, ...}
end

ui.run{
  render = function()
    local memTotal = sys.memory.total / 2^30
    return ui.scroll{
      ui.column{padding = 20, gap = 14,
        ui.label{"Charts", size = 24, style = "bold"},
        ui.grid{columns = {"1fr", "1fr", "1fr"}, gap = 14,
          card("CPU",
            ui.gauge{"of " .. sys.cpus .. " cores", value = sys.cpu / 100, height = 150}),
          card("Memory",
            ui.gauge{string.format("of %.0f GB", memTotal), value = sys.memory.used / sys.memory.total,
              center = string.format("%.1f GB", sys.memory.used / 2^30), color = "magenta", height = 150}),
          card("Disk",
            ui.donut{"385 GB", values = disk.values, labels = disk.labels, unit = " GB", height = 150}),
        },
        card("CPU, last two minutes",
          ui.chart{kind = "area", labels = times, unit = "%", min = 0, max = 100, height = 180,
            series = {{name = "CPU", values = cpu}}}),
        ui.grid{columns = 2, gap = 14,
          card("Requests this week",
            ui.chart{kind = "bar", stacked = true, labels = days, height = 220,
              series = {{name = "2xx", values = ok2xx, color = "green"},
                        {name = "4xx", values = err4xx, color = "yellow"},
                        {name = "5xx", values = err5xx, color = "red"}}}),
          card("Errors this week",
            ui.chart{kind = "bar", labels = days, height = 220,
              series = {{name = "4xx", values = err4xx, color = "yellow"},
                        {name = "5xx", values = err5xx, color = "red"}}}),
        },
        card("Memory used and load",
          ui.chart{labels = times, height = 180,
            series = {{name = "Memory (GB)", values = mem}, {name = "Load", values = load}}}),
      },
    }
  end,
}
