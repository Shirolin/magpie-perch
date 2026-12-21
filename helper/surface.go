package main

import (
	"time"

	"github.com/egoist/mygo"
)

func (a *perchApp) currentSurface() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return EffectiveSurface(a.cfg, a.winState)
}

// dockSaved docks at the previously remembered edge, offset and monitor so
// returning from the taskbar or free HUD restores the user's notch placement.
func (a *perchApp) dockSaved() {
	a.mu.Lock()
	if a.winState.Docked {
		a.mu.Unlock()
		return
	}
	edge := EffectiveNotchEdge(a.cfg, a.winState)
	along, ok := a.winState.NotchAlong[edge]
	if !ok {
		along = 0.5
	}
	label := a.winState.NotchMonitor
	a.mu.Unlock()
	a.dock(edge, along, label)
}

// setSurface switches between the free HUD, edge notch and taskbar strip.
// Entering the taskbar keeps Docked intact so leaving it can restore the notch.
func (a *perchApp) setSurface(surface string) {
	surface = normalizeSurface(surface)
	a.cancelPositionSave()
	a.mu.Lock()
	now := time.Now().UnixMilli()
	a.winState.SurfaceLocal = surface
	a.winState.SurfaceOverrideAt = now
	a.winState.Hidden = false
	if surface == "taskbar" {
		side := effectiveTaskbarSide(a.cfg, a.winState)
		if side == "off" {
			side = "left"
		}
		a.winState.TaskbarModeLocal = side
		a.winState.TaskbarOverrideAt = now
	}
	needDock := surface == "notch" && !a.winState.Docked
	needUndock := surface == "hud" && a.winState.Docked
	a.persistStateLocked()
	a.mu.Unlock()

	mygo.RunOnMain(func() {
		switch surface {
		case "taskbar":
			a.applyTaskbarMode()
		case "notch":
			if needDock {
				a.dockSaved()
			}
			a.applyTaskbarMode()
			a.applyNotch()
		default:
			if needUndock {
				a.undock()
			} else {
				a.applyNotch()
				a.applyTaskbarMode()
			}
		}
		a.rebuildTrayMenu()
	})
	a.emitEffectiveOptionsPatch()
	a.pushModel(false)
}

// applySurfaceConfig reconciles a settings-page surface change with the visible windows.
func (a *perchApp) applySurfaceConfig(oldSurface, newSurface string) bool {
	if oldSurface == newSurface {
		return false
	}
	mygo.RunOnMain(func() { a.setSurface(newSurface) })
	return true
}

// reconcileStartupSurface applies an explicit settings surface after the windows exist.
func (a *perchApp) reconcileStartupSurface() {
	a.mu.Lock()
	surface := EffectiveSurface(a.cfg, a.winState)
	docked := a.winState.Docked
	if surface == "notch" && !docked {
		a.winState.Hidden = false
		a.persistStateLocked()
	}
	a.mu.Unlock()
	switch {
	case surface == "notch" && !docked:
		a.dockSaved()
	case surface == "hud" && docked:
		a.undock()
	}
}
