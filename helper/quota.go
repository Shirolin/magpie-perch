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
	"strings"
	"sync"
	"time"
)

const (
	defaultMagpiePort = 3425
	keptTimeout       = 5 * time.Second
	liveTimeout       = 35 * time.Second
)

// QuotaWindow models one usage/rate-limit window returned by Magpie's /v1/magpie/quotas API.
type QuotaWindow struct {
	Name      string  `json:"name"`
	Used      float64 `json:"used"`
	Remaining float64 `json:"remaining"`
	ResetsAt  string  `json:"resetsAt,omitempty"`
	Unlimited bool    `json:"unlimited,omitempty"`
	Credits   bool    `json:"credits,omitempty"`
	Display   string  `json:"display,omitempty"`
	Amount    float64 `json:"amount,omitempty"`
	Limit     float64 `json:"limit,omitempty"`
	Unit      string  `json:"unit,omitempty"`
	Text      bool    `json:"text,omitempty"`
	Aside     bool    `json:"aside,omitempty"`
	Free      bool    `json:"free,omitempty"`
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
	Pin          string             `json:"pin,omitempty"`
	Balance      string             `json:"balance,omitempty"`
	BalanceSplit []BalanceSplitItem `json:"balanceSplit,omitempty"`
	Windows      []QuotaWindow      `json:"windows"`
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

// HasPercentBar reports whether a window has a genuine 0..100 percentage bar.
// Per brief: text/balance/unlimited windows must never synthesize a fake progress bar.
func (w QuotaWindow) HasPercentBar() bool {
	if w.Text || w.Unlimited {
		return false
	}
	return true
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

// PrimaryWindows returns main display windows (non-aside first, falling back to first aside).
func PrimaryWindows(a AccountQuota, maxCount int) []QuotaWindow {
	if maxCount <= 0 {
		maxCount = 3
	}
	var main []QuotaWindow
	for _, w := range a.Windows {
		if !w.Aside {
			main = append(main, w)
		}
	}
	if len(main) == 0 && len(a.Windows) > 0 {
		// For balance accounts (e.g. OpenRouter), balance is already the headline;
		// keep aside windows only when there is no balance string.
		if a.Kind == "balance" && strings.TrimSpace(a.Balance) != "" {
			return nil
		}
		main = append(main, a.Windows[0])
	}
	if len(main) > maxCount {
		return main[:maxCount]
	}
	return main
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

// FormatResetCountdown formats resetsAt as concise countdown like "↻ 59m", "↻ 2h15m", "↻ 6d".
func FormatResetCountdown(resetsAt string, now time.Time, lang string) string {
	t, ok := ParseRFC3339(resetsAt)
	if !ok {
		return ""
	}
	d := t.Sub(now)
	if d <= 0 {
		return tr(lang, "↻ 即将重置", "↻ resets soon")
	}
	if d >= 24*time.Hour {
		days := int(math.Floor(d.Hours() / 24))
		remHours := int(math.Floor(d.Hours())) % 24
		if days < 7 && remHours > 0 {
			return fmt.Sprintf("↻ %dd%dh", days, remHours)
		}
		return fmt.Sprintf("↻ %dd", days)
	}
	if d >= time.Hour {
		h := int(d.Hours())
		m := int(d.Minutes()) % 60
		if m == 0 {
			return fmt.Sprintf("↻ %dh", h)
		}
		return fmt.Sprintf("↻ %dh%dm", h, m)
	}
	mins := max(1, int(math.Ceil(d.Minutes())))
	return fmt.Sprintf("↻ %dm", mins)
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
		return tr(lang, fmt.Sprintf("%dm前", int(d.Minutes())), fmt.Sprintf("%dm ago", int(d.Minutes())))
	case d < 24*time.Hour:
		return tr(lang, fmt.Sprintf("%dh前", int(d.Hours())), fmt.Sprintf("%dh ago", int(d.Hours())))
	default:
		return tr(lang, fmt.Sprintf("%dd前", int(d.Hours()/24)), fmt.Sprintf("%dd ago", int(d.Hours()/24)))
	}
}

// ShortWindowLabel compacts common window titles for clean aligned rows.
func ShortWindowLabel(name, lang string) string {
	s := strings.TrimSpace(name)
	low := strings.ToLower(s)
	switch {
	case low == "5 hours" || low == "5h" || strings.Contains(low, "5 hour"):
		return "5h"
	case low == "7 days" || low == "weekly" || low == "week" || strings.Contains(low, "7 day"):
		return "7d"
	case low == "month" || low == "monthly" || strings.Contains(low, "30 day"):
		return tr(lang, "月度", "Monthly")
	case low == "total credits":
		return tr(lang, "总积分", "Total credits")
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
