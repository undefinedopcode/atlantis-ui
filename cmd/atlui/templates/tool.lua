-- {{NAME}}: a command's output, as a table you can sort and filter.
--
--   atlui {{FILE}}
--
-- A script runs only the commands it lists in exec.allow, and only once
-- you've agreed (atlui asks before the UI shows). Change the list, the
-- command and parse() for your own.
local ui = require("ui")
local exec = require("exec")

exec.allow{"ps -eo pid,comm,%cpu,%mem --no-headers"}
local command = {"ps", "-eo", "pid,comm,%cpu,%mem", "--no-headers"}
local header = {"PID", "Command", "CPU %", "Memory %"}

local rows, err, filter = nil, nil, "" -- rows: nil until the first run
local sortBy, descending = 3, true

-- The output's lines as rows of cells.
local function parse(out)
  local t = {}
  for line in out:gmatch("[^\n]+") do
    local cells = {}
    for w in line:gmatch("%S+") do cells[#cells + 1] = w end
    if #cells >= #header then t[#t + 1] = cells end
  end
  return t
end

local function refresh()
  exec.run(command, function(r) -- in the background: the UI doesn't wait
    if r.ok then rows, err = parse(r.stdout), nil else err = r.error end
  end)
end
ui.after(0, refresh) -- once allowed
ui.every(5000, refresh)

local function shown()
  local out = {}
  for _, r in ipairs(rows or {}) do
    if filter == "" or table.concat(r, " "):lower():find(filter:lower(), 1, true) then out[#out + 1] = r end
  end
  table.sort(out, function(a, b)
    local x, y = tonumber(a[sortBy]) or a[sortBy], tonumber(b[sortBy]) or b[sortBy]
    if type(x) ~= type(y) then x, y = tostring(x), tostring(y) end
    if descending then return x > y end
    return x < y
  end)
  return out
end

ui.run{
  on_key = function(k) if k == "r" then refresh() end end,
  render = function()
    local list = shown()
    return ui.column{padding = 16, gap = 12,
      ui.row{gap = 10, align = "center",
        ui.label{"{{NAME}}", size = 22, style = "bold", nowrap = true},
        ui.label{rows and (#list .. " of " .. #rows) or "Loading…", style = "dim"},
        ui.spacer{},
        ui.button{"Refresh  r", id = "refresh", on_click = refresh},
      },
      ui.input{id = "filter", placeholder = "Filter", value = filter, on_change = function(s) filter = s end},
      err and ui.label{err, color = "red"} or false,
      ui.card{grow = 1, padding = 6,
        ui.table{id = "rows", header = header, rows = list, grow = 1,
          columns = {70, "1fr", 80, 90}, aligns = {"end", "start", "end", "end"},
          sort = sortBy, descending = descending,
          on_sort = function(c)
            if c == sortBy then descending = not descending else sortBy, descending = c, true end
          end}},
    }
  end,
}
