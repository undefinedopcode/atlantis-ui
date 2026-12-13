-- What your Claude Code sessions are working on, from their transcripts:
-- a river of every read, edit, command, agent and prompt over the last
-- hour, one lane per running session; a card per session (its task,
-- what it's doing now, how busy it's been); and for the one picked, its
-- prompt, the files it has touched and everything it did, in order.
--
--   atlui claudework.lua ~/.claude
--
-- Claude Code keeps a file per running session (~/.claude/sessions/PID.json:
-- its id and folder) and a transcript of each (~/.claude/projects/FOLDER/
-- ID.jsonl), a JSON record per line. This follows each transcript's end
-- (its last 4 MB to begin with) and reads only the records it needs.
local ui = require("ui")
local fs = require("fs")
local log = require("log")
local json = require("json")
local proc = require("proc")
local prefs = require("store").keep("prefs", {window = 2, picked = false})

local root = arg and arg[1]
root = root and root:gsub("/+$", "")

local sessions = {} -- by session id
local order = {}    -- ids: working first, then the most recently busy
local problem = nil -- why there's nothing to show

-- What each kind of action looks like.
local KINDS = {
  prompt = {"prompt", "fg"},
  read   = {"read", "#5aa9f2"},
  edit   = {"edit", "#7bd389"},
  bash   = {"command", "#f2c14e"},
  agent  = {"agent", "#c792ea"},
  web    = {"web", "#5bc0be"},
  mcp    = {"connector", "#f78c6c"},
  other  = {"other", "#9aa5b1"},
  say    = {"reply", "dim"},
}
local KIND_ORDER = {"edit", "read", "bash", "agent", "web", "mcp", "other"}

local WINDOWS = {{"15 min", 900}, {"1 hour", 3600}, {"4 hours", 14400}}

------------------------------------------------------------------ helpers --

local utcOffset = os.time() - os.time(os.date("!*t"))
local function epoch(s)
  local y, mo, d, h, mi, se = (s or ""):match("(%d+)-(%d+)-(%d+)T(%d+):(%d+):(%d+)")
  if not y then return nil end
  return os.time{year = y, month = mo, day = d, hour = h, min = mi, sec = se} + utcOffset
end

local function ago(t)
  if not t then return "" end
  local s = math.max(0, os.time() - t)
  if s < 60 then return s .. "s ago" end
  if s < 3600 then return math.floor(s / 60) .. "m ago" end
  if s < 86400 then return math.floor(s / 3600) .. "h ago" end
  return math.floor(s / 86400) .. "d ago"
end

local function firstLine(s, max)
  s = (s or ""):gsub("^%s+", ""):match("[^\n]*") or ""
  max = max or 120
  if #s > max then s = s:sub(1, max - 1) .. "…" end
  return s
end

local function base(p) return (p or ""):match("([^/]+)/*$") or p or "" end

