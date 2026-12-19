package main

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestComputePaceZonesAndGuards(t *testing.T) {
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)

	// 1. Guard: just reset (<1% elapsed or <1m) must not emit noisy pace
	justReset := QuotaWindow{
		Name:      "5 hours",
		Used:      2,
		Remaining: 98,
		ResetsAt:  now.Add(4*time.Hour + 59*time.Minute + 30*time.Second).Format(time.RFC3339),
	}
	if p := ComputePace(justReset, now, 80); p.HasPace {
		t.Fatalf("expected no pace at 30s elapsed, got %+v", p)
	}

	// 2. Guard: NotReadSince must never emit pace or percent bar
	unread := QuotaWindow{
		Name:         "5 hours",
		Used:         0,
		Remaining:    100,
		ResetsAt:     now.Add(2 * time.Hour).Format(time.RFC3339),
		NotReadSince: now.Add(-10 * time.Minute).Format(time.RFC3339),
	}
	if unread.HasPercentBar() {
		t.Fatal("notReadSince window must not report HasPercentBar=true")
	}
	if p := ComputePace(unread, now, 80); p.HasPace {
		t.Fatalf("expected no pace on unread window, got %+v", p)
	}

	// 2b. Guard: small consumption right after start (e.g. 6% used at 3% elapsed) must not flash red PaceHot
	earlySmall := QuotaWindow{
		Name:      "5 hours",
		Used:      6,
		Remaining: 94,
		ResetsAt:  now.Add(4*time.Hour + 50*time.Minute).Format(time.RFC3339),
	}
	if esp := ComputePace(earlySmall, now, 80); !esp.HasPace || esp.Zone != PaceOnTrack {
		t.Fatalf("expected early 6%% used to stay PaceOnTrack (no false red), got %+v", esp)
	}

	// 3. Hot zone: 1h elapsed of 5h (20%), 50% used -> projected 250%, runs out in ~1h
	hot := QuotaWindow{
		Name:      "5 hours",
		Used:      50,
		Remaining: 50,
		ResetsAt:  now.Add(4 * time.Hour).Format(time.RFC3339),
	}
	hp := ComputePace(hot, now, 80)
	if !hp.HasPace || hp.Zone != PaceHot {
		t.Fatalf("expected PaceHot, got %+v", hp)
	}
	if hp.RunsOutIn < 55*time.Minute || hp.RunsOutIn > 65*time.Minute {
		t.Fatalf("expected ~1h RunsOutIn, got %v", hp.RunsOutIn)
	}
	// Tick ratio mirrors remaining vs used
	remTick, ok1 := PaceTickRatio(hp, "remaining")
	usedTick, ok2 := PaceTickRatio(hp, "used")
	if !ok1 || !ok2 || remTick < 0.79 || remTick > 0.81 || usedTick < 0.19 || usedTick > 0.21 {
		t.Fatalf("unexpected tick ratios: rem=%v used=%v", remTick, usedTick)
	}

	// 4. Surplus ("Use it or lose it"): 80% of 7d elapsed, still 80% remaining
	surplus := QuotaWindow{
		Name:      "7 days",
		Used:      20,
		Remaining: 80,
		ResetsAt:  now.Add(time.Duration(float64(7*24*time.Hour) * 0.20)).Format(time.RFC3339),
	}
	sp := ComputePace(surplus, now, 80)
	if !sp.HasPace || sp.Zone != PaceSurplus {
		t.Fatalf("expected PaceSurplus, got %+v", sp)
	}

	// 5. Pool prefix span inference ("Gemini · 5 hours")
	poolWin := QuotaWindow{
		Name:      "Gemini · 5 hours",
		Pool:      "Gemini",
		Used:      25,
		Remaining: 75,
		ResetsAt:  now.Add(2 * time.Hour).Format(time.RFC3339),
	}
	pp := ComputePace(poolWin, now, 80)
	if !pp.HasPace || pp.Span != 5*time.Hour || pp.Zone != PaceOnTrack {
		t.Fatalf("expected pool window 5h PaceOnTrack, got %+v", pp)
	}

	// 6. Explicit Period overrides name
	explicit := QuotaWindow{
		Name:      "Custom bucket",
		Period:    int64((10 * time.Hour).Seconds()),
		Used:      45,
		Remaining: 55,
		ResetsAt:  now.Add(5 * time.Hour).Format(time.RFC3339),
	}
	ep := ComputePace(explicit, now, 80)
	if !ep.HasPace || ep.Span != 10*time.Hour || ep.Zone != PaceWarning {
		t.Fatalf("expected explicit 10h PaceWarning (projected 90%%), got %+v", ep)
	}
}

