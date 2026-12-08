// atlui runs a UI written in Lua in this terminal pane, drawn with Kitty
// graphics.
//
//	atlui [--unsafe] [--log FILE] [--no-atlantis] [--watch] app.lua   (flags may follow it)
//	atlui test [FILE|DIR...]         run *_test.lua files: apps driven without a terminal
//	atlui new NAME [--kind app|dashboard|tool]   start a script
//	atlui --png out.png app.lua      paint a 120×40 pane and quit
//	  (--png-size 80x24 for another; --png-wait 2s for after its timers)
//	atlui skill install              teach coding agents to build these
//	atlui --version
package main

import (
	"flag"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"runtime/debug"

	"github.com/undefinedopcode/atlantis-ui/internal/host"
	"github.com/undefinedopcode/atlantis-ui/internal/luaui"
	"github.com/undefinedopcode/atlantis-ui/internal/surface"
)

// version is set by the build (-ldflags "-X main.version=v0.1.0"); else
// it's the module's, when go install fetched one.
var version = ""

func versionString() string {
	if version != "" {
		return version
	}
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		return bi.Main.Version
	}
	return "dev"
}

func main() {
	if len(os.Args) > 1 && (os.Args[1] == "--version" || os.Args[1] == "-version") {
		fmt.Println("atlui", versionString())
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "skill" {
		if err := runSkill(os.Args[2:], os.Stdout); err != nil {
			fail(err)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "test" {
		if err := runTests(os.Args[2:], os.Stdout); err != nil {
			if err == errTestsFailed {
				os.Exit(1)
			}
			if err == flag.ErrHelp {
				os.Exit(2)
			}
			fail(err)
		}
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "new" {
		if err := newScript(os.Args[2:], os.Stdout); err != nil {
			fail(err)
		}
		return
	}
	unsafe := flag.Bool("unsafe", false, "open io and all of os to the script")
	logPath := flag.String("log", "", "write the script's print output and errors to this file")
	theme := flag.String("theme", "terminal", "colours: terminal (the terminal's, where it says) or default")
	noAtl := flag.Bool("no-atlantis", false, "leave out the atlantis module")
	atlCmd := flag.String("atlantis-cmd", os.Getenv("ATLUI_ATLANTIS"), "the command the atlantis module runs ($ATLUI_ATLANTIS; default: the pane's server's, from $REX_BIN_DIR, else atlantis)")
	shot := flag.String("png", "", "paint one frame of a pane (9x18 cells) to this PNG and quit")
	shotSize := flag.String("png-size", "120x40", "--png's pane, in cells: COLSxROWS")
	watch := flag.Bool("watch", false, "load the script again when it, or a .lua file beside it, is saved")
	shotWait := flag.Duration("png-wait", 0, "--png the UI as it is this long after it starts (2s, 500ms): its timers run on a simulated clock, background calls are waited for")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: atlui [--unsafe] [--log FILE] [--watch] [--png FILE] app.lua [args...]")
		fmt.Fprintln(os.Stderr, "       atlui test [FILE.lua|DIR ...]   drive apps from *_test.lua files, without a terminal")
		fmt.Fprintln(os.Stderr, "       atlui new NAME [--kind app|dashboard|tool]")
		fmt.Fprintln(os.Stderr, "       atlui skill install|uninstall|status   a skill for coding agents on building these")
		fmt.Fprintln(os.Stderr, "       atlui --version")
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
	opts := luaui.Options{Unsafe: *unsafe, Log: log, NoAtlantis: *noAtl, AtlantisCmd: *atlCmd,
		DefaultTheme: *theme == "default", Args: args[1:]}
	if *watch {
		if *shot != "" {
			fail(fmt.Errorf("--watch is for a pane, not --png"))
		}
		w := newWatcher(script, opts)
		defer w.Close()
		reportResume(os.Stdout, script, args[1:])
		if err := host.Run(w, host.Options{}); err != nil {
			fail(err)
		}
		return
	}
	app, err := luaui.Load(script, opts)
	if err != nil {
		fail(err)
	}
	defer app.Close()
	if *shot != "" {
		var cols, rows int
		if _, err := fmt.Sscanf(*shotSize, "%dx%d", &cols, &rows); err != nil || cols < 1 || rows < 1 {
			fail(fmt.Errorf("--png-size %q: want COLSxROWS, like 80x24", *shotSize))
		}
		g := surface.Geometry{Cols: cols, Rows: rows, CellW: 9, CellH: 18}
		var img image.Image
		if *shotWait > 0 {
			img = app.SnapshotAfter(g, *shotWait)
		} else {
			img = app.Snapshot(g)
		}
		f, err := os.Create(*shot)
		if err == nil {
			err = png.Encode(f, img)
			f.Close()
		}
		if err != nil {
			fail(err)
		}
		if e := app.Err(); e != "" { // painted, and said: a checker sees it
			fail(fmt.Errorf("the script failed: %s", e))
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
