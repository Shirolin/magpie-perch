package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	defaultMagpiePort = 3425
	keptTimeout       = 5 * time.Second
	liveTimeout       = 35 * time.Second
)

// WindowRouted models the gateway-routed usage inside WindowHolds.
type WindowRouted struct {
	Calls     int64   `json:"calls,omitempty"`
	Tokens    int64   `json:"tokens,omitempty"`
	CacheRead int64   `json:"cacheRead,omitempty"`
	Cost      float64 `json:"cost,omitempty"`
}

// WindowHolds models Magpie's estimated window capacity / routed usage.
type WindowHolds struct {
	Tokens int64         `json:"tokens,omitempty"`
	Cost   float64       `json:"cost,omitempty"`
	Priced bool          `json:"priced,omitempty"`
	Used   float64       `json:"used,omitempty"`
	Routed *WindowRouted `json:"routed,omitempty"`
	Since  string        `json:"since,omitempty"`
}

// WindowSpend models Magpie's estimated spend for percentage-only windows.
type WindowSpend struct {
	Cost     float64 `json:"cost,omitempty"`
	PerM     float64 `json:"perM,omitempty"`
	Used     float64 `json:"used,omitempty"`
	Readings int     `json:"readings,omitempty"`
	Calls    int64   `json:"calls,omitempty"`
	Sure     string  `json:"sure,omitempty"`
	Since    string  `json:"since,omitempty"`
}

// ResetCredits models banked rate-limit reset cards reported by Magpie.
type ResetCredits struct {
	Available int    `json:"available,omitempty"`
	Count     int    `json:"count,omitempty"`
	ExpiresAt string `json:"expiresAt,omitempty"`
}

// Total returns the effective number of banked reset cards.
func (r *ResetCredits) Total() int {
	if r == nil {
		return 0
	}
	if r.Available > 0 {
		return r.Available
	}
	return r.Count
}

// QuotaWindow models one usage/rate-limit window returned by Magpie's /v1/magpie/quotas API.
type QuotaWindow struct {
	Name         string       `json:"name"`
	Used         float64      `json:"used"`
	Remaining    float64      `json:"remaining"`
	ResetsAt     string       `json:"resetsAt,omitempty"`
	StartsAt     string       `json:"startsAt,omitempty"`
	Period       int64        `json:"period,omitempty"`
	NotReadSince string       `json:"notReadSince,omitempty"`
	Unlimited    bool         `json:"unlimited,omitempty"`
	Credits      bool         `json:"credits,omitempty"`
	Display      string       `json:"display,omitempty"`
	Amount       float64      `json:"amount,omitempty"`
	Limit        float64      `json:"limit,omitempty"`
	Unit         string       `json:"unit,omitempty"`
	Pool         string       `json:"pool,omitempty"`
	RunsOutAt    string       `json:"runsOutAt,omitempty"`
	RunsOut      float64      `json:"runsOut,omitempty"`
	Outlasts     float64      `json:"outlasts,omitempty"`
	Balance      *float64     `json:"balance,omitempty"`
	BalanceText  string       `json:"balanceText,omitempty"`
	Marker       *float64     `json:"marker,omitempty"`
	Holds        *WindowHolds `json:"holds,omitempty"`
	Spend        *WindowSpend `json:"spend,omitempty"`
	Text         bool         `json:"text,omitempty"`
	Aside        bool         `json:"aside,omitempty"`
	Free         bool         `json:"free,omitempty"`
}

// BalanceSplitItem models optional breakdown notes on balance accounts (e.g. OpenRouter).
type BalanceSplitItem struct {
	Label string `json:"label,omitempty"`
	Text  string `json:"text,omitempty"`
	Error string `json:"error,omitempty"`
}

// AccountQuota models one entry in data[] from /v1/magpie/quotas.
type AccountQuota struct {
	Provider     string             `json:"provider"`
	Name         string             `json:"name"`
	Kind         string             `json:"kind"`
	Plan         string             `json:"plan,omitempty"`
	User         string             `json:"user,omitempty"`
	Alias        string             `json:"alias,omitempty"`
	Seat         string             `json:"seat,omitempty"`
	From         string             `json:"from,omitempty"`
	Pin          string             `json:"pin,omitempty"`
	Balance      string             `json:"balance,omitempty"`
	BalanceSplit []BalanceSplitItem `json:"balanceSplit,omitempty"`
	Windows      []QuotaWindow      `json:"windows"`
	Resets       *ResetCredits      `json:"resets,omitempty"`
	Until        string             `json:"until,omitempty"`
	Renew        string             `json:"renew,omitempty"`
	SignInEnds   string             `json:"signInEnds,omitempty"`
	Error        string             `json:"error,omitempty"`
	ReadError    string             `json:"readError,omitempty"`
	ReadAt       string             `json:"readAt,omitempty"`
	AsOf         string             `json:"asOf,omitempty"`
	LastServedAt string             `json:"lastServedAt,omitempty"`
	Last         bool               `json:"last,omitempty"`
}