-- A path as the session sees it: relative to its folder when inside it.
local function rel(s, p)
  if not p then return "" end
  if s.cwd and p:sub(1, #s.cwd + 1) == s.cwd .. "/" then return p:sub(#s.cwd + 2) end
  local home = s.cwd and s.cwd:match("^(/home/[^/]+)") or s.cwd and s.cwd:match("^(/Users/[^/]+)")
  if home and p:sub(1, #home) == home then return "~" .. p:sub(#home + 1) end
  return p
end

-- Claude Code's folder for a project: the path with anything but letters
-- and digits made a dash.
local function slug(cwd) return (cwd:gsub("[^%w]", "-")) end

local function name(s)
  if s.title ~= "" then return s.title end
  return base(s.cwd)
end

---------------------------------------------------------- the transcripts --

-- One tool call as an action: its kind, a line saying what, and a file.
local function action(s, use)
  local n, i = use.name or "", use.input or {}
  if n == "Read" then return "read", "Read " .. rel(s, i.file_path), i.file_path end
  if n == "Edit" or n == "MultiEdit" then return "edit", "Edit " .. rel(s, i.file_path), i.file_path end
  if n == "Write" then return "edit", "Write " .. rel(s, i.file_path), i.file_path end
  if n == "NotebookEdit" then return "edit", "Edit " .. rel(s, i.notebook_path), i.notebook_path end
  if n == "Grep" then return "read", "Search for " .. firstLine(i.pattern, 60) end
  if n == "Glob" then return "read", "Find " .. firstLine(i.pattern, 60) end
  if n == "LSP" then return "read", "LSP " .. (i.operation or i.method or "") end
  if n == "Bash" then
    local what = i.description and i.description ~= "" and i.description or firstLine(i.command, 90)
    return "bash", what
  end
  if n == "Agent" or n == "Task" then return "agent", "Agent: " .. firstLine(i.description or i.prompt, 80) end
  if n == "SendMessage" then return "agent", "Message to " .. tostring(i.to or "an agent") end
  if n == "WebFetch" then return "web", "Fetch " .. firstLine(i.url, 80) end
  if n == "WebSearch" then return "web", "Search the web: " .. firstLine(i.query, 70) end
  if n:match("^mcp__") then
    local server, tool = n:match("^mcp__(.-)__(.+)$")
    return "mcp", (server or n):gsub("^claude_ai_", "") .. ": " .. (tool or ""):gsub("_", " ")
  end
  if n == "Skill" then return "other", "Skill " .. tostring(i.skill or "") end
  if n == "AskUserQuestion" then return "other", "Asked you a question" end
  return "other", n
end

local MAX_EVENTS = 1500

local function add(s, ev)
  local evs = s.events
  evs[#evs + 1] = ev
  if #evs > MAX_EVENTS then table.remove(evs, 1) end
  if ev.kind ~= "say" and ev.kind ~= "prompt" then s.now = ev end
  s.last = math.max(s.last or 0, ev.t)
end

local function touch(s, path, kind, t)
  if not path then return end
  local f = s.files[path]
  if not f then f = {reads = 0, edits = 0}; s.files[path] = f end
  if kind == "edit" then f.edits = f.edits + 1 else f.reads = f.reads + 1 end
  f.last = t
end

-- One transcript line. Most are skipped undecoded: only those named here,
-- found by where their type sits (first, for Claude Code's own records; near
-- the start of a prompt; near the end of a reply), never by searching a
-- whole line, as some are megabytes (tool results, request copies).
local TOP = {["ai-title"] = true, ["custom-title"] = true, ["pr-link"] = true, ["last-prompt"] = true}
local function wanted(line)
  local t = line:sub(1, 48):match('^{"type":"([%w%-]+)"')
  if t then return TOP[t] or false end
  -- A prompt typed as text (a list of parts is a tool's result, or an image).
  if line:sub(1, 400):find('"type":"user"', 1, true) then
    return line:sub(1, 600):find('"message":{"role":"user","content":"', 1, true) ~= nil
  end
  return line:sub(-1200):find('"type":"assistant"', 1, true) ~= nil
end

local function ingest(s, line)
  if not wanted(line) then return end
  local ok, d = pcall(json.decode, line)
  if not ok or type(d) ~= "table" then return end
  if d.type == "ai-title" then
    if not s.custom then s.title = d.aiTitle or s.title end
    return
  elseif d.type == "custom-title" then
    s.title, s.custom = d.customTitle or s.title, true
    return
  elseif d.type == "last-prompt" then
    -- Written now and then: the prompt, when it's further back than read.
    if not s.prompt then s.prompt = d.lastPrompt end
    return
  elseif d.type == "pr-link" then
    s.pr = d.prRepository and (d.prRepository .. "#" .. tostring(d.prNumber)) or d.prUrl
    return
  end
  if d.isSidechain then return end
  local t = epoch(d.timestamp) or os.time()
  if d.gitBranch and d.gitBranch ~= "" and d.gitBranch ~= "HEAD" then s.branch = d.gitBranch end
  local m = d.message or {}
  if d.type == "user" then
    local text = type(m.content) == "string" and m.content or nil
    if not text and type(m.content) == "table" then
      for _, c in ipairs(m.content) do
        if c.type == "text" and not (c.text or ""):match("^%s*<") then text = c.text; break end
      end
    end
    -- Prompts the user typed; not command echoes, hook output or reminders.
    if text and not text:match("^%s*<") and not d.isMeta then
      s.prompt, s.promptAt = text, t
      add(s, {t = t, kind = "prompt", text = firstLine(text, 140)})
      s.turnOpen = true
      s.turns[#s.turns + 1] = {from = t}
      if #s.turns > 200 then table.remove(s.turns, 1) end
    end
    return
  end
  if d.type ~= "assistant" then return end
  local u = m.usage
  if u and u.output_tokens then
    -- (Keyed by a string: Lua here would grow a list to reach a number
    -- this large.)
    local minute = "m" .. math.floor(t / 60)
    s.tokens[minute] = (s.tokens[minute] or 0) + u.output_tokens
  end
  for _, c in ipairs(type(m.content) == "table" and m.content or {}) do
    if c.type == "tool_use" then
      local kind, text, file = action(s, c)
      touch(s, file, kind, t)
      add(s, {t = t, kind = kind, text = text, file = file})
    elseif c.type == "text" and (c.text or ""):match("%S") then
      s.said = firstLine(c.text, 200)
      add(s, {t = t, kind = "say", text = firstLine(c.text, 140)})
    end
  end
  local turn = s.turns[#s.turns]
  if turn and not turn.to and m.stop_reason == "end_turn" then turn.to = t end
  if m.stop_reason == "end_turn" then s.turnOpen = false
  elseif m.stop_reason == "tool_use" then s.turnOpen = true end
end

-- New lines from every transcript since last time.
local function drain()
  for _, s in pairs(sessions) do
    local n = #s.log
    if n < s.done then s.done = 0 end -- the file was cut short: read it again
    if n > s.done then
      for _, line in ipairs(s.log:tail(n - s.done)) do ingest(s, line) end
      s.done = n
    end
  end
end

------------------------------------------------------------- the sessions --

local function state(s)
  local quiet = os.time() - (s.last or 0)
  if s.turnOpen and quiet < 120 then return "working" end
  if quiet < 20 then return "working" end
  if s.turnOpen then return "stalled" end
  return "waiting"
end
local STATE_LOOK = {working = {"working", "info"}, stalled = {"quiet mid-turn", "warning"}, waiting = {"your turn", nil}}

local function sortOrder()
  order = {}
  for id in pairs(sessions) do order[#order + 1] = id end
  table.sort(order, function(a, b)
    local sa, sb = sessions[a], sessions[b]
    local wa, wb = state(sa) == "working", state(sb) == "working"
    if wa ~= wb then return wa end
    if (sa.last or 0) ~= (sb.last or 0) then return (sa.last or 0) > (sb.last or 0) end
    return a < b
  end)
  if not (prefs.picked and sessions[prefs.picked]) then prefs.picked = order[1] or false end
end

-- Which sessions are running: their files, less those whose process is gone.
local function scan()
  if not root then
    problem = "Name Claude's folder after the script:  atlui claudework.lua ~/.claude"
    return
  end
  local list, err = fs.list(root .. "/sessions")
  if not list then problem = err; return end
  local alive = {}
  for _, p in ipairs(proc.list() or {}) do alive[p.pid] = true end
  local seen = {}
  for _, f in ipairs(list) do
    local pid = tonumber(f.name:match("^(%d+)%.json$") or "")
    if pid and alive[pid] then
      local text = fs.read(f.path)
      local ok, info = pcall(json.decode, text or "")
      if ok and type(info) == "table" and info.sessionId and info.cwd then
        local id = info.sessionId
        seen[id] = true
        if not sessions[id] then
          local s = {id = id, pid = pid, cwd = info.cwd, kind = info.kind, title = "", events = {},
            files = {}, tokens = {}, turns = {}, done = 0, log = log.new{}, started = math.floor((info.startedAt or 0) / 1000)}
          s.path = root .. "/projects/" .. slug(info.cwd) .. "/" .. id .. ".jsonl"
          local okf, why = s.log:follow(s.path, {back = 4 * 1024 * 1024})
          if not okf then s.problem = why end
          sessions[id] = s
        end
      end
    end
  end
  for id, s in pairs(sessions) do
    if not seen[id] then s.log:stop(); sessions[id] = nil end
  end
  problem = next(sessions) == nil and "No Claude Code sessions running" or nil
end

local function refresh()
  scan()
  drain()
  sortOrder()
end

ui.after(0, refresh)
ui.every(1000, function() drain(); sortOrder() end)
ui.every(5000, scan)

------------------------------------------------------------------ numbers --

local function since(s, secs)
  local from, n = os.time() - secs, {}
  for i = #s.events, 1, -1 do
    local e = s.events[i]
    if e.t < from then break end
    n[e.kind] = (n[e.kind] or 0) + 1
  end
  return n
end

-- Actions a minute over the last half hour.
local function perMinute(s)
  local now = math.floor(os.time() / 60)
  local v = {}
  for i = 1, 30 do v[i] = 0 end
  for i = #s.events, 1, -1 do
    local e = s.events[i]
    local m = now - math.floor(e.t / 60)
    if m >= 30 then break end
    if e.kind ~= "say" and e.kind ~= "prompt" then v[30 - m] = v[30 - m] + 1 end
  end
  return v
end

local function totals(secs)
  local n = {}
  for _, s in pairs(sessions) do
    for k, c in pairs(since(s, secs)) do n[k] = (n[k] or 0) + c end
  end
  return n
end

---------------------------------------------------------------- the river --

local LANE_H, LABEL_W, AXIS_H = 34, 170, 20
local GRID = "#8080803a"
local hover = nil -- {lane, event}
local riverW = 800 -- the canvas's last width

local function laneOf(y) return math.floor((y - AXIS_H) / LANE_H) + 1 end

local function nearest(c, x, y)
  local i = laneOf(y)
  local s = sessions[order[i] or ""]
  if not s or x < LABEL_W then return i, nil end
  local span = WINDOWS[prefs.window][2]
  local now = os.time()
  local w = c.width - LABEL_W - 12
  local best, bd
  for j = #s.events, 1, -1 do
    local e = s.events[j]
    if e.t < now - span then break end
    local ex = LABEL_W + w - (now - e.t) / span * w
    local d = math.abs(ex - x)
    if d < 8 and (not bd or d < bd) then best, bd = e, d end
  end
  return i, best
end

local function drawRiver(c)
  riverW = c.width
  local span = WINDOWS[prefs.window][2]
  local now = os.time()
  local w = c.width - LABEL_W - 12
  local function xOf(t) return LABEL_W + w - (now - t) / span * w end

  -- The axis: a tick every so often, labelled with how long ago.
  local step = span <= 900 and 300 or span <= 3600 and 600 or 3600
  for a = 0, span, step do
    local x = LABEL_W + w - a / span * w
    c:line(x, AXIS_H - 4, x, c.height, {color = GRID, width = 1})
    c:text(x, 2, a == 0 and "now" or (a < 3600 and (a / 60) .. "m" or (a / 3600) .. "h"),
      {color = "dim", size = 11, align = a == 0 and "right" or "center"})
  end

  for i, id in ipairs(order) do
    local s = sessions[id]
    local y = AXIS_H + (i - 1) * LANE_H
    local mid = y + LANE_H / 2
    local picked = id == prefs.picked
    if picked then c:rect(0, y + 1, c.width, LANE_H - 2, {fill = "accent", alpha = 0.10, radius = 6}) end
    local st = state(s)
    -- A working session's dot breathes.
    local r = st == "working" and 4 + math.sin(c.time * 4) * 1.5 or 4
    c:circle(10, mid, r, {fill = st == "working" and "#5aa9f2" or st == "stalled" and "#f2c14e" or "dim"})
    local label = name(s)
    while #label > 4 and c:measure(label, {size = 12}) > LABEL_W - 30 do label = label:sub(1, -3) end
    if label ~= name(s) then label = label .. "…" end
    c:text(22, mid, label, {size = 12, bold = picked, valign = "middle", color = picked and "fg" or "dim"})
    c:line(LABEL_W, mid, LABEL_W + w, mid, {color = GRID, width = 1})

    -- Each turn, from a prompt to Claude's last word on it, a band: when
    -- it was busy. One still going runs to now.
    for j = #s.turns, 1, -1 do
      local tn = s.turns[j]
      local to = tn.to or (j == #s.turns and now) or tn.from
      if to < now - span then break end
      local x1, x2 = math.max(LABEL_W, xOf(tn.from)), xOf(to)
      if x2 > x1 then
        c:rect(x1, mid - 12, math.max(2, x2 - x1), 24, {fill = "#5aa9f2", alpha = 0.13, radius = 4})
      end
    end
    for j = #s.events, 1, -1 do
      local e = s.events[j]
      if e.t < now - span then break end
      local x = xOf(e.t)
      if e.kind == "prompt" then
        c:path({x, mid - 9, x + 5, mid, x, mid + 9, x - 5, mid}, {fill = "fg", closed = true})
      elseif e.kind == "say" then
        c:circle(x, mid, 2, {fill = "dim"})
      else
        local col = KINDS[e.kind][2]
        local h = e.kind == "edit" and 22 or e.kind == "agent" and 18 or 12
        c:rect(x - 1.5, mid - h / 2, 3, h, {fill = col, radius = 1.5, alpha = 0.9})
      end
    end
    if hover and hover.lane == i and hover.event then
      local x = xOf(hover.event.t)
      c:circle(x, mid, 7, {stroke = "fg", width = 1.5})
    end
  end

  -- What's under the pointer, at the bottom.
  if hover and hover.event then
    local e = hover.event
    local text = os.date("%H:%M:%S", e.t) .. "  " .. KINDS[e.kind][1] .. "  " .. e.text
    c:text(c.width - 8, c.height - 2, text, {size = 12, align = "right", valign = "bottom", color = KINDS[e.kind][2] == "dim" and "fg" or KINDS[e.kind][2]})
  end
end

local function river()
  local rows = math.max(1, #order)
  return ui.canvas{id = "river", height = AXIS_H + rows * LANE_H + 18, animate = true, fps = 10, draw = drawRiver,
    on_move = function(x, y)
      local lane, e = nearest({width = riverW}, x, y)
      hover = {lane = lane, event = e}
    end,
    on_press = function(x, y)
      local id = order[laneOf(y)]
      if id then prefs.picked = id end
    end}
end

local function legend()
  local items = {}
  for _, k in ipairs(KIND_ORDER) do
    items[#items + 1] = ui.row{gap = 4, align = "center",
      ui.label{"▮", color = KINDS[k][2]}, ui.label{KINDS[k][1], style = "dim", size = 12}}
  end
  items[#items + 1] = ui.row{gap = 4, align = "center", ui.label{"◆"}, ui.label{"your prompt", style = "dim", size = 12}}
  items[#items + 1] = ui.row{gap = 4, align = "center", ui.label{"▬", color = "#5aa9f2"},
    ui.label{"a turn, prompt to answer", style = "dim", size = 12}}
  return ui.row{gap = 14, wrap = true, children = items}
end

---------------------------------------------------------------- the cards --

local function card(s)
  local st = STATE_LOOK[state(s)]
  local n = since(s, 3600)
  local now = s.now
  return ui.column{gap = 4, padding = {8, 10},
    ui.row{align = "center", gap = 8,
      ui.badge{st[1], kind = st[2], dot = true},
      ui.label{name(s), style = "bold", nowrap = true, grow = 1, width = 0},
      ui.label{ago(s.last), style = "dim", size = 12},
    },
    ui.label{base(s.cwd) .. (s.branch and ("  ⎇ " .. s.branch) or "") .. (s.pr and ("  · " .. s.pr) or ""),
      style = "dim", size = 12, nowrap = true},
    now and ui.row{gap = 6, align = "center",
      ui.label{"▮", color = KINDS[now.kind][2]},
      ui.label{now.text, nowrap = true, grow = 1, width = 0},
    } or ui.label{"Nothing yet", style = "dim"},
    ui.row{gap = 10, align = "center",
      ui.sparkline{values = perMinute(s), min = 0, height = 22, color = "#5aa9f2", grow = 1},
      ui.label{(n.edit or 0) .. " edits · " .. (n.read or 0) .. " reads · " .. (n.bash or 0) .. " cmds",
        style = "dim", size = 12, nowrap = true, hide_below = 300},
    },
  }
end

local function cards()
  if #order == 0 then
    return ui.card{grow = 1, align = "center", justify = "center", ui.label{problem or "Looking…", style = "dim"}}
  end
  local rows, sel = {}, 1
  for i, id in ipairs(order) do
    rows[i] = card(sessions[id])
    if id == prefs.picked then sel = i end
  end
  return ui.list{id = "sessions", selected = sel, children = rows, grow = 1,
    on_select = function(i) prefs.picked = order[i] end}
end

--------------------------------------------------------------- the detail --

local function fileMap(s)
  local items = {}
  for path, f in pairs(s.files) do
    local edited = f.edits > 0
    items[#items + 1] = {rel(s, path), value = f.edits * 3 + f.reads, id = path,
      color = edited and KINDS.edit[2] or KINDS.read[2]}
  end
  table.sort(items, function(a, b) return a.value > b.value end)
  for i = #items, 41, -1 do items[i] = nil end
  if #items == 0 then return ui.label{"No files touched yet", style = "dim"} end
  return ui.treemap{id = "files", items = items, height = 150}
end

local function activityLines(s)
  local lines = {}
  for i = math.max(1, #s.events - 400), #s.events do
    local e = s.events[i]
    lines[#lines + 1] = os.date("%H:%M:%S", e.t) .. "  " .. string.format("%-9s", KINDS[e.kind][1]) .. " " .. e.text
  end
  return lines
end

local MARKS = {}
for k, look in pairs(KINDS) do
  if look[2] ~= "fg" then MARKS[#MARKS + 1] = {"  " .. string.format("%-9s", look[1]) .. " ", look[2]} end
end

local function detail()
  local s = prefs.picked and sessions[prefs.picked]
  if not s then return false end
  local n = since(s, 3600)
  local tok = 0
  local m = math.floor(os.time() / 60)
  for i = 0, 59 do tok = tok + (s.tokens["m" .. (m - i)] or 0) end
  return ui.card{gap = 10, grow = 1,
    ui.label{name(s), size = 16, style = "bold", nowrap = true},
    ui.label{s.cwd .. (s.branch and ("  ⎇ " .. s.branch) or "") .. "  · pid " .. s.pid .. "  · started " .. ago(s.started),
      style = "dim", size = 12, nowrap = true},
    s.problem and ui.label{s.problem, style = "warning"} or false,
    s.prompt and ui.column{gap = 2,
      ui.label{s.promptAt and ("Asked " .. ago(s.promptAt)) or "Asked", style = "dim", size = 12},
      ui.text{firstLine(s.prompt, 400)},
    } or false,
    ui.row{gap = 8, wrap = true,
      ui.badge{(n.edit or 0) .. " edits", color = KINDS.edit[2]},
      ui.badge{(n.read or 0) .. " reads", color = KINDS.read[2]},
      ui.badge{(n.bash or 0) .. " commands", color = KINDS.bash[2]},
      (n.agent or 0) > 0 and ui.badge{n.agent .. " agents", color = KINDS.agent[2]} or false,
      ui.badge{string.format("%.1fk tokens out", tok / 1000)},
      ui.label{"in the last hour", style = "dim", size = 12},
    },
    fileMap(s),
    ui.log{id = "activity", source = activityLines(s), marks = MARKS, follow = true, grow = 1},
  }
end

------------------------------------------------------------------ the app --

ui.run{
  commands = {
    {"Reload", key = "r", run = refresh},
    {"Wider window", key = "+", run = function() prefs.window = math.min(#WINDOWS, prefs.window + 1) end},
    {"Narrower window", key = "-", run = function() prefs.window = math.max(1, prefs.window - 1) end},
  },
  render = function()
    local n = totals(3600)
    local working = 0
    for _, s in pairs(sessions) do if state(s) == "working" then working = working + 1 end end
    local wide = ui.size().width >= 900
    local body = wide and ui.row{gap = 12, grow = 1,
      ui.column{width = "42%", grow = 1, cards()},
      ui.column{width = "58%", grow = 1, detail()},
    } or ui.column{gap = 12, grow = 1, cards(), detail()}
    return ui.column{padding = 16, gap = 10,
      ui.row{align = "center", gap = 10, wrap = true,
        ui.label{"Claude at work", size = 20, style = "bold"},
        ui.label{#order .. (#order == 1 and " session" or " sessions"), style = "dim"},
        working > 0 and ui.badge{working .. " working", kind = "info", dot = true} or false,
        ui.spacer{},
        ui.label{(n.edit or 0) .. " edits, " .. (n.bash or 0) .. " commands, " .. (n.prompt or 0) .. " prompts this hour",
          style = "dim", hide_below = 640},
        ui.tabs{id = "window", items = {WINDOWS[1][1], WINDOWS[2][1], WINDOWS[3][1]}, selected = prefs.window,
          on_select = function(i) prefs.window = i end},
      },
      #order > 0 and ui.card{padding = 8, gap = 6, river(), legend()} or false,
      body,
      ui.label{"click a lane or card to pick · + and - change the window · r reloads", style = "dim", size = 12, hide_below = 400},
    }
  end,
}
