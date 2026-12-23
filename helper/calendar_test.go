package main

import (
	"strings"
	"testing"
	"time"
)

func calendarTestAccount(provider, name string, windows ...QuotaWindow) AccountQuota {
	return AccountQuota{
		Provider: provider,
		Name:     name,
		Kind:     "subscription",
		Pin:      provider + "/test",
		Windows:  windows,
	}
}

func findCalendarDay(t *testing.T, m CalendarMonth, y int, mo time.Month, d int) CalendarDay {
	t.Helper()
	for _, week := range m.Weeks {
		for _, day := range week {
			if day.Date.Year() == y && day.Date.Month() == mo && day.Date.Day() == d {
				return day
			}
		}
	}
	t.Fatalf("day %04d-%02d-%02d not found in grid", y, mo, d)
	return CalendarDay{}
}

func TestBuildCalendarMonthWeeklyCrossesMonthBoundary(t *testing.T) {
	now := time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)
	acc := calendarTestAccount("codex", "ChatGPT", QuotaWindow{
		Name:      "7 days",
		Used:      20,
		Remaining: 80,
		ResetsAt:  "2027-01-04T12:00:00Z",
	})
	month := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	cal := BuildCalendarMonth([]AccountQuota{acc}, now, month, 80)
	if !cal.HasData || len(cal.Windows) != 1 {
		t.Fatalf("expected one window, got %+v", cal.Windows)
	}
	w := cal.Windows[0]
	if !w.StartAt.Equal(time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)) {
		t.Fatalf("start = %v", w.StartAt)
	}
	jan4 := findCalendarDay(t, cal, 2027, time.January, 4)
	if len(jan4.Resets) != 1 || len(jan4.Active) != 1 {
		t.Fatalf("Jan 4 should be reset day: resets=%d active=%d", len(jan4.Resets), len(jan4.Active))
	}
	jan1 := findCalendarDay(t, cal, 2027, time.January, 1)
	if len(jan1.Active) != 1 || len(jan1.Resets) != 0 {
		t.Fatalf("Jan 1 should be active only: resets=%d active=%d", len(jan1.Resets), len(jan1.Active))
	}
	dec31 := findCalendarDay(t, cal, 2026, time.December, 31)
	if dec31.InMonth {
		t.Fatalf("Dec 31 should be out of month")
	}
	if len(dec31.Active) != 1 {
		t.Fatalf("Dec 31 should still carry the active cycle, got %d", len(dec31.Active))
	}
}

func TestBuildCalendarMonthRollingWindowOnlyCurrentCycle(t *testing.T) {
	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	acc := calendarTestAccount("claude", "Claude", QuotaWindow{
		Name:      "5 hours",
		Used:      50,
		Remaining: 50,
		ResetsAt:  "2026-12-22T13:00:00Z",
	})
	month := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	cal := BuildCalendarMonth([]AccountQuota{acc}, now, month, 80)
	if len(cal.Windows) != 1 {
		t.Fatalf("expected one window, got %d", len(cal.Windows))
	}
	today := findCalendarDay(t, cal, 2026, time.December, 22)
	if len(today.Active) != 1 || len(today.Resets) != 1 {
		t.Fatalf("today should be active and reset: active=%d resets=%d", len(today.Active), len(today.Resets))
	}
	next := findCalendarDay(t, cal, 2026, time.December, 23)
	if len(next.Active) != 0 || len(next.Resets) != 0 {
		t.Fatalf("next day should have no fabricated cycle: active=%d resets=%d", len(next.Active), len(next.Resets))
	}

	jan := BuildCalendarMonth([]AccountQuota{acc}, now, time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), 80)
	if jan.HasData || len(jan.Windows) != 0 {
		t.Fatalf("January should not show December's cycle: %+v", jan.Windows)
	}
}