// StableKey returns the canonical stable key used for visibility/order config.
func (a AccountQuota) StableKey() string {
	if s := strings.TrimSpace(a.Pin); s != "" {
		return s
	}
	prov := strings.ToLower(strings.TrimSpace(a.Provider))
	if u := strings.TrimSpace(a.User); u != "" {
		return prov + "/" + strings.ToLower(u)
	}
	if n := strings.TrimSpace(a.Name); n != "" {
		return prov + "/" + strings.ToLower(n)
	}
	return prov
}

// DisplayTitle returns the friendly account title ("Name" or fallback "Provider").
func (a AccountQuota) DisplayTitle() string {
	if s := strings.TrimSpace(a.Name); s != "" {
		return s
	}
	if s := strings.TrimSpace(a.Provider); s != "" {
		return strings.ToUpper(s[:1]) + s[1:]
	}
	return "Unknown"
}

// CompactDisplayTitle trims trailing parenthetical source/variant suffixes
// (e.g. "Antigravity (agy TUI)" -> "Antigravity") so narrow HUD rows avoid ugly
// "(a..." truncation. The full DisplayTitle stays in tooltips and expanded drawers.
func (a AccountQuota) CompactDisplayTitle() string {
	full := a.DisplayTitle()
	for _, sep := range []string{" (", "（", "("} {
		if idx := strings.LastIndex(full, sep); idx > 0 {
			tail := strings.TrimSpace(full[idx:])
			if strings.HasSuffix(tail, ")") || strings.HasSuffix(tail, "）") {
				head := strings.TrimSpace(full[:idx])
				if utf8.RuneCountInString(head) >= 3 {
					return head
				}
			}
		}
	}
	return full
}

// ShortErrorReason returns a concise single-line sanitized reason for failed quota reads.
func (a AccountQuota) ShortErrorReason(lang string) string {
	raw := strings.TrimSpace(a.Error)
	if raw == "" {
		return ""
	}
	// Collapse whitespace/newlines into single spaces.
	fields := strings.Fields(raw)
	clean := strings.Join(fields, " ")
	runes := []rune(clean)
	if len(runes) > 56 {
		return string(runes[:55]) + "…"
	}
	return clean
}

// HasPercentBar reports whether a window has a genuine 0..100 percentage bar.
// Per brief: text/balance/unlimited/notReadSince windows must never synthesize a fake progress bar.
func (w QuotaWindow) HasPercentBar() bool {
	if w.Text || w.Unlimited || w.Balance != nil || strings.TrimSpace(w.NotReadSince) != "" {
		return false
	}
	return true
}

// IsNotReadSinceReset reports whether the window reset has passed since the last reading.
func (w QuotaWindow) IsNotReadSinceReset() bool {
	return strings.TrimSpace(w.NotReadSince) != ""
}

// ClampedUsed returns used percentage clamped to [0, 100].
func (w QuotaWindow) ClampedUsed() float64 {
	return math.Max(0, math.Min(100, w.Used))
}

// ClampedRemaining returns remaining percentage clamped to [0, 100].
func (w QuotaWindow) ClampedRemaining() float64 {
	if w.Remaining == 0 && w.Used > 0 && w.Used < 100 {
		return math.Max(0, math.Min(100, 100-w.Used))
	}
	return math.Max(0, math.Min(100, w.Remaining))
}

// StaleTimestamp returns the timestamp string indicating stale/cached reading when applicable.
func (a AccountQuota) StaleTimestamp() string {
	if strings.TrimSpace(a.AsOf) != "" {
		return strings.TrimSpace(a.AsOf)
	}
	if strings.TrimSpace(a.ReadError) != "" && strings.TrimSpace(a.ReadAt) != "" {
		return strings.TrimSpace(a.ReadAt)
	}
	return ""
}

// PrimaryWindows returns main display windows aligned with Magpie's trayWindows rule:
// 1) non-aside primary windows first;
// 2) if none (e.g. Antigravity whose shared pools are all aside), keep all counted shared-pool aside windows;
// 3) otherwise fall back to the first window (except balance accounts that already headline Balance).
func PrimaryWindows(a AccountQuota, maxCount int) []QuotaWindow {
	if maxCount <= 0 {
		maxCount = 3
	}
	hasAside := false
	for _, w := range a.Windows {
		if w.Aside {
			hasAside = true
			break
		}
	}
	if !hasAside {
		if len(a.Windows) > maxCount {
			return a.Windows[:maxCount]
		}
		return a.Windows
	}
	main := make([]QuotaWindow, 0, min(len(a.Windows), maxCount))
	for _, w := range a.Windows {
		if !w.Aside {
			main = append(main, w)
		}
	}
	if len(main) == 0 && len(a.Windows) > 0 {
		// For balance accounts (e.g. OpenRouter), balance is already the headline;
		// keep aside windows only in the detail drawer when there is a balance string.
		if a.Kind == "balance" && strings.TrimSpace(a.Balance) != "" {
			return nil
		}
		// Keep counted shared-pool aside windows (e.g. Antigravity Gemini / Claude & GPT pools).
		for _, w := range a.Windows {
			if strings.TrimSpace(w.Pool) != "" && !w.Text && !w.Unlimited && w.Balance == nil {
				main = append(main, w)
			}
		}
		if len(main) == 0 {
			main = append(main, a.Windows[0])
		}
	}
	if len(main) > maxCount {
		return main[:maxCount]
	}
	return main
}

