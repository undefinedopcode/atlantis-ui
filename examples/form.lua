-- A form: text fields, a textarea, a number field, sliders, a date,
-- radio buttons, a select and a checkbox, with validation.
--
--   atlui examples/form.lua
--
-- Tab moves between fields; Up and Down step the number; arrows move a
-- slider, a date (by days, and weeks) and the radio buttons. Submit
-- checks the form, and after that it's checked as you type. What's
-- typed is kept as a draft until it's sent.
local ui = require("ui")

local regions = {"eu-west-1", "eu-central-1", "us-east-1", "ap-southeast-2"}
-- The form so far, kept between runs as a draft (global, so tests can
-- read it).
form = require("store").keep("draft", {
  name = "", notes = "", replicas = 3, cpu = 1, memory = 2,
  date = os.date("%Y-%m-%d", os.time() + 86400), env = 1, region = nil, notify = true,
})
local tried = false -- errors show once Submit has been pressed
local sent = {}

local function errors()
  local e = {}
  if form.name == "" then
    e.name = "A name is needed."
  elseif not form.name:match("^[a-z][a-z0-9-]*$") then
    e.name = "Lower case letters, digits and dashes, starting with a letter."
  elseif #form.name > 30 then
    e.name = "At most 30 characters."
  end
  if form.env == 2 and form.replicas < 2 then e.replicas = "Production wants at least 2." end
  if form.date < os.date("%Y-%m-%d") then e.date = "That's in the past." end
  if not form.region then e.region = "Pick a region." end
  if form.env == 2 and #form.notes < 10 then e.notes = "Say what changes, for production (10 characters or more)." end
  return e
end

local function submit()
  tried = true
  local e = errors()
  if next(e) then
    local n = 0
    for _ in pairs(e) do n = n + 1 end
    ui.toast(n .. (n == 1 and " field needs" or " fields need") .. " a look.", {kind = "error"})
    return
  end
  table.insert(sent, 1, {name = form.name, env = form.env == 1 and "staging" or "production",
    region = regions[form.region], replicas = form.replicas, date = form.date})
  ui.toast(form.name .. " is scheduled for " .. form.date .. ".", {title = "Requested", kind = "success"})
  form.name, form.notes, tried = "", "", false
end

ui.run{
  render = function()
    local e = tried and errors() or {}
    local list = {}
    for i, s in ipairs(sent) do
      list[#list + 1] = ui.column{gap = 4,
        ui.row{gap = 8, align = "center",
          ui.label{s.name, style = "bold"},
          ui.badge{s.env, kind = s.env == "production" and "warning" or "info"}},
        ui.label{string.format("%d × %s, %s", s.replicas, s.region, s.date), style = "dim"}}
    end
    return ui.scroll{
      ui.row{padding = 20, gap = 20, align = "start", stack = 900, -- one above the other, when narrow
        ui.card{"New deployment", width = "100%", max_width = 560, gap = 16,
          ui.field{"Name", error = e.name, hint = "Lower case, like checkout-api.",
            ui.input{id = "name", value = form.name, placeholder = "service name",
              on_change = function(s) form.name = s end, on_submit = submit}},
          ui.field{"Environment",
            ui.radio{id = "env", items = {"Staging", "Production"}, selected = form.env, direction = "row",
              on_select = function(i) form.env = i end}},
          ui.row{gap = 16,
            ui.field{"Region", error = e.region, grow = 1,
              ui.select{id = "region", items = regions, selected = form.region, placeholder = "Choose…",
                on_select = function(i) form.region = i end}},
            ui.field{"Replicas", error = e.replicas, width = 170,
              ui.number{id = "replicas", value = form.replicas, min = 1, max = 20,
                on_change = function(v) form.replicas = v end}},
          },
          ui.field{"CPU per replica",
            ui.slider{id = "cpu", value = form.cpu, min = 0.25, max = 8, step = 0.25, unit = " cores",
              on_change = function(v) form.cpu = v end}},
          ui.field{"Memory per replica",
            ui.slider{id = "memory", value = form.memory, min = 0.5, max = 32, step = 0.5, unit = " GB",
              on_change = function(v) form.memory = v end}},
          ui.field{"Start on", error = e.date,
            ui.date{id = "date", value = form.date, on_change = function(s) form.date = s end}},
          ui.field{"Notes", error = e.notes, hint = "Enter starts a line.",
            ui.textarea{id = "notes", value = form.notes, lines = 4, placeholder = "What changes, and why",
              on_change = function(s) form.notes = s end}},
          ui.checkbox{"Tell the team when it's done", id = "notify", checked = form.notify,
            on_change = function(v) form.notify = v end},
          ui.row{gap = 10, justify = "end", align = "center",
            ui.label{string.format("%g cores, %g GB in all", form.cpu * form.replicas, form.memory * form.replicas),
              style = "dim", grow = 1},
            ui.button{"Submit", id = "submit", primary = true, on_click = submit}},
        },
        ui.card{"Requested", width = 300, gap = 12,
          #list == 0 and ui.label{"Nothing yet.", style = "dim"} or ui.column{gap = 12, unpack(list)}},
      },
    }
  end,
}
