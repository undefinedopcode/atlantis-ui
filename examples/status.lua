-- Status at a glance: stat tiles, badges and toasts.
--
--   atlui examples/status.lua
--
-- The numbers are made up and move every two seconds. The buttons show
-- toasts; a press on a toast closes it.
local ui = require("ui")

local function trend(n, base, spread)
  local t = {}
  for i = 1, n do t[i] = base + math.sin(i / 3) * spread + math.random() * spread end
  return t
end
local rps = trend(30, 1200, 150)
local errs = trend(30, 0.8, 0.3)
local p95 = trend(30, 180, 25)

local services = {
  {name = "api", state = "running", kind = "success", version = "v2.14.0"},
  {name = "worker", state = "running", kind = "success", version = "v2.14.0"},
  {name = "scheduler", state = "degraded", kind = "warning", version = "v2.13.2"},
  {name = "search", state = "down", kind = "error", version = "v1.9.0"},
  {name = "billing", state = "deploying", kind = "info", version = "v3.0.0-rc1"},
  {name = "reports", state = "stopped", kind = "neutral", version = "v0.8.4"},
}

local function push(t, v) table.remove(t, 1); t[#t + 1] = v end
ui.every(2000, function()
  push(rps, rps[#rps] + (math.random() - 0.5) * 160)
  push(errs, math.max(0, errs[#errs] + (math.random() - 0.5) * 0.4))
  push(p95, math.max(60, p95[#p95] + (math.random() - 0.5) * 30))
end)

local function change(t, fmt)
  local a, b = t[#t - 1], t[#t]
  local d = (b - a) / a * 100
  return string.format("%s%.1f%%", d >= 0 and "+" or "−", math.abs(d))
end

local deploying = false
local function deploy()
  if deploying then
    ui.toast("A deploy is already running.", {kind = "warning"})
    return
  end
  deploying = true
  services[5].state, services[5].kind = "deploying", "info"
  ui.toast("Rolling out billing v3.0.0 to 3 hosts.", {title = "Deploy started", kind = "info"})
  ui.after(3000, function()
    deploying = false
    services[5].state, services[5].kind, services[5].version = "running", "success", "v3.0.0"
    ui.toast("billing v3.0.0 is live on all hosts.", {title = "Deployed", kind = "success"})
  end)
end

ui.toast("Numbers move every two seconds. Press a toast to close it.", {title = "Made-up data"})

ui.run{
  render = function()
    local list = {}
    for i, s in ipairs(services) do
      list[#list + 1] = ui.row{align = "center", gap = 12, padding = {0, 4}, height = 40,
        ui.label{s.name, width = 110, style = "bold"},
        ui.badge{s.state, kind = s.kind, dot = true, width = 120},
        ui.label{s.version, style = "dim", grow = 1},
        s.kind == "error" and ui.button{"Restart", id = "restart" .. i, on_click = function()
          s.state, s.kind = "starting", "info"
          ui.toast("Restarting " .. s.name .. "…", {kind = "info", duration = 2000})
          ui.after(2000, function()
            s.state, s.kind = "running", "success"
            ui.toast(s.name .. " is back.", {kind = "success"})
          end)
        end} or false,
      }
    end
    return ui.column{padding = 20, gap = 16,
      ui.row{align = "center", gap = 10,
        ui.label{"Status", size = 24, style = "bold", nowrap = true, shrink = 0},
        -- In a narrow pane the badges go, and the tiles take fewer columns.
        ui.badge{"production", kind = "error", hide_below = 600},
        ui.badge{"eu-west-1", hide_below = 600},
        ui.spacer{},
        ui.button{"Deploy billing", id = "deploy", primary = true, on_click = deploy},
        ui.button{"Fail something", id = "fail", on_click = function()
          ui.toast("search: connection refused (10.0.4.17:9200)", {title = "Health check failed", kind = "error", duration = 0})
        end},
      },
      ui.grid{min_column = 200, gap = 14,
        ui.stat{"Requests / s", value = string.format("%.0f", rps[#rps]), delta = change(rps), good = "up", values = rps},
        ui.stat{"Error rate", value = string.format("%.2f%%", errs[#errs]), delta = change(errs), good = "down",
          values = errs, kind = "error"},
        ui.stat{"p95 latency", value = string.format("%.0f ms", p95[#p95]), delta = change(p95), good = "down",
          values = p95, kind = "warning"},
        ui.stat{"Uptime, 30 days", value = "99.97%", delta = "+0.02%", good = "up"},
      },
      ui.card{"Services", gap = 0, unpack(list)},
    }
  end,
}
