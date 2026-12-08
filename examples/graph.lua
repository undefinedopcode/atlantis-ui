-- Graphs: a service map (flowing right), a CI pipeline (flowing down), a
-- network laid out by force, and, given a Go module's folder, its
-- packages' imports.
--
--   atlui examples/graph.lua
--   atlui examples/graph.lua ~/projects/atlantis-graphics
--
-- Drag the background to pan, the wheel zooms, double click (or 0) fits;
-- drag a node to move it. Point at a node to light its neighbours; click
-- one for its details.
local ui = require("ui")
local fs = require("fs")

local services = {
  nodes = {
    {"web", detail = "nginx", kind = "info", shape = "pill"},
    {"api", detail = "go · 6 pods", kind = "success"},
    {"auth", detail = "go · 2 pods", kind = "success"},
    {"search", detail = "elasticsearch", kind = "error"},
    {"worker", detail = "go · 4 pods", kind = "success"},
    {"billing", detail = "deploying v3", kind = "warning"},
    {"postgres", detail = "primary", shape = "pill"},
    {"redis", detail = "cache", shape = "pill"},
    {"queue", detail = "nats", shape = "pill"},
    {"stripe", detail = "external", color = "magenta"},
  },
  edges = {
    {"web", "api", label = "https"}, {"api", "auth", label = "grpc"},
    {"api", "search", kind = "error", label = "timeouts"}, {"api", "postgres"},
    {"api", "redis"}, {"api", "queue", dashed = true, label = "events"},
    {"queue", "worker", dashed = true}, {"worker", "postgres"},
    {"worker", "billing"}, {"billing", "stripe", label = "https"},
    {"billing", "postgres"}, {"auth", "postgres"}, {"auth", "redis"},
  },
}

local pipeline = {
  nodes = {
    {"checkout", kind = "success", detail = "4s"}, {"deps", kind = "success", detail = "1m 12s"},
    {"lint", kind = "success", detail = "38s"}, {"vet", kind = "success", detail = "21s"},
    {"unit", kind = "success", detail = "3m 02s"}, {"race", kind = "warning", detail = "flaky: retried"},
    {"build linux", kind = "success", detail = "1m 40s"}, {"build mac", kind = "success", detail = "2m 05s"},
    {"e2e", kind = "error", detail = "2 failed"}, {"publish", detail = "skipped"},
  },
  edges = {
    {"checkout", "deps"}, {"deps", "lint"}, {"deps", "vet"}, {"deps", "unit"},
    {"unit", "race"}, {"lint", "build linux"}, {"vet", "build linux"},
    {"lint", "build mac"}, {"vet", "build mac"}, {"build linux", "e2e"},
    {"race", "e2e"}, {"e2e", "publish", kind = "error", dashed = true},
    {"build mac", "publish"},
  },
}

-- A made-up network: hosts in three racks, plus a few links between.
local network = {nodes = {}, edges = {}}
for r = 1, 3 do
  local sw = "switch " .. r
  network.nodes[#network.nodes + 1] = {sw, kind = "info", shape = "pill"}
  if r > 1 then network.edges[#network.edges + 1] = {"switch " .. (r - 1), sw, label = "40G"} end
  for h = 1, 5 do
    local host = string.format("host-%d%d", r, h)
    network.nodes[#network.nodes + 1] = {host, shape = "circle", kind = (r == 2 and h == 3) and "error" or nil}
    network.edges[#network.edges + 1] = {sw, host}
  end
end
network.edges[#network.edges + 1] = {"switch 3", "switch 1", label = "40G", dashed = true}

-- A Go module's packages and their imports of each other.
local root = arg[1]
local packages
local function goImports()
  local gomod = root and fs.read(root .. "/go.mod")
  if not gomod then return nil end
  local module = gomod:match("module%s+(%S+)")
  local g, seen = {nodes = {}, edges = {}}, {}
  local function walk(dir, depth)
    local entries = fs.list(dir) or {}
    local files, imports = 0, {}
    for _, e in ipairs(entries) do
      if e.dir and depth < 4 and not e.name:match("^[._]") and e.name ~= "testdata" and e.name ~= "vendor" then
        walk(e.path, depth + 1)
      elseif e.name:match("%.go$") and not e.name:match("_test%.go$") then
        files = files + 1
        local src = fs.read(e.path) or ""
        local block = src:match("\nimport%s*(%b())") or ""
        for path in (block .. " " .. (src:match('\nimport%s+("[^"]+")') or "")):gmatch('"([^"]+)"') do
          if path:sub(1, #module + 1) == module .. "/" then imports[path:sub(#module + 2)] = true end
        end
      end
    end
    if files > 0 then
      local name = dir == root and "." or dir:sub(#root + 2)
      g.nodes[#g.nodes + 1] = {name, detail = files .. (files == 1 and " file" or " files"),
        kind = name:match("^cmd") and "info" or nil}
      for imp in pairs(imports) do g.edges[#g.edges + 1] = {name, imp} end
    end
  end
  walk(root, 0)
  table.sort(g.edges, function(a, b) return a[1] .. a[2] < b[1] .. b[2] end)
  return g, module
end
local module
packages, module = goImports()

local tabs = {"Services", "Pipeline", "Network"}
if packages then tabs[#tabs + 1] = "Packages" end
local tab = 1
local selected = {}

local function info(g, id)
  if not id then return ui.label{"Click a node.", style = "dim"} end
  local node
  for _, n in ipairs(g.nodes) do if (n.id or n[1]) == id then node = n end end
  local ins, outs = {}, {}
  for _, e in ipairs(g.edges) do
    if e[2] == id then ins[#ins + 1] = e[1] end
    if e[1] == id then outs[#outs + 1] = e[2] end
  end
  local function list(title, items)
    if #items == 0 then return false end
    local out = {ui.label{title, style = "dim"}}
    for _, s in ipairs(items) do
      out[#out + 1] = ui.button{s, id = "go-" .. title .. s, on_click = function() selected[tab] = s end}
    end
    return ui.column{gap = 6, unpack(out)}
  end
  return ui.column{gap = 12,
    ui.label{id, size = 20, style = "bold"},
    node and node.detail and ui.label{node.detail, style = "dim"} or false,
    node and node.kind and ui.badge{node.kind, kind = node.kind, dot = true} or false,
    list("From", ins), list("To", outs),
  }
end

ui.run{
  render = function()
    local g, opts = services, {}
    if tab == 2 then g, opts = pipeline, {flow = "down"} end
    if tab == 3 then g, opts = network, {layout = "force", directed = false} end
    if tab == 4 then g = packages end
    return ui.column{padding = 20, gap = 12,
      ui.row{align = "center", gap = 10,
        ui.label{"Graphs", size = 24, style = "bold", nowrap = true, shrink = 0},
        ui.label{tab == 4 and module or "drag to pan · wheel to zoom · double click to fit · drag nodes",
          style = "dim", nowrap = true, min_width = 0, shrink = 1},
      },
      ui.tabs{id = "tabs", items = tabs, selected = tab, on_select = function(i) tab = i end},
      ui.row{gap = 14, grow = 1,
        ui.graph{id = "graph" .. tab, nodes = g.nodes, edges = g.edges, layout = opts.layout, flow = opts.flow, directed = opts.directed,
          grow = 1, height = "100%", selected = selected[tab],
          on_pick = function(id) selected[tab] = id end},
        ui.card{width = 240, info(g, selected[tab])},
      },
    }
  end,
}
