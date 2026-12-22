package main

import (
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
	if cal.HasData || len(cal.Windows) != 0 {
		t.Fatalf("expected no calendar windows, got %+v", cal.Windows)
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