// SecondaryWindows returns aside or overflow windows not shown in PrimaryWindows,
// suitable for the expandable detail drawer (e.g. Cursor Grok Bot, Free usage +$70.74, WorkBuddy breakdown).
func SecondaryWindows(a AccountQuota, primaryLimit int) []QuotaWindow {
	if len(a.Windows) == 0 {
		return nil
	}
	primary := PrimaryWindows(a, primaryLimit)
	shown := make(map[string]int, len(primary))
	for _, w := range primary {
		shown[strings.ToLower(strings.TrimSpace(w.Name))]++
	}
	var out []QuotaWindow
	for _, w := range a.Windows {
		key := strings.ToLower(strings.TrimSpace(w.Name))
		if shown[key] > 0 {
			shown[key]--
			continue
		}
		// Skip generic "Total" mirror when primary windows already break down the pools.
		if key == "total" && len(primary) >= 2 && w.Aside {
			continue
		}
		out = append(out, w)
	}
	return out
}

// MaskIdentifier privacy-masks an email or username for safe HUD display / screen sharing.
func MaskIdentifier(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" || strings.EqualFold(s, "signed in") {
		return ""
	}
	if at := strings.Index(s, "@"); at > 0 && at < len(s)-1 {
		local := []rune(s[:at])
		domain := s[at+1:]
		if len(local) <= 2 {
			return string(local[:1]) + "*@" + domain
		}
		return string(local[:2]) + "…@" + domain
	}
	runes := []rune(s)
	if len(runes) <= 4 {
		return s
	}
	if len(runes) <= 10 {
		return string(runes[:2]) + "…" + string(runes[len(runes)-2:])
	}
	return string(runes[:3]) + "…" + string(runes[len(runes)-2:])
}

// AccountSubtitle returns a concise disambiguation label when multiple accounts share
// the same provider, or when an account carries a user alias or remote Magpie source.
func AccountSubtitle(a AccountQuota, all []AccountQuota) string {
	if alias := strings.TrimSpace(a.Alias); alias != "" && !strings.EqualFold(alias, a.DisplayTitle()) {
		return alias
	}
	if from := strings.TrimSpace(a.From); from != "" {
		return "@" + from
	}
	prov := strings.ToLower(strings.TrimSpace(a.Provider))
	sameProvider := 0
	for _, other := range all {
		if strings.ToLower(strings.TrimSpace(other.Provider)) == prov {
			sameProvider++
		}
	}
	return accountSubtitleForCount(a, sameProvider)
}

// accountSubtitleForCount finishes AccountSubtitle once the caller already
// knows how many accounts share this provider.
func accountSubtitleForCount(a AccountQuota, sameProvider int) string {
	if alias := strings.TrimSpace(a.Alias); alias != "" && !strings.EqualFold(alias, a.DisplayTitle()) {
		return alias
	}
	if from := strings.TrimSpace(a.From); from != "" {
		return "@" + from
	}
	if sameProvider >= 2 {
		if masked := MaskIdentifier(a.User); masked != "" {
			return masked
		}
	}
	return ""
}

// FormatTokenCount formats large token counts compactly like "891K", "12.4M", "1.2B".
func FormatTokenCount(n int64) string {
	if n <= 0 {
		return "0"
	}
	switch {
	case n >= 1_000_000_000:
		return fmt.Sprintf("%.1fB", float64(n)/1_000_000_000)
	case n >= 1_000_000:
		return fmt.Sprintf("%.1fM", float64(n)/1_000_000)
	case n >= 1_000:
		return fmt.Sprintf("%.0fK", float64(n)/1_000)
	default:
		return fmt.Sprintf("%d", n)
	}
}

// FormatAccountCostSummary builds a concise one-line routed usage/cost summary from
// holds or spend data across the account's windows for the expandable detail drawer.
func FormatAccountCostSummary(a AccountQuota, lang string) string {
	for _, w := range a.Windows {
		if w.Holds != nil && w.Holds.Routed != nil && (w.Holds.Routed.Calls > 0 || w.Holds.Routed.Tokens > 0 || w.Holds.Routed.Cost > 0) {
			r := w.Holds.Routed
			parts := []string{ShortWindowLabel(w.Name, lang)}
			if r.Calls > 0 {
				parts = append(parts, tr(lang, fmt.Sprintf("%d次", r.Calls), fmt.Sprintf("%d calls", r.Calls)))
			}
			if r.Tokens > 0 {
				parts = append(parts, FormatTokenCount(r.Tokens)+" tok")
			}
			if r.Cost > 0.005 {
				parts = append(parts, fmt.Sprintf("~$%.2f", r.Cost))
			}
			return strings.Join(parts, " · ")
		}
	}
	for _, w := range a.Windows {
		if w.Spend != nil && (w.Spend.Cost > 0.005 || w.Spend.Calls > 0) {
			parts := []string{ShortWindowLabel(w.Name, lang)}
			if w.Spend.Calls > 0 {
				parts = append(parts, tr(lang, fmt.Sprintf("%d次", w.Spend.Calls), fmt.Sprintf("%d calls", w.Spend.Calls)))
			}
			if w.Spend.Cost > 0.005 {
				parts = append(parts, tr(lang, fmt.Sprintf("估算 ~$%.2f", w.Spend.Cost), fmt.Sprintf("est. ~$%.2f", w.Spend.Cost)))
			}
			return strings.Join(parts, " · ")
		}
	}
	return ""
}

