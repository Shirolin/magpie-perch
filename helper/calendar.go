package main

import (
	"math"
	"strings"
	"time"
)

const calendarWeekRows = 6

// CalendarWindow is one quota window's current cycle placed on the calendar.
// Only the active cycle (start -> next reset) is represented; no past cycles
// and no speculative future occurrences are derived.
type CalendarWindow struct {
	Pin                string
	Provider           string
	AccountName        string
	WindowName         string
	StartAt            time.Time
	ResetsAt           time.Time
	Remaining          float64
	Used               float64
	Pace               WindowPace
	HasPrediction      bool
	PredictedOutAt     time.Time // zero when the window is not projected to run out
	ProjectedRemaining float64
	Stale              bool
}

// CalendarDay is one cell of the month grid.
type CalendarDay struct {
	Date      time.Time
	InMonth   bool
	Today     bool
	Active    []CalendarWindow // current cycles covering this day
	Resets    []CalendarWindow // current cycles resetting on this day
	Predicted []CalendarWindow // windows projected to run out on this day
}

// CalendarMonth is the rendered month grid plus all current-cycle windows.
type CalendarMonth struct {
	Month   time.Time
	Weeks   [][]CalendarDay
	Windows []CalendarWindow
	HasData bool
}

// calendarAccountWindows picks the windows that carry a real percentage bar.
// Aside windows (Total/Free/etc.) are excluded unless the account only has
// counted aside windows, mirroring PrimaryWindows' Antigravity rule.
func calendarAccountWindows(a AccountQuota) []QuotaWindow {
	var main, aside []QuotaWindow
	for _, w := range a.Windows {
		if !w.HasPercentBar() {
			continue
		}
		if w.Aside {
			aside = append(aside, w)
			continue
		}
		main = append(main, w)
	}
	if len(main) > 0 {
		return main
	}
	return aside
}

func calendarDateKey(t time.Time) string {
	return t.Format("2006-01-02")
}

func calendarSameDate(a, b time.Time) bool {
	ay, am, ad := a.Date()
	by, bm, bd := b.Date()
	return ay == by && am == bm && ad == bd
}

func clampCalendarPct(v float64) float64 {
	if math.IsNaN(v) {
		return 0
	}
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}

// BuildCalendarMonth projects every account's current quota cycles onto a
// six-week month grid (weeks start on Monday, local time). Predictions reuse
// ComputePace only; stale readings and windows without a usable span carry no
// prediction.
func BuildCalendarMonth(accounts []AccountQuota, now time.Time, month time.Time, warnPct int) CalendarMonth {
	loc := now.Location()
	localNow := now.In(loc)
	monthStart := time.Date(month.Year(), month.Month(), 1, 0, 0, 0, 0, loc)
	offset := (int(monthStart.Weekday()) + 6) % 7
	gridStart := monthStart.AddDate(0, 0, -offset)
	totalDays := calendarWeekRows * 7

	days := make([]CalendarDay, totalDays)
	index := make(map[string]int, totalDays)
	for i := 0; i < totalDays; i++ {
		d := gridStart.AddDate(0, 0, i)
		days[i] = CalendarDay{
			Date:    d,
			InMonth: d.Year() == monthStart.Year() && d.Month() == monthStart.Month(),
			Today:   calendarSameDate(d, localNow),
		}
		index[calendarDateKey(d)] = i
	}
	gridEnd := gridStart.AddDate(0, 0, totalDays-1)

	var windows []CalendarWindow
	for _, a := range accounts {
		stale := a.StaleTimestamp() != ""
		pin := a.StableKey()
		for _, w := range calendarAccountWindows(a) {
			resetsAt, ok := ParseRFC3339(w.ResetsAt)
			if !ok {
				continue
			}
			resetsAt = resetsAt.In(loc)
			if !resetsAt.After(localNow) {
				continue
			}
			span := InferWindowSpan(w, localNow)
			if span <= 0 {
				continue
			}
			startAt := resetsAt.Add(-span)
			if st, ok := ParseRFC3339(w.StartsAt); ok {
				st = st.In(loc)
				if st.Before(resetsAt) && !st.After(localNow) {
					startAt = st
				}
			}
			if startAt.After(localNow) || startAt.After(resetsAt) {
				continue
			}

			pace := ComputePace(w, localNow, warnPct)
			cw := CalendarWindow{
				Pin:         pin,
				Provider:    a.Provider,
				AccountName: a.DisplayTitle(),
				WindowName:  w.Name,
				StartAt:     startAt,
				ResetsAt:    resetsAt,
				Remaining:   w.ClampedRemaining(),
				Used:        w.ClampedUsed(),
				Pace:        pace,
				Stale:       stale,
			}
			if !stale && pace.HasPace {
				cw.HasPrediction = true
				cw.ProjectedRemaining = clampCalendarPct(100 - pace.ProjectedUsed)
				if pace.Zone == PaceHot && pace.RunsOutIn > 0 {
					if outAt := localNow.Add(pace.RunsOutIn); outAt.Before(resetsAt) {
						cw.PredictedOutAt = outAt
					}
				}
			}

			startDay := time.Date(startAt.Year(), startAt.Month(), startAt.Day(), 0, 0, 0, 0, loc)
			endDay := time.Date(resetsAt.Year(), resetsAt.Month(), resetsAt.Day(), 0, 0, 0, 0, loc)
			if endDay.Before(gridStart) || startDay.After(gridEnd) {
				continue
			}
			windows = append(windows, cw)

			predKey := ""
			if !cw.PredictedOutAt.IsZero() {
				predKey = calendarDateKey(cw.PredictedOutAt.In(loc))
			}
			resetKey := calendarDateKey(endDay)
			for d := startDay; !d.After(endDay); d = d.AddDate(0, 0, 1) {
				key := calendarDateKey(d)
				i, ok := index[key]
				if !ok {
					continue
				}
				days[i].Active = append(days[i].Active, cw)
				if key == resetKey {
					days[i].Resets = append(days[i].Resets, cw)
				}
				if predKey != "" && key == predKey {
					days[i].Predicted = append(days[i].Predicted, cw)
				}
			}
		}
	}

	weeks := make([][]CalendarDay, calendarWeekRows)
	for r := 0; r < calendarWeekRows; r++ {
		weeks[r] = days[r*7 : (r+1)*7]
	}
	return CalendarMonth{
		Month:   monthStart,
		Weeks:   weeks,
		Windows: windows,
		HasData: len(windows) > 0,
	}
}

// calendarWindowKey identifies a window across the day lists for de-duplication.
func calendarWindowKey(cw CalendarWindow) string {
	return strings.ToLower(strings.TrimSpace(cw.Pin)) + "|" + strings.ToLower(strings.TrimSpace(cw.WindowName))
}
