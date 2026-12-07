-- An input, a scrolling list that follows new items, and per-item buttons.
local ui = require("ui")

local items = {
  {text = "Try the scroll wheel over this list", done = false},
  {text = "Tab between widgets; Enter or space presses buttons", done = true},
  {text = "PageUp / PageDown / Home / End scroll the list", done = false},
}
for i = 1, 12 do
  table.insert(items, {text = "Something to do, number " .. i, done = i % 3 == 0})
end
local draft = ""

local function add()
  if draft:match("%S") then
    table.insert(items, {text = draft, done = false})
    draft = ""
  end
end

local function row(i, item)
  return ui.row{id = "row" .. i, gap = 10, align = "center", padding = {6, 10}, radius = 8,
    bg = i % 2 == 0 and "panel" or nil,
    ui.button{item.done and "×" or " ", id = "done" .. i, primary = item.done, width = 34,
      on_click = function() item.done = not item.done end},
    ui.label{item.text, grow = 1, style = item.done and "dim" or nil},
    ui.button{"Remove", id = "rm" .. i, on_click = function() table.remove(items, i) end},
  }
end

ui.run{render = function()
  local rows, left = {}, 0
  for i, item in ipairs(items) do
    rows[i] = row(i, item)
    if not item.done then left = left + 1 end
  end
  return ui.column{padding = 24, gap = 14,
    ui.row{align = "center",
      ui.label{"To do", size = 26, style = "bold"},
      ui.spacer{},
      ui.label{left .. " left of " .. #items, style = "dim"},
    },
    ui.row{gap = 10,
      ui.input{id = "draft", value = draft, placeholder = "Add something, then Enter",
        on_change = function(s) draft = s end, on_submit = add},
      ui.button{"Add", primary = true, on_click = add},
    },
    ui.card{"Items", grow = 1,
      ui.scroll{id = "list", follow = true, gap = 4, children = rows},
    },
  }
end}