func TestSortAccountsByPriorityOrdering(t *testing.T) {
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	accounts := []AccountQuota{
		{
			Provider: "healthy", Name: "Healthy", Pin: "healthy/1",
			Windows: []QuotaWindow{{Name: "7 days", Used: 20, Remaining: 80, ResetsAt: now.Add(5 * 24 * time.Hour).Format(time.RFC3339)}},
		},
		{
			Provider: "depleted", Name: "Depleted", Pin: "depleted/1",
			Windows: []QuotaWindow{{Name: "5 hours", Used: 100, Remaining: 0, ResetsAt: now.Add(2 * time.Hour).Format(time.RFC3339)}},
		},
		{
			Provider: "surplus", Name: "Surplus", Pin: "surplus/1",
			Windows: []QuotaWindow{{Name: "7 days", Used: 10, Remaining: 90, ResetsAt: now.Add(12 * time.Hour).Format(time.RFC3339)}},
		},
		{
			Provider: "erracct", Name: "ErrorAcct", Pin: "err/1",
			Error: "auth failed",
		},
		{
			Provider: "hot", Name: "Hot", Pin: "hot/1",
			Windows: []QuotaWindow{{Name: "5 hours", Used: 60, Remaining: 40, ResetsAt: now.Add(4 * time.Hour).Format(time.RFC3339)}},
		},
	}

	got := SortAccountsByPriority(accounts, now, 80)
	want := []string{"hot/1", "err/1", "surplus/1", "healthy/1", "depleted/1"}
	for i, w := range want {
		if got[i].Pin != w {
			t.Fatalf("priority[%d]: want %s, got %s", i, w, got[i].Pin)
		}
	}
}

func TestWindowLayeringPoolsAndMetadata(t *testing.T) {
	// Antigravity: all 4 shared pools have aside:true -> PrimaryWindows must keep all 4
	agy := AccountQuota{
		Provider: "agy-tui",
		Name:     "Antigravity",
		Pin:      "agy-tui/1",
		Windows: []QuotaWindow{
			{Name: "Gemini · 7 days", Pool: "Gemini", Aside: true, Used: 44, Remaining: 56},
			{Name: "Gemini · 5 hours", Pool: "Gemini", Aside: true, Used: 24, Remaining: 76},
			{Name: "Claude & GPT · 7 days", Pool: "Claude & GPT", Aside: true, Used: 10, Remaining: 90},
			{Name: "Claude & GPT · 5 hours", Pool: "Claude & GPT", Aside: true, Used: 0, Remaining: 100},
		},
	}
	if p := PrimaryWindows(agy, 4); len(p) != 4 {
		t.Fatalf("expected all 4 Antigravity pool windows preserved, got %d", len(p))
	}

	// Cursor: 2 primary + Grok Bot & Free usage in SecondaryWindows, generic Total omitted
	cursor := AccountQuota{
		Provider: "cursor",
		Name:     "Cursor",
		User:     "shirolin.com@gmail.com",
		Windows: []QuotaWindow{
			{Name: "Cursor Models", Used: 16, Remaining: 84},
			{Name: "Other Models", Used: 39, Remaining: 61},
			{Name: "Grok Bot", Used: 9, Remaining: 91, Aside: true},
			{Name: "Free usage", Display: "+$70.74 on us", Text: true, Aside: true},
			{Name: "Total", Used: 18, Remaining: 82, Aside: true},
		},
	}
	if p := PrimaryWindows(cursor, 4); len(p) != 2 {
		t.Fatalf("cursor primary want 2, got %d", len(p))
	}
	sec := SecondaryWindows(cursor, 4)
	if len(sec) != 2 || sec[0].Name != "Grok Bot" || sec[1].Name != "Free usage" {
		t.Fatalf("cursor secondary mismatch: %+v", sec)
	}

	// Multi-account disambiguation masks email only when duplicate provider exists
	if sub := AccountSubtitle(cursor, []AccountQuota{cursor}); sub != "" {
		t.Fatalf("single account should have empty subtitle, got %q", sub)
	}
	cursor2 := cursor
	cursor2.User = "work@corp.io"
	if sub := AccountSubtitle(cursor, []AccountQuota{cursor, cursor2}); sub != "sh…@gmail.com" {
		t.Fatalf("duplicate provider subtitle mismatch: got %q", sub)
	}

	// Holds / Spend cost summary formatting
	codex := AccountQuota{
		Provider: "codex",
		Name:     "ChatGPT",
		Windows: []QuotaWindow{{
			Name: "5 hours",
			Holds: &WindowHolds{
				Routed: &WindowRouted{Calls: 205, Tokens: 890667, Cost: 18.50},
			},
		}},
	}
	summary := FormatAccountCostSummary(codex, "zh")
	if !strings.Contains(summary, "205次") || !strings.Contains(summary, "891K tok") || !strings.Contains(summary, "$18.50") {
		t.Fatalf("unexpected cost summary: %q", summary)
	}
}

