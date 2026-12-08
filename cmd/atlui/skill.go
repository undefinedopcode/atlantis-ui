package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"

	atlantisui "github.com/undefinedopcode/atlantis-ui"
)

// atlui skill: a skill for coding agents (Claude Code, and those reading
// ~/.agents/skills) on building atlui apps, with the reference, the guide
// and the examples beside it.
//
//	atlui skill install [--project] [--dir DIR] [--force]
//	atlui skill uninstall [--project] [--dir DIR]
//	atlui skill status [--project] [--dir DIR]

const (
	skillName   = "atlui"
	skillMarker = "installed by atlui skill install"
)

// skillFiles is the skill as installed: its path in the skill's folder,
// and its contents.
func skillFiles() (map[string][]byte, error) {
	out := map[string][]byte{}
	read := func(from, to string) error {
		b, err := atlantisui.Files.ReadFile(from)
		if err != nil {
			return err
		}
		out[to] = b
		return nil
	}
	if err := read("skill/SKILL.md", "SKILL.md"); err != nil {
		return nil, err
	}
	out["SKILL.md"] = bytes.ReplaceAll(out["SKILL.md"], []byte("{{VERSION}}"), []byte(versionString()))
	if err := read("README.md", "reference.md"); err != nil {
		return nil, err
	}
	if err := read("GUIDE.md", "guide.md"); err != nil {
		return nil, err
	}
	ex, err := fs.Glob(atlantisui.Files, "examples/*.lua")
	if err != nil {
		return nil, err
	}
	for _, p := range ex {
		if err := read(p, path.Join("examples", path.Base(p))); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// skillDirs is where the skill goes: each agent's skills folder found
// (Claude Code's, and ~/.agents/skills for Codex, OpenCode and Pi), or
// with project, the repository's; or dir alone.
func skillDirs(project bool, dir string) ([]string, error) {
	if dir != "" {
		return []string{filepath.Join(dir, skillName)}, nil
	}
	if project {
		root, err := os.Getwd()
		if err != nil {
			return nil, err
		}
		if out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output(); err == nil {
			root = strings.TrimSpace(string(out))
		}
		return []string{filepath.Join(root, ".claude", "skills", skillName)}, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	claude := os.Getenv("CLAUDE_CONFIG_DIR")
	if claude == "" {
		claude = filepath.Join(home, ".claude")
	}
	codex := os.Getenv("CODEX_HOME")
	if codex == "" {
		codex = filepath.Join(home, ".codex")
	}
	var out []string
	if isDir(claude) {
		out = append(out, filepath.Join(claude, "skills", skillName))
	}
	for _, d := range []string{codex, filepath.Join(home, ".config", "opencode"), filepath.Join(home, ".pi"), filepath.Join(home, ".agents")} {
		if isDir(d) {
			out = append(out, filepath.Join(home, ".agents", "skills", skillName))
			break
		}
	}
	if len(out) == 0 { // no agent found: Claude Code's place
		out = append(out, filepath.Join(claude, "skills", skillName))
	}
	return out, nil
}

func isDir(p string) bool { fi, err := os.Stat(p); return err == nil && fi.IsDir() }

// skillState is "missing", "current", "outdated" (ours, another
// version), or "foreign" (a skill of that name that isn't ours).
func skillState(dir string, want map[string][]byte) string {
	b, err := os.ReadFile(filepath.Join(dir, "SKILL.md"))
	switch {
	case errors.Is(err, fs.ErrNotExist) && !isDir(dir):
		return "missing"
	case err != nil || !bytes.Contains(b, []byte(skillMarker)):
		return "foreign"
	}
	for p, w := range want {
		if got, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(p))); err != nil || !bytes.Equal(got, w) {
			return "outdated"
		}
	}
	return "current"
}

func runSkill(args []string, stdout io.Writer) error {
	if len(args) == 0 {
		return errors.New("usage: atlui skill install|uninstall|status [--project] [--dir DIR] [--force]")
	}
	cmd := args[0]
	fl := flag.NewFlagSet("atlui skill "+cmd, flag.ContinueOnError)
	project := fl.Bool("project", false, "this repository's .claude/skills, not your account's")
	dir := fl.String("dir", "", "a skills folder of your choosing (the skill goes in DIR/atlui)")
	force := fl.Bool("force", false, "install over a skill named atlui that atlui didn't install")
	if err := fl.Parse(args[1:]); err != nil {
		return err
	}
	want, err := skillFiles()
	if err != nil {
		return err
	}
	dirs, err := skillDirs(*project, *dir)
	if err != nil {
		return err
	}
	switch cmd {
	case "status":
		for _, d := range dirs {
			fmt.Fprintf(stdout, "%s: %s\n", d, skillState(d, want))
		}
	case "install":
		for _, d := range dirs {
			st := skillState(d, want)
			if st == "foreign" && !*force {
				return fmt.Errorf("%s holds a skill atlui didn't install: left as it is (--force to replace it)", d)
			}
			if st == "current" {
				fmt.Fprintf(stdout, "%s: already current\n", d)
				continue
			}
			if st != "missing" {
				if err := os.RemoveAll(d); err != nil {
					return err
				}
			}
			for p, b := range want {
				f := filepath.Join(d, filepath.FromSlash(p))
				if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
					return err
				}
				if err := os.WriteFile(f, b, 0o644); err != nil {
					return err
				}
			}
			fmt.Fprintf(stdout, "%s: installed (%s)\n", d, versionString())
		}
	case "uninstall":
		for _, d := range dirs {
			switch skillState(d, want) {
			case "missing":
				fmt.Fprintf(stdout, "%s: not installed\n", d)
			case "foreign":
				return fmt.Errorf("%s holds a skill atlui didn't install: left as it is", d)
			default:
				if err := os.RemoveAll(d); err != nil {
					return err
				}
				fmt.Fprintf(stdout, "%s: removed\n", d)
			}
		}
	default:
		return fmt.Errorf("atlui skill %s: want install, uninstall or status", cmd)
	}
	return nil
}
