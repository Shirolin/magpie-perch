//go:build !windows

package main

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