// FormatExpiryCountdown formats runsOutAt when a credit package expires before or without a reset.
func FormatExpiryCountdown(runsOutAt, resetsAt string, now time.Time, lang string) (string, bool) {
	exp, ok := ParseRFC3339(runsOutAt)
	if !ok {
		return "", false
	}
	if rt, hasReset := ParseRFC3339(resetsAt); hasReset && !exp.Before(rt) {
		return "", false
	}
	d := exp.Sub(now)
	if d <= 0 {
		return tr(lang, "即将过期", "expiring"), true
	}
	return tr(lang, FormatDurationCompact(d)+"过期", FormatDurationCompact(d)+" exp"), true
}

// AccountIndexEntry is a sanitized, PII-free summary written for the settings page.
type AccountIndexEntry struct {
	Pin      string `json:"pin"`
	Provider string `json:"provider"`
	Name     string `json:"name"`
	Plan     string `json:"plan,omitempty"`
	Kind     string `json:"kind"`
}

// AccountIndexFile is persisted to accounts-index.json so the plugin settings page can
// show an up-to-date account visibility list without violating iframe sandbox rules.
type AccountIndexFile struct {
	UpdatedAt string              `json:"updatedAt"`
	Accounts  []AccountIndexEntry `json:"accounts"`
}

func BuildSanitizedIndex(accounts []AccountQuota, now time.Time) AccountIndexFile {
	entries := make([]AccountIndexEntry, 0, len(accounts))
	for _, a := range accounts {
		entries = append(entries, AccountIndexEntry{
			Pin:      a.StableKey(),
			Provider: a.Provider,
			Name:     a.DisplayTitle(),
			Plan:     a.Plan,
			Kind:     a.Kind,
		})
	}
	return AccountIndexFile{
		UpdatedAt: now.UTC().Format(time.RFC3339),
		Accounts:  entries,
	}
}

// FilterAccountsWithQuotaData drops accounts Magpie's tray panel cannot draw:
// it keeps only those with balance, error, or at least one usage window.
func FilterAccountsWithQuotaData(accounts []AccountQuota) []AccountQuota {
	out := make([]AccountQuota, 0, len(accounts))
	for _, a := range accounts {
		if len(a.Windows) > 0 || strings.TrimSpace(a.Balance) != "" || strings.TrimSpace(a.Error) != "" {
			out = append(out, a)
		}
	}
	return out
}

// FilterAndSortAccounts applies hiddenAccounts and accountOrder (by StableKey / pin).
func FilterAndSortAccounts(accounts []AccountQuota, hidden []string, order []string) []AccountQuota {
	hiddenSet := make(map[string]struct{}, len(hidden))
	for _, k := range hidden {
		if t := strings.TrimSpace(k); t != "" {
			hiddenSet[t] = struct{}{}
		}
	}
	out := make([]AccountQuota, 0, len(accounts))
	for _, a := range accounts {
		if _, skip := hiddenSet[a.StableKey()]; skip {
			continue
		}
		out = append(out, a)
	}
	if len(order) > 0 && len(out) > 1 {
		rank := make(map[string]int, len(order))
		for i, k := range order {
			rank[strings.TrimSpace(k)] = i
		}
		sort.SliceStable(out, func(i, j int) bool {
			ri, oki := rank[out[i].StableKey()]
			rj, okj := rank[out[j].StableKey()]
			switch {
			case oki && okj:
				return ri < rj
			case oki != okj:
				return oki
			default:
				return false
			}
		})
	}
	return out
}

// FilterAndSortAccountsByProvider follows Magpie's tray panel visibility (panelUsageHidden,
// by provider id) and its Usage page order (usageOrder, by provider id), keeping the
// original order within one provider and placing unranked providers last.
func FilterAndSortAccountsByProvider(accounts []AccountQuota, hiddenProviders, providerOrder []string) []AccountQuota {
	hidden := make(map[string]struct{}, len(hiddenProviders))
	for _, p := range hiddenProviders {
		if k := strings.ToLower(strings.TrimSpace(p)); k != "" {
			hidden[k] = struct{}{}
		}
	}
	out := make([]AccountQuota, 0, len(accounts))
	for _, a := range accounts {
		if _, skip := hidden[strings.ToLower(strings.TrimSpace(a.Provider))]; skip {
			continue
		}
		out = append(out, a)
	}
	if len(providerOrder) > 0 && len(out) > 1 {
		rank := make(map[string]int, len(providerOrder))
		for i, p := range providerOrder {
			if k := strings.ToLower(strings.TrimSpace(p)); k != "" {
				if _, exists := rank[k]; !exists {
					rank[k] = i
				}
			}
		}
		sort.SliceStable(out, func(i, j int) bool {
			ri, oki := rank[strings.ToLower(strings.TrimSpace(out[i].Provider))]
			rj, okj := rank[strings.ToLower(strings.TrimSpace(out[j].Provider))]
			switch {
			case oki && okj:
				return ri < rj
			case oki != okj:
				return oki
			default:
				return false
			}
		})
	}
	return out
}

