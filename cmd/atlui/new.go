package main

import (
	"embed"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

//go:embed templates/*.lua
var templates embed.FS

func kinds() []string {
	entries, _ := templates.ReadDir("templates")
	var out []string
	for _, e := range entries {
		out = append(out, strings.TrimSuffix(e.Name(), ".lua"))
	}
	sort.Strings(out)
	return out
}

// newScript is `atlui new NAME [--kind K]`: a starting script, NAME.lua
// (or NAME, if it ends in .lua), from a template, never written over.
func newScript(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("new", flag.ContinueOnError)
	fs.SetOutput(out)
	kind := fs.String("kind", "app", "what to start from: "+strings.Join(kinds(), ", "))
	fs.Usage = func() {
		fmt.Fprintln(out, "usage: atlui new NAME [--kind "+strings.Join(kinds(), "|")+"]")
		fmt.Fprintln(out, "  app        a list and the one picked, with commands and kept preferences")
		fmt.Fprintln(out, "  dashboard  tiles and a chart, refreshed on a timer")
		fmt.Fprintln(out, "  tool       a command's output as a table, sorted and filtered")
	}
	rest, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(rest) != 1 {
		fs.Usage()
		return errors.New("want one name")
	}
	src, err := templates.ReadFile("templates/" + *kind + ".lua")
	if err != nil {
		return fmt.Errorf("no kind %q: %s", *kind, strings.Join(kinds(), ", "))
	}
	file := rest[0]
	if !strings.HasSuffix(file, ".lua") {
		file += ".lua"
	}
	name := strings.TrimSuffix(filepath.Base(file), ".lua")
	title := strings.ReplaceAll(strings.ReplaceAll(name, "-", " "), "_", " ")
	if title != "" {
		title = strings.ToUpper(title[:1]) + title[1:]
	}
	text := strings.NewReplacer("{{NAME}}", luaText(title), "{{FILE}}", file).Replace(string(src))
	f, err := os.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if errors.Is(err, os.ErrExist) {
		return fmt.Errorf("%s is there already: not written over", file)
	}
	if err != nil {
		return err
	}
	if _, err := f.WriteString(text); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	fmt.Fprintf(out, "wrote %s (%s). Run it: atlui %s\n", file, *kind, file)
	return nil
}

// luaText makes s safe inside a Lua string in quotes.
func luaText(s string) string {
	return strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", " ").Replace(s)
}
