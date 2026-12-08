-- The smallest app: state in a local, a render function, and handlers.
local ui = require("ui")

local n = 0

ui.run{render = function()
  return ui.column{padding = 32, gap = 16,
    ui.label{"Counter", size = 28, style = "bold"},
    ui.label{"Clicked " .. n .. (n == 1 and " time" or " times"), style = "dim", id = "count"},
    ui.row{gap = 10,
      ui.button{"Add one", id = "add", primary = true, on_click = function() n = n + 1 end},
      n > 0 and ui.button{"Reset", id = "reset", on_click = function() n = 0 end},
    },
  }
end}