func TestBuildCalendarMonthPredictions(t *testing.T) {
	now := time.Date(2027, 1, 10, 12, 0, 0, 0, time.UTC)
	reset := "2027-01-14T12:00:00Z"
	hot := calendarTestAccount("codex", "ChatGPT", QuotaWindow{
		Name:      "7 days",
		Used:      70,
		Remaining: 30,
		ResetsAt:  reset,
	})
	onTrack := calendarTestAccount("claude", "Claude", QuotaWindow{
		Name:      "7 days",
		Used:      30,
		Remaining: 70,
		ResetsAt:  reset,
	})
	month := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	cal := BuildCalendarMonth([]AccountQuota{hot, onTrack}, now, month, 80)
	if len(cal.Windows) != 2 {
		t.Fatalf("expected two windows, got %d", len(cal.Windows))
	}
	var hotW, onTrackW CalendarWindow
	for _, w := range cal.Windows {
		if w.Provider == "codex" {
			hotW = w
		} else {
			onTrackW = w
		}
	}
	if !hotW.HasPrediction || hotW.PredictedOutAt.IsZero() {
		t.Fatalf("hot window should predict early exhaustion: %+v", hotW)
	}
	if hotW.ProjectedRemaining != 0 {
		t.Fatalf("hot projected remaining = %v", hotW.ProjectedRemaining)
	}
	outDay := findCalendarDay(t, cal, hotW.PredictedOutAt.Year(), hotW.PredictedOutAt.Month(), hotW.PredictedOutAt.Day())
	if len(outDay.Predicted) != 1 || outDay.Predicted[0].Provider != "codex" {
		t.Fatalf("predicted out day not marked: %+v", outDay.Predicted)
	}
	if !onTrackW.HasPrediction || !onTrackW.PredictedOutAt.IsZero() {
		t.Fatalf("on-track window should not predict running out: %+v", onTrackW)
	}
	if onTrackW.ProjectedRemaining < 25 || onTrackW.ProjectedRemaining > 35 {
		t.Fatalf("on-track projected remaining = %v", onTrackW.ProjectedRemaining)
	}
}

func TestBuildCalendarMonthSkipsUnusableWindows(t *testing.T) {
	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	acc := calendarTestAccount("mixed", "Mixed",
		QuotaWindow{Name: "Balance", Text: true, Display: "$10", ResetsAt: "2026-12-25T10:00:00Z"},
		QuotaWindow{Name: "5 hours", Unlimited: true, ResetsAt: "2026-12-22T13:00:00Z"},
		QuotaWindow{Name: "7 days", Used: 10, Remaining: 90},
		QuotaWindow{Name: "mystery", Used: 10, Remaining: 90, ResetsAt: "2026-12-25T10:00:00Z"},
		QuotaWindow{Name: "5 hours", Used: 10, Remaining: 90, ResetsAt: "2026-12-20T10:00:00Z"},
	)
	month := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	cal := BuildCalendarMonth([]AccountQuota{acc}, now, month, 80)
	if len(cal.Windows) != 1 || cal.Windows[0].WindowName != "mystery" || !cal.Windows[0].ResetOnly {
		t.Fatalf("only the window with a known reset and unknown span should remain, as reset-only: %+v", cal.Windows)
	}
	dec25 := findCalendarDay(t, cal, 2026, time.December, 25)
	if len(dec25.Active) != 1 || len(dec25.Resets) != 1 {
		t.Fatalf("reset-only window should appear on its reset day: active=%d resets=%d", len(dec25.Active), len(dec25.Resets))
	}
	dec24 := findCalendarDay(t, cal, 2026, time.December, 24)
	if len(dec24.Active) != 0 {
		t.Fatalf("reset-only window must not claim days before its reset, got %d", len(dec24.Active))
	}
}

func TestCalendarLanesSeparateOverlappingCycles(t *testing.T) {
	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	a := calendarTestAccount("codex", "ChatGPT",
		QuotaWindow{Name: "7 days", Used: 10, Remaining: 90, ResetsAt: "2026-12-25T03:30:00Z"},
		QuotaWindow{Name: "5 hours", Used: 20, Remaining: 80, ResetsAt: "2026-12-22T13:00:00Z"},
	)
	b := calendarTestAccount("opencode-go", "OpenCode Go",
		QuotaWindow{Name: "Month", Used: 39, Remaining: 61, ResetsAt: "2027-01-07T07:17:00Z"},
	)
	cal := BuildCalendarMonth([]AccountQuota{a, b}, now, time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), 80)
	lanes := map[string]int{}
	for _, w := range cal.Windows {
		lanes[w.WindowName] = w.Lane
	}
	if len(lanes) != 3 {
		t.Fatalf("expected 3 windows, got %+v", cal.Windows)
	}
	if lanes["7 days"] == lanes["5 hours"] || lanes["7 days"] == lanes["Month"] || lanes["5 hours"] == lanes["Month"] {
		t.Fatalf("overlapping cycles must use different lanes: %v", lanes)
	}
	if lanes["5 hours"] != 0 {
		t.Fatalf("the cycle that resets first should take the top lane, got %v", lanes)
	}
	for _, week := range cal.Weeks {
		for _, day := range week {
			for _, w := range day.Active {
				if w.Lane != lanes[w.WindowName] {
					t.Fatalf("day %s carries lane %d for %s, want %d", calendarDateKey(day.Date), w.Lane, w.WindowName, lanes[w.WindowName])
				}
			}
		}
	}
}

