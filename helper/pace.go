package main

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

// PaceZone classifies how fast a quota window is burning relative to its reset window.
type PaceZone string

const (
	PaceNone     PaceZone = ""
	PaceSurplus  PaceZone = "surplus"  // Plenty left near reset ("use it or lose it")
	PaceOnTrack  PaceZone = "on-track" // Projected to stay comfortably under limit
	PaceWarning  PaceZone = "warning"  // Projected 85..100% or crossed static warn threshold
	PaceHot      PaceZone = "hot"      // Projected >100%; will run out before reset
	PaceDepleted PaceZone = "depleted" // Exhausted (>=100% used)
)

// WindowPace holds the time-normalized burn analysis for one quota window.
type WindowPace struct {
	HasPace            bool
	Span               time.Duration
	ElapsedRatio       float64 // [0, 1] share of the window elapsed
	RemainingTimeRatio float64 // [0, 1] share of the window left
	EvenUsed           float64 // [0, 100] used% under even burn
	EvenRemaining      float64 // [0, 100] remaining% under even burn
	ProjectedUsed      float64 // projected used% at reset under current burn rate
	DeltaPct           float64 // remaining - evenRemaining (>0 reserve, <0 behind)
	RunsOutIn          time.Duration
	Zone               PaceZone
}

// InferWindowSpan deduces the nominal duration of a rolling quota window.
// Prefers explicit Period or (ResetsAt - StartsAt) when Magpie provides them,
// then falls back to name-based span detection with resetsAt sanity checks.
func InferWindowSpan(w QuotaWindow, now time.Time) time.Duration {
	return inferWindowSpan(w, now, ParseRFC3339)
}

func inferWindowSpan(w QuotaWindow, now time.Time, parse func(string) (time.Time, bool)) time.Duration {
	if w.Period > 0 {
		return time.Duration(w.Period) * time.Second
	}
	if st, ok1 := parse(w.StartsAt); ok1 {
		if rt, ok2 := parse(w.ResetsAt); ok2 && rt.After(st) {
			return rt.Sub(st)
		}
	}
	raw := strings.ToLower(strings.TrimSpace(w.Name))
	// Strip pool prefix like "gemini · 5 hours" -> "5 hours"
	if idx := strings.LastIndex(raw, "·"); idx >= 0 {
		raw = strings.TrimSpace(raw[idx+len("·"):])
	}
	var span time.Duration
	switch {
	case raw == "5h" || raw == "5 hours" || strings.Contains(raw, "5 hour"):
		span = 5 * time.Hour
	case raw == "24h" || raw == "1d" || raw == "daily" || raw == "day" || raw == "today" ||
		strings.Contains(raw, "24 hour") || strings.Contains(raw, "1 day"):
		span = 24 * time.Hour
	case raw == "7d" || raw == "7 days" || raw == "weekly" || raw == "week" || strings.Contains(raw, "7 day"):
		span = 7 * 24 * time.Hour
	case raw == "month" || raw == "monthly" || raw == "30d" || raw == "30 days" ||
		strings.Contains(raw, "30 day") || strings.Contains(raw, "billing"):
		span = 30 * 24 * time.Hour
	default:
		return 0
	}

	if resetsAt, ok := parse(w.ResetsAt); ok {
		rem := resetsAt.Sub(now)
		if rem <= 0 {
			return 0
		}
		// Calendar months can be up to 31 days.
		if span == 30*24*time.Hour && rem > span && rem <= 31*24*time.Hour+time.Hour {
			span = 31 * 24 * time.Hour
		}
		if rem > span+span/10 {
			return 0
		}
	}
	return span
}

// ComputePace computes burn pace relative to the window's reset timeline.
// Guards against noise right after reset (<1% elapsed or <1m) and non-percentage windows.
func ComputePace(w QuotaWindow, now time.Time, warnPct int) WindowPace {
	return computePace(w, now, warnPct, ParseRFC3339)
}

