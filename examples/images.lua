-- Images: natural size, a fixed width keeping their shape, and the three
-- fits in square boxes.
local ui = require("ui")
local src = "assets/mandelbrot.png" -- beside this script
local fits = {"contain", "cover", "fill"}

ui.run(function()
  local boxes = {}
  for i, f in ipairs(fits) do
    boxes[i] = ui.column{gap = 6, align = "center",
      ui.image{src = src, fit = f, width = 150, height = 150, bg = "bg", radius = 6},
      ui.label{f, style = "dim"},
    }
  end
  return ui.column{padding = 20, gap = 14,
    ui.label{"Images", size = 24, style = "bold"},
    ui.row{gap = 20, align = "start",
      ui.card{"Width 320", ui.image{src = src, width = 320}},
      ui.card{"Fits", ui.row{gap = 12, children = boxes}},
    },
    ui.row{gap = 12, align = "center",
      ui.image{src = src, height = 40},
      ui.label{"Height 40, beside text; a missing file shows as a box:"},
      ui.image{src = "assets/nope.png", width = 160, height = 40},
    },
  }
end)
