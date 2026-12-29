//go:build !windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/egoist/mygo"
)

func prepareRelaunch(_ *exec.Cmd) {}

// InstanceLock is a per-state-dir flock so sandboxed Magpie instances stay isolated.
type InstanceLock struct {
	file *os.File
}

func (l *InstanceLock) Release() {
	if l == nil || l.file == nil {
		return
	}
	_ = syscall.Flock(int(l.file.Fd()), syscall.LOCK_UN)
	_ = l.file.Close()
	l.file = nil
}

func acquireSingleInstance(scopeKey string) (*InstanceLock, bool) {
	dir := scopeKey
	if dir == "" {
		dir = DefaultStateDir()
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, false
	}
	f, err := os.OpenFile(filepath.Join(dir, "helper.lock"), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, false
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		return nil, false
	}
	return &InstanceLock{file: f}, true
}

func installActiveBackdropSubclass(_ uintptr) {}

var hudMoveHooks struct {
	mu     sync.Mutex
	start  func()
	end    func()
	timer  *time.Timer
	armed  bool
	ignore func() bool
}

func setHudMoveIgnore(fn func() bool) {
	hudMoveHooks.mu.Lock()
	hudMoveHooks.ignore = fn
	hudMoveHooks.mu.Unlock()
}

func setHudMoveHooks(start, end func()) {
	hudMoveHooks.mu.Lock()
	hudMoveHooks.start = start
	hudMoveHooks.end = end
	hudMoveHooks.mu.Unlock()
}

func bindHudMoveWindow(win *mygo.Window) {
	if win == nil {
		return
	}
	win.OnMove(func() {
		hudMoveHooks.mu.Lock()
		ignore := hudMoveHooks.ignore
		start := hudMoveHooks.start
		end := hudMoveHooks.end
		hudMoveHooks.mu.Unlock()
		if ignore != nil && ignore() {
			return
		}
		hudMoveHooks.mu.Lock()
		if !hudMoveHooks.armed {
			hudMoveHooks.armed = true
			hudMoveHooks.mu.Unlock()
			if start != nil {
				start()
			}
		} else {
			hudMoveHooks.mu.Unlock()
		}
		hudMoveHooks.mu.Lock()
		if hudMoveHooks.timer != nil {
			hudMoveHooks.timer.Stop()
		}
		hudMoveHooks.timer = time.AfterFunc(180*time.Millisecond, func() {
			hudMoveHooks.mu.Lock()
			hudMoveHooks.armed = false
			hudMoveHooks.timer = nil
			hudMoveHooks.mu.Unlock()
			if end != nil {
				mygo.RunOnMain(end)
			}
		})
		hudMoveHooks.mu.Unlock()
	})
}

type Win32Probe struct{}

func probeWindow(_ uintptr) Win32Probe { return Win32Probe{} }

func displayPhysicalBounds(_ int64) (x, y, w, h int, ok bool) { return 0, 0, 0, 0, false }

func cursorPhysicalPoint() (x, y int, ok bool) { return 0, 0, false }

func windowPhysicalBounds(_ uintptr) (x, y, w, h int, ok bool) { return 0, 0, 0, 0, false }

// foregroundFullScreen is Windows-only; other platforms never report fullscreen.
func foregroundFullScreen(_ uintptr) bool { return false }

// screenLuminanceAt is Windows-only; other platforms have no backdrop probe.
func screenLuminanceAt(_, _ int) (float64, bool) { return 0, false }

// sampleScreenBackdrop is Windows-only; other platforms have no backdrop probe.
func sampleScreenBackdrop(_ [8]backdropPoint) (float64, bool) { return 0, false }

// resetBackdropSampler is a no-op off Windows.
func resetBackdropSampler() {}

// systemAnimationsEnabled follows the desktop Reduce Motion preference.
func systemAnimationsEnabled() bool {
	return !mygo.Theme.Preferences().ReduceMotion
}

// playAlertSound uses MyGo's platform beep.
func playAlertSound() {
	mygo.Shell.Beep()
}

// systemLocale falls back to the POSIX locale environment variables off Windows.
func systemLocale() string { return systemLocaleFallback() }
