// Package sysinfo reads the machine's processes and totals, as top does:
// from /proc on Linux, and from sysctl and proc_info on macOS
// (sysinfo_darwin.go). CPU use is measured between one reading and the
// next, so a Sampler keeps the last.
package sysinfo

import (
	"bytes"
	"errors"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// ErrUnsupported is a system without /proc.
var ErrUnsupported = errors.New("process information needs Linux or macOS")

// userHZ is the clock ticks a second that /proc counts CPU time in
// (USER_HZ, 100 on every Linux).
const userHZ = 100

// Process is one process.
type Process struct {
	PID, PPID int
	Name      string // the program's name (comm)
	Command   string // its command line, or [name] for a kernel thread
	User      string
	State     string // R running, S sleeping, D waiting on I/O, Z zombie, ...
	Threads   int
	Memory    uint64  // resident, in bytes
	CPU       float64 // percent of one CPU since the last reading
	Started   time.Time
}

// System is the machine's totals.
type System struct {
	CPUs                   int
	CPU                    float64 // percent of all CPUs since the last reading
	MemTotal, MemAvailable uint64  // bytes
	SwapTotal, SwapFree    uint64
	Load                   [3]float64
	Uptime                 time.Duration
}

// Sampler reads processes and totals, keeping what CPU use is measured
// from. It's safe for concurrent use.
type Sampler struct {
	Root string // "/proc" if empty; tests point it elsewhere

	mu       sync.Mutex
	ticks    map[int]uint64 // each process's CPU time at the last reading
	last     time.Time
	cpuBusy  uint64 // the machine's, at the last System
	cpuTotal uint64
	users    map[uint32]string
	boot     time.Time
	pageSize uint64
	now      func() time.Time
	// macOS: Mach time units in nanoseconds, and when System last read
	// the tasks' CPU time (cpuBusy, in nanoseconds there).
	tick    float64
	sysLast time.Time
}

func (s *Sampler) root() string {
	if s.Root == "" {
		return "/proc"
	}
	return s.Root
}

func (s *Sampler) init() error {
	if s.ticks != nil {
		return nil
	}
	if runtime.GOOS != "linux" && s.Root == "" {
		return ErrUnsupported
	}
	if _, err := os.Stat(filepath.Join(s.root(), "stat")); err != nil {
		return ErrUnsupported
	}
	s.ticks, s.users = map[int]uint64{}, map[uint32]string{}
	s.pageSize = uint64(os.Getpagesize())
	if s.now == nil {
		s.now = time.Now
	}
	if up, err := s.uptime(); err == nil {
		s.boot = s.now().Add(-up)
	}
	return nil
}

// Processes reads every process. The first reading's CPU use is 0.
func (s *Sampler) Processes() ([]Process, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if native && s.Root == "" {
		return s.nativeProcesses()
	}
	if err := s.init(); err != nil {
		return nil, err
	}
	ents, err := os.ReadDir(s.root())
	if err != nil {
		return nil, err
	}
	now := s.now()
	secs := now.Sub(s.last).Seconds()
	first := s.last.IsZero()
	ticks := make(map[int]uint64, len(s.ticks))
	var out []Process
	for _, e := range ents {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		p, t, ok := s.process(pid)
		if !ok {
			continue // gone since the directory was read
		}
		ticks[pid] = t
		if was, ok := s.ticks[pid]; ok && !first && secs > 0 && t >= was {
			p.CPU = float64(t-was) / userHZ / secs * 100
		}
		out = append(out, p)
	}
	s.ticks, s.last = ticks, now
	return out, nil
}

// process reads one process, and its CPU time in ticks.
func (s *Sampler) process(pid int) (Process, uint64, bool) {
	dir := filepath.Join(s.root(), strconv.Itoa(pid))
	stat, err := os.ReadFile(filepath.Join(dir, "stat"))
	if err != nil {
		return Process{}, 0, false
	}
	// pid (comm) state ppid ...: comm may hold spaces and parentheses.
	open, close := bytes.IndexByte(stat, '('), bytes.LastIndexByte(stat, ')')
	if open < 0 || close < open {
		return Process{}, 0, false
	}
	f := strings.Fields(string(stat[close+1:]))
	if len(f) < 22 {
		return Process{}, 0, false
	}
	n := func(i int) uint64 { v, _ := strconv.ParseUint(f[i], 10, 64); return v }
	// f[0] is field 3 (state): field k is f[k-3].
	p := Process{PID: pid, Name: string(stat[open+1 : close]), State: f[0], PPID: int(n(1)),
		Threads: int(n(17)), Memory: n(21) * s.pageSize}
	if !s.boot.IsZero() {
		p.Started = s.boot.Add(time.Duration(n(19)) * time.Second / userHZ)
	}
	if cmd, err := os.ReadFile(filepath.Join(dir, "cmdline")); err == nil && len(cmd) > 0 {
		p.Command = strings.TrimSpace(strings.ReplaceAll(string(bytes.TrimRight(cmd, "\x00")), "\x00", " "))
	} else {
		p.Command = "[" + p.Name + "]"
	}
	if fi, err := os.Stat(dir); err == nil {
		if st, ok := fi.Sys().(*syscall.Stat_t); ok {
			p.User = s.userName(st.Uid)
		}
	}
	return p, n(11) + n(12), true
}

func (s *Sampler) userName(uid uint32) string {
	if name, ok := s.users[uid]; ok {
		return name
	}
	name := strconv.Itoa(int(uid))
	if u, err := user.LookupId(name); err == nil {
		name = u.Username
	}
	s.users[uid] = name
	return name
}

// System reads the machine's totals. The first reading's CPU use is
// since boot.
func (s *Sampler) System() (System, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if native && s.Root == "" {
		return s.nativeSystem()
	}
	if err := s.init(); err != nil {
		return System{}, err
	}
	var sys System
	stat, err := os.ReadFile(filepath.Join(s.root(), "stat"))
	if err != nil {
		return sys, err
	}
	for _, line := range strings.Split(string(stat), "\n") {
		f := strings.Fields(line)
		switch {
		case len(f) > 4 && f[0] == "cpu":
			var total, idle uint64
			for i, v := range f[1:] {
				n, _ := strconv.ParseUint(v, 10, 64)
				if i == 8 || i == 9 {
					continue // guest time, already in user and nice
				}
				total += n
				if i == 3 || i == 4 { // idle, iowait
					idle += n
				}
			}
			busy := total - idle
			if dt := total - s.cpuTotal; total > s.cpuTotal && busy >= s.cpuBusy {
				sys.CPU = float64(busy-s.cpuBusy) / float64(dt) * 100
			}
			s.cpuBusy, s.cpuTotal = busy, total
		case len(f) > 0 && strings.HasPrefix(f[0], "cpu"):
			sys.CPUs++
		}
	}
	if mem, err := os.ReadFile(filepath.Join(s.root(), "meminfo")); err == nil {
		for _, line := range strings.Split(string(mem), "\n") {
			f := strings.Fields(line)
			if len(f) < 2 {
				continue
			}
			v, _ := strconv.ParseUint(f[1], 10, 64)
			v *= 1024 // kB
			switch f[0] {
			case "MemTotal:":
				sys.MemTotal = v
			case "MemAvailable:":
				sys.MemAvailable = v
			case "SwapTotal:":
				sys.SwapTotal = v
			case "SwapFree:":
				sys.SwapFree = v
			}
		}
	}
	if load, err := os.ReadFile(filepath.Join(s.root(), "loadavg")); err == nil {
		f := strings.Fields(string(load))
		for i := 0; i < 3 && i < len(f); i++ {
			sys.Load[i], _ = strconv.ParseFloat(f[i], 64)
		}
	}
	sys.Uptime, _ = s.uptime()
	return sys, nil
}

func (s *Sampler) uptime() (time.Duration, error) {
	b, err := os.ReadFile(filepath.Join(s.root(), "uptime"))
	if err != nil {
		return 0, err
	}
	f := strings.Fields(string(b))
	if len(f) == 0 {
		return 0, errors.New("uptime: empty")
	}
	secs, err := strconv.ParseFloat(f[0], 64)
	return time.Duration(secs * float64(time.Second)), err
}

// Signal sends a signal by name (TERM, KILL, INT, HUP, STOP, CONT, USR1,
// USR2) to a process.
func Signal(pid int, name string) error {
	sig, ok := map[string]syscall.Signal{"TERM": syscall.SIGTERM, "KILL": syscall.SIGKILL, "INT": syscall.SIGINT,
		"HUP": syscall.SIGHUP, "STOP": syscall.SIGSTOP, "CONT": syscall.SIGCONT, "USR1": syscall.SIGUSR1,
		"USR2": syscall.SIGUSR2}[strings.TrimPrefix(strings.ToUpper(name), "SIG")]
	if !ok {
		return errors.New("unknown signal " + name)
	}
	if pid <= 0 {
		return errors.New("not a process: " + strconv.Itoa(pid))
	}
	return syscall.Kill(pid, sig)
}