func TestHistoryStoreCycleResetDedupeAndPersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	hs := NewHistoryStore(path)
	t0 := time.Date(2026, 12, 18, 10, 0, 0, 0, time.UTC)
	reset1 := t0.Add(5 * time.Hour).Format(time.RFC3339)

	acct := func(rem float64, resetAt string) []AccountQuota {
		return []AccountQuota{{
			Provider: "codex",
			Name:     "ChatGPT",
			Pin:      "codex/1",
			Windows:  []QuotaWindow{{Name: "5 hours", Used: 100 - rem, Remaining: rem, ResetsAt: resetAt}},
		}}
	}

	hs.Record(acct(90, reset1), t0)
	// Within 5m with <1% delta should dedupe
	if changed := hs.Record(acct(89.6, reset1), t0.Add(1*time.Minute)); changed {
		t.Fatal("expected small delta within 5m to be deduplicated")
	}
	// >=1% drop appends
	if changed := hs.Record(acct(80, reset1), t0.Add(2*time.Minute)); !changed {
		t.Fatal("expected >=1% drop to record")
	}
	// Flush and reload
	hs.Flush()
	hs2 := NewHistoryStore(path)
	pts := hs2.Snapshot()[HistoryKey("codex/1", "5 hours")]
	if len(pts) != 2 || pts[0].R != 90 || pts[1].R != 80 {
		t.Fatalf("reloaded points mismatch: %+v", pts)
	}

	// Cycle reset (resetsAt moves forward by 5h) clears old cycle
	reset2 := t0.Add(10 * time.Hour).Format(time.RFC3339)
	hs2.Record(acct(100, reset2), t0.Add(5*time.Hour+1*time.Minute))
	ptsAfter := hs2.Snapshot()[HistoryKey("codex/1", "5 hours")]
	if len(ptsAfter) != 1 || ptsAfter[0].R != 100 {
		t.Fatalf("expected cycle reset to clear old points, got %+v", ptsAfter)
	}
}

func TestComputeWindowSizeAllStylesAndExpanded(t *testing.T) {
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	accts := []AccountQuota{{
		Provider: "codex",
		Name:     "ChatGPT",
		Pin:      "codex/1",
		Windows: []QuotaWindow{
			{Name: "5 hours", Used: 45, Remaining: 55, ResetsAt: now.Add(3 * time.Hour).Format(time.RFC3339)},
			{Name: "7 days", Used: 30, Remaining: 70, ResetsAt: now.Add(5 * 24 * time.Hour).Format(time.RFC3339)},
		},
	}}

	for _, style := range []string{"glass", "rings", "numbers", "tabs"} {
		base := RenderModel{
			Style:         style,
			ShowHeader:    true,
			ShowPaceMarks: true,
			ShowSparkline: true,
			Connected:     true,
			Now:           now,
			Accounts:      accts,
		}
		w1, h1 := ComputeWindowSize(base)
		if w1 < 240 || h1 < 60 {
			t.Fatalf("style %s collapsed size too small: %dx%d", style, w1, h1)
		}
		if style == "tabs" {
			if w1 != tabsWindowWidth {
				t.Fatalf("tabs width want %d, got %d", tabsWindowWidth, w1)
			}
			bal := base
			bal.Accounts = []AccountQuota{{
				Provider: "openrouter",
				Name:     "OpenRouter",
				Pin:      "openrouter/1",
				Kind:     "balance",
				Balance:  "$12.40",
				Windows: []QuotaWindow{{
					Name: "Free models", Aside: true, Remaining: 100, Used: 0,
					ResetsAt: now.Add(3 * time.Hour).Format(time.RFC3339),
				}},
			}}
			_, hBal := ComputeWindowSize(bal)
			if hBal >= h1 {
				t.Fatalf("tabs balance card should be shorter than a 2-window card: bal=%d sub=%d", hBal, h1)
			}
			continue
		}
		exp := base
		exp.ExpandedPin = "codex/1"
		w2, h2 := ComputeWindowSize(exp)
		if w2 != w1 || h2 <= h1 {
			t.Fatalf("style %s expanded should grow height: base=%dx%d exp=%dx%d", style, w1, h1, w2, h2)
		}
	}
}

func TestResolveSelectedAccountPrefersPinThenLast(t *testing.T) {
	accts := []AccountQuota{
		{Provider: "codex", Name: "ChatGPT", Pin: "codex/1"},
		{Provider: "cursor", Name: "Cursor", Pin: "cursor/1", Last: true},
	}
	if a, pin := ResolveSelectedAccount(accts, "codex/1"); pin != "codex/1" || a.Name != "ChatGPT" {
		t.Fatalf("explicit pin should win: %+v %q", a, pin)
	}
	if _, pin := ResolveSelectedAccount(accts, "missing"); pin != "cursor/1" {
		t.Fatalf("missing pin should fall back to last-routed, got %q", pin)
	}
	if _, pin := ResolveSelectedAccount(nil, "codex/1"); pin != "" {
		t.Fatalf("empty accounts should yield empty pin, got %q", pin)
	}
}

