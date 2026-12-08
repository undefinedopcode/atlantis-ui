-- atlui test examples/menus_test.lua
local test = require("test")

test("a menubar's item runs, and the menu closes", function()
  local app = test.open("menus.lua")
  app:click("file")
  test.ok(app:has("New note"), "the File menu shows")
  app:click{text = "New note"}
  test.ok(app:has("Note 4"))
  test.ok(not app:has("Export"), "closed after choosing")
end)

test("submenus open on hover; checks show what's on", function()
  local app = test.open("menus.lua")
  app:click("view")
  app:hover{text = "Sort by"}
  app:click{text = "Name"}
  test.eq(app:text("status"), "Sorted by name.")
  test.eq(app:text("text1"), "Buy milk")
  test.eq(app:text("text2"), "Call the bank")
end)

test("menus work from the keyboard", function()
  local app = test.open("menus.lua")
  app:click("file")
  app:key("down", "down", "right")   -- New note, Export, into its submenu
  app:key("enter")                   -- As text
  test.eq(app:text("status"), "Exported as text.")
  app:click("edit")
  app:key("esc")
  test.ok(not app:has("Clear all"), "Esc closes it")
  test.eq(app:focused(), "edit")
end)

test("a menubar passes the open menu along", function()
  local app = test.open("menus.lua")
  app:click("file")
  app:hover("view")
  test.ok(app:has("Wrap lines") and not app:has("Export"), "View's menu replaced File's")
end)

test("context menus", function()
  local app = test.open("menus.lua")
  app:click("text2", "right")
  test.ok(app:has("Duplicate"))
  app:click{text = "Delete"}
  test.eq(app:text("status"), "Removed “Call the bank”.")
  test.eq(app:text("text2"), "Water the plants")
end)

test("shortcuts of the menubar's items", function()
  local app = test.open("menus.lua")
  app:key("ctrl+n")
  test.ok(app:has("Note 4"), "a command named by an item")
  app:key("ctrl+d")
  test.eq(app:text("status"), "Removed “Note 4”.", "an item's own key")
  test.ok(not app:shows("text4"))
end)

test("tooltips show after a rest", function()
  local app = test.open("menus.lua")
  app:hover("add")
  test.ok(not app:has("Add a note (ctrl+n)"), "not at once")
  app:wait(1000)
  test.ok(app:has("Add a note (ctrl+n)"))
  app:hover("text1")
  test.ok(not app:has("Add a note (ctrl+n)"), "gone when the pointer leaves")
end)

test("disabled items can't be chosen", function()
  local app = test.open("menus.lua")
  app:click("file")
  app:hover{text = "Export"}
  app:click{text = "As PDF"}
  test.ok(app:has("As PDF"), "still open: the click did nothing")
end)
