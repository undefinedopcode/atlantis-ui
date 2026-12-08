package luaui

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/undefinedopcode/atlantis-graphics/internal/layout"
	"github.com/undefinedopcode/atlantis-graphics/internal/ui"
)

// Permissions: without --unsafe, a script runs only the commands and
// fetches only the URLs it declares at its top (exec.allow, http.allow),
// and only once the user has agreed to that list. Until they answer,
// the script's UI and timers wait behind a screen that shows the list.
// "Always" is kept, in the config folder (out of a script's reach), for
// that script's path and that list exactly: a changed list asks again.

type perms struct {
	commands [][]string // patterns: words; * is any one but an option, ... any more
	urls     []*url.URL // prefixes
	state    permState
}

type permState int

const (
	permNone   permState = iota // the script's top is running
	permAsking                  // declared, not answered
	permAllowed
	permDenied
)

// parseCommand splits a pattern into words: spaces separate them, and
// quotes ("...") keep spaces in one.
func parseCommand(s string) ([]string, error) {
	var out []string
	var cur strings.Builder
	in, has := false, false
	for _, r := range s {
		switch {
		case r == '"':
			in, has = !in, true
		case (r == ' ' || r == '\t') && !in:
			if has || cur.Len() > 0 {
				out = append(out, cur.String())
				cur.Reset()
				has = false
			}
		default:
			cur.WriteRune(r)
		}
	}
	if in {
		return nil, fmt.Errorf("%q: a quote isn't closed", s)
	}
	if has || cur.Len() > 0 {
		out = append(out, cur.String())
	}
	if len(out) == 0 {
		return nil, errors.New("an empty command")
	}
	if out[0] == "*" || out[0] == "..." {
		return nil, fmt.Errorf("%q: the program is named, not *", s)
	}
	for i, w := range out {
		if w == "..." && i != len(out)-1 {
			return nil, fmt.Errorf("%q: ... comes last", s)
		}
	}
	return out, nil
}

// matchCommand is whether argv fits the pattern. * isn't an option
// (an argument starting with -): an option could change what a command
// does (git show --output=FILE writes one), so options are spelled out.
func matchCommand(pat, argv []string) bool {
	for i, w := range pat {
		if w == "..." {
			return true
		}
		if i >= len(argv) {
			return false
		}
		if w == "*" && strings.HasPrefix(argv[i], "-") || w != "*" && w != argv[i] {
			return false
		}
	}
	return len(argv) == len(pat)
}

func parsePrefix(s string) (*url.URL, error) {
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("%q: want an http or https URL", s)
	}
	if u.Path == "" {
		u.Path = "/"
	}
	return u, nil
}

// matchURL is whether u is under prefix p: the same scheme, host and
// port, and a path from p's (at a / if p's doesn't end in one).
func matchURL(p, u *url.URL) bool {
	if !strings.EqualFold(p.Scheme, u.Scheme) || !strings.EqualFold(p.Host, u.Host) {
		return false
	}
	path := u.EscapedPath()
	if path == "" {
		path = "/"
	}
	pp := p.EscapedPath()
	if !strings.HasPrefix(path, pp) {
		return false
	}
	return strings.HasSuffix(pp, "/") || len(path) == len(pp) || path[len(pp)] == '/' || path[len(pp)] == '?'
}

// mayRun is nil if argv may run, else why not.
func (a *App) mayRun(argv []string) error {
	if a.opts.Unsafe {
		return nil
	}
	p := &a.perms
	switch p.state {
	case permNone:
		return errors.New("not yet allowed: the script's top is still running (run things from ui.run's callbacks)")
	case permAsking:
		return errors.New("not yet allowed: the user hasn't answered")
	case permDenied:
		return errors.New("not allowed: the user said no")
	}
	for _, pat := range p.commands {
		if matchCommand(pat, argv) {
			return nil
		}
	}
	return fmt.Errorf("not allowed: %q isn't in exec.allow", strings.Join(argv, " "))
}

// mayFetch is nil if u may be fetched, else why not.
func (a *App) mayFetch(u *url.URL) error {
	if a.opts.Unsafe {
		return nil
	}
	p := &a.perms
	switch p.state {
	case permNone:
		return errors.New("not yet allowed: the script's top is still running (run things from ui.run's callbacks)")
	case permAsking:
		return errors.New("not yet allowed: the user hasn't answered")
	case permDenied:
		return errors.New("not allowed: the user said no")
	}
	for _, pre := range p.urls {
		if matchURL(pre, u) {
			return nil
		}
	}
	return fmt.Errorf("not allowed: %s isn't under http.allow", u.Redacted())
}

// The answers kept.

func approvalsPath() string {
	dir := os.Getenv("XDG_CONFIG_HOME")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		dir = filepath.Join(home, ".config")
	}
	return filepath.Join(dir, "atlui", "allowed.json")
}

