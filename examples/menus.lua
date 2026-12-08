-- Menus and tooltips: a menubar with shortcuts, checks and a submenu,
-- context menus (right-click a note, or shift+F10 on it), a menu
-- button, and tooltips (rest the pointer on a button).
local ui = require("ui")

local notes = {"Buy milk", "Call the bank", "Water the plants"}
local status = "Right-click a note, or use the menus."
local wrap, compact = true, false
local sort = "added"
local picked = 1

local function add()
  table.insert(notes, "Note " .. (#notes + 1))
  picked = #notes
  status = "Added a note."
end

local function remove(i)
  status = "Removed “" .. notes[i] .. "”."
  table.remove(notes, i)
  picked = math.min(picked, #notes)
end

local function sorted(by)
  return function()
    sort = by
    if by == "name" then table.sort(notes) end
    status = "Sorted by " .. by .. "."
  end
end

local function note(i, text)
  return ui.row{id = "note" .. i, gap = 10, align = "center", padding = {8, 12}, radius = 8,
    bg = i == picked and "panel" or nil,
    context_menu = {
      {"Open", on_click = function() picked = i; status = "Opened “" .. text .. "”." end},
      {"Duplicate", on_click = function() table.insert(notes, i + 1, text); status = "Duplicated." end},
      {"Move to", items = {
        {"Top", disabled = i == 1, on_click = function() table.insert(notes, 1, table.remove(notes, i)) end},
        {"Bottom", disabled = i == #notes, on_click = function() table.insert(notes, table.remove(notes, i)) end},
      }},
      "-",
      {"Delete", key = "delete", on_click = function() remove(i) end},
    },
    ui.label{text, grow = 1, id = "text" .. i},
    ui.button{"✕", id = "rm" .. i, tooltip = "Delete “" .. text .. "”", on_click = function() remove(i) end},
  }
end

ui.run{
  commands = {
    {"New note", key = "ctrl+n", run = add},
  },
  render = function()
    local rows = {}
    for i, t in ipairs(notes) do rows[i] = note(i, t) end
    return ui.column{
      ui.menubar{
        ui.menu{"File", id = "file", items = {
          {command = "New note"},
          {"Export", items = {
            {"As text", on_click = function() status = "Exported as text." end},
            {"As Markdown", on_click = function() status = "Exported as Markdown." end},
            {"As PDF", disabled = true},
          }},
          "-",
          {"Quit", key = "ctrl+q", on_click = ui.quit},
        }},
        ui.menu{"Edit", id = "edit", items = {
          {"Delete note", key = "ctrl+d", disabled = #notes == 0, on_click = function() remove(picked) end},
          {"Clear all", disabled = #notes == 0, on_click = function() notes = {}; status = "Cleared." end},
        }},
        ui.menu{"View", id = "view", items = {
          {"Wrap lines", checked = wrap, on_click = function() wrap = not wrap end},
          {"Compact", checked = compact, on_click = function() compact = not compact end},
          "-",
          {"Sort by", items = {
            {"Date added", checked = sort == "added", on_click = sorted("added")},
            {"Name", checked = sort == "name", on_click = sorted("name")},
          }},
        }},
      },
      ui.column{padding = 24, gap = compact and 2 or 8, grow = 1,
        ui.row{gap = 10, align = "center",
          ui.label{"Notes", size = 26, style = "bold"},
          ui.spacer{},
          ui.menu{"Actions", id = "actions", items = {
            {"Add a note", on_click = add},
            {"Sort by name", on_click = sorted("name")},
          }},
          ui.button{"+", primary = true, id = "add", tooltip = "Add a note (ctrl+n)", on_click = add},
        },
        ui.scroll{grow = 1, gap = compact and 0 or 4, children = rows},
        ui.label{status, id = "status", style = "dim",
          tooltip = "What the last thing you did did"},
      },
    }
  end,
}
