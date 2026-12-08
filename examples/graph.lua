-- Graphs: a service map (flowing right), a CI pipeline (flowing down), a
-- network laid out by force, and, given a Go module's folder, its
-- packages' imports. Each has groups of nodes, framed.
--
--   atlui examples/graph.lua
--   atlui examples/graph.lua ~/projects/atlantis-graphics
--
-- Drag the background to pan, the wheel zooms, double click (or 0) fits;
-- drag a node to move it. Point at a node to light its neighbours; click
-- one for its details. Click a group's label to collapse it into one
-- node; click that node to expand it again. The tab and collapsed
-- groups are remembered.
local ui = require("ui")
local fs = require("fs")

local services = {
  nodes = {
    {"web", group = "edge", detail = "nginx", kind = "info", shape = "pill"},
    {"api", group = "core", detail = "go · 6 pods", kind = "success"},
    {"auth", group = "core", detail = "go · 2 pods", kind = "success"},
    {"search", group = "core", detail = "elasticsearch", kind = "error"},
    {"worker", group = "core", detail = "go · 4 pods", kind = "success"},
    {"billing", group = "core", detail = "deploying v3", kind = "warning"},
    {"postgres", group = "data", detail = "primary", shape = "pill"},
    {"redis", group = "data", detail = "cache", shape = "pill"},
    {"queue", group = "data", detail = "nats", shape = "pill"},
    {"stripe", detail = "external", color = "magenta"},
  },
  groups = {{"Edge", id = "edge", kind = "info"}, {"Services", id = "core"}, {"Data", id = "data", color = "blue"}},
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
    {"lint", group = "check", kind = "success", detail = "38s"}, {"vet", group = "check", kind = "success", detail = "21s"},
    {"unit", group = "test", kind = "success", detail = "3m 02s"}, {"race", group = "test", kind = "warning", detail = "flaky: retried"},
    {"build linux", group = "build", kind = "success", detail = "1m 40s"}, {"build mac", group = "build", kind = "success", detail = "2m 05s"},
    {"e2e", kind = "error", detail = "2 failed"}, {"publish", detail = "skipped"},
  },
  groups = {{"Checks", id = "check"}, {"Tests", id = "test", kind = "warning"}, {"Builds", id = "build"}},
  edges = {
    {"checkout", "deps"}, {"deps", "lint"}, {"deps", "vet"}, {"deps", "unit"},
    {"unit", "race"}, {"lint", "build linux"}, {"vet", "build linux"},
    {"lint", "build mac"}, {"vet", "build mac"}, {"build linux", "e2e"},
    {"race", "e2e"}, {"e2e", "publish", kind = "error", dashed = true},
    {"build mac", "publish"},
  },
}

-- A made-up network: hosts in three racks, plus a few links between.
local network = {nodes = {}, edges = {}, groups = {}}
for r = 1, 3 do
  local sw = "switch " .. r
  network.groups[r] = {"Rack " .. r, id = "rack" .. r}
  network.nodes[#network.nodes + 1] = {sw, group = "rack" .. r, kind = "info", shape = "pill"}
  if r > 1 then network.edges[#network.edges + 1] = {"switch " .. (r - 1), sw, label = "40G"} end
  for h = 1, 5 do
    local host = string.format("host-%d%d", r, h)
    network.nodes[#network.nodes + 1] = {host, group = "rack" .. r, shape = "circle", kind = (r == 2 and h == 3) and "error" or nil}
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
        kind = name:match("^cmd") and "info" or nil, group = name:match("^([^/]+)/")}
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
-- Kept between runs: the tab, and which groups are collapsed (by the
-- tab's name, then the group's id).
local view = require("store").keep("view", {tab = 1, collapsed = {}})
local tab = math.min(view.tab, #tabs)
local selected = {}

local function collapsedHere()
  view.collapsed[tabs[tab]] = view.collapsed[tabs[tab]] or {}
  return view.collapsed[tabs[tab]]
end

-- g's groups, collapsed as the user left them (a group only nodes name,
-- as the packages' folders, is listed once it's collapsed).
local function groups(g)
  local here, out, listed = collapsedHere(), {}, {}
  for i, gr in ipairs(g.groups or {}) do
    out[i] = {gr[1], id = gr.id, kind = gr.kind, color = gr.color, collapsed = here[gr.id]}
    listed[gr.id] = true
  end
  for id in pairs(here) do
    if not listed[id] then out[#out + 1] = {id, id = id, collapsed = true} end
  end
  return out
end
local function toggle(id)
  local here = collapsedHere()
  here[id] = not here[id] or nil
end

local function info(g, id)
  if not id then return ui.label{"Click a node.", style = "dim"} end
  if collapsedHere()[id] then
    local members = {}
    for _, n in ipairs(g.nodes) do if n.group == id then members[#members + 1] = n.id or n[1] end end
    return ui.column{gap = 12,
      ui.label{id, size = 20, style = "bold"},
      ui.label{#members .. " nodes, collapsed", style = "dim"},
      ui.label{table.concat(members, ", ")},
      ui.button{"Expand", id = "expand", primary = true, on_click = function() toggle(id); selected[tab] = nil end},
    }
  end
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
      ui.tabs{id = "tabs", items = tabs, selected = tab, on_select = function(i) tab, view.tab = i, i end},
      ui.row{gap = 14, grow = 1,
        ui.graph{id = "graph" .. tab, nodes = g.nodes, edges = g.edges, groups = groups(g), on_group = toggle,
          layout = opts.layout, flow = opts.flow, directed = opts.directed,
          grow = 1, height = "100%", selected = selected[tab],
          on_pick = function(id) selected[tab] = id end},
        ui.card{width = 240, info(g, selected[tab])},
      },
    }
  end,
}
