//go:build !windows

package main

import "errors"

var errTaskbarCaptureUnavailable = errors.New("taskbar capture is windows-only")

type taskbarRuntime struct{}

func (a *perchApp) startTaskbar()     {}
func (a *perchApp) stopTaskbar()      {}
func (a *perchApp) applyTaskbarMode() {}
func (a *perchApp) taskbarOnModel()   {}
func (a *perchApp) taskbarActive() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return false
}
func (a *perchApp) taskbarReadyForOpen(int) bool { return false }
func (a *perchApp) taskbarCardOpen() bool        { return false }
func (a *perchApp) forceTaskbarOpen(int)         {}
func (a *perchApp) captureTaskbarFiles(string, string) error {
	return errTaskbarCaptureUnavailable
}
func (a *perchApp) taskbarProbe() map[string]any { return nil }
