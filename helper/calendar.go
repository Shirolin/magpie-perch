package main

import (
	"math"
	"sort"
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
	Lane               int  // vertical lane of the cycle bar, stable across the month grid
	ResetOnly          bool // reset time is known but the cycle start cannot be inferred; only the reset day is marked
	Index              int  // position in CalendarMonth.Windows, unique even when two windows share a name
	Short              bool // a cycle of at most five hours, hidden from the month grid by default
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
			resetOnly := span <= 0
			startAt := resetsAt
			if !resetOnly {
				startAt = resetsAt.Add(-span)
				if st, ok := ParseRFC3339(w.StartsAt); ok {
					st = st.In(loc)
					if st.Before(resetsAt) && !st.After(localNow) {
						startAt = st
					}
				}
				if startAt.After(localNow) || startAt.After(resetsAt) {
					continue
				}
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
				ResetOnly:   resetOnly,
				Short:       calendarIsShortWindow(w, span, resetOnly),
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
			cw.Index = len(windows)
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
				if !cw.ResetOnly || key == resetKey {
					days[i].Active = append(days[i].Active, cw)
				}
				if key == resetKey {
					days[i].Resets = append(days[i].Resets, cw)
				}
				if predKey != "" && key == predKey {
					days[i].Predicted = append(days[i].Predicted, cw)
				}
			}
		}
	}

	for i := range windows {
		windows[i].Index = i
	}
	assignCalendarLanes(windows)
	copyLane := func(list []CalendarWindow) {
		for j := range list {
			list[j].Lane = windows[list[j].Index].Lane
		}
	}
	for i := range days {
		copyLane(days[i].Active)
		copyLane(days[i].Resets)
		copyLane(days[i].Predicted)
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

// assignCalendarLanes stacks current cycles into horizontal lanes. Cycles that
// reset first sit higher, and cycles whose covered days overlap never share a lane,
// so each cycle bar keeps one lane across every week of the grid.
func assignCalendarLanes(windows []CalendarWindow) {
	order := make([]int, len(windows))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool {
		wa, wb := windows[order[a]], windows[order[b]]
		if !wa.ResetsAt.Equal(wb.ResetsAt) {
			return wa.ResetsAt.Before(wb.ResetsAt)
		}
		if !wa.StartAt.Equal(wb.StartAt) {
			return wa.StartAt.Before(wb.StartAt)
		}
		return calendarWindowKey(wa) < calendarWindowKey(wb)
	})

	var laneDays [][][2]time.Time
	for _, idx := range order {
		cw := windows[idx]
		start := calendarDayStart(cw.StartAt)
		end := calendarDayStart(cw.ResetsAt)
		if cw.ResetOnly {
			start = end
		}
		placed := -1
		for lane, spans := range laneDays {
			free := true
			for _, sp := range spans {
				if !end.Before(sp[0]) && !start.After(sp[1]) {
					free = false
					break
				}
			}
			if free {
				placed = lane
				break
			}
		}
		if placed < 0 {
			placed = len(laneDays)
			laneDays = append(laneDays, nil)
		}
		laneDays[placed] = append(laneDays[placed], [2]time.Time{start, end})
		windows[idx].Lane = placed
	}
}

// calendarIsShortWindow reports whether a window is a short cycle of at most
// five hours. Windows whose span is unknown are short only when their name says so.
func calendarIsShortWindow(w QuotaWindow, span time.Duration, resetOnly bool) bool {
	name := strings.ToLower(strings.TrimSpace(w.Name))
	if i := strings.LastIndex(name, "·"); i >= 0 {
		name = strings.TrimSpace(name[i+len("·"):])
	}
	if name == "5h" || strings.Contains(name, "5 hour") {
		return true
	}
	return !resetOnly && span > 0 && span <= 5*time.Hour
}

// CalendarFilter selects which current cycles the calendar shows.
// Providers is empty when every provider is shown.
type CalendarFilter struct {
	ShowShort bool
	// Providers lists selected provider ids separated by newlines. Empty shows every provider.
	Providers string
	// MenuOpen keeps the provider list open across redraws while the window is open.
	MenuOpen bool
}

func (f CalendarFilter) providerList() []string {
	if f.Providers == "" {
		return nil
	}
	return strings.Split(f.Providers, "\n")
}

func (f CalendarFilter) allowsProvider(provider string) bool {
	list := f.providerList()
	if len(list) == 0 {
		return true
	}
	for _, p := range list {
		if strings.EqualFold(p, provider) {
			return true
		}
	}
	return false
}

// toggleProvider adds or removes one provider. Starting from every provider,
// choosing one shows only that provider. Choosing every provider again returns to all.
func (f CalendarFilter) toggleProvider(provider string, all []string) CalendarFilter {
	selected := f.providerList()
	if len(selected) == 0 {
		f.Providers = provider
		return f
	}
	var next []string
	found := false
	for _, p := range selected {
		if strings.EqualFold(p, provider) {
			found = true
			continue
		}
		next = append(next, p)
	}
	if !found {
		next = append(next, provider)
	}
	if len(next) == 0 || len(next) == len(all) {
		f.Providers = ""
		return f
	}
	f.Providers = strings.Join(next, "\n")
	return f
}

// FilterCalendarMonth returns the month with only the cycles the filter allows.
// includeShort keeps five-hour cycles even when the filter hides them, which the
// selected-day detail uses. Lanes are assigned again among the remaining cycles.
func FilterCalendarMonth(cal CalendarMonth, f CalendarFilter, includeShort bool) CalendarMonth {
	keep := make(map[int]int, len(cal.Windows))
	var windows []CalendarWindow
	for _, cw := range cal.Windows {
		if !f.allowsProvider(cw.Provider) {
			continue
		}
		if cw.Short && !includeShort && !f.ShowShort {
			continue
		}
		keep[cw.Index] = len(windows)
		cw.Index = len(windows)
		windows = append(windows, cw)
	}
	assignCalendarLanes(windows)

	filterList := func(list []CalendarWindow) []CalendarWindow {
		var out []CalendarWindow
		for _, cw := range list {
			idx, ok := keep[cw.Index]
			if !ok {
				continue
			}
			out = append(out, windows[idx])
		}
		return out
	}
	weeks := make([][]CalendarDay, len(cal.Weeks))
	for wi, week := range cal.Weeks {
		days := make([]CalendarDay, len(week))
		for di, day := range week {
			day.Active = filterList(day.Active)
			day.Resets = filterList(day.Resets)
			day.Predicted = filterList(day.Predicted)
			days[di] = day
		}
		weeks[wi] = days
	}
	return CalendarMonth{
		Month:   cal.Month,
		Weeks:   weeks,
		Windows: windows,
		HasData: cal.HasData,
	}
}

// calendarProviders lists the providers that have cycles in the month, with a display name.
func calendarProviders(cal CalendarMonth) (ids []string, names map[string]string) {
	names = map[string]string{}
	for _, cw := range cal.Windows {
		if _, seen := names[cw.Provider]; seen {
			continue
		}
		names[cw.Provider] = calendarCompactAccount(cw.AccountName)
		ids = append(ids, cw.Provider)
	}
	sort.Slice(ids, func(i, j int) bool { return names[ids[i]] < names[ids[j]] })
	return ids, names
}

func calendarDayStart(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

// calendarWindowKey identifies a window across the day lists for de-duplication.
func calendarWindowKey(cw CalendarWindow) string {
	return strings.ToLower(strings.TrimSpace(cw.Pin)) + "|" + strings.ToLower(strings.TrimSpace(cw.WindowName))
}