func computePace(w QuotaWindow, now time.Time, warnPct int, parse func(string) (time.Time, bool)) WindowPace {
	if warnPct <= 0 {
		warnPct = 80
	}
	if w.Text || w.Unlimited || strings.TrimSpace(w.NotReadSince) != "" {
		return WindowPace{}
	}
	used := w.ClampedUsed()
	rem := w.ClampedRemaining()
	if used >= 100 && !w.Credits {
		return WindowPace{Zone: PaceDepleted}
	}
	resetsAt, ok := parse(w.ResetsAt)
	if !ok {
		return WindowPace{}
	}
	remTime := resetsAt.Sub(now)
	if remTime <= 0 {
		return WindowPace{}
	}
	span := inferWindowSpan(w, now, parse)
	if span <= 0 {
		return WindowPace{}
	}
	elapsed := span - remTime
	if elapsed < time.Minute {
		return WindowPace{}
	}
	elapsedRatio := float64(elapsed) / float64(span)
	if elapsedRatio < 0.01 || elapsedRatio >= 1.0 {
		return WindowPace{}
	}

	evenUsed := elapsedRatio * 100
	evenRem := 100 - evenUsed
	projected := used / elapsedRatio
	delta := rem - evenRem

	wp := WindowPace{
		HasPace:            true,
		Span:               span,
		ElapsedRatio:       elapsedRatio,
		RemainingTimeRatio: 1 - elapsedRatio,
		EvenUsed:           evenUsed,
		EvenRemaining:      evenRem,
		ProjectedUsed:      projected,
		DeltaPct:           delta,
	}

	switch {
	case used >= 100:
		wp.Zone = PaceDepleted
	case projected > 100 && used >= 12:
		wp.Zone = PaceHot
		// Estimate ETA until remaining hits 0 at current average burn rate.
		ratePerSec := used / elapsed.Seconds()
		if ratePerSec > 0 {
			etaSec := rem / ratePerSec
			eta := time.Duration(etaSec * float64(time.Second))
			if eta < time.Minute {
				eta = time.Minute
			}
			if eta < remTime {
				wp.RunsOutIn = eta
			}
		}
	case elapsedRatio >= 0.75 && rem >= 65:
		wp.Zone = PaceSurplus
	case (projected >= 85 && used >= 12) || used >= float64(warnPct):
		wp.Zone = PaceWarning
	default:
		wp.Zone = PaceOnTrack
	}
	return wp
}

// PaceTickRatio returns the [0, 1] horizontal position for the pace tick mark on a progress bar.
// Under "remaining" mode, the bar shrinks from 100% -> 0%, so the even-pace mark sits at (1 - elapsedRatio).
// Under "used" mode, the bar grows from 0% -> 100%, so the even-pace mark sits at elapsedRatio.
func PaceTickRatio(p WindowPace, percentMode string) (float64, bool) {
	if !p.HasPace {
		return 0, false
	}
	pos := p.RemainingTimeRatio
	if percentMode == "used" {
		pos = p.ElapsedRatio
	}
	if pos < 0.02 || pos > 0.98 {
		return 0, false
	}
	return pos, true
}

// FormatDurationCompact formats a positive duration concisely like "42m", "1h08m", "2d5h", "6d".
func FormatDurationCompact(d time.Duration) string {
	if d <= 0 {
		return "0m"
	}
	if d >= 24*time.Hour {
		days := int(math.Floor(d.Hours() / 24))
		remHours := int(math.Floor(d.Hours())) % 24
		if days < 7 && remHours > 0 {
			return fmt.Sprintf("%dd%dh", days, remHours)
		}
		return fmt.Sprintf("%dd", days)
	}
	if d >= time.Hour {
		h := int(d.Hours())
		m := int(d.Minutes()) % 60
		if m == 0 {
			return fmt.Sprintf("%dh", h)
		}
		return fmt.Sprintf("%dh%02dm", h, m)
	}
	mins := max(1, int(math.Ceil(d.Minutes())))
	return fmt.Sprintf("%dm", mins)
}

// FormatRunsOutETA formats the projected depletion countdown concisely for pairing with a vector icon.
func FormatRunsOutETA(d time.Duration, lang string) string {
	if d <= 0 {
		return ""
	}
	return FormatDurationCompact(d)
}

