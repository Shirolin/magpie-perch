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

func setHudMoveHooks(_, _ func()) {}

type Win32Probe struct{}

func probeWindow(_ uintptr) Win32Probe { return Win32Probe{} }

func displayPhysicalBounds(_ int64) (x, y, w, h int, ok bool) { return 0, 0, 0, 0, false }

func cursorPhysicalPoint() (x, y int, ok bool) { return 0, 0, false }

func windowPhysicalBounds(_ uintptr) (x, y, w, h int, ok bool) { return 0, 0, 0, 0, false }

// foregroundFullScreen is Windows-only; other platforms never report fullscreen.
func foregroundFullScreen(_ uintptr) bool { return false }

// screenLuminanceAt is Windows-only; other platforms have no backdrop probe.
func screenLuminanceAt(_, _ int) (float64, bool) { return 0, false }

// systemAnimationsEnabled defaults to motion on non-Windows platforms.
func systemAnimationsEnabled() bool { return true }

// playAlertSound is a no-op off Windows.
func playAlertSound() {}

// systemLocale falls back to the POSIX locale environment variables off Windows.
func systemLocale() string { return systemLocaleFallback() }
