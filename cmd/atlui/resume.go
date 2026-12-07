package main

// Program resume (OSC 7577, Superlogical's Program Resume Protocol): atlui
// tells the terminal how to start it again, so a terminal server that
// restarts (atlantis, Rex) brings the UI back. The server runs it again
// only if a trust rule names it: see README.md.

import (
	"crypto/sha256"
	"encoding/base64"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// resumeReport is the report for running script again, signed with
// token: atlui by name if that's this binary on PATH, else by its path;
// the script's absolute path; and the directory it ran in. "" if there's
// no token (the terminal doesn't take reports) or something's unknown.
func resumeReport(token, script string, args []string, now time.Time) string {
	if token == "" {
		return ""
	}
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	exe, _ = filepath.EvalSymlinks(exe)
	prog := exe
	if found, err := exec.LookPath("atlui"); err == nil {
		if real, err := filepath.EvalSymlinks(found); err == nil && real == exe {
			prog = "atlui"
		}
	}
	script, err1 := filepath.Abs(script)
	cwd, err2 := os.Getwd()
	if err1 != nil || err2 != nil {
		return ""
	}
	b64 := base64.StdEncoding.EncodeToString
	argv := b64([]byte(prog)) + "," + b64([]byte(script))
	for _, a := range args {
		argv += "," + b64([]byte(a))
	}
	body := fmt.Sprintf("pid=%d:time=%d:argv=%s:cwd=%s", os.Getpid(), now.Unix(), argv, b64([]byte(cwd)))
	mac := sha256.Sum256([]byte(body + ":" + token))
	return fmt.Sprintf("\x1b]7577;%s:mac=%x\x1b\\", body, mac)
}

// reportResume sends the report, if the terminal takes them.
func reportResume(w io.Writer, script string, args []string) {
	if r := resumeReport(os.Getenv("OSC7577_TOKEN"), script, args, time.Now()); r != "" {
		io.WriteString(w, r)
	}
}

// parseArgs parses flags before and after the script (a restart puts
// the flags it keeps after it), giving the plain arguments; after "--"
// all are plain.
func parseArgs(fs *flag.FlagSet, args []string) ([]string, error) {
	var plain []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		left := fs.Args()
		if len(left) == 0 {
			return plain, nil
		}
		if n := len(args) - len(left); n > 0 && args[n-1] == "--" {
			return append(plain, left...), nil
		}
		plain = append(plain, left[0])
		args = left[1:]
	}
}