// FormatPaceSummary returns a short human-readable pace verdict for card subtitles / detail drawers.
func FormatPaceSummary(p WindowPace, lang string) string {
	if !p.HasPace {
		return ""
	}
	switch p.Zone {
	case PaceHot:
		if p.RunsOutIn > 0 {
			return tr(lang,
				"超速 · 预计 "+FormatDurationCompact(p.RunsOutIn)+" 耗尽",
				"Burning fast · out in "+FormatDurationCompact(p.RunsOutIn))
		}
		return tr(lang, "消耗偏快 · 预计提前耗尽", "Burning fast · runs out early")
	case PaceWarning:
		return tr(lang,
			fmt.Sprintf("偏快 · 预计末期 %.0f%%", math.Min(100, p.ProjectedUsed)),
			fmt.Sprintf("Tight · ~%.0f%% by reset", math.Min(100, p.ProjectedUsed)))
	case PaceSurplus:
		return tr(lang,
			fmt.Sprintf("富余 +%.0f%% · 临重置可放心用", p.DeltaPct),
			fmt.Sprintf("Surplus +%.0f%% · use before reset", p.DeltaPct))
	case PaceOnTrack:
		if p.DeltaPct >= 8 {
			return tr(lang,
				fmt.Sprintf("稳健 · 余量 +%.0f%%", p.DeltaPct),
				fmt.Sprintf("On pace · +%.0f%% reserve", p.DeltaPct))
		}
		return tr(lang, "节奏平稳 · 可持续至重置", "On pace · lasts until reset")
	default:
		return ""
	}
}

// FormatPaceVerdictCompact returns a crisp CodexBar-style right-column verdict
// describing deficit/reserve and forecast without repeating the remaining%.
func FormatPaceVerdictCompact(p WindowPace, lang string) string {
	if !p.HasPace {
		return ""
	}
	switch p.Zone {
	case PaceHot:
		deficit := math.Max(0, -p.DeltaPct)
		if p.RunsOutIn > 0 {
			if deficit >= 1 {
				return tr(lang,
					fmt.Sprintf("超支 %.0f%% · %s耗尽", deficit, FormatDurationCompact(p.RunsOutIn)),
					fmt.Sprintf("%.0f%% deficit · out in %s", deficit, FormatDurationCompact(p.RunsOutIn)))
			}
			return tr(lang,
				"预计 "+FormatDurationCompact(p.RunsOutIn)+" 耗尽",
				"Out in "+FormatDurationCompact(p.RunsOutIn))
		}
		return tr(lang,
			fmt.Sprintf("超支 %.0f%% · 提前耗尽", deficit),
			fmt.Sprintf("%.0f%% deficit · runs out early", deficit))
	case PaceWarning:
		return tr(lang,
			fmt.Sprintf("偏快 · 末期约 %.0f%%", math.Min(100, p.ProjectedUsed)),
			fmt.Sprintf("Tight · ~%.0f%% at reset", math.Min(100, p.ProjectedUsed)))
	case PaceSurplus:
		return tr(lang,
			fmt.Sprintf("富余 +%.0f%% · 可放心用", p.DeltaPct),
			fmt.Sprintf("%.0f%% in reserve · use it", p.DeltaPct))
	case PaceOnTrack:
		if p.DeltaPct >= 8 {
			return tr(lang,
				fmt.Sprintf("富余 +%.0f%% · 稳健", p.DeltaPct),
				fmt.Sprintf("%.0f%% in reserve · on pace", p.DeltaPct))
		}
		return tr(lang, "平稳 · 可持续至重置", "On pace · lasts until reset")
	default:
		return ""
	}
}