func TestBuildCalendarMonthStaleAccountHasNoPrediction(t *testing.T) {
	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	acc := calendarTestAccount("codex", "ChatGPT", QuotaWindow{
		Name:      "7 days",
		Used:      70,
		Remaining: 30,
		ResetsAt:  "2026-12-24T10:00:00Z",
	})
	acc.AsOf = "2026-12-20T10:00:00Z"
	month := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	cal := BuildCalendarMonth([]AccountQuota{acc}, now, month, 80)
	if len(cal.Windows) != 1 {
		t.Fatalf("expected stale window to remain visible, got %d", len(cal.Windows))
	}
	w := cal.Windows[0]
	if !w.Stale || w.HasPrediction || !w.PredictedOutAt.IsZero() {
		t.Fatalf("stale window must not predict: %+v", w)
	}
}

func TestFilterCalendarMonthHidesShortCyclesAndReassignsLanes(t *testing.T) {
	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	a := calendarTestAccount("codex", "ChatGPT",
		QuotaWindow{Name: "7 days", Used: 10, Remaining: 90, ResetsAt: "2026-12-25T03:30:00Z"},
		QuotaWindow{Name: "5 hours", Used: 20, Remaining: 80, ResetsAt: "2026-12-22T13:00:00Z"},
	)
	b := calendarTestAccount("opencode-go", "OpenCode Go",
		QuotaWindow{Name: "Month", Used: 39, Remaining: 61, ResetsAt: "2027-01-07T07:17:00Z"},
		QuotaWindow{Name: "5h", Used: 5, Remaining: 95, ResetsAt: "2026-12-22T12:00:00Z"},
	)
	all := BuildCalendarMonth([]AccountQuota{a, b}, now, time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), 80)
	short := 0
	for _, w := range all.Windows {
		if w.Short {
			short++
		}
	}
	if short != 2 {
		t.Fatalf("expected both five-hour windows to be marked short, got %d in %+v", short, all.Windows)
	}

	grid := FilterCalendarMonth(all, CalendarFilter{}, false)
	for _, w := range grid.Windows {
		if w.Short {
			t.Fatalf("the month grid hides five-hour cycles by default, still has %s %s", w.Provider, w.WindowName)
		}
	}
	if len(grid.Windows) != 2 {
		t.Fatalf("expected 2 grid windows, got %d", len(grid.Windows))
	}
	lanes := map[int]bool{}
	for i, w := range grid.Windows {
		if w.Index != i {
			t.Fatalf("window index %d, want %d", w.Index, i)
		}
		lanes[w.Lane] = true
	}
	if grid.Windows[0].Lane == grid.Windows[1].Lane {
		t.Fatalf("overlapping cycles must stay on different lanes: %+v", grid.Windows)
	}
	day := findCalendarDay(t, grid, 2026, time.December, 22)
	for _, w := range day.Active {
		if w.Short || w.Index >= len(grid.Windows) || grid.Windows[w.Index].WindowName != w.WindowName {
			t.Fatalf("day list does not match filtered windows: %+v", w)
		}
	}

	detail := FilterCalendarMonth(all, CalendarFilter{}, true)
	if len(detail.Windows) != 4 {
		t.Fatalf("the day detail keeps five-hour cycles, got %d windows", len(detail.Windows))
	}
	shown := FilterCalendarMonth(all, CalendarFilter{ShowShort: true}, false)
	if len(shown.Windows) != 4 {
		t.Fatalf("showing five-hour cycles should restore them to the grid, got %d", len(shown.Windows))
	}

	only := FilterCalendarMonth(all, CalendarFilter{Providers: "opencode-go"}, true)
	if len(only.Windows) != 2 {
		t.Fatalf("provider filter should keep both OpenCode Go windows, got %+v", only.Windows)
	}
	for _, w := range only.Windows {
		if w.Provider != "opencode-go" {
			t.Fatalf("provider filter kept %s", w.Provider)
		}
	}
	if !only.HasData {
		t.Fatal("a filtered month still knows that the month has cycles")
	}
}