// listKey is what's agreed to: the script and its whole list.
func (a *App) listKey() (script, list string) {
	var lines []string
	for _, c := range a.perms.commands {
		lines = append(lines, "run "+strings.Join(c, " "))
	}
	for _, u := range a.perms.urls {
		lines = append(lines, "fetch "+u.String())
	}
	sort.Strings(lines)
	h := sha256.Sum256([]byte(strings.Join(lines, "\n")))
	abs, _ := filepath.Abs(a.path)
	return abs, hex.EncodeToString(h[:])
}

func (a *App) rememberApproval() error {
	path := a.approvalsFile
	if path == "" {
		path = approvalsPath()
	}
	if path == "" {
		return errors.New("no config folder")
	}
	all := loadApprovalsFrom(path)
	script, list := a.listKey()
	all[script] = append(all[script], list)
	b, _ := json.MarshalIndent(all, "", "  ")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o600)
}

func loadApprovalsFrom(path string) map[string][]string {
	out := map[string][]string{}
	if b, err := os.ReadFile(path); err == nil {
		json.Unmarshal(b, &out)
	}
	return out
}

// settlePerms decides, once the script has loaded, whether to ask.
func (a *App) settlePerms() {
	p := &a.perms
	if a.opts.Unsafe || len(p.commands) == 0 && len(p.urls) == 0 {
		p.state = permAllowed
		return
	}
	file := a.approvalsFile
	if file == "" {
		file = approvalsPath()
	}
	script, list := a.listKey()
	for _, k := range loadApprovalsFrom(file)[script] {
		if k == list {
			p.state = permAllowed
			return
		}
	}
	p.state = permAsking
}

// answer takes the user's answer: allow (remembering it, if always), or
// not.
func (a *App) answer(allow, always bool) {
	if !allow {
		a.perms.state = permDenied
	} else {
		a.perms.state = permAllowed
		if always {
			if err := a.rememberApproval(); err != nil {
				fmt.Fprintln(a.opts.Log, "atlui: keeping the answer:", err)
			}
		}
	}
	for _, f := range a.afterAnswer {
		f()
	}
	a.afterAnswer = nil
	a.rerender()
}

// gateNode is the screen asking for the user's answer.
func (a *App) gateNode() *ui.Node {
	pad := func(v float32) *layout.Edges { return &layout.Edges{Left: v, Right: v, Top: v, Bottom: v} }
	gap := func(v float32) *[2]float32 { return &[2]float32{v, v} }
	mono := func(s string) *ui.Node {
		return &ui.Node{Type: "label", Text: s, Props: ui.Props{Style: "mono"}}
	}
	card := &ui.Node{Type: "card", Text: filepath.Base(a.path) + " asks to", Props: ui.Props{Gap: gap(12),
		Width: layout.Length(min(640, a.tree.Width()-40))}}
	if len(a.perms.commands) > 0 {
		card.Children = append(card.Children, &ui.Node{Type: "label", Text: "Run these commands:", Props: ui.Props{Style: "bold"}})
		list := &ui.Node{Type: "column", Props: ui.Props{Gap: gap(4), Padding: &layout.Edges{Left: 12}}}
		for _, c := range a.perms.commands {
			var words []string
			for _, w := range c {
				if strings.ContainsAny(w, " \t") {
					w = `"` + w + `"`
				}
				words = append(words, w)
			}
			list.Children = append(list.Children, mono(strings.Join(words, " ")))
		}
		card.Children = append(card.Children, list)
	}
	if len(a.perms.urls) > 0 {
		card.Children = append(card.Children, &ui.Node{Type: "label", Text: "Fetch from:", Props: ui.Props{Style: "bold"}})
		list := &ui.Node{Type: "column", Props: ui.Props{Gap: gap(4), Padding: &layout.Edges{Left: 12}}}
		for _, u := range a.perms.urls {
			list.Children = append(list.Children, mono(u.String()+"…"))
		}
		card.Children = append(card.Children, list)
	}
	var notes []string
	if len(a.perms.commands) > 0 {
		notes = append(notes, "Commands run only as listed, without a shell: * stands for any one argument that isn't an option (starting with -), ... for any arguments at all.")
	}
	if len(a.perms.urls) > 0 {
		notes = append(notes, "Only URLs starting as listed are fetched, redirects included.")
	}
	abs, _ := filepath.Abs(a.path)
	card.Children = append(card.Children,
		&ui.Node{Type: "label", Text: strings.Join(notes, " "), Props: ui.Props{Style: "dim"}},
		&ui.Node{Type: "label", Text: "Always is kept for " + abs + " with this list; a different list asks again.",
			Props: ui.Props{Style: "dim"}},
		&ui.Node{Type: "row", Props: ui.Props{Gap: gap(8), Justify: "end"}, Children: []*ui.Node{
			{Type: "button", ID: "__deny", Text: "Don't allow", OnClick: func() { a.answer(false, false) }},
			{Type: "button", ID: "__once", Text: "Allow this time", OnClick: func() { a.answer(true, false) }},
			{Type: "button", ID: "__always", Text: "Always allow", Props: ui.Props{Primary: true}, OnClick: func() { a.answer(true, true) }},
		}},
	)
	return &ui.Node{Type: "column", Props: ui.Props{Padding: pad(24), Align: "center", Justify: "center"},
		Children: []*ui.Node{card}}
}