// TightestWindow describes the most constrained quota window for the tray tooltip.
type TightestWindow struct {
	AccountName string
	WindowName  string
	Used        float64
	Remaining   float64
	ResetsAt    string
	HasWindow   bool
}

// FindTightestWindow picks the window with highest Used% across visible accounts.
func FindTightestWindow(accounts []AccountQuota, lang string) TightestWindow {
	var best TightestWindow
	for _, a := range accounts {
		if a.Error != "" {
			continue
		}
		for _, w := range PrimaryWindows(a, 4) {
			if !w.HasPercentBar() {
				continue
			}
			used := w.ClampedUsed()
			if !best.HasWindow || used > best.Used {
				best = TightestWindow{
					AccountName: a.DisplayTitle(),
					WindowName:  ShortWindowLabel(w.Name, lang),
					Used:        used,
					Remaining:   w.ClampedRemaining(),
					ResetsAt:    w.ResetsAt,
					HasWindow:   true,
				}
			}
		}
	}
	return best
}

// QuotaAlert describes a threshold-crossing alert ready to be shown as a desktop notification.
type QuotaAlert struct {
	Key      string
	Title    string
	Body     string
	Critical bool
}

// EvaluateQuotaAlerts tracks per-window over-threshold state and returns notifications for
// newly crossed windows. The first call (prev == nil) seeds state without alerting so startup
// stays quiet. mode is "off" | "warn" | "critical".
func EvaluateQuotaAlerts(prev map[string]bool, accounts []AccountQuota, hidden []string, warnPct int, mode, lang string) (map[string]bool, []QuotaAlert) {
	if mode != "warn" && mode != "critical" {
		return nil, nil
	}
	if warnPct <= 0 {
		warnPct = 80
	}
	seed := prev == nil
	next := make(map[string]bool)
	var alerts []QuotaAlert
	for _, a := range FilterAndSortAccounts(accounts, hidden, nil) {
		if strings.TrimSpace(a.Error) != "" {
			continue
		}
		for _, w := range PrimaryWindows(a, 4) {
			if !w.HasPercentBar() {
				continue
			}
			key := a.StableKey() + "|" + strings.ToLower(strings.TrimSpace(w.Name))
			used := w.ClampedUsed()
			over := false
			if mode == "critical" {
				over = used >= 100
			} else {
				over = used >= float64(warnPct)
			}
			next[key] = over
			if seed || !over || prev[key] {
				continue
			}
			label := ShortWindowLabel(w.Name, lang)
			critical := used >= 100
			title := tr(lang, "栖木 · 额度提醒", "Perch · Quota alert")
			body := tr(lang,
				fmt.Sprintf("%s · %s 已用 %.0f%%（剩余 %.0f%%）", a.DisplayTitle(), label, used, w.ClampedRemaining()),
				fmt.Sprintf("%s · %s used %.0f%% (%.0f%% left)", a.DisplayTitle(), label, used, w.ClampedRemaining()))
			if critical {
				title = tr(lang, "栖木 · 额度用尽", "Perch · Quota exhausted")
				body = tr(lang,
					fmt.Sprintf("%s · %s 已用尽（剩余 0%%）", a.DisplayTitle(), label),
					fmt.Sprintf("%s · %s exhausted (0%% left)", a.DisplayTitle(), label))
			}
			alerts = append(alerts, QuotaAlert{
				Key:      "magpie-perch-alert-" + key,
				Title:    title,
				Body:     body,
				Critical: critical,
			})
		}
	}
	return next, alerts
}

// ResetAlert describes a quota window that has just renewed, for the notch's
// reset card (codenotch's reset_alert).
type ResetAlert struct {
	Provider string
	Title    string
	Subtitle string
	Status   string
	Next     string
}

func resetTimelineChanged(prev, cur string) bool {
	if prev == "" || cur == "" || prev == cur {
		return false
	}
	pt, pok := ParseRFC3339(prev)
	ct, cok := ParseRFC3339(cur)
	if pok && cok {
		d := ct.Sub(pt)
		if d < 0 {
			d = -d
		}
		return d >= time.Minute
	}
	return true
}