// ComputeDailyTarget calculates the CodexBar-style daily budget for a monthly window:
// remaining% divided by remaining local calendar days until reset (counting today and
// any partial reset day, min 1; an exact midnight reset does not add an extra day).
func ComputeDailyTarget(w QuotaWindow, now time.Time) (pctPerDay float64, daysLeft int, ok bool) {
	if w.Text || w.Unlimited || w.Balance != nil || w.IsNotReadSinceReset() || w.ClampedUsed() >= 100 {
		return 0, 0, false
	}
	resetsAt, parsed := ParseRFC3339(w.ResetsAt)
	if !parsed || !resetsAt.After(now) {
		return 0, 0, false
	}
	span := InferWindowSpan(w, now)
	if span < 27*24*time.Hour {
		return 0, 0, false
	}
	locNow := now.Local()
	locEnd := resetsAt.Local()
	startDay := time.Date(locNow.Year(), locNow.Month(), locNow.Day(), 0, 0, 0, 0, locNow.Location())
	endDay := time.Date(locEnd.Year(), locEnd.Month(), locEnd.Day(), 0, 0, 0, 0, locEnd.Location())
	days := int(math.Round(endDay.Sub(startDay).Hours() / 24))
	// Include partial reset day; exact midnight (00:00:00) finishes at the previous day's end.
	if locEnd.Hour() != 0 || locEnd.Minute() != 0 || locEnd.Second() != 0 {
		days++
	}
	if days < 1 {
		days = 1
	}
	rem := w.ClampedRemaining()
	return rem / float64(days), days, true
}

// FindMonthlyDailyTarget finds the first monthly primary window in an account with a valid daily target.
func FindMonthlyDailyTarget(a AccountQuota, now time.Time) (QuotaWindow, float64, int, bool) {
	for _, w := range PrimaryWindows(a, 4) {
		if perDay, days, ok := ComputeDailyTarget(w, now); ok {
			return w, perDay, days, true
		}
	}
	return QuotaWindow{}, 0, 0, false
}

// FormatResetAbsolute formats a reset timestamp as concise local wall-clock time,
// e.g. "04:33", "明天 04:33", "12/25 03:30" (zh) or "04:33", "Tom 04:33", "Dec 25 03:30" (en).
func FormatResetAbsolute(resetsAt string, now time.Time, lang string) string {
	t, ok := ParseRFC3339(resetsAt)
	if !ok {
		return ""
	}
	localT := t.Local()
	localNow := now.Local()
	if !t.After(now) {
		return tr(lang, "即将重置", "Resets soon")
	}
	y1, m1, d1 := localNow.Date()
	y2, m2, d2 := localT.Date()
	if y1 == y2 && m1 == m2 && d1 == d2 {
		return localT.Format("15:04")
	}
	tom := localNow.AddDate(0, 0, 1)
	ty, tm, td := tom.Date()
	if y2 == ty && m2 == tm && d2 == td {
		return tr(lang, "明 ", "Tom ") + localT.Format("15:04")
	}
	if lang == "en" {
		return localT.Format("Jan 2 15:04")
	}
	return localT.Format("1/2 15:04")
}

// MostUrgentWindow picks the most attention-worthy primary window of an account
// (used for rings card summary / burn-down sparkline selection).
func MostUrgentWindow(a AccountQuota, now time.Time, warnPct int) (QuotaWindow, WindowPace, bool) {
	wins := PrimaryWindows(a, 4)
	var bestW QuotaWindow
	var bestP WindowPace
	bestRank := -1
	for _, w := range wins {
		if !w.HasPercentBar() {
			continue
		}
		p := ComputePace(w, now, warnPct)
		rank := 0
		switch {
		case p.Zone == PaceHot:
			rank = 500000 - int(p.RunsOutIn.Minutes())
		case w.ClampedUsed() >= 100 && !w.Credits:
			rank = 400000
		case p.Zone == PaceWarning:
			rank = 300000 + int(w.ClampedUsed()*10)
		case p.Zone == PaceSurplus:
			rank = 200000 + int(p.DeltaPct*10)
		case p.HasPace:
			rank = 100000 + int(w.ClampedUsed()*10)
		default:
			rank = int(w.ClampedUsed() * 10)
		}
		if rank > bestRank {
			bestRank = rank
			bestW = w
			bestP = p
		}
	}
	return bestW, bestP, bestRank >= 0
}

type priorityRank struct {
	tier  int
	score float64 // lower comes first within same tier
}

