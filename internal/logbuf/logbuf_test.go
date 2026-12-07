package logbuf

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBuffer(t *testing.T) {
	b := New(3)
	b.Write([]byte("one\ntw"))
	b.Write([]byte("o\r\n\x1b[31mthree\x1b[0m\tx\nfour\n"))
	l := b.Snapshot()
	if strings.Join(l.Lines, "|") != "two|three    x|four" || l.First != 1 {
		t.Fatalf("%q from %d", l.Lines, l.First)
	}
	b.Write([]byte("five"))
	if len(b.Snapshot().Lines) != 3 {
		t.Fatal("an unended line was added")
	}
	b.Flush()
	if l := b.Snapshot(); l.Lines[2] != "five" || l.First != 2 {
		t.Fatalf("%q", l.Lines)
	}
	b.Clear()
	b.Append("six")
	if l := b.Snapshot(); len(l.Lines) != 1 || l.First != 5 {
		t.Fatalf("%q from %d", l.Lines, l.First)
	}
}

func TestBufferGrows(t *testing.T) {
	b := New(5000)
	for i := range 6000 {
		b.Append(fmt.Sprint(i))
	}
	l := b.Snapshot()
	if len(l.Lines) != 5000 || l.Lines[0] != "1000" || l.Lines[4999] != "5999" || l.First != 1000 {
		t.Fatalf("%d lines, %s..%s from %d", len(l.Lines), l.Lines[0], l.Lines[len(l.Lines)-1], l.First)
	}
}

func TestFollow(t *testing.T) {
	Poll = 10 * time.Millisecond
	dir := t.TempDir()
	path := filepath.Join(dir, "app.log")
	os.WriteFile(path, []byte("old 1\nold 2\nold 3\n"), 0o644)
	b := New(0)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go Follow(ctx, b, path, 8, nil) // the last 8 bytes: only "old 3"
	wait := func(want string) {
		t.Helper()
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			if got := strings.Join(b.Snapshot().Lines, "|"); got == want {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatalf("got %q, want %q", strings.Join(b.Snapshot().Lines, "|"), want)
	}
	wait("old 3")
	f, _ := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	f.WriteString("new 1\n")
	f.Close()
	wait("old 3|new 1")
	// Rotated: renamed away, a new one made.
	os.Rename(path, path+".1")
	os.WriteFile(path, []byte("fresh\n"), 0o644)
	wait("old 3|new 1|fresh")
	// Truncated, then written (shorter than it was: a file rewritten to
	// the same size can't be told from one unchanged, as with tail -F).
	os.WriteFile(path, []byte("hi\n"), 0o644)
	wait("old 3|new 1|fresh|hi")
}

func TestRun(t *testing.T) {
	b := New(0)
	err := Run(context.Background(), b, "", []string{"sh", "-c", "echo out; echo err >&2; printf last"})
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(b.Snapshot().Lines, "|"); got != "out|err|last" {
		t.Fatalf("%q", got)
	}
}