// EvaluateResetAlerts tracks each quota window's previous reading and reports
// windows that renewed after at least 10% use. The first call seeds state
// quietly.
func EvaluateResetAlerts(prev map[string]resetWindowTrack, accounts []AccountQuota, hidden []string, lang string, now time.Time) (map[string]resetWindowTrack, []ResetAlert) {
	seed := prev == nil
	next := make(map[string]resetWindowTrack)
	var alerts []ResetAlert
	for _, a := range FilterAndSortAccounts(accounts, hidden, nil) {
		if strings.TrimSpace(a.Error) != "" {
			continue
		}
		for _, w := range PrimaryWindows(a, 4) {
			if !w.HasPercentBar() || w.Unlimited || w.IsNotReadSinceReset() {
				continue
			}
			key := a.StableKey() + "|" + strings.ToLower(strings.TrimSpace(w.Name))
			used := w.ClampedUsed()
			cur := resetWindowTrack{Used: used, ResetsAt: strings.TrimSpace(w.ResetsAt), HasRead: true}
			next[key] = cur
			if seed {
				continue
			}
			p, ok := prev[key]
			if !ok || !p.HasRead || p.Used < 10 {
				continue
			}
			timeline := resetTimelineChanged(p.ResetsAt, cur.ResetsAt) && used <= 25
			dropped := used <= p.Used-10 && used <= 15
			if !timeline && !dropped {
				continue
			}
			label := ShortWindowLabel(w.Name, lang)
			title := tr(lang,
				fmt.Sprintf("%s 已重置", a.DisplayTitle()),
				fmt.Sprintf("%s renewed", a.DisplayTitle()))
			subtitle := tr(lang,
				fmt.Sprintf("%s 限额已重置", label),
				fmt.Sprintf("%s limit renewed", label))
			status := tr(lang,
				fmt.Sprintf("额度可用 · %.0f%%", used),
				fmt.Sprintf("Quota available · %.0f%%", used))
			nextText := ""
			if cd := FormatResetCountdownText(w.ResetsAt, now, lang); cd != "" {
				nextText = tr(lang, "下次重置 · ", "Next reset · ") + cd
			}
			alerts = append(alerts, ResetAlert{
				Provider: strings.ToLower(strings.TrimSpace(a.Provider)),
				Title:    title,
				Subtitle: subtitle,
				Status:   status,
				Next:     nextText,
			})
		}
	}
	return next, alerts
}

// BuildTrayTooltip formats the system tray hover tooltip.
func BuildTrayTooltip(connected bool, accounts []AccountQuota, now time.Time, lang string) string {
	if !connected {
		return tr(lang, "栖木 · Magpie 未运行", "Perch · Magpie is not running")
	}
	t := FindTightestWindow(accounts, lang)
	if !t.HasWindow {
		return tr(lang,
			fmt.Sprintf("栖木 · %d 个账号在线", len(accounts)),
			fmt.Sprintf("Perch · %d accounts online", len(accounts)))
	}
	tip := tr(lang,
		fmt.Sprintf("栖木 · %s %s 剩 %.0f%%", t.AccountName, t.WindowName, t.Remaining),
		fmt.Sprintf("Perch · %s %s %.0f%% left", t.AccountName, t.WindowName, t.Remaining))
	if rs := FormatResetCountdown(t.ResetsAt, now, lang); rs != "" {
		tip += " (" + rs + ")"
	}
	// Windows NOTIFYICONDATA.szTip limit is 127 UTF-16 chars; keep concise.
	runes := []rune(tip)
	if len(runes) > 120 {
		return string(runes[:119]) + "…"
	}
	return tip
}

// ParseRFC3339 parses both RFC3339Nano and RFC3339 timestamps.
func ParseRFC3339(raw string) (time.Time, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return time.Time{}, false
	}
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t, true
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, true
	}
	return time.Time{}, false
}

// FormatResetCountdownText formats resetsAt without a leading glyph so UI views
// can pair it with a crisp vector reset icon.
func FormatResetCountdownText(resetsAt string, now time.Time, lang string) string {
	t, ok := ParseRFC3339(resetsAt)
	if !ok {
		return ""
	}
	d := t.Sub(now)
	if d <= 0 {
		return tr(lang, "即将重置", "resets soon")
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
		return fmt.Sprintf("%dh%dm", h, m)
	}
	mins := max(1, int(math.Ceil(d.Minutes())))
	return fmt.Sprintf("%dm", mins)
}

// FormatResetCountdown formats resetsAt as concise countdown like "↻ 59m", "↻ 2h15m", "↻ 6d".
func FormatResetCountdown(resetsAt string, now time.Time, lang string) string {
	txt := FormatResetCountdownText(resetsAt, now, lang)
	if txt == "" {
		return ""
	}
	return "↻ " + txt
}

// FormatAgeShort formats elapsed time since a past timestamp (e.g. "刚刚", "3m前", "2h前").
func FormatAgeShort(raw string, now time.Time, lang string) string {
	t, ok := ParseRFC3339(raw)
	if !ok {
		return ""
	}
	d := now.Sub(t)
	if d < 0 {
		d = 0
	}
	switch {
	case d < time.Minute:
		return tr(lang, "刚刚", "just now")
	case d < time.Hour:
		m := strconv.Itoa(int(d.Minutes()))
		if lang == "en" {
			return m + "m ago"
		}
		return m + "m前"
	case d < 24*time.Hour:
		h := strconv.Itoa(int(d.Hours()))
		if lang == "en" {
			return h + "h ago"
		}
		return h + "h前"
	default:
		days := strconv.Itoa(int(d.Hours() / 24))
		if lang == "en" {
			return days + "d ago"
		}
		return days + "d前"
	}
}