func TestCalendarProviderToggle(t *testing.T) {
	all := []string{"codex", "cursor", "opencode-go"}
	f := CalendarFilter{}.toggleProvider("cursor", all)
	if f.Providers != "cursor" {
		t.Fatalf("choosing one provider from all should show only it, got %q", f.Providers)
	}
	f = f.toggleProvider("codex", all)
	if !f.allowsProvider("codex") || !f.allowsProvider("cursor") || f.allowsProvider("opencode-go") {
		t.Fatalf("adding a provider should keep the earlier choice, got %q", f.Providers)
	}
	f = f.toggleProvider("opencode-go", all)
	if f.Providers != "" {
		t.Fatalf("selecting every provider returns to all, got %q", f.Providers)
	}
}

func TestCalendarProviderColorsAreDistinct(t *testing.T) {
	providers := []string{"codex", "cursor", "openrouter", "opencode-go", "agy-tui", "trae-cn", "workbuddy", "workbuddy-ai", "qoder"}
	seenLight := map[[3]uint8]string{}
	seenDark := map[[3]uint8]string{}
	for _, p := range providers {
		light, dark := calendarProviderPalette(p)
		if other, ok := seenLight[light]; ok {
			t.Errorf("%s and %s share the light color %v", p, other, light)
		}
		if other, ok := seenDark[dark]; ok {
			t.Errorf("%s and %s share the dark color %v", p, other, dark)
		}
		seenLight[light] = p
		seenDark[dark] = p
	}
	for _, p := range []string{"codex", "cursor", "openrouter"} {
		light, dark := calendarProviderPalette(p)
		baseLight, baseDark := providerAccentPalette(p)
		if light != baseLight || dark != baseDark {
			t.Errorf("%s should keep its usual color", p)
		}
	}
}

func TestBuildCalendarMonthGrid(t *testing.T) {
	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	month := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	cal := BuildCalendarMonth(nil, now, month, 80)
	if len(cal.Weeks) != calendarWeekRows {
		t.Fatalf("weeks = %d", len(cal.Weeks))
	}
	first := cal.Weeks[0][0]
	if !first.Date.Equal(time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("grid should start on Monday Nov 30, got %v", first.Date)
	}
	if first.InMonth {
		t.Fatalf("Nov 30 should be out of month")
	}
	dec1 := cal.Weeks[0][1]
	if !dec1.InMonth || dec1.Date.Day() != 1 {
		t.Fatalf("expected Dec 1 in month, got %+v", dec1)
	}
	today := findCalendarDay(t, cal, 2026, time.December, 22)
	if !today.Today {
		t.Fatalf("Dec 22 should be marked today")
	}
	last := cal.Weeks[calendarWeekRows-1][6]
	if last.Date.Before(time.Date(2027, 1, 10, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("six-week grid should cover into January, got %v", last.Date)
	}
}

func TestCalendarDayTooltipPutsCycleFactsOnSeparateLines(t *testing.T) {
	now := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	day := CalendarDay{
		Date: time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC),
		Active: []CalendarWindow{{
			AccountName:        "ChatGPT",
			WindowName:         "7 days",
			Remaining:          90,
			Used:               10,
			ResetsAt:           time.Date(2026, 12, 25, 3, 30, 0, 0, time.UTC),
			HasPrediction:      true,
			ProjectedRemaining: 87,
		}},
	}
	tip := calendarDayTooltip(RenderModel{Lang: "zh", Now: now, PercentMode: "remaining"}, day)
	lines := strings.Split(tip, "\n")
	want := []string{"12月23日 周三", "ChatGPT · 7d", "剩 90%", "重置 12/25 03:30", "预计重置时剩 87%"}
	if len(lines) != len(want) {
		t.Fatalf("tooltip lines = %#v, want %#v", lines, want)
	}
	for i := range want {
		if lines[i] != want[i] {
			t.Fatalf("tooltip line %d = %q, want %q\nfull:\n%s", i, lines[i], want[i], tip)
		}
	}
}
