-- A markdown reader: a file rendered (headings, lists, tables, code
-- coloured by language, links), following links to other markdown files
-- beside it, with Back.
--
--   atlui examples/markdown.lua ~/projects/atlantis-graphics
--   atlui examples/markdown.lua README.md
--
-- Given a folder, it opens its README.md; given nothing, a sample.
local ui = require("ui")
local fs = require("fs")

local sample = [[
# A markdown reader

This is **rich text**: *italic*, **bold**, `inline code`, ~~struck~~,
and [a link](https://example.com), all wrapped as one paragraph however
wide the pane is.

## Lists

- Plain items, with `code` in them
- Nested ones:
  1. first
  2. second
- [x] A task done
- [ ] One still to do

## A table

| Widget   | Kind     | Rows      |
|----------|:--------:|----------:|
| table    | data     | thousands |
| tree     | data     | hundreds  |
| markdown | document | –         |

## Code

```go
// Hello says hello.
func Hello(name string) string {
	return "Hello, " + name
}
```

> Block quotes are dimmed, with a bar beside them. They can hold
> **marks** too.

---

That's all of it.
]]

local root = arg[1]
local path, text, err = nil, sample, nil
local history = {}
local note = nil

local function dirname(p) return p:match("^(.*)/[^/]*$") or "." end

local function load(p)
  local st = fs.stat(p)
  if st and st.dir then p = p .. "/README.md" end
  local t, e = fs.read(p)
  if not t then return false, e end
  path, text, err = p, t, nil
  return true
end

if root then
  local ok, e = load(root)
  if not ok then err = e end
end

local function follow(target)
  note = nil
  if target:match("^%a+://") or target:match("^mailto:") then
    note = "Link: " .. target
    return
  end
  if not path then return end
  local file = target:gsub("#.*$", "")
  if file == "" then return end
  local p = file:sub(1, 1) == "/" and file or dirname(path) .. "/" .. file
  local prev = path
  local ok, e = load(p)
  if ok then history[#history + 1] = prev else note = e end
end

ui.run{
  render = function()
    return ui.column{padding = 20, gap = 12,
      ui.row{align = "center", gap = 10,
        #history > 0 and ui.button{"← Back", id = "back", on_click = function()
          load(table.remove(history)); note = nil
        end} or false,
        ui.label{path and path:match("[^/]*$") or "Markdown", size = 22, style = "bold", nowrap = true, shrink = 0},
        ui.label{path and dirname(path) or "a sample: name a file or folder to read it", style = "dim",
          nowrap = true, min_width = 0, shrink = 1},
      },
      err and ui.label{err, color = "red"} or false,
      note and ui.label{note, style = "dim"} or false,
      ui.card{grow = 1, padding = 0,
        ui.scroll{id = "page",
          ui.column{padding = {20, 28}, max_width = 860,
            ui.markdown{text, id = "doc", on_link = follow}},
        },
      },
    }
  end,
}
