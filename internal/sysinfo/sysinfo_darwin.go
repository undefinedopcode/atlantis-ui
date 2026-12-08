//go:build darwin

package sysinfo

// macOS has no /proc: processes come from sysctl (kern.proc.all, and
// kern.procargs2 for their command lines) and the proc_info system call
// (what libproc's proc_pidinfo makes) for their memory, CPU time and
// threads; the machine's totals from sysctl. No cgo, so it builds as the
// rest does.

import (
	"bytes"
	"encoding/binary"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

// native: this system's own calls, not /proc.
const native = true

// taskInfo is struct proc_taskinfo (sys/proc_info.h).
type taskInfo struct {
	VirtualSize, ResidentSize      uint64
	TotalUser, TotalSystem         uint64 // CPU time, in Mach time units
	ThreadsUser, ThreadsSystem     uint64
	Policy, Faults, Pageins, Cow   int32
	MessagesSent, MessagesReceived int32
	SyscallsMach, SyscallsUnix     int32
	Csw, Threadnum, Numrunning     int32
	Priority                       int32
}

const (
	procInfoCallPidinfo = 2 // PROC_INFO_CALL_PIDINFO
	procPidTaskinfo     = 4 // PROC_PIDTASKINFO
)

// taskinfo is pid's task info: proc_pidinfo(pid, PROC_PIDTASKINFO).
// Another user's process may be refused.
func taskinfo(pid int) (taskInfo, bool) {
	var ti taskInfo
	n, _, errno := syscall.Syscall6(unix.SYS_PROC_INFO, procInfoCallPidinfo, uintptr(pid), procPidTaskinfo, 0,
		uintptr(unsafe.Pointer(&ti)), unsafe.Sizeof(ti))
	return ti, errno == 0 && n == unsafe.Sizeof(ti)
}

// nsPerTick turns Mach time units into nanoseconds: 1 on Intel, 125/3
// on Apple silicon (a 24 MHz timebase).
func nsPerTick() float64 {
	if f, err := unix.SysctlUint64("hw.tbfrequency"); err == nil && f > 0 {
		return 1e9 / float64(f)
	}
	if f, err := unix.SysctlUint32("hw.tbfrequency"); err == nil && f > 0 {
		return 1e9 / float64(f)
	}
	return 1
}

func (s *Sampler) nativeInit() {
	if s.ticks != nil {
		return
	}
	s.ticks, s.users = map[int]uint64{}, map[uint32]string{}
	s.tick = nsPerTick()
	if s.now == nil {
		s.now = time.Now
	}
}

// cpuNS is a task's CPU time in nanoseconds.
func (s *Sampler) cpuNS(ti taskInfo) uint64 {
	return uint64(float64(ti.TotalUser+ti.TotalSystem) * s.tick)
}

func (s *Sampler) nativeProcesses() ([]Process, error) {
	s.nativeInit()
	kps, err := unix.SysctlKinfoProcSlice("kern.proc.all")
	if err != nil {
		return nil, err
	}
	now := s.now()
	secs := now.Sub(s.last).Seconds()
	first := s.last.IsZero()
	ticks := make(map[int]uint64, len(kps))
	out := make([]Process, 0, len(kps))
	for i := range kps {
		k := &kps[i]
		pid := int(k.Proc.P_pid)
		p := Process{PID: pid, PPID: int(k.Eproc.Ppid), Name: cstr(k.Proc.P_comm[:]),
			User:    s.userName(k.Eproc.Ucred.Uid),
			Started: time.Unix(int64(k.Proc.P_starttime.Sec), int64(k.Proc.P_starttime.Usec)*1000)}
		p.State = map[int8]string{1: "I", 2: "R", 3: "S", 4: "T", 5: "Z"}[k.Proc.P_stat]
		if ti, ok := taskinfo(pid); ok {
			p.Memory = ti.ResidentSize
			p.Threads = int(ti.Threadnum)
			if p.State == "R" && ti.Numrunning == 0 {
				p.State = "S" // runnable, macOS says, but no thread is running
			}
			t := s.cpuNS(ti)
			ticks[pid] = t
			if was, ok := s.ticks[pid]; ok && !first && secs > 0 && t >= was {
				p.CPU = float64(t-was) / 1e9 / secs * 100
			}
		}
		if argv := procArgs(pid); len(argv) > 0 {
			p.Command = strings.Join(argv, " ")
		} else {
			p.Command = p.Name // another user's: its arguments aren't ours to read
		}
		out = append(out, p)
	}
	s.ticks, s.last = ticks, now
	return out, nil
}

func (s *Sampler) nativeSystem() (System, error) {
	s.nativeInit()
	var sys System
	if n, err := unix.SysctlUint32("hw.ncpu"); err == nil {
		sys.CPUs = int(n)
	}
	// The machine's CPU use: all its tasks' time since the last reading.
	now := s.now()
	if kps, err := unix.SysctlKinfoProcSlice("kern.proc.all"); err == nil {
		var total uint64
		for i := range kps {
			if ti, ok := taskinfo(int(kps[i].Proc.P_pid)); ok {
				total += s.cpuNS(ti)
			}
		}
		if secs := now.Sub(s.sysLast).Seconds(); !s.sysLast.IsZero() && secs > 0 && total >= s.cpuBusy && sys.CPUs > 0 {
			sys.CPU = min(float64(total-s.cpuBusy)/1e9/secs/float64(sys.CPUs)*100, 100)
		}
		s.cpuBusy, s.sysLast = total, now
	}
	if m, err := unix.SysctlUint64("hw.memsize"); err == nil {
		sys.MemTotal = m
	}
	page := uint64(unix.Getpagesize())
	var avail uint64
	for _, name := range []string{"vm.page_free_count", "vm.page_pageable_external_count", "vm.page_purgeable_count"} {
		if n, err := unix.SysctlUint32(name); err == nil {
			avail += uint64(n) * page
		}
	}
	sys.MemAvailable = min(avail, sys.MemTotal)
	// struct xsw_usage: total, avail, used (uint64), ...
	if b, err := unix.SysctlRaw("vm.swapusage"); err == nil && len(b) >= 24 {
		sys.SwapTotal = binary.LittleEndian.Uint64(b[0:])
		sys.SwapFree = binary.LittleEndian.Uint64(b[8:])
	}
	// struct loadavg: fixpt_t ldavg[3] (uint32), then long fscale.
	if b, err := unix.SysctlRaw("vm.loadavg"); err == nil && len(b) >= 24 {
		if scale := float64(binary.LittleEndian.Uint64(b[16:])); scale > 0 {
			for i := range 3 {
				sys.Load[i] = float64(binary.LittleEndian.Uint32(b[i*4:])) / scale
			}
		}
	}
	if tv, err := unix.SysctlTimeval("kern.boottime"); err == nil {
		sys.Uptime = now.Sub(time.Unix(int64(tv.Sec), int64(tv.Usec)*1000)).Round(time.Second)
	}
	return sys, nil
}

// procArgs is pid's argv, from kern.procargs2: argc (int32), the
// executable's path, NULs to align, then the arguments, each NUL-ended.
func procArgs(pid int) []string {
	raw, err := unix.SysctlRaw("kern.procargs2", pid)
	if err != nil || len(raw) < 4 {
		return nil
	}
	argc := int(binary.LittleEndian.Uint32(raw))
	rest := raw[4:]
	i := bytes.IndexByte(rest, 0)
	if i < 0 {
		return nil
	}
	rest = bytes.TrimLeft(rest[i:], "\x00")
	var argv []string
	for len(rest) > 0 && len(argv) < argc {
		j := bytes.IndexByte(rest, 0)
		if j < 0 {
			argv = append(argv, string(rest))
			break
		}
		argv = append(argv, string(rest[:j]))
		rest = rest[j+1:]
	}
	return argv
}

func cstr(b []byte) string {
	if i := bytes.IndexByte(b, 0); i >= 0 {
		b = b[:i]
	}
	return string(b)
}
