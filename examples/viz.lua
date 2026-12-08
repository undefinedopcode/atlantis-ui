-- Heatmap, treemap and timeline.
--
--   atlui examples/viz.lua            -- made-up numbers
--   atlui examples/viz.lua ~/projects -- the treemap shows that folder's
--                                        disk use; click a folder to go in
--
-- Point at anything for its numbers.
local ui = require("ui")
local fs = require("fs")

-- Heatmap: requests by weekday and hour (made up, busiest mid-week
-- afternoons).
local days = {"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"}
local hours, grid = {}, {}
for h = 0, 23 do hours[#hours + 1] = string.format("%02d", h) end
for d = 1, 7 do
  grid[d] = {}
  for h = 0, 23 do
    local day = (d <= 5) and 1 or 0.35
    local hour = math.exp(-((h - 14) / 5) ^ 2)
    grid[d][h + 1] = math.floor(1000 * day * hour + math.random() * 120)
  end
end

-- Treemap: a folder's disk use, or made up.
local root = arg[1]
local here = root
local budget -- entries left to read
local function du(path, depth)
  local entries = fs.list(path)
  if not entries then return 0, nil end
  local total, kids = 0, {}
  for _, e in ipairs(entries) do
    budget = budget - 1
    if budget < 0 then break end
    local size = e.size
    local children
    if e.dir and not e.link then
      if depth > 0 then size, children = du(e.path, depth - 1) else size = select(1, du(e.path, -1)) end
    end
    if depth >= 0 then kids[#kids + 1] = {e.name, id = e.path, value = size, children = children} end
    total = total + size
  end
  return total, kids
end
local disk, diskTotal
local function measure()
  if not here then
    disk = {
      {"Video", children = {{"Films", value = 120}, {"Recordings", value = 62}}},
      {"Projects", children = {{"atlantis", value = 40}, {"puddle-jumper", value = 31}, {"atlantis-graphics", value = 25}}},
      {"Photos", value = 54}, {"Mail", value = 31},
      {"Other", children = {{"Cache", value = 12}, {"Downloads", value = 10}}},
    }
    diskTotal = 385
    return
  end
  budget = 20000
  diskTotal, disk = du(here, 1)
end
measure()

-- Timeline: a CI run (made up), in clock times.
local now = os.time()
local t0 = now - 1500
local function job(label, row, from, to, color)
  return {label, row = row, start = t0 + from, ["end"] = t0 + to, color = color}
end
local ci = {
  job("checkout", "setup", 0, 25), job("deps", "setup", 25, 190),
  job("lint", "check", 190, 320), job("vet", "check", 190, 260),
  job("unit tests", "test", 190, 740), job("race", "test", 740, 1150, "yellow"),
  job("build linux", "build", 320, 610), job("build mac", "build", 610, 930),
  job("e2e", "e2e", 930, 1380, "red"),
  job("publish", "release", 1380, 1470, "green"),
}

local function size(n)
  for _, u in ipairs{"B", "KB", "MB", "GB", "TB"} do
    if n < 1024 then return string.format(u == "B" and "%d %s" or "%.1f %s", n, u) end
    n = n / 1024
  end
end

ui.run{
  render = function()
    return ui.scroll{
      ui.column{padding = 20, gap = 14,
        ui.label{"Heatmap, treemap and timeline", size = 22, style = "bold"},
        ui.card{"Requests by hour", gap = 10,
          ui.heatmap{id = "heat", values = grid, row_labels = days, column_labels = hours, unit = " req"}},
        ui.card{here and ("Disk use: " .. here .. " (" .. size(diskTotal) .. ")") or "Disk use (made up)", gap = 10,
          ui.row{gap = 8,
            here and here ~= root and ui.button{"↑ Up", id = "up", on_click = function()
              here = here:match("^(.*)/[^/]*$") or root
              measure()
            end} or false,
            ui.label{here and "Click a folder to go into it." or "Name a folder to see its own.", style = "dim"},
          },
          ui.treemap{id = "disk", items = disk, height = 300, unit = here and "bytes" or " GB",
            on_pick = function(id)
              if not here then return end
              local st = fs.stat(id)
              if st and not st.dir then id = id:match("^(.*)/[^/]*$") end -- a file: its folder
              if id ~= here and id:sub(1, #root) == root then here = id; measure() end
            end}},
        ui.card{"CI run", gap = 10,
          ui.timeline{id = "ci", items = ci, time = true}},
      },
    }
  end,
}
