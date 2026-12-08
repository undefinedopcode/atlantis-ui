package luaui

// Drag and drop: drag = value (drag_kind, drag_label), on_drop and
// accepts, on_reorder; and files dropped on the pane (on_files).
//
// A terminal gives a dropped file as its path, typed as if pasted (Rex
// uploads it first when the pane is on another machine). A paste that is
// only paths to files that exist, with no input focused, is a drop: the
// node under the pointer with on_files has it, or else ui.run's. The
// files may then be read (fs, log), as if named on the command line.

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"

	lua "github.com/undefinedopcode/gopher-lua"

	"github.com/undefinedopcode/atlantis-ui/internal/ui"
)

// dndNode reads a node's drag and drop fields.
func (a *App) dndNode(n *ui.Node, t *lua.LTable) {
	if v := t.RawGetString("drag"); v != lua.LNil && v != lua.LFalse {
		n.Drag = &ui.DragSpec{Data: v, Kind: lua.LVAsString(t.RawGetString("drag_kind")),
			Label: lua.LVAsString(t.RawGetString("drag_label"))}
	}
	switch v := t.RawGetString("accepts").(type) {
	case lua.LString:
		n.Accepts = []string{string(v)}
	case *lua.LTable:
		for i := 1; i <= v.MaxN(); i++ {
			n.Accepts = append(n.Accepts, lua.LVAsString(v.RawGetInt(i)))
		}
	}
	if f, ok := t.RawGetString("on_drop").(*lua.LFunction); ok {
		n.OnDrop = func(data any, kind string, index int) {
			v, _ := data.(lua.LValue)
			if v == nil {
				v = lua.LNil
			}
			a.call(f, 0, v, lua.LNumber(index+1), lua.LString(kind))
			a.rerender()
		}
	}
	if f, ok := t.RawGetString("on_reorder").(*lua.LFunction); ok {
		n.OnReorder = func(from, to int) {
			a.call(f, 0, lua.LNumber(from+1), lua.LNumber(to+1))
			a.rerender()
		}
	}
	if f, ok := t.RawGetString("on_files").(*lua.LFunction); ok {
		n.OnFiles = func(paths []string) {
			a.call(f, 0, a.pathList(paths))
			a.rerender()
		}
	}
}

func (a *App) pathList(paths []string) *lua.LTable {
	lt := a.L.NewTable()
	for _, p := range paths {
		lt.Append(lua.LString(p))
	}
	return lt
}

// dropFiles takes a paste that is a drop of files: true if something
// had it.
func (a *App) dropFiles(text string) bool {
	if a.tree.Typing() {
		return false
	}
	paths := droppedPaths(text)
	if len(paths) == 0 {
		return false
	}
	f := a.tree.FilesAt()
	if f == nil && a.onFiles == nil {
		return false
	}
	a.dropped = append(a.dropped, paths...)
	if f != nil {
		f(paths)
		return true
	}
	a.call(a.onFiles, 0, a.pathList(paths))
	a.rerender()
	return true
}

// droppedPaths are the files a paste names, if it names only files that
// exist: paths as shells quote them (spaces escaped, or in quotes), or
// file:// URLs, separated by spaces or lines.
func droppedPaths(text string) []string {
	text = strings.TrimSpace(text)
	if text == "" || len(text) > 64<<10 {
		return nil
	}
	if out := quotedPaths(text); out != nil {
		return out
	}
	// A path a line, as it is (spaces and all).
	var out []string
	for _, l := range strings.Split(text, "\n") {
		l = strings.TrimSpace(l)
		if l == "" {
			continue
		}
		p, ok := existing(l)
		if !ok {
			return nil
		}
		out = append(out, p)
	}
	return out
}

// existing is w as a file's path, if it names one that exists: absolute,
// ~, or a file:// URL.
func existing(w string) (string, bool) {
	if strings.HasPrefix(w, "file://") {
		u, err := url.Parse(w)
		if err != nil {
			return "", false
		}
		w = u.Path
	}
	w = expandHome(w)
	if !filepath.IsAbs(w) {
		return "", false
	}
	if _, err := os.Stat(w); err != nil {
		return "", false
	}
	return filepath.Clean(w), true
}

// quotedPaths reads text as a shell would: words, quoted or escaped.
func quotedPaths(text string) []string {
	var words []string
	var cur strings.Builder
	has := false
	var quote rune
	esc := false
	for _, r := range text {
		switch {
		case esc:
			cur.WriteRune(r)
			esc = false
		case r == '\\' && quote != '\'':
			esc, has = true, true
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
		case r == '\'' || r == '"':
			quote, has = r, true
		case r == ' ' || r == '\t' || r == '\n' || r == '\r':
			if has || cur.Len() > 0 {
				words = append(words, cur.String())
				cur.Reset()
				has = false
			}
		default:
			cur.WriteRune(r)
		}
	}
	if quote != 0 {
		return nil
	}
	if has || cur.Len() > 0 {
		words = append(words, cur.String())
	}
	var out []string
	for _, w := range words {
		p, ok := existing(w)
		if !ok {
			return nil
		}
		out = append(out, p)
	}
	return out
}
