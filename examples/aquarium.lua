-- An aquarium on a canvas: pixel-art sprites, paths, alpha and a
-- pointer. Fish swim and turn, weed sways, bubbles rise; click to drop
-- food, and the nearest fish goes for it.
--
--   atlui examples/aquarium.lua
local ui = require("ui")

-- Two frames each: the tail flicks.
local fishArt = {
  {
    "....####....",
    "..########.#",
    ".#o########.",
    "############",
    ".##########.",
    "..########.#",
    "....####....",
  },
  {
    "....####....",
    "..########..",
    ".#o#########",
    "###########.",
    ".###########",
    "..########..",
    "....####....",
  },
}
local function fishSprite(body)
  return ui.sprite{frames = fishArt, palette = {["#"] = body, o = "#101418"}}
end
local kinds = {fishSprite("#f2a541"), fishSprite("#5bc0be"), fishSprite("#e86a92"), fishSprite("#9ad17b")}

local fish, bubbles, food = {}, {}, {}
local W, H = 800, 500 -- the tank's last size
for i = 1, 7 do
  fish[i] = {x = math.random() * W, y = 60 + math.random() * (H - 160), vx = (math.random() < 0.5 and -1 or 1) * (30 + math.random() * 40),
    vy = 0, kind = kinds[(i - 1) % #kinds + 1], scale = 3 + math.random() * 2, phase = math.random() * 6}
end

local function step(dt)
  for _, f in ipairs(fish) do
    -- The nearest food, if any, pulls it.
    local best, bd
    for _, p in ipairs(food) do
      local d = (p.x - f.x) ^ 2 + (p.y - f.y) ^ 2
      if not bd or d < bd then best, bd = p, d end
    end
    if best then
      local dx, dy = best.x - f.x, best.y - f.y
      local d = math.sqrt(dx * dx + dy * dy) + 0.01
      f.vx = f.vx + dx / d * 160 * dt
      f.vy = f.vy + dy / d * 160 * dt
      if d < 14 then best.eaten = true end
    else
      f.vy = f.vy * (1 - dt) + math.sin(f.phase) * 6 * dt
    end
    local speed = math.sqrt(f.vx * f.vx + f.vy * f.vy)
    local top = best and 150 or 70
    if speed > top then f.vx, f.vy = f.vx / speed * top, f.vy / speed * top end
    f.x, f.y, f.phase = f.x + f.vx * dt, f.y + f.vy * dt, f.phase + dt
    if f.x < 30 and f.vx < 0 or f.x > W - 30 and f.vx > 0 then f.vx = -f.vx end
    if f.y < 50 and f.vy < 0 or f.y > H - 90 and f.vy > 0 then f.vy = -f.vy end
  end
  local left = {}
  for _, p in ipairs(food) do
    p.y = math.min(p.y + 40 * dt, H - 50)
    if not p.eaten then left[#left + 1] = p end
  end
  food = left
  if math.random() < dt * 3 then
    bubbles[#bubbles + 1] = {x = 80 + math.random() * (W - 160), y = H - 40, r = 2 + math.random() * 4}
  end
  local up = {}
  for _, b in ipairs(bubbles) do
    b.y = b.y - (40 + b.r * 10) * dt
    b.x = b.x + math.sin(b.y / 20) * 0.4
    if b.y > 30 then up[#up + 1] = b end
  end
  bubbles = up
end

local function drawTank(c)
  W, H = c.width, c.height
  step(math.min(c.dt, 0.1))
  local t = c.time
  c:clear("#0b2233")
  -- Light from above.
  for i = 0, 3 do
    local x = (i + 0.5) * W / 4 + math.sin(t * 0.3 + i) * 30
    c:path({x - 30, 0, x + 30, 0, x + 120, H, x - 60, H}, {fill = "#9fd8ff", alpha = 0.05})
  end
  -- The surface.
  local wave = {}
  for x = 0, W, 16 do
    wave[#wave + 1] = x
    wave[#wave + 1] = 22 + math.sin(x / 40 + t * 2) * 3
  end
  c:path(wave, {stroke = "#6fb7d8", width = 2})
  -- Sand, and weed swaying from it.
  c:rect(0, H - 40, W, 40, {fill = "#c2a36b"})
  for i = 1, 9 do
    local x0 = i * W / 10
    local pts = {}
    for k = 0, 8 do
      pts[#pts + 1] = x0 + math.sin(t * 1.3 + k * 0.6 + i) * k * 2.2
      pts[#pts + 1] = H - 40 - k * (14 + (i % 3) * 4)
    end
    c:path(pts, {stroke = i % 2 == 0 and "#2f9e6e" or "#3fb37f", width = 5})
  end
  for _, p in ipairs(food) do c:circle(p.x, p.y, 3, {fill = "#d9b26f"}) end
  for _, b in ipairs(bubbles) do c:circle(b.x, b.y, b.r, {stroke = "#cfefff", width = 1.5, alpha = 0.7}) end
  for _, f in ipairs(fish) do
    c:sprite(f.kind, f.x, f.y, {center = true, scale = f.scale, flip = f.vx > 0,
      frame = math.floor(f.phase * 4) % 2 + 1, angle = math.max(-0.4, math.min(0.4, (f.vx < 0 and -1 or 1) * f.vy / 120))})
  end
  c:text(16, H - 30, #fish .. " fish · click to feed them", {color = "#3d2f17", bold = true})
end

ui.run{
  commands = {{"More fish", key = "f", run = function()
    fish[#fish + 1] = {x = W / 2, y = H / 2, vx = 50, vy = 0, kind = kinds[math.random(#kinds)], scale = 3 + math.random() * 2, phase = 0}
  end}},
  render = function()
    return ui.column{padding = 12, gap = 8,
      ui.row{align = "center", gap = 8,
        ui.label{"Aquarium", size = 20, style = "bold"},
        ui.label{"f adds a fish", style = "dim"},
      },
      ui.canvas{id = "tank", grow = 1, animate = true, draw = drawTank,
        on_press = function(x, y) food[#food + 1] = {x = x, y = y} end},
    }
  end,
}
