-- Claude Code sessions in atlantis and Rex: every terminal that runs Claude,
-- on the server this pane is in and on the local Rex server, with what
-- it's doing (working, waiting on you, done, idle), what it said last, and
-- its screen. Enter (or Focus) takes you to it.
--
--   atlui claudes.lua                 this pane's server, and the local Rex
--   atlui claudes.lua SERVER...       this pane's server, and these
--
-- Claude Code reports its state to the terminal (program status), which
-- the server keeps per terminal: com.superlogical.terminal.program_status.
local ui = require("ui")
local atl = require("atlantis")
local prefs = require("store").keep("prefs", {view = 1}) -- 1 list, 2 agents, 3 pond

local servers = {}     -- {name, ep (nil: the pane's), err}
local claudes = {}     -- by key (server and block): {srv, block, session, sid, title, cwd, state, kind, msg, agents, since}
local order = {}       -- keys, most urgent first
local picked = nil     -- a key
local preview = {}     -- the picked terminal's last lines
local lastLoad, loading, stale = 0, false, true

-- How each state shows, and its place in the list.
local STATES = {
  blocked = {"needs you", "warning", 1},
  error   = {"error", "error", 2},
  done    = {"done", "success", 3},
  working = {"working", "info", 4},
  idle    = {"idle", nil, 5},
  running = {"running", nil, 6},
}

local function short(id) return (id or ""):match(":(%x%x%x%x%x%x%x%x)") or id or "" end

-- Unix seconds of an RFC 3339 time (Z or an offset; atlantis says Z, Rex local).
local utcOffset = os.time() - os.time(os.date("!*t"))
local function epoch(s)
  local y, mo, d, h, mi, se, rest = (s or ""):match("(%d+)-(%d+)-(%d+)T(%d+):(%d+):(%d+)[%.%d]*(.*)")
  if not y then return nil end
  local t = os.time{year = y, month = mo, day = d, hour = h, min = mi, sec = se} + utcOffset
  local sign, oh, om = rest:match("([+-])(%d%d):?(%d%d)")
  if sign then t = t - (sign == "+" and 1 or -1) * (oh * 3600 + om * 60) end
  return t
end

local function ago(t)
  if not t then return "" end
  local s = math.max(0, os.time() - t)
  if s < 60 then return s .. "s" end
  if s < 3600 then return math.floor(s / 60) .. "m" end
  if s < 86400 then return math.floor(s / 3600) .. "h" end
  return math.floor(s / 86400) .. "d"
end

local function home(p, h)
  if h and p and p:sub(1, #h) == h then return "~" .. p:sub(#h + 1) end
  return p or ""
end

-- The command's flags for a server. (Only ever the one flag: atlui 0.2.0
-- muddles several. Sessions go in the arguments instead.)
local function on(srv) return {server = srv.ep} end

local function sortOrder()
  order = {}
  for k in pairs(claudes) do order[#order + 1] = k end
  table.sort(order, function(a, b)
    local ca, cb = claudes[a], claudes[b]
    local ra, rb = STATES[ca.state][3], STATES[cb.state][3]
    if ra ~= rb then return ra < rb end
    if (ca.since or 0) ~= (cb.since or 0) then return (ca.since or 0) > (cb.since or 0) end
    return a < b
  end)
  if picked and not claudes[picked] then picked = nil end
  if not picked then picked = order[1] end
end

-- A change worth telling the user about.
local function announce(c, before)
  if before == c.state or before == nil then return end
  local name = c.title ~= "" and c.title or c.session
  if c.state == "blocked" then
    ui.toast(c.msg ~= "" and c.msg or "Waiting for you", {title = name, kind = "warning", duration = 8000})
  elseif c.state == "done" then
    ui.toast(c.msg ~= "" and c.msg or "Finished", {title = name, kind = "success"})
  end
end

-- A scan: every server's sessions, their terminals, and each terminal's
-- status. `pending` counts calls out; when it's back to none, the scan is
-- done, and terminals it didn't see are gone (unless their server failed).
local load
local pending, seen, failed = 0, {}, {}
local function finished()
  for k, c in pairs(claudes) do
    if not seen[k] and not failed[c.srv] then claudes[k] = nil end
  end
  sortOrder()
  loading = false
  if stale then ui.after(0, load) end -- asked for again while it ran
end
local function out() pending = pending + 1 end
local function back()
  pending = pending - 1
  if pending == 0 then finished() end
end

-- One terminal: is it Claude, and how is it doing?
local function probe(srv, sess, b)
  local key = (srv.ep or "") .. "|" .. b.block_id
  local args = {session_id = sess.session_id, block_id = b.block_id, args = {}}
  out()
  atl.call("com.superlogical.terminal.program_status", args, on(srv), function(r)
    -- The session's own record has no id; its subagents' have one each.
    local rec, first, agents, subs = nil, nil, 0, {}
    for _, x in ipairs(r and r.records or {}) do
      if x.app == "claude-code" or x.effective_app == "claude-code" then
        first = first or x
        if not x.id then rec = x
        else
          subs[#subs + 1] = {id = x.id, title = x.title or x.msg or "agent",
            state = STATES[x.state] and x.state or "running", since = epoch(x.updated_at)}
          if x.state == "working" or x.state == "blocked" then agents = agents + 1 end
        end
      end
    end
    rec = rec or first
    local old = claudes[key]
    if not rec and not old then return back() end
    -- Without a record any more, it may have quit: the process says.
    out()
    atl.call("com.superlogical.terminal.process", args, on(srv), function(p)
      local fg = p and p.foreground or {}
      if not (rec or fg.argv0 == "claude" or (fg.invoked_path or ""):match("/claude$")) then
        back(); return back()
      end
      out()
      atl.call("com.superlogical.terminal.title", args, on(srv), function(t)
        local c = old or {}
        local before = old and old.state
        c.srv, c.block, c.sid, c.session = srv, b.block_id, sess.session_id, sess.label or short(sess.session_id)
        c.title = (t and t.title or ""):gsub("^[^%w%p]+%s*", "") -- a spinner or ✳ before it
        c.cwd = home(fg.cwd, p and p.home)
        c.state = rec and STATES[rec.state] and rec.state or "running"
        c.kind = rec and rec.kind or ""
        c.msg = rec and rec.msg or ""
        c.agents, c.subs = agents, subs
        c.since = rec and epoch(rec.updated_at) or c.since
        claudes[key] = c
        seen[key] = true
        announce(c, before)
        back(); back(); back()
      end)
    end)
  end)
end

local function scan(srv)
  out()
  atl.call("session.list", nil, on(srv), function(r, e)
    srv.err = e and (srv.name .. ": " .. e:gsub("\n.*", "")) or nil
    if not r then failed[srv] = true; return back() end
    for _, sess in ipairs(r.sessions or {}) do
      out()
      atl.call("session.list_blocks", {session_id = sess.session_id}, on(srv), function(bl, e2)
        if not bl then failed[srv] = true end
        for _, b in ipairs(bl and bl.blocks or {}) do
          if (b.creator_name or "com.superlogical.terminal") == "com.superlogical.terminal" then probe(srv, sess, b) end
        end
        back()
      end)
    end
    back()
  end)
end

function load()
  if loading or #servers == 0 then stale = true; return end
  loading, stale, lastLoad = true, false, os.time()
  pending, seen, failed = 0, {}, {}
  out()
  for _, srv in ipairs(servers) do scan(srv) end
  back()
end

-- Which servers: the pane's, then those named after the script, or else
-- the local Rex server (its socket is in the user's runtime directory),
-- unless that's the pane's own.
local function discover()
  local function add(ep, name, paneInstance)
    atl.call("server.status", nil, {server = ep}, function(st)
      if st and st.instance_id == paneInstance then return end
      servers[#servers + 1] = {name = name, ep = ep, err = not st and (name .. ": not running") or nil}
      load()
    end)
  end
  atl.call("server.status", function(st, e)
    servers[1] = {name = st and st.server or "this server", err = e}
    local pane = st and st.instance_id
    stale = true
    load()
    if #(arg or {}) > 0 then
      for _, ep in ipairs(arg) do add(ep, ep:match("([^/]+)/[^/]+$") or ep, pane) end
      return
    end
    atl.call("server.whoami", function(w)
      local uid = w and w.principal and w.principal.uid
      if uid then add("unix:///run/user/" .. uid .. "/rex/server.sock", "rex", pane) end
    end)
  end)
end

local capturing = false
local function refreshPreview()
  local c = picked and claudes[picked]
  if not c or capturing then return end
  capturing = true
  local args = {session_id = c.sid, block_id = c.block, args = {format = "text", trim = true, max_bytes = 32000}}
  atl.call("com.superlogical.terminal.format", args, on(c.srv), function(r)
    capturing = false
    local text = r and r.content or ""
    local lines = {}
    for l in ((text or "") .. "\n"):gmatch("(.-)\n") do lines[#lines + 1] = l end
    while #lines > 0 and lines[#lines]:match("^%s*$") do lines[#lines] = nil end
    preview = {}
    for i = math.max(1, #lines - 199), #lines do preview[#preview + 1] = lines[i] end
  end)
end

-- Focusing a block only moves focus within its session; an app (Rex,
-- PuddleJumper) showing another session stays there. So ask one app to
-- reveal it (its workspace and tab come forward, the pane gets focus):
-- one already showing that session if there is one, else the most recently
-- connected, trying the next if one can't. With no app, focus it in its
-- session.
local function focus(k)
  local c = k and claudes[k]
  if not c then return end
  local function fallback()
    atl.call("session.focus_block", {session_id = c.sid, block_id = c.block}, on(c.srv), function(_, e)
      ui.toast(e or ("No app on " .. c.srv.name .. " could show it"),
        {title = e and "Couldn't focus" or "Focused in its session", kind = e and "error" or "info"})
    end)
  end
  atl.call("client.list", nil, on(c.srv), function(r)
    local apps = {}
    for _, cl in ipairs(r and r.clients or {}) do
      if (cl.info or {}).kind == "app" and cl.connection_state == "connected" then
        local showing = false
        for _, sid in ipairs(cl.session_ids or {}) do showing = showing or sid == c.sid end
        apps[#apps + 1] = {id = cl.client_id, showing = showing, at = epoch(cl.connected_at) or 0}
      end
    end
    table.sort(apps, function(a, b)
      if a.showing ~= b.showing then return a.showing end
      return a.at > b.at
    end)
    local function try(i)
      if not apps[i] then return fallback() end
      atl.call("client.perform", {client_id = apps[i].id, action = "client.block.reveal", timeout_ms = 5000,
        args = {session_id = c.sid, block_id = c.block}}, on(c.srv), function(res)
        if not res then try(i + 1) end
      end)
    end
    try(1)
  end)
end

-- Anything happening on this pane's server may be a status change: scan
-- again soon, no more than every two seconds. Other servers' events don't
-- come here, so scan every five seconds regardless.
atl.on("*", function() stale = true end)
ui.every(2000, function()
  if loading and os.time() - lastLoad >= 30 then loading = false end -- a call that never came back
  if stale or os.time() - lastLoad >= 5 then load() end
  refreshPreview()
end)
ui.after(0, discover)

-- Typing into a session: keys go to its terminal as they are.
local function write(c, data, after)
  atl.call("com.superlogical.terminal.write", {session_id = c.sid, block_id = c.block, args = {data = data}},
    on(c.srv), function(_, e)
      if e then ui.toast(e, {title = "Couldn't send", kind = "error"}); return end
      if after then after() end
      stale = true
      ui.after(400, refreshPreview)
    end)
end

-- The choices of a question Claude is showing (a permission prompt, or a
-- question with options): the numbered lines near the bottom of its
-- screen. Pressing the number picks one.
local function choices()
  local found = {}
  for i = math.max(1, #preview - 30), #preview do
    -- (Lua's [...] are bytes, so the box and pointer characters go first.)
    local l = preview[i]:gsub("│", ""):gsub("┃", ""):gsub("❯", ""):gsub("›", "")
    local n, text = l:match("^[%s|>]*(%d+)%.%s+(.-)[%s|]*$")
    n = tonumber(n)
    if n == 1 then found = {} end
    if n and n == #found + 1 and text ~= "" then found[n] = text end
  end
  return found
end

local reply = ""
local function answerBar(c)
  if not c then return false end
  local opts = c.state == "blocked" and choices() or {}
  local buttons = {}
  for i, text in ipairs(opts) do
    buttons[#buttons + 1] = ui.button{i .. ". " .. text, id = "opt" .. i, primary = i == 1,
      on_click = function() write(c, tostring(i)) end}
  end
  if c.state == "blocked" then
    buttons[#buttons + 1] = ui.button{"Esc", id = "opt-esc", on_click = function() write(c, "\27") end}
  end
  return ui.column{gap = 8,
    #buttons > 0 and ui.row{gap = 8, wrap = true, children = buttons} or false,
    ui.input{id = "reply", value = reply,
      placeholder = c.state == "blocked" and "Or type an answer, Enter sends" or "Send Claude a prompt, Enter sends",
      on_change = function(v) reply = v end,
      on_submit = function(v)
        if v == "" then return end
        reply = ""
        -- The text, then Enter on its own, as typing would.
        write(c, v, function() ui.after(150, function() write(c, "\r") end) end)
      end},
  }
end

local function counts()
  local n = {}
  for _, c in pairs(claudes) do n[c.state] = (n[c.state] or 0) + 1 end
  return n
end

local function errors()
  local list = {}
  for _, srv in ipairs(servers) do if srv.err then list[#list + 1] = srv.err end end
  return #list > 0 and ui.label{table.concat(list, " · "), style = "warning", nowrap = true} or false
end

local function name(c) return c.title ~= "" and c.title or "Claude" end

local function select(k)
  if k ~= picked then picked, preview, reply = k, {}, "" end
  refreshPreview()
end

----------------------------------------------------------------- the list --

local function row(c)
  local st = STATES[c.state]
  local what = st[1]
  if c.state == "blocked" and c.kind ~= "" then what = c.kind end
  local where = (#servers > 1 and c.srv.name .. " · " or "") .. c.session
  return ui.column{gap = 2, padding = {6, 8},
    ui.row{align = "center", gap = 10,
      ui.badge{what, kind = st[2], dot = true, width = 110},
      ui.label{name(c), style = "bold", nowrap = true, grow = 1, width = 0},
      c.agents > 0 and ui.badge{"+" .. c.agents .. (c.agents == 1 and " agent" or " agents")} or false,
      ui.label{ago(c.since), style = "dim"},
    },
    ui.row{gap = 10, padding = {0, 0, 0, 120},
      ui.label{c.msg ~= "" and c.msg or c.cwd, nowrap = true, grow = 1, width = 0,
        style = c.state == "blocked" and "warning" or "dim"},
      ui.label{where, style = "dim", nowrap = true, hide_below = 300},
    },
  }
end

local function empty()
  return ui.card{grow = 1, align = "center", justify = "center",
    ui.label{loading and "Looking…" or "No Claude sessions running", style = "dim"}}
end

local function sessionList()
  if #order == 0 then return empty() end
  local rows, sel = {}, 1
  for i, id in ipairs(order) do
    rows[i] = row(claudes[id])
    if id == picked then sel = i end
  end
  return ui.list{id = "claudes", selected = sel, children = rows, grow = 1,
    on_select = function(i) select(order[i]) end,
    on_activate = function(i) focus(order[i]) end}
end

local function detail()
  local c = picked and claudes[picked]
  if not c then return false end
  return ui.card{gap = 10, grow = 1,
    ui.row{align = "center", gap = 10,
      ui.label{name(c), size = 16, style = "bold", nowrap = true, grow = 1, width = 0},
      ui.button{"Focus", primary = true, on_click = function() focus(picked) end},
    },
    ui.label{c.cwd .. "  ·  " .. c.srv.name .. " / " .. c.session .. " / " .. short(c.block), style = "dim", nowrap = true},
    ui.log{id = "preview", source = preview, follow = true, grow = 1},
    answerBar(c),
  }
end

--------------------------------------------------------------- the graph --

-- Each state's colour, for things drawn rather than badged.
local TINT = {blocked = "yellow", error = "red", done = "green", working = "blue", idle = "dim", running = "dim"}

local function agentGraph()
  if #order == 0 then return empty() end
  local nodes, edges, groups, grouped = {}, {}, {}, {}
  for _, k in ipairs(order) do
    local c = claudes[k]
    if not grouped[c.srv.name] then
      grouped[c.srv.name] = true
      groups[#groups + 1] = {c.srv.name, id = c.srv.name}
    end
    nodes[#nodes + 1] = {name(c), id = k, detail = STATES[c.state][1] .. " · " .. c.session,
      color = TINT[c.state], group = c.srv.name}
    for _, a in ipairs(c.subs or {}) do
      local id = k .. "/" .. a.id
      nodes[#nodes + 1] = {a.title, id = id, detail = STATES[a.state][1] .. " · " .. ago(a.since),
        color = TINT[a.state], shape = "pill", group = c.srv.name}
      edges[#edges + 1] = {k, id, color = TINT[a.state], dashed = a.state ~= "working"}
    end
  end
  return ui.card{grow = 1, padding = 4,
    ui.graph{id = "agents", nodes = nodes, edges = edges, groups = groups, flow = "right", grow = 1,
      selected = picked,
      on_pick = function(id) if claudes[id] then select(id) end end,
      on_activate = function(id) if claudes[id] then focus(id) end end},
  }
end

---------------------------------------------------------------- the pond --

-- Every Claude is a fish. Working ones swim (and their subagents, little
-- fry, follow), idle ones drift and bob, one that needs you stops and
-- wriggles with its question over its head, a done one wears a tick, and
-- one in error floats belly-up.
local fish, tick = {}, 0
local SPEED = {working = 0.012, idle = 0.0015, running = 0.002, done = 0.004, blocked = 0, error = 0}

local function swim()
  tick = tick + 1
  for k, c in pairs(claudes) do
    local f = fish[k]
    if not f then
      f = {x = math.random(), dir = math.random() < 0.5 and -1 or 1, phase = math.random(0, 60)}
      fish[k] = f
    end
    f.x = f.x + f.dir * (SPEED[c.state] or 0.002)
    if f.x > 1 then f.x, f.dir = 1, -1 elseif f.x < 0 then f.x, f.dir = 0, 1 end
  end
  for k in pairs(fish) do if not claudes[k] then fish[k] = nil end end
end

-- One fish facing dir, scale s; its tail beats while it swims.
local function fishNode(color, dir, s, beat, bellyUp)
  local bw, bh = math.floor(40 * s), math.floor(24 * s)
  local eye = math.max(3, math.floor(6 * s))
  local body = ui.box{width = bw, height = bh, radius = bh / 2, bg = color,
    padding = {bellyUp and bh - eye - math.floor(5 * s) or math.floor(5 * s), 0, 0,
      dir > 0 and bw - eye - math.floor(9 * s) or math.floor(9 * s)},
    ui.box{width = eye, height = eye, radius = eye / 2, bg = "bg"}}
  local tail = ui.box{width = math.floor(12 * s), height = math.floor((beat and 10 or 18) * s),
    radius = math.floor(3 * s), bg = color}
  if dir > 0 then return ui.row{align = "center", tail, body} end
  return ui.row{align = "center", body, tail}
end

local FISH_W = 52
local function lane(k, c, width)
  local f = fish[k] or {x = 0.5, dir = 1, phase = 0}
  local color = TINT[c.state] == "dim" and "cyan" or TINT[c.state]
  local fry = math.min(c.agents or 0, 5)
  local room = math.max(0, width - FISH_W - fry * 26 - 24)
  local x = math.floor(f.x * room)
  local t = tick + f.phase
  local bob = ({
    working = 2 + math.floor(1.5 * math.sin(t / 3)),
    blocked = 4 + math.floor(4 * math.sin(t * 1.3)),
    error = 0,
  })[c.state] or 4 + math.floor(3 * math.sin(t / 7))
  local beat = (c.state == "working" and t % 4 < 2) or (c.state == "blocked" and t % 2 == 0)

  local school = {}
  if f.dir > 0 then
    for i = 1, fry do school[#school + 1] = fishNode(color, f.dir, 0.4, (t + i) % 4 < 2) end
    school[#school + 1] = fishNode(color, f.dir, 1, beat, c.state == "error")
  else
    school[#school + 1] = fishNode(color, f.dir, 1, beat, c.state == "error")
    for i = 1, fry do school[#school + 1] = fishNode(color, f.dir, 0.4, (t + i) % 4 < 2) end
  end

  -- Over its head: a question, a tick, or bubbles.
  local above
  if c.state == "blocked" then
    above = ui.badge{c.msg ~= "" and c.msg or "needs you", kind = "warning", dot = true}
  elseif c.state == "done" then
    above = ui.badge{"✓ done", kind = "success"}
  elseif c.state == "working" then
    local b = ({"°", "° o", "o  °", "  O", "°", ""})[t % 6 + 1]
    above = ui.label{b, style = "dim", size = 12,
      padding = {0, 0, 0, f.dir > 0 and FISH_W + fry * 26 - 6 or 0}}
  else
    above = ui.label{c.state == "idle" and (t % 40 < 20 and "z" or "zz") or "", style = "dim", size = 11,
      padding = {0, 0, 0, f.dir > 0 and FISH_W or 0}}
  end

  return ui.column{id = "lane-" .. k, gap = 2, padding = {6, 10}, radius = 10,
    border = k == picked and "accent" or nil,
    on_click = function() select(k) end,
    ui.row{padding = {0, 0, 0, x}, height = 22, align = "end", above},
    ui.row{padding = {bob, 0, 8 - math.max(0, math.min(8, bob)), x}, gap = 4, align = "center", children = school},
    ui.row{padding = {0, 0, 0, x},
      ui.label{name(c), size = 11, nowrap = true, style = k == picked and "bold" or "dim"}},
  }
end

local function pond(width)
  if #order == 0 then return empty() end
  local inner = width - 32 - 24
  local waves = ("~ ˜ "):rep(math.floor(inner / 12) + 2)
  local shift = (tick % 4) + 1
  local lanes = {}
  -- In a steady order (not by urgency), so fish don't swap lanes.
  local keys = {}
  for k in pairs(claudes) do keys[#keys + 1] = k end
  table.sort(keys)
  for _, k in ipairs(keys) do lanes[#lanes + 1] = lane(k, claudes[k], inner) end
  local weeds = {}
  for i = 1, math.max(3, math.floor(inner / 70)) do
    weeds[#weeds + 1] = ui.spacer{}
    weeds[#weeds + 1] = ui.box{width = 5, radius = 3, bg = "green",
      height = math.floor(22 + 7 * math.sin(i * 1.7) + 4 * math.sin(tick / 6 + i))}
  end
  local c = picked and claudes[picked]
  return ui.card{grow = 1, gap = 6, padding = 12, bg = "#4a90d926", -- a little water, over any theme
    ui.label{waves:sub(shift, shift + math.floor(inner / 4.6)), style = "dim", nowrap = true},
    ui.scroll{id = "pond", grow = 1, gap = 4, children = lanes},
    ui.row{align = "end", height = 32, children = weeds},
    c and c.state == "blocked" and ui.column{gap = 6,
      ui.label{name(c) .. ": " .. (c.msg ~= "" and c.msg or "needs you"), style = "warning", nowrap = true},
      answerBar(c)} or false,
  }
end

ui.every(120, function()
  if prefs.view == 3 then swim() end
end)

------------------------------------------------------------------ the app --

local VIEWS = {"List", "Agents", "Pond"}

ui.run{
  commands = {
    {"Reload", key = "r", run = load},
    {"Focus the session", key = "f", run = function() focus(picked) end},
    {"Next view", key = "v", run = function() prefs.view = prefs.view % #VIEWS + 1 end},
  },
  render = function()
    local n = counts()
    local size = ui.size()
    local wide = size.width >= 760 -- room for the screen beside the list
    local body
    if prefs.view == 3 then
      body = pond(size.width)
    elseif prefs.view == 2 then
      body = wide and ui.row{gap = 12, grow = 1,
        ui.column{grow = 1, width = "55%", agentGraph()},
        ui.column{grow = 1, width = "45%", detail()},
      } or agentGraph()
    else
      body = wide and ui.row{gap = 12, grow = 1,
        ui.column{grow = 1, width = "50%", sessionList()},
        ui.column{grow = 1, width = "50%", detail()},
      } or ui.column{grow = 1, sessionList()}
    end
    return ui.column{padding = 16, gap = 12,
      ui.row{align = "center", gap = 10, wrap = true,
        ui.label{"Claude sessions", size = 20, style = "bold"},
        ui.label{tostring(#order), style = "dim"},
        ui.spacer{},
        (n.blocked or 0) > 0 and ui.badge{n.blocked .. " need you", kind = "warning", dot = true} or false,
        (n.error or 0) > 0 and ui.badge{n.error .. " error", kind = "error", dot = true} or false,
        (n.done or 0) > 0 and ui.badge{n.done .. " done", kind = "success", dot = true} or false,
        (n.working or 0) > 0 and ui.badge{n.working .. " working", kind = "info", dot = true} or false,
        (n.idle or 0) + (n.running or 0) > 0 and ui.badge{((n.idle or 0) + (n.running or 0)) .. " idle", dot = true} or false,
      },
      ui.tabs{id = "view", items = VIEWS, selected = prefs.view, on_select = function(i) prefs.view = i end},
      errors(),
      body,
      ui.label{"↑↓ choose · Enter focuses · v changes view · r reloads", style = "dim", size = 12, hide_below = 360},
    }
  end,
}
