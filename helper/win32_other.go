//go:build !windows

package main

import "os/exec"

func prepareRelaunch(_ *exec.Cmd) {}

// InstanceLock is a no-op stub on non-Windows platforms so macOS/Linux builds remain unblocked.
type InstanceLock struct{}

func (l *InstanceLock) Release() {}

func acquireSingleInstance(_ string) (*InstanceLock, bool) {
	return &InstanceLock{}, true
}

func installActiveBackdropSubclass(_ uintptr) {}

type Win32Probe struct{}

func probeWindow(_ uintptr) Win32Probe { return Win32Probe{} }

// systemLocale falls back to the POSIX locale environment variables off Windows.
func systemLocale() string { return systemLocaleFallback() }