// ShortWindowLabel compacts common window titles for clean aligned rows.
func ShortWindowLabel(name, lang string) string {
	s := strings.TrimSpace(name)
	low := strings.ToLower(s)
	if idx := strings.LastIndex(low, "·"); idx >= 0 {
		prefix := strings.TrimSpace(s[:idx])
		suffix := ShortWindowLabel(strings.TrimSpace(s[idx+len("·"):]), lang)
		if prefix != "" && suffix != "" {
			pl := strings.ToLower(prefix)
			switch {
			case pl == "gemini":
				prefix = "Gem"
			case strings.Contains(pl, "claude") && strings.Contains(pl, "gpt"):
				prefix = "C&G"
			case pl == "claude":
				prefix = "Cld"
			default:
				pr := []rune(prefix)
				if len(pr) > 4 {
					prefix = string(pr[:3])
				}
			}
			return prefix + " " + suffix
		}
	}
	switch {
	case low == "5 hours" || low == "5h" || strings.Contains(low, "5 hour"):
		return "5h"
	case low == "24 hours" || low == "24h" || low == "daily" || low == "1 day":
		return "24h"
	case low == "7 days" || low == "weekly" || low == "week" || strings.Contains(low, "7 day"):
		return "7d"
	case low == "month" || low == "monthly" || strings.Contains(low, "30 day"):
		return tr(lang, "月度", "Monthly")
	case low == "total credits":
		return tr(lang, "总积分", "Total credits")
	case low == "extra credits":
		return tr(lang, "赠积分", "Extra credits")
	case low == "credits":
		return tr(lang, "积分", "Credits")
	case low == "cursor models":
		return "Cursor"
	case low == "other models":
		return tr(lang, "其他模型", "Other models")
	case low == "free models":
		return tr(lang, "免费额度", "Free models")
	case low == "free usage":
		return tr(lang, "赠送", "Free usage")
	}
	runes := []rune(s)
	if len(runes) > 9 {
		return string(runes[:8]) + "…"
	}
	return s
}

// MicroWindowLabel returns an ultra-compact 2–4 char label for Numbers/Ring micro-slots.
func MicroWindowLabel(name, lang string) string {
	s := strings.TrimSpace(name)
	low := strings.ToLower(s)
	if idx := strings.LastIndex(low, "·"); idx >= 0 {
		prefix := strings.TrimSpace(s[:idx])
		suffix := MicroWindowLabel(strings.TrimSpace(s[idx+len("·"):]), lang)
		pr := []rune(prefix)
		if len(pr) > 1 && suffix != "" {
			return strings.ToUpper(string(pr[:1])) + "·" + suffix
		}
	}
	switch {
	case low == "5 hours" || low == "5h" || strings.Contains(low, "5 hour"):
		return "5h"
	case low == "24 hours" || low == "24h" || low == "daily" || low == "1 day":
		return "1d"
	case low == "7 days" || low == "weekly" || low == "week" || strings.Contains(low, "7 day"):
		return "7d"
	case low == "month" || low == "monthly" || strings.Contains(low, "30 day"):
		return tr(lang, "月", "mo")
	case low == "cursor models":
		return "Cur"
	case low == "other models":
		return tr(lang, "其他", "Oth")
	case low == "grok bot":
		return "Grok"
	case low == "total credits" || low == "credits":
		return tr(lang, "积分", "Cr")
	case low == "extra credits":
		return tr(lang, "赠", "Ex")
	}
	runes := []rune(ShortWindowLabel(name, lang))
	if len(runes) > 4 {
		return string(runes[:4])
	}
	return string(runes)
}

// RequestLogEntry records one HTTP call made by the helper (credential-free, PII-free).
type RequestLogEntry struct {
	Time       string `json:"time"`
	Path       string `json:"path"`
	Mode       string `json:"mode"` // "poll-kept" | "manual-refresh" | "manual-kept" | "hello"
	Status     int    `json:"status,omitempty"`
	DurationMs int64  `json:"durationMs"`
	Error      string `json:"error,omitempty"`
}

// RequestLogger appends JSONL lines to a log file when configured.
type RequestLogger struct {
	mu   sync.Mutex
	path string
}

func NewRequestLogger(path string) *RequestLogger {
	return &RequestLogger{path: strings.TrimSpace(path)}
}

