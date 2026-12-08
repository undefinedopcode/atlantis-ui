-- A git repository: its branch, changed files with their diffs, and
-- recent commits, refreshed every few seconds. It runs git, so it asks
-- first: exec.allow lists exactly the commands it may run.
--
--   atlui examples/git.lua ~/projects/some-repo
--
-- Pick a file for its diff, a commit for what it changed. r refreshes.
local ui = require("ui")
local exec = require("exec")

exec.allow{
  "git status --porcelain=v1 --branch",
  "git log -n 40 --format=%h%x09%an%x09%ar%x09%s",
  "git diff --no-color -- *",
  "git diff --no-color --cached -- *",
  "git show --no-color --format=%B%n *",
}

local dir = arg[1] or "."
local branch, files, commits = "…", {}, {}
local picked -- {kind = "file", i = n} or {kind = "commit", i = n}
local diff, err, note
local loading = false

local function git(args, cb)
  exec.run(args, {dir = arg[1]}, cb)
end

local function parseStatus(out)
  local fs = {}
  for line in out:gmatch("[^\n]+") do
    if line:sub(1, 2) == "##" then
      branch = line:sub(4)
    else
      local x, y, path = line:sub(1, 1), line:sub(2, 2), line:sub(4)
      fs[#fs + 1] = {staged = x ~= " " and x ~= "?", code = x ~= " " and x or y, path = (path:gsub('^.* %-> ', ''))}
    end
  end
  return fs
end

local function showDiff()
  diff, err, note = nil, nil, nil
  if not picked then return end
  local args
  if picked.kind == "file" then
    local f = files[picked.i]
    if not f then return end
    if f.code == "?" then note = f.path .. " isn't tracked yet: it has no diff." return end
    args = f.staged and {"git", "diff", "--no-color", "--cached", "--", f.path}
      or {"git", "diff", "--no-color", "--", f.path}
  else
    local c = commits[picked.i]
    if not c then return end
    args = {"git", "show", "--no-color", "--format=%B%n", c.hash}
  end
  git(args, function(r)
    if r.ok then diff = r.stdout else err = r.error .. (r.stderr ~= "" and ("\n" .. r.stderr) or "") end
  end)
end

local function refresh()
  if loading then return end
  loading = true
  git({"git", "status", "--porcelain=v1", "--branch"}, function(r)
    loading = false
    if not r.ok then err = r.stderr ~= "" and r.stderr or r.error return end
    files = parseStatus(r.stdout)
    if picked and picked.kind == "file" then showDiff() end
  end)
  git({"git", "log", "-n", "40", "--format=%h%x09%an%x09%ar%x09%s"}, function(r)
    if not r.ok then return end
    commits = {}
    for line in r.stdout:gmatch("[^\n]+") do
      local h, who, when, subject = line:match("^(%S+)\t([^\t]*)\t([^\t]*)\t(.*)$")
      if h then commits[#commits + 1] = {hash = h, who = who, when = when, subject = subject} end
    end
  end)
end

local codes = {M = {"modified", "info"}, A = {"added", "success"}, D = {"deleted", "error"},
  R = {"renamed", "info"}, ["?"] = {"new", "warning"}, U = {"conflict", "error"}}

ui.run{
  on_key = function(k) if k == "r" then refresh() end end,
  render = function()
    local fileRows = {}
    for i, f in ipairs(files) do
      local c = codes[f.code] or {f.code, "neutral"}
      fileRows[i] = {f.path, f.staged and "staged" or "", c[1]}
    end
    local commitRows = {}
    for i, c in ipairs(commits) do commitRows[i] = {c.hash, c.subject, c.who, c.when} end
    local sel = picked and picked.i
    return ui.column{padding = 16, gap = 12,
      ui.row{gap = 10, align = "center",
        ui.label{"Repository", size = 22, style = "bold"},
        ui.badge{branch, kind = "info"},
        ui.label{dir, style = "dim", nowrap = true, min_width = 0, shrink = 1},
        ui.spacer{},
        ui.button{"Refresh  r", id = "refresh", on_click = refresh},
      },
      ui.split{id = "split", ratio = 0.42, grow = 1,
        ui.column{gap = 12, grow = 1,
          ui.card{#files == 0 and "No changes" or (#files .. " changed"), grow = 1, min_height = 0,
            ui.table{id = "files", header = {"File", "", ""}, columns = {"1fr", "auto", "auto"}, rows = fileRows,
              selected = picked and picked.kind == "file" and sel or nil, grow = 1,
              on_select = function(i) picked = {kind = "file", i = i}; showDiff() end}},
          ui.card{"Commits", grow = 2, min_height = 0,
            ui.table{id = "commits", header = {"", "Subject", "Author", "When"}, columns = {"auto", "1fr", "auto", "auto"},
              rows = commitRows, selected = picked and picked.kind == "commit" and sel or nil, grow = 1,
              on_select = function(i) picked = {kind = "commit", i = i}; showDiff() end}},
        },
        ui.card{padding = 8, grow = 1, min_height = 0,
          err and ui.label{err, color = "red"}
            or diff and ui.code{diff, id = "diff", language = "diff", grow = 1}
            or ui.label{note or "Pick a file or a commit.", style = "dim"}},
      },
    }
  end,
}

ui.after(0, refresh) -- after the user agrees to the commands
ui.every(5000, refresh)
