-- atlui test examples/claudework_test.lua: claudework.lua reading a made-up
-- ~/.claude (testdata/claude): one running session (pid 1 is always
-- there) and one whose process is gone.
local test = require("test")

local function open()
  local app = test.open("claudework.lua", {args = {"testdata/claude"}, size = "160x50"})
  app:wait(1500)
  return app
end

test("shows the running session, not the gone one", function()
  local app = open()
  test.ok(app:has("Speed up the parser"), "the session's title")
  test.ok(app:has("1 session"), "one session")
  test.ok(not app:has("gone"), "not the session whose process ended")
end)

test("says what it did, in order", function()
  local app = open()
  local lines = app:text("activity")
  test.contains(lines, "Read parse.go")
  test.contains(lines, "Edit parse.go")
  test.contains(lines, "Run the tests")
  test.contains(lines, "The parser is twice as fast now.")
  test.ok(lines:find("Read parse.go", 1, true) < lines:find("Run the tests", 1, true), "in order")
end)

test("the card: what it's doing, its branch and PR", function()
  local app = open()
  test.ok(app:has("Run the tests"), "what it did last")
  test.ok(app:has("speedup"), "the branch")
  test.ok(app:has("me/demo#7"), "the PR")
  test.ok(app:has("Make the parser faster"), "the prompt")
end)

test("without Claude's folder, says how to start it", function()
  local app = test.open("claudework.lua")
  app:wait(500)
  test.ok(app:has("atlui claudework.lua ~/.claude"), "the hint")
end)