func (l *RequestLogger) Log(entry RequestLogEntry) {
	if l == nil || l.path == "" {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	_ = os.MkdirAll(filepath.Dir(l.path), 0o700)
	f, err := os.OpenFile(l.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	if b, err := json.Marshal(entry); err == nil {
		_, _ = f.Write(append(b, '\n'))
	}
}

// QuotasClient talks to Magpie's local loopback HTTP gateway.
type QuotasClient struct {
	BaseURL string
	HTTP    *http.Client
	Logger  *RequestLogger
}

func NewQuotasClient(port int, logger *RequestLogger) *QuotasClient {
	if port <= 0 || port >= 65536 {
		port = defaultMagpiePort
	}
	return &QuotasClient{
		BaseURL: fmt.Sprintf("http://127.0.0.1:%d", port),
		HTTP:    &http.Client{},
		Logger:  logger,
	}
}

type quotasEnvelope struct {
	Object string         `json:"object"`
	Data   []AccountQuota `json:"data"`
}

var ErrGatewayOffline = errors.New("magpie gateway unreachable")

// FetchKept calls GET /v1/magpie/quotas?kept=1 for routine background polling.
func (c *QuotasClient) FetchKept(ctx context.Context) ([]AccountQuota, error) {
	tctx, cancel := context.WithTimeout(ctx, keptTimeout)
	defer cancel()
	return c.fetchQuotas(tctx, "/v1/magpie/quotas?kept=1", "poll-kept")
}

// DistinctProviders returns the distinct, non-empty providers in accounts.
func DistinctProviders(accounts []AccountQuota) []string {
	seen := map[string]bool{}
	var out []string
	for _, a := range accounts {
		p := strings.TrimSpace(a.Provider)
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

// RefreshLive triggers Magpie's per-card live reads on an explicit manual
// refresh. Calling Magpie's card refresh for each provider (rather than
// relying on GET /quotas or a single whole-page refresh) also reads providers
// Magpie only reads when asked, such as agy-tui. The refreshed cards are then
// read from the kept snapshot.
func (c *QuotasClient) RefreshLive(ctx context.Context, providers []string) ([]AccountQuota, error) {
	tctx, cancel := context.WithTimeout(ctx, liveTimeout)
	defer cancel()

	buildPaths := func(list []string) []string {
		var out []string
		seen := map[string]bool{}
		for _, provider := range list {
			p := strings.TrimSpace(provider)
			if p == "" || seen[p] {
				continue
			}
			seen[p] = true
			out = append(out, "/v1/magpie/quotas/refresh?provider="+url.QueryEscape(p))
		}
		return out
	}
	paths := buildPaths(providers)
	if len(paths) == 0 {
		// Refresh clicked before the first kept poll populated the provider list.
		// Discover providers from the cached snapshot; a provider-less refresh
		// skips read-when-asked cards such as agy-tui.
		if accounts, err := c.fetchQuotas(tctx, "/v1/magpie/quotas?kept=1", "manual-kept"); err == nil {
			paths = buildPaths(DistinctProviders(accounts))
		}
	}
	if len(paths) == 0 {
		paths = append(paths, "/v1/magpie/quotas/refresh")
	}
	var wg sync.WaitGroup
	for _, path := range paths {
		wg.Add(1)
		go func(path string) {
			defer wg.Done()
			_ = c.postRefresh(tctx, path)
		}(path)
	}
	wg.Wait()

	return c.fetchQuotas(tctx, "/v1/magpie/quotas?kept=1", "manual-kept")
}

func (c *QuotasClient) postRefresh(ctx context.Context, path string) error {
	start := time.Now()
	base := strings.TrimRight(c.BaseURL, "/")
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "MagpiePerch/0.1")

	httpClient := c.HTTP
	if httpClient == nil {
		httpClient = &http.Client{}
	}
	resp, err := httpClient.Do(req)
	dur := time.Since(start).Milliseconds()
	if err != nil {
		c.Logger.Log(RequestLogEntry{
			Time:       start.UTC().Format(time.RFC3339),
			Path:       path,
			Mode:       "manual-refresh",
			DurationMs: dur,
			Error:      "unreachable",
		})
		return fmt.Errorf("%w: %v", ErrGatewayOffline, err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 8<<20))

	c.Logger.Log(RequestLogEntry{
		Time:       start.UTC().Format(time.RFC3339),
		Path:       path,
		Mode:       "manual-refresh",
		Status:     resp.StatusCode,
		DurationMs: dur,
	})
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("magpie %s: HTTP %d", path, resp.StatusCode)
	}
	return nil
}

func (c *QuotasClient) fetchQuotas(ctx context.Context, path string, mode string) ([]AccountQuota, error) {
	start := time.Now()
	base := strings.TrimRight(c.BaseURL, "/")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+path, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "MagpiePerch/0.1")

	httpClient := c.HTTP
	if httpClient == nil {
		httpClient = &http.Client{}
	}

	resp, err := httpClient.Do(req)
	dur := time.Since(start).Milliseconds()
	if err != nil {
		c.Logger.Log(RequestLogEntry{
			Time:       start.UTC().Format(time.RFC3339),
			Path:       path,
			Mode:       mode,
			DurationMs: dur,
			Error:      "unreachable",
		})
		return nil, fmt.Errorf("%w: %v", ErrGatewayOffline, err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		c.Logger.Log(RequestLogEntry{
			Time:       start.UTC().Format(time.RFC3339),
			Path:       path,
			Mode:       mode,
			Status:     resp.StatusCode,
			DurationMs: dur,
			Error:      "read_failed",
		})
		return nil, err
	}

	c.Logger.Log(RequestLogEntry{
		Time:       start.UTC().Format(time.RFC3339),
		Path:       path,
		Mode:       mode,
		Status:     resp.StatusCode,
		DurationMs: dur,
	})

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("magpie %s: HTTP %d", path, resp.StatusCode)
	}

	var env quotasEnvelope
	if err := json.Unmarshal(body, &env); err != nil {
		return nil, fmt.Errorf("magpie %s: invalid json: %w", path, err)
	}
	return env.Data, nil
}
