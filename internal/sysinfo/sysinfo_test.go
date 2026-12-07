package sysinfo

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"
	"time"
)

func write(t *testing.T, path, body string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// fakeProc is a /proc with one process, 42, "my (odd) prog", that has
// used ticks of CPU, and a machine that's been busy for busy of total.
func fakeProc(t *testing.T, root string, ticks, busy, total int) {
	t.Helper()
	// Fields 3 to 24: state ppid pgrp session tty tpgid flags minflt
	// cminflt majflt cmajflt utime stime cutime cstime priority nice
	// threads itreal starttime vsize rss.
	stat := "42 (my (odd) prog) S 1 42 42 0 -1 0 0 0 0 0 " + strconv.Itoa(ticks) + " 0 0 0 20 0 3 0 500 1000 7"
	write(t, filepath.Join(root, "42", "stat"), stat)
	write(t, filepath.Join(root, "42", "cmdline"), "/bin/prog\x00--flag\x00x\x00")
	write(t, filepath.Join(root, "stat"), "cpu  "+strconv.Itoa(busy)+" 0 0 "+strconv.Itoa(total-busy)+" 0 0 0 0 0 0\ncpu0 1 0 0 1 0 0 0 0 0 0\ncpu1 1 0 0 1 0 0 0 0 0 0\nintr 0\n")
	write(t, filepath.Join(root, "meminfo"), "MemTotal:  1000 kB\nMemFree: 100 kB\nMemAvailable: 400 kB\nSwapTotal: 50 kB\nSwapFree: 50 kB\n")
	write(t, filepath.Join(root, "loadavg"), "0.50 1.25 2.00 1/100 42\n")
	write(t, filepath.Join(root, "uptime"), "100.00 150.00\n")
}

func TestFakeProc(t *testing.T) {
	root := t.TempDir()
	clock := time.Unix(1000, 0)
	s := &Sampler{Root: root, now: func() time.Time { return clock }}
	fakeProc(t, root, 100, 300, 1000)
	ps, err := s.Processes()
	if err != nil || len(ps) != 1 {
		t.Fatalf("%v %v", ps, err)
	}
	p := ps[0]
	if p.PID != 42 || p.PPID != 1 || p.Name != "my (odd) prog" || p.State != "S" || p.Threads != 3 ||
		p.Command != "/bin/prog --flag x" || p.Memory != 7*uint64(os.Getpagesize()) || p.CPU != 0 {
		t.Fatalf("%+v", p)
	}
	// Started 5 s after boot, which was 100 s before the clock.
	if want := clock.Add(-100*time.Second + 5*time.Second); !p.Started.Equal(want) {
		t.Fatalf("started %v, want %v", p.Started, want)
	}
	sys, _ := s.System()
	if sys.CPUs != 2 || sys.MemTotal != 1000*1024 || sys.MemAvailable != 400*1024 || sys.Load != [3]float64{0.5, 1.25, 2} ||
		sys.Uptime != 100*time.Second || sys.CPU != 30 {
		t.Fatalf("%+v", sys)
	}

	// Two seconds later: 50 more ticks (half a second of CPU) is 25%;
	// the machine 100 of 400 more busy.
	clock = clock.Add(2 * time.Second)
	fakeProc(t, root, 150, 400, 1400)
	ps, _ = s.Processes()
	if ps[0].CPU != 25 {
		t.Fatalf("cpu %v", ps[0].CPU)
	}
	if sys, _ = s.System(); sys.CPU != 25 {
		t.Fatalf("system cpu %v", sys.CPU)
	}
}

func TestRealProc(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("no /proc")
	}
	var s Sampler
	ps, err := s.Processes()
	if err != nil {
		t.Fatal(err)
	}
	me := os.Getpid()
	found := false
	for _, p := range ps {
		if p.PID == me {
			found = true
			if p.User == "" || p.Memory == 0 || p.Started.IsZero() || p.Started.After(time.Now()) {
				t.Fatalf("%+v", p)
			}
		}
	}
	if !found {
		t.Fatal("this process isn't listed")
	}
	sys, err := s.System()
	if err != nil || sys.CPUs < 1 || sys.MemTotal == 0 || sys.MemAvailable > sys.MemTotal {
		t.Fatalf("%+v %v", sys, err)
	}
	if Signal(me, "BOGUS") == nil || Signal(0, "TERM") == nil {
		t.Fatal("a bad signal or pid was sent")
	}
}
