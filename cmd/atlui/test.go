package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/undefinedopcode/atlantis-ui/internal/luaui"
)

// runTests is atlui test [flags] [FILE|DIR...]: each *_test.lua (in the
// current folder, with none named) drives its apps without a terminal.
func runTests(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("atlui test", flag.ContinueOnError)
	unsafe := fs.Bool("unsafe", false, "open io and all of os to the apps")
	noAtl := fs.Bool("no-atlantis", false, "leave out the atlantis module")
	atlCmd := fs.String("atlantis-cmd", os.Getenv("ATLUI_ATLANTIS"), "the command the atlantis module runs")
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "usage: atlui test [--unsafe] [--no-atlantis] [FILE.lua|DIR ...]   (default: ./*_test.lua)")
		fs.PrintDefaults()
	}
	rest, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(rest) == 0 {
		rest = []string{"."}
	}
	var files []string
	for _, a := range rest {
		fi, err := os.Stat(a)
		if err != nil {
			return err
		}
		if !fi.IsDir() {
			files = append(files, a)
			continue
		}
		found, _ := filepath.Glob(filepath.Join(a, "*_test.lua"))
		sort.Strings(found)
		if len(found) == 0 {
			return fmt.Errorf("no *_test.lua in %s", a)
		}
		files = append(files, found...)
	}
	var total luaui.TestResult
	broken := 0
	for _, f := range files {
		r, err := luaui.RunTests(f, out, luaui.Options{Unsafe: *unsafe, NoAtlantis: *noAtl, AtlantisCmd: *atlCmd})
		total.Passed += r.Passed
		total.Failed += r.Failed
		if err != nil {
			broken++
			fmt.Fprintf(out, "FAIL %s: %s\n", f, strings.ReplaceAll(err.Error(), "\n", "\n     "))
		}
	}
	fmt.Fprintf(out, "%d passed, %d failed", total.Passed, total.Failed)
	if broken > 0 {
		fmt.Fprintf(out, ", %d files didn't run", broken)
	}
	fmt.Fprintln(out)
	if total.Failed > 0 || broken > 0 {
		return errTestsFailed
	}
	return nil
}

var errTestsFailed = errors.New("tests failed")