func TestCompactTitleDailyTargetAndBarColorMode(t *testing.T) {
	// 1. CompactDisplayTitle strips parenthetical runtime suffixes without hurting plain names
	agy := AccountQuota{Name: "Antigravity (agy TUI)", Provider: "agy-tui"}
	if got := agy.CompactDisplayTitle(); got != "Antigravity" {
		t.Fatalf("expected Antigravity, got %q", got)
	}
	zh := AccountQuota{Name: "WorkBuddy（体验版）", Provider: "workbuddy"}
	if got := zh.CompactDisplayTitle(); got != "WorkBuddy" {
		t.Fatalf("expected WorkBuddy, got %q", got)
	}
	plain := AccountQuota{Name: "OpenCode Go", Provider: "opencode-go"}
	if got := plain.CompactDisplayTitle(); got != "OpenCode Go" {
		t.Fatalf("expected OpenCode Go, got %q", got)
	}

	// 2. ShortErrorReason collapses newlines and caps long messages
	errAcct := AccountQuota{Error: "HTTP 401:\n  token   expired\tplease re-login via CLI command"}
	gotErr := errAcct.ShortErrorReason("en")
	if strings.Contains(gotErr, "\n") || strings.Contains(gotErr, "  ") || !strings.Contains(gotErr, "token expired") {
		t.Fatalf("unexpected short error: %q", gotErr)
	}

	// 3. Monthly DailyTarget (including exact midnight edge case)
	loc := time.FixedZone("UTC+8", 8*3600)
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, loc)
	monthWin := QuotaWindow{
		Name:      "Month",
		Used:      40,
		Remaining: 60,
		ResetsAt:  time.Date(2026, 12, 20, 12, 0, 0, 0, loc).Format(time.RFC3339),
	}
	perDay, days, ok := ComputeDailyTarget(monthWin, now)
	if !ok || days != 11 || perDay < 5.4 || perDay > 5.5 {
		t.Fatalf("monthly daily target mismatch: ok=%v days=%d perDay=%v", ok, days, perDay)
	}
	// Exact midnight reset does not add an extra calendar day
	midnightWin := monthWin
	midnightWin.ResetsAt = time.Date(2026, 12, 20, 0, 0, 0, 0, loc).Format(time.RFC3339)
	_, daysMid, okMid := ComputeDailyTarget(midnightWin, now)
	if !okMid || daysMid != 10 {
		t.Fatalf("exact midnight reset should be 10 days, got ok=%v days=%d", okMid, daysMid)
	}
	// 5h window is not a monthly daily target
	shortWin := QuotaWindow{Name: "5 hours", Used: 20, Remaining: 80, ResetsAt: now.Add(3 * time.Hour).Format(time.RFC3339)}
	if _, _, ok := ComputeDailyTarget(shortWin, now); ok {
		t.Fatal("5h window must not produce monthly daily target")
	}

	if got := normalizeStyleName("tabs"); got != "tabs" {
		t.Fatalf("tabs style normalize mismatch: %q", got)
	}

	// 4. BarColorMode normalization & override precedence
	cfg := DefaultConfig()
	if cfg.BarColorMode != "status" {
		t.Fatalf("default BarColorMode want status, got %q", cfg.BarColorMode)
	}
	cfg.UpdatedAt = 100
	st := WindowState{BarColorOverride: "provider", OverrideAt: 200}
	if got := EffectiveBarColorMode(cfg, st); got != "provider" {
		t.Fatalf("expected override provider, got %q", got)
	}
	cfg.UpdatedAt = 300
	if got := EffectiveBarColorMode(cfg, st); got != "status" {
		t.Fatalf("newer config should beat stale override, got %q", got)
	}

	// 5. Collapsed ring verdict hidden on quiet on-track or stale cards
	if showsCollapsedRingVerdict(WindowPace{HasPace: true, Zone: PaceOnTrack}, true, false) {
		t.Fatal("on-track ring card must stay quiet")
	}
	if showsCollapsedRingVerdict(WindowPace{HasPace: true, Zone: PaceHot}, true, true) {
		t.Fatal("stale ring card must not show hot pace verdict")
	}
	if !showsCollapsedRingVerdict(WindowPace{HasPace: true, Zone: PaceHot}, true, false) {
		t.Fatal("fresh hot ring card must show verdict")
	}
}
