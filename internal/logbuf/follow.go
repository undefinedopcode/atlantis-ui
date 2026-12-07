package logbuf

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"syscall"
	"time"
)

// Poll is how often a followed file is checked for more.
var Poll = 250 * time.Millisecond

// Follow reads path into b as tail -F does: its last `back` bytes'
// lines first, then what's written after. A file replaced (rotated) or
// cut short (truncated, to less than was read) is read again from its
// start; one gone is
// waited for. It runs until ctx ends; status, if not nil, is told what
// happens (opened, waiting, an error).
func Follow(ctx context.Context, b *Buffer, path string, back int64, status func(string)) {
	say := func(s string) {
		if status != nil {
			status(s)
		}
	}
	var f *os.File
	var ino uint64
	var off int64
	waiting := false
	announced := false
	defer func() {
		if f != nil {
			f.Close()
		}
	}()
	buf := make([]byte, 64<<10)
	tick := time.NewTicker(Poll)
	defer tick.Stop()
	first := true
	for {
		if f == nil {
			var err error
			f, err = os.Open(path)
			if err != nil {
				if !waiting {
					say("waiting: " + err.Error())
					waiting = true
				}
			} else {
				waiting = false
				st, _ := f.Stat()
				ino, off = inode(st), 0
				if first && back >= 0 && st.Size() > back {
					off = st.Size() - back
					f.Seek(off, io.SeekStart)
					skipPartial(f, &off)
				}
				first = false
			}
		}
		if f != nil {
			for {
				n, err := f.Read(buf)
				if n > 0 {
					b.Write(buf[:n])
					off += int64(n)
				}
				if err != nil || n == 0 {
					break
				}
			}
			if !announced {
				say("following") // after the first read: what was there is in
				announced = true
			}
			// Rotated (a new file at the path) or truncated: start over.
			if st, err := os.Stat(path); err != nil || inode(st) != ino {
				b.Flush()
				f.Close()
				f = nil
				announced = false
				if err == nil {
					say("reopened (rotated)")
				}
				continue
			} else if st.Size() < off {
				b.Flush()
				f.Seek(0, io.SeekStart)
				off = 0
				say("reread (truncated)")
				continue
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// skipPartial moves past the rest of a line begun before off.
func skipPartial(f *os.File, off *int64) {
	one := make([]byte, 1)
	for {
		n, err := f.Read(one)
		if n == 0 || err != nil {
			return
		}
		*off++
		if one[0] == '\n' {
			return
		}
	}
}

func inode(fi os.FileInfo) uint64 {
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		return st.Ino
	}
	return 0
}

// Run reads a command's output (stdout and stderr) into b until it ends
// or ctx does, and gives how it ended.
func Run(ctx context.Context, b *Buffer, dir string, argv []string) error {
	if len(argv) == 0 {
		return errors.New("logbuf: no command")
	}
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Dir = dir
	cmd.Stdout, cmd.Stderr = b, b
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	cmd.WaitDelay = 2 * time.Second
	err := cmd.Run()
	b.Flush()
	return err
}