func accountPriorityRank(a AccountQuota, now time.Time, warnPct int) priorityRank {
	if warnPct <= 0 {
		warnPct = 80
	}
	if strings.TrimSpace(a.Error) != "" {
		return priorityRank{tier: 2, score: 0}
	}
	if t, ok := ParseRFC3339(a.SignInEnds); ok && t.Sub(now) <= 7*24*time.Hour {
		return priorityRank{tier: 2, score: t.Sub(now).Seconds()}
	}

	wins := PrimaryWindows(a, 4)
	if len(wins) == 0 {
		return priorityRank{tier: 4, score: 0}
	}

	hasHot := false
	minRunsOut := time.Duration(math.MaxInt64)
	hasLow := false
	minRem := 101.0
	hasAttention := false
	hasSurplus := false
	minSurplusReset := time.Duration(math.MaxInt64)
	allDepleted := true
	countedBar := 0
	minDepletedReset := time.Duration(math.MaxInt64)

	for _, w := range wins {
		if strings.TrimSpace(w.NotReadSince) != "" {
			hasAttention = true
		}
		if t, ok := ParseRFC3339(w.RunsOutAt); ok && t.After(now) && t.Sub(now) <= 24*time.Hour {
			hasAttention = true
		}
		if !w.HasPercentBar() {
			continue
		}
		countedBar++
		used := w.ClampedUsed()
		rem := w.ClampedRemaining()
		if used < 100 || w.Credits {
			allDepleted = false
		} else if t, ok := ParseRFC3339(w.ResetsAt); ok && t.After(now) {
			if d := t.Sub(now); d < minDepletedReset {
				minDepletedReset = d
			}
		}

		p := ComputePace(w, now, warnPct)
		if p.Zone == PaceHot {
			hasHot = true
			eta := p.RunsOutIn
			if eta <= 0 {
				eta = 24 * time.Hour
			}
			if eta < minRunsOut {
				minRunsOut = eta
			}
		}
		if used >= float64(warnPct) && used < 100 {
			hasLow = true
			if rem < minRem {
				minRem = rem
			}
		}
		if p.Zone == PaceSurplus {
			hasSurplus = true
			if t, ok := ParseRFC3339(w.ResetsAt); ok && t.After(now) {
				if d := t.Sub(now); d < minSurplusReset {
					minSurplusReset = d
				}
			}
		}
	}

	switch {
	case hasHot:
		return priorityRank{tier: 0, score: minRunsOut.Seconds()}
	case hasLow:
		return priorityRank{tier: 1, score: minRem}
	case hasAttention:
		return priorityRank{tier: 2, score: 1}
	case hasSurplus:
		return priorityRank{tier: 3, score: minSurplusReset.Seconds()}
	case countedBar > 0 && allDepleted:
		return priorityRank{tier: 5, score: minDepletedReset.Seconds()}
	default:
		return priorityRank{tier: 4, score: 0}
	}
}

// SortAccountsByPriority returns a new slice ordered by urgency:
// 0: Burning fast (soonest ETA first)
// 1: Running low (lowest remaining% first)
// 2: Needs attention (error / sign-in expiring / stale reset)
// 3: Use it or lose it (surplus near reset, soonest reset first)
// 4: Healthy (preserves original order)
// 5: Exhausted (soonest reset first so user sees what recovers next)
func SortAccountsByPriority(accounts []AccountQuota, now time.Time, warnPct int) []AccountQuota {
	if len(accounts) <= 1 {
		return accounts
	}
	type ranked struct {
		acct AccountQuota
		rank priorityRank
	}
	items := make([]ranked, len(accounts))
	for i, a := range accounts {
		items[i] = ranked{acct: a, rank: accountPriorityRank(a, now, warnPct)}
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].rank.tier != items[j].rank.tier {
			return items[i].rank.tier < items[j].rank.tier
		}
		if items[i].rank.tier == 4 {
			return false
		}
		return items[i].rank.score < items[j].rank.score
	})
	out := make([]AccountQuota, len(items))
	for i, it := range items {
		out[i] = it.acct
	}
	return out
}
