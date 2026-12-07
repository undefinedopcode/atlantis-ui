// atlui runs a UI written in Lua in this terminal pane, drawn with Kitty
// graphics.
//
//	atlui [--unsafe] [--log FILE] [--no-atlantis] app.lua   (flags may follow it)
//	atlui --png out.png app.lua      paint a 120×40 pane and quit
package main

import (
	"flag"
	"fmt"
	"image/png"
	"io"
	"os"

	"github.com/undefinedopcode/atlantis-graphics/internal/host"
	"github.com/undefinedopcode/atlantis-graphics/internal/luaui"
	"github.com/undefinedopcode/atlantis-graphics/internal/surface"
)

func main() {
	unsafe := flag.Bool("unsafe", false, "open io and all of os to the script")
	logPath := flag.String("log", "", "write the script's print output and errors to this file")
	theme := flag.String("theme", "terminal", "colours: terminal (the terminal's, where it says) or default")
	noAtl := flag.Bool("no-atlantis", false, "leave out the atlantis module")
	atlCmd := flag.String("atlantis-cmd", os.Getenv("ATLUI_ATLANTIS"), "the command the atlantis module runs ($ATLUI_ATLANTIS; default: the pane's server's, from $REX_BIN_DIR, else atlantis)")
	shot := flag.String("png", "", "paint one frame of a 120x40 pane (9x18 cells) to this PNG and quit")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: atlui [--unsafe] [--log FILE] [--png FILE] app.lua [args...]")
		flag.PrintDefaults()
	}
	args, err := parseArgs(flag.CommandLine, os.Args[1:])
	if err != nil || len(args) < 1 {
		flag.Usage()
		os.Exit(2)
	}
	script := args[0]
	var log io.Writer = io.Discard
	if *logPath != "" {
		f, err := os.OpenFile(*logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if err != nil {
			fail(err)
		}
		defer f.Close()
		log = f
	}
	app, err := luaui.Load(script, luaui.Options{Unsafe: *unsafe, Log: log, NoAtlantis: *noAtl, AtlantisCmd: *atlCmd,
		DefaultTheme: *theme == "default", Args: args[1:]})
	if err != nil {
		fail(err)
	}
	defer app.Close()
	if *shot != "" {
		img := app.Snapshot(surface.Geometry{Cols: 120, Rows: 40, CellW: 9, CellH: 18})
		f, err := os.Create(*shot)
		if err == nil {
			err = png.Encode(f, img)
			f.Close()
		}
		if err != nil {
			fail(err)
		}
		return
	}
	reportResume(os.Stdout, script, args[1:])
	if err := host.Run(app, host.Options{}); err != nil {
		fail(err)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "atlui:", err)
	os.Exit(1)
}
