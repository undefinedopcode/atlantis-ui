-- The smaller widgets: tabs, checkboxes, switches, a select, progress
-- bars and sparklines. The numbers are made up, moving every half
-- second.
local ui = require("ui")

local tab = 1
local wifi, bluetooth, dark = true, false, true
local notify = {email = true, chat = false, builds = true}
local regions = {"Sydney", "Singapore", "Frankfurt", "Virginia", "Oregon", "São Paulo"}
local region = 1
local size = nil
local sizes = {"Small (1 vCPU)", "Medium (2 vCPU)", "Large (4 vCPU)", "Huge (16 vCPU)"}

local cpu, net = {}, {}
for i = 1, 60 do
  cpu[i] = 30 + 20 * math.sin(i / 6) + math.random() * 10
  net[i] = math.random() * 40
end
local progress = 0.15
ui.every(500, function()
  table.remove(cpu, 1)
  cpu[#cpu + 1] = math.max(0, math.min(100, cpu[#cpu] + math.random(-12, 12)))
  table.remove(net, 1)
  net[#net + 1] = math.random() < 0.15 and math.random(60, 100) or math.random() * 40
  progress = progress >= 1 and 0 or math.min(1, progress + 0.03)
end)

local function section(title, ...)
  return ui.card{title, gap = 12, ...}
end

local function check(label, key)
  return ui.checkbox{label, id = "n-" .. key, checked = notify[key],
    on_change = function(v) notify[key] = v end}
end

local function settings()
  return ui.grid{columns = 2, gap = 14,
    section("Connections",
      ui.switch{"Wi-Fi", id = "wifi", checked = wifi, on_change = function(v) wifi = v end},
      ui.switch{"Bluetooth", id = "bt", checked = bluetooth, on_change = function(v) bluetooth = v end},
      ui.switch{"Dark mode", id = "dark", checked = dark, on_change = function(v) dark = v end},
      ui.label{string.format("Wi-Fi %s, Bluetooth %s", wifi and "on" or "off", bluetooth and "on" or "off"), style = "dim"}),
    section("Notify me about",
      check("Email", "email"), check("Chat messages", "chat"), check("Builds", "builds")),
    section("Server",
      ui.label{"Region", style = "dim"},
      ui.select{id = "region", items = regions, selected = region, on_select = function(i) region = i end},
      ui.label{"Size", style = "dim"},
      ui.select{id = "size", items = sizes, selected = size, placeholder = "Choose a size",
        on_select = function(i) size = i end},
      ui.label{string.format("%s in %s", size and sizes[size] or "No size", regions[region]), style = "dim"}),
    section("Deploying",
      ui.label{string.format("Uploading… %d%%", math.floor(progress * 100))},
      ui.progress{value = progress},
      ui.label{"Disk", style = "dim"},
      ui.progress{value = 0.82, color = "yellow"}),
  }
end

local function charts()
  local function last(t) return t[#t] end
  return ui.grid{columns = 2, gap = 14,
    section("CPU",
      ui.label{string.format("%.0f%%", last(cpu)), size = 22, style = "bold"},
      ui.sparkline{values = cpu, min = 0, max = 100, height = 80}),
    section("Network",
      ui.label{string.format("%.0f Mb/s", last(net)), size = 22, style = "bold"},
      ui.sparkline{values = net, min = 0, color = "green", height = 80}),
  }
end

ui.run{
  render = function()
    return ui.column{padding = 20, gap = 16,
      ui.label{"Widgets", size = 24, style = "bold"},
      ui.tabs{id = "tabs", items = {"Settings", "Charts"}, selected = tab, on_select = function(i) tab = i end},
      ui.scroll{grow = 1, tab == 1 and settings() or charts()},
    }
  end,
}
