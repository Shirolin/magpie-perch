package main

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const (
	calendarWindowWidth  = 1240
	calendarWindowHeight = 846
)

// toggleCalendar opens the reset-cycle calendar window, or hides it when already visible.
func (a *perchApp) toggleCalendar() {
	mygo.RunOnMain(func() {
		if a.calendarWin != nil && !a.calendarWin.IsDestroyed() {
			if a.calendarWin.IsVisible() {
				a.calendarWin.Hide()
				a.calendarFilterSig.Set(CalendarFilter{})
				return
			}
			a.calendarWin.Show()
			a.calendarWin.Focus()
			return
		}
		a.createCalendarWindow()
	})
}

func (a *perchApp) hideCalendar() {
	mygo.RunOnMain(func() {
		if a.calendarWin != nil && !a.calendarWin.IsDestroyed() {
			a.calendarWin.Hide()
		}
		// Filters last only while the calendar is open.
		if a.calendarFilterSig != nil {
			a.calendarFilterSig.Set(CalendarFilter{})
		}
	})
}

func (a *perchApp) createCalendarWindow() {
	a.mu.Lock()
	lang := resolvedPrefsLang(a.magpiePrefs)
	onTop := a.cfg.AlwaysOnTop
	a.mu.Unlock()

	win := mygo.NewWindow(mygo.WindowOptions{
		Title:         tr(lang, "栖木 · 周期日历", "Perch · Reset calendar"),
		Width:         calendarWindowWidth,
		Height:        calendarWindowHeight,
		Frameless:     true,
		Transparent:   true,
		AlwaysOnTop:   onTop,
		SkipTaskbar:   true,
		Panel:         true,
		DisableResize: true,
		DisableMove:   false,
		DisableShadow: false,
		Vibrancy:      mygo.VibrancyHUD,
		CornerRadius:  winCornerRadius,
		Opacity:       1.0,
		Content: ui.View(func() {
			renderCalendarView(a.modelSig, a.calendarSig, a.calendarFilterSig, a.hideCalendar, a.triggerManualRefresh)
		}),
	})
	win.SetActiveAppearance(true)
	win.OnClose(func(e *mygo.CloseEvent) {
		if !a.quitting.Load() {
			e.PreventDefault()
			win.Hide()
		}
		a.calendarFilterSig.Set(CalendarFilter{})
	})
	a.calendarWin = win
	win.Show()
	win.Focus()
}
