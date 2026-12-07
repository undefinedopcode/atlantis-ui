-- A code browser: a folder's files in a tree, the one picked beside it
-- with its syntax coloured, and (with --unsafe, in a git repository) its
-- uncommitted changes as a diff.
--
--   atlui examples/code.lua ~/projects/atlantis-graphics
--   atlui --unsafe examples/code.lua ~/projects/atlantis-graphics
--
-- Drag over lines to select them; ctrl+c copies them.
local ui = require("ui")
local fs = require("fs")

local root = arg[1]
local listed, picked, text, err = {}, nil, nil, nil
local tab = 1
local numbers = true

local function read(dir) listed[dir] = fs.list(dir) or {} end
if root then read(root) end

local function items(dir)
  if not listed[dir] then return true end
  local out = {}
  for _, e in ipairs(listed[dir]) do
    if e.name:sub(1, 1) ~= "." then
      out[#out + 1] = {e.name, id = e.path, icon = e.dir and "▪" or "·",
        color = e.dir and "blue" or nil, children = e.dir and items(e.path) or nil}
    end
  end
  return out
end

local function open(path)
  local st = fs.stat(path)
  if not st or st.dir then return end
  picked = path
  text, err = fs.read(path)
end

-- The diff: git's, with --unsafe; a sample otherwise.
local sample = [[
diff --git a/internal/greet.go b/internal/greet.go
index 3b18e51..a2c4f9d 100644
--- a/internal/greet.go
+++ b/internal/greet.go
@@ -1,9 +1,12 @@
 package greet

-import "fmt"
+import (
+	"fmt"
+	"strings"
+)

 // Hello says hello to name.
 func Hello(name string) string {
-	return fmt.Sprintf("Hello, %s", name)
+	return fmt.Sprintf("Hello, %s!", strings.TrimSpace(name))
 }
]]
local function diff()
  if not (io and root) then return sample, "a sample (git diff needs --unsafe)" end
  local p = io.popen("git -C '" .. root:gsub("'", "'\\''") .. "' diff 2>&1")
  local out = p:read("*a")
  p:close()
  if out == "" then return "", "no uncommitted changes" end
  return out, "git diff"
end
local changes, changesNote = diff()

local function viewer()
  if tab == 2 then
    return ui.column{gap = 8, grow = 1,
      ui.row{align = "center", gap = 10,
        ui.label{changesNote, style = "dim"},
        ui.spacer{},
        ui.button{"Refresh", id = "refresh", on_click = function() changes, changesNote = diff() end},
      },
      ui.code{changes, id = "diff", language = "diff", grow = 1},
    }
  end
  if not picked then
    return ui.column{grow = 1, ui.label{root and "Pick a file." or "Name a folder: atlui examples/code.lua DIR", style = "dim"}}
  end
  return ui.column{gap = 8, grow = 1,
    ui.row{align = "center", gap = 10,
      ui.label{picked:sub(#root + 2), style = "bold", nowrap = true, min_width = 0, shrink = 1},
      ui.spacer{},
      ui.checkbox{"Line numbers", id = "numbers", checked = numbers, on_change = function(v) numbers = v end},
    },
    err and ui.label{err, color = "red"} or
      ui.code{text, id = "code", name = picked, numbers = numbers, grow = 1},
  }
end

ui.run{
  render = function()
    return ui.column{padding = 20, gap = 12,
      ui.row{align = "center", gap = 10,
        ui.label{"Code", size = 24, style = "bold", nowrap = true, shrink = 0},
        ui.label{root or "", style = "dim", nowrap = true, min_width = 0, shrink = 1},
      },
      ui.tabs{id = "tabs", items = {"Files", "Changes"}, selected = tab, on_select = function(i) tab = i end},
      ui.row{gap = 14, grow = 1,
        tab == 1 and ui.card{width = 260, padding = 6,
          ui.tree{id = "files", items = root and items(root) or {}, selected = picked,
            on_select = open,
            on_expand = function(id, isOpen) if isOpen and not listed[id] then read(id) end end},
        } or false,
        viewer(),
      },
    }
  end,
}
