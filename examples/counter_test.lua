-- atlui test examples/counter_test.lua: drives counter.lua without a
-- terminal and checks what it shows.
local test = require("test")

test("counts clicks", function()
  local app = test.open("counter.lua")
  test.eq(app:text("count"), "Clicked 0 times")
  test.ok(not app:shows("reset"), "no Reset before a click")
  app:click("add")
  app:click{text = "Add one"}
  test.eq(app:text("count"), "Clicked 2 times")
end)

test("resets", function()
  local app = test.open("counter.lua")
  app:click("add")
  app:click("reset")
  test.eq(app:text("count"), "Clicked 0 times")
  test.ok(app:has("Counter"), "the title shows")
end)
