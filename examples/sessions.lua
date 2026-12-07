-- A session browser for the atlantis server this pane runs in: sessions,
-- their terminals, a live preview of one, and a line to type into it.
local ui = require("ui")
local atl = require("atlantis")

local sessions, blocks, err = {}, {}, nil
local picked, block, preview, line = nil, nil, "", ""
local stale = true

local function short(id) return (id or ""):match(":(%x+)") or id end

-- Polling runs in the background (a callback as the last argument), so a
-- slow server never stalls the UI; clicks reload at once.
local loading = false
local function reload()
  if loading then return end
  loading = true
  atl.sessions(function(s, e)
    sessions, err = s or {}, e
    if not picked then loading, stale = false, false; return end
    atl.blocks(picked, function(r, e2)
      blocks = r and r.blocks or {}
      err = err or e2
      loading, stale = false, false
    end)
  end)
end

local capturing = false
local function refreshPreview()
  if not block or capturing then return end
  capturing = true
  atl.capture(block, {session = picked}, function(text)
    capturing = false
    -- The last 60 lines are plenty.
    local lines = {}
    for l in ((text or "") .. "\n"):gmatch("(.-)\n") do table.insert(lines, l) end
    preview = table.concat(lines, "\n", math.max(1, #lines - 59))
  end)
end

atl.on("*", function() stale = true end)
ui.every(2000, function()
  if stale then reload() end
  refreshPreview()
end)
reload()

local function sessionList()
  local rows = {}
  for i, s in ipairs(sessions) do
    rows[i] = ui.button{s.label or short(s.session_id), id = "s" .. i, primary = s.label == picked,
      align_self = "stretch", on_click = function()
        picked, block, preview = s.label, nil, ""
        reload()
      end}
  end
  if #rows == 0 then rows[1] = ui.label{err or "No sessions", style = "dim"} end
  return ui.card{"Sessions", width = 220, ui.scroll{id = "sessions", gap = 6, children = rows}}
end

local function blockList()
  if not picked then
    return ui.card{"Terminals", grow = 1, ui.label{"Pick a session.", style = "dim"}}
  end
  local rows = {}
  for i, b in ipairs(blocks) do
    rows[i] = ui.row{gap = 10, align = "center",
      ui.button{(b.label or "block") .. " · " .. short(b.block_id), id = "b" .. i,
        primary = b.block_id == block, on_click = function()
          block = b.block_id
          refreshPreview()
        end},
      ui.label{(b.flavor or ""):gsub("^com%.superlogical%.", "") .. " · " .. (b.placement or ""), style = "dim"},
    }
  end
  return ui.card{"Terminals in " .. picked, grow = 1, gap = 10,
    ui.column{gap = 6, children = rows},
    block and ui.scroll{id = "preview", follow = true, grow = 1, bg = "bg", radius = 8, padding = 10,
      ui.label{preview ~= "" and preview or "(empty)", size = 13},
    },
    block and ui.row{gap = 8,
      ui.input{id = "line", value = line, placeholder = "Type a line to send to " .. short(block),
        on_change = function(s) line = s end,
        on_submit = function(s)
          atl.send(block, s .. "\n", {session = picked})
          line = ""
          refreshPreview()
        end},
    },
  }
end

ui.run{render = function()
  return ui.column{padding = 20, gap = 14,
    ui.row{align = "center", gap = 12,
      ui.label{"atlantis", size = 24, style = "bold"},
      ui.label{#sessions .. " sessions", style = "dim"},
      ui.spacer{},
      err and ui.label{err, style = "warning"},
      ui.button{"Refresh", on_click = reload},
    },
    ui.row{gap = 14, grow = 1, sessionList(), blockList()},
  }
end}
