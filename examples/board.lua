-- Drag and drop: a board whose cards move between columns (drag and
-- on_drop), a list put in order by dragging (on_reorder), and files
-- dropped on the pane from outside (on_files). Esc puts a drag back.
local ui = require("ui")

local columns = {
  {name = "To do", cards = {"Write the release notes", "Fix the flaky test", "Answer the survey"}},
  {name = "Doing", cards = {"Review the menus PR"}},
  {name = "Done", cards = {"Ship the terminal view"}},
}
local priorities = {"Speed", "Docs", "macOS", "Tests"}
local status = "Drag a card to another column, or drop files on the pane."

local function card(c, i, text)
  return ui.box{id = "card-" .. c .. "-" .. i, padding = {10, 12}, radius = 8, bg = "panel",
    border = "line", drag = {c = c, i = i}, drag_kind = "card",
    tooltip = "Drag it to another column",
    ui.label{text, id = "text-" .. c .. "-" .. i},
  }
end

local function column(c, col)
  local cards = {}
  for i, text in ipairs(col.cards) do cards[i] = card(c, i, text) end
  if #cards == 0 then
    cards[1] = ui.label{"Drop cards here", style = "dim", padding = {10, 12}}
  end
  return ui.card{col.name .. " · " .. #col.cards, id = "col-" .. c, grow = 1, basis = 0,
    ui.column{id = "cards-" .. c, gap = 8, grow = 1, accepts = "card", children = cards,
      on_drop = function(from, at)
        local text = table.remove(columns[from.c].cards, from.i)
        if from.c == c and from.i < at then at = at - 1 end -- it left a gap
        if #col.cards == 0 then at = 1 end                  -- past the placeholder
        table.insert(col.cards, math.min(at, #col.cards + 1), text)
        status = "Moved “" .. text .. "” to " .. col.name .. "."
      end},
  }
end

ui.run{
  on_files = function(paths)
    for _, p in ipairs(paths) do
      table.insert(columns[1].cards, "Look at " .. p:match("[^/]+$"))
    end
    status = #paths .. " file" .. (#paths == 1 and "" or "s") .. " dropped: added to To do."
  end,
  render = function()
    local cols = {}
    for c, col in ipairs(columns) do cols[c] = column(c, col) end
    local prio = {}
    for i, p in ipairs(priorities) do
      prio[i] = ui.row{id = "prio-" .. i, gap = 10, padding = {8, 10}, radius = 6, bg = "panel",
        ui.label{"⠿", style = "dim"}, ui.label{i .. ". " .. p, id = "prio-text-" .. i}}
    end
    return ui.column{padding = 20, gap = 14,
      ui.label{"Board", size = 26, style = "bold"},
      ui.row{gap = 14, grow = 1, stack = 640,
        ui.row{gap = 14, grow = 3, children = cols},
        ui.card{"Priorities", width = 220,
          ui.column{id = "prios", gap = 6, children = prio,
            on_reorder = function(from, to)
              table.insert(priorities, to, table.remove(priorities, from))
              status = "“" .. priorities[to] .. "” is now number " .. to .. "."
            end},
        },
      },
      ui.label{status, id = "status", style = "dim"},
    }
  end,
}
