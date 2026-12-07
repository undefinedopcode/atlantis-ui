module github.com/undefinedopcode/atlantis-graphics

go 1.26.6

require (
	golang.org/x/sys v0.50.0
	golang.org/x/term v0.48.0
)

require (
	github.com/yuin/gopher-lua v1.1.2
	golang.org/x/image v0.48.0
	golang.org/x/text v0.44.0 // indirect
)

replace github.com/yuin/gopher-lua => ../atlantis/third_party/gopher-lua
