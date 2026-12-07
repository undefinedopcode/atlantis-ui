package main

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"flag"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestParseArgs(t *testing.T) {
	for _, c := range []struct {
		args  []string
		plain []string
		theme string
	}{
		{[]string{"app.lua"}, []string{"app.lua"}, ""},
		{[]string{"--theme", "default", "app.lua"}, []string{"app.lua"}, "default"},
		{[]string{"app.lua", "--theme", "default"}, []string{"app.lua"}, "default"}, // as a restart runs it
		{[]string{"a.lua", "b.lua"}, []string{"a.lua", "b.lua"}, ""},
		{[]string{"--", "-odd.lua"}, []string{"-odd.lua"}, ""},
		{[]string{"app.lua", "--", "--theme"}, []string{"app.lua", "--theme"}, ""},
	} {
		fs := flag.NewFlagSet("atlui", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		theme := fs.String("theme", "", "")
		plain, err := parseArgs(fs, c.args)
		if err != nil || !reflect.DeepEqual(plain, c.plain) || *theme != c.theme {
			t.Errorf("%q: %q %q %v", c.args, plain, *theme, err)
		}
	}
}

func TestResumeReport(t *testing.T) {
	now := time.Unix(1765000000, 0)
	if resumeReport("", "app.lua", nil, now) != "" {
		t.Fatal("a report with no token")
	}
	r := resumeReport("tok", "app.lua", []string{"x.log"}, now)
	body, ok := strings.CutPrefix(r, "\x1b]7577;")
	body, ok2 := strings.CutSuffix(body, "\x1b\\")
	if !ok || !ok2 {
		t.Fatalf("%q", r)
	}
	i := strings.LastIndex(body, ":mac=")
	signed, mac := body[:i], body[i+5:]
	want := sha256.Sum256([]byte(signed + ":tok"))
	if mac != hex.EncodeToString(want[:]) {
		t.Fatal("bad mac")
	}
	fields := map[string]string{}
	for _, f := range strings.Split(signed, ":") {
		k, v, _ := strings.Cut(f, "=")
		fields[k] = v
	}
	dec := func(s string) string {
		b, err := base64.StdEncoding.DecodeString(s)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	argv := strings.Split(fields["argv"], ",")
	cwd, _ := os.Getwd()
	if fields["time"] != "1765000000" || len(argv) != 3 || dec(argv[1]) != filepath.Join(cwd, "app.lua") || dec(argv[2]) != "x.log" || dec(fields["cwd"]) != cwd {
		t.Fatalf("%v", fields)
	}
	if prog := dec(argv[0]); prog != "atlui" && !filepath.IsAbs(prog) {
		t.Fatalf("program %q", prog)
	}
}
