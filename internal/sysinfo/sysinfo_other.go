//go:build !darwin

package sysinfo

// native: this system's own calls, not /proc (macOS only).
const native = false

func (s *Sampler) nativeProcesses() ([]Process, error) { return nil, ErrUnsupported }
func (s *Sampler) nativeSystem() (System, error)       { return System{}, ErrUnsupported }
