package main

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestDiscoverMagpiePortPriority(t *testing.T) {
	tmp := t.TempDir()
	xdg := filepath.Join(tmp, "xdg")
	home := filepath.Join(tmp, "home")

	if err := os.MkdirAll(filepath.Join(xdg, "magpie"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(home, ".config", "magpie"), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(xdg, "magpie", "settings.json"), []byte(`{"port":4401}`), 0o644)
	_ = os.WriteFile(filepath.Join(home, ".config", "magpie", "settings.json"), []byte(`{"port":4402}`), 0o644)

	envWithXDG := func(k string) string {
		if k == "XDG_CONFIG_HOME" {
			return xdg
		}
		return ""
	}
	envEmpty := func(string) string { return "" }
	homeFn := func() (string, error) { return home, nil }

	// 1. Explicit config port wins
	if got := DiscoverMagpiePort(5555, envWithXDG, homeFn); got != 5555 {
		t.Fatalf("explicit port: want 5555, got %d", got)
	}
	// 2. XDG_CONFIG_HOME wins over ~/.config
	if got := DiscoverMagpiePort(0, envWithXDG, homeFn); got != 4401 {
		t.Fatalf("xdg port: want 4401, got %d", got)
	}
	// 3. ~/.config/magpie/settings.json fallback
	if got := DiscoverMagpiePort(0, envEmpty, homeFn); got != 4402 {
		t.Fatalf("home port: want 4402, got %d", got)
	}
	// 4. Default 3425 when neither exists
	if got := DiscoverMagpiePort(0, envEmpty, func() (string, error) { return filepath.Join(tmp, "missing"), nil }); got != 3425 {
		t.Fatalf("default port: want 3425, got %d", got)
	}
	// 5. gateway.json addr beats settings.json port, but explicit config port still wins
	_ = os.WriteFile(filepath.Join(home, ".config", "magpie", "gateway.json"), []byte(`{"addr":"127.0.0.1:4499"}`), 0o644)
	if got := DiscoverMagpiePort(0, envEmpty, homeFn); got != 4499 {
		t.Fatalf("gateway addr port: want 4499, got %d", got)
	}
	if got := DiscoverMagpiePort(5555, envEmpty, homeFn); got != 5555 {
		t.Fatalf("explicit port must beat gateway addr: want 5555, got %d", got)
	}
}

func TestLoadMagpiePrefsAndResolvedModes(t *testing.T) {
	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	dir := filepath.Join(home, ".config", "magpie")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	envEmpty := func(string) string { return "" }
	homeFn := func() (string, error) { return home, nil }

	// No settings.json yet -> defaults (system theme/lang, no accent, quotaLeft false)
	def := LoadMagpiePrefs(envEmpty, func() (string, error) { return filepath.Join(tmp, "missing"), nil })
	if !def.sameAs(defaultMagpiePrefs()) {
		t.Fatalf("missing settings should yield defaults, got %+v", def)
	}

	_ = os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{"quotaLeft":true,"theme":"dark","lang":"zh","accent":"#0D9488","uiFont":{"family":"LXGW Neo XiHei Plus","weight":400},"trayUsageEvery":5,"usageAlert":85,"usageOrder":["codex","cursor"],"panelUsageHidden":["openrouter"]}`), 0o644)
	prefs := LoadMagpiePrefs(envEmpty, homeFn)
	if !prefs.QuotaLeft || prefs.Theme != "dark" || prefs.Lang != "zh" || prefs.Accent != "#0d9488" || prefs.UIFontFamily != "LXGW Neo XiHei Plus" {
		t.Fatalf("unexpected loaded prefs: %+v", prefs)
	}
	if prefs.TrayUsageEvery != 5 || len(prefs.UsageOrder) != 2 || len(prefs.PanelUsageHidden) != 1 || prefs.PanelUsageHidden[0] != "openrouter" {
		t.Fatalf("unexpected follow prefs: %+v", prefs)
	}

	// Invalid theme/accent fall back safely
	_ = os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{"quotaLeft":false,"theme":"neon","lang":"fr","accent":"red","uiFont":{"family":"  \"bad,name\"  "}}`), 0o644)
	bad := LoadMagpiePrefs(envEmpty, homeFn)
	if bad.QuotaLeft || bad.Theme != "system" || bad.Lang != "system" || bad.Accent != "" || bad.UIFontFamily != "" || bad.TrayUsageEvery != 3 {
		t.Fatalf("invalid prefs should normalize: %+v", bad)
	}

	// Follow rules for poll interval and quota alerts
	if got := ResolveRefreshInterval(0, MagpiePrefs{TrayUsageEvery: 3}); got != 180 {
		t.Fatalf("follow interval 3m want 180s, got %d", got)
	}
	if got := ResolveRefreshInterval(0, MagpiePrefs{TrayUsageEvery: 30}); got != 1800 {
		t.Fatalf("follow interval 30m want 1800s, got %d", got)
	}
	if got := ResolveRefreshInterval(45, MagpiePrefs{TrayUsageEvery: 3}); got != 45 {
		t.Fatalf("explicit interval must win, got %d", got)
	}
	// Follow delegates to Magpie's own notifications; the helper must stay silent
	if got := OwnAlertMode("follow"); got != "off" {
		t.Fatalf("follow alerts must not use the helper engine, got %s", got)
	}
	if got := OwnAlertMode("warn"); got != "warn" {
		t.Fatalf("warn alerts should use the helper engine, got %s", got)
	}
	if got := OwnAlertMode("critical"); got != "critical" {
		t.Fatalf("critical alerts should use the helper engine, got %s", got)
	}

	// Provider-level visibility/order follows Magpie tray panel + Usage page order
	accounts := []AccountQuota{
		{Provider: "openrouter", Name: "OpenRouter"},
		{Provider: "cursor", Name: "Cursor"},
		{Provider: "codex", Name: "Codex A", Pin: "codex/a"},
		{Provider: "codex", Name: "Codex B", Pin: "codex/b"},
		{Provider: "workbuddy", Name: "WorkBuddy"},
	}
	filtered := FilterAndSortAccountsByProvider(accounts, []string{"openrouter", "workbuddy"}, []string{"codex", "cursor"})
	if len(filtered) != 3 || filtered[0].Pin != "codex/a" || filtered[1].Pin != "codex/b" || filtered[2].Name != "Cursor" {
		t.Fatalf("provider follow filter/order mismatch: %+v", filtered)
	}

	// percentMode follow reads quotaLeft; explicit overrides win
	if got := ResolvePercentMode("follow", MagpiePrefs{QuotaLeft: true}); got != "remaining" {
		t.Fatalf("follow+quotaLeft=true want remaining, got %s", got)
	}
	if got := ResolvePercentMode("follow", MagpiePrefs{QuotaLeft: false}); got != "used" {
		t.Fatalf("follow+quotaLeft=false want used, got %s", got)
	}
	if got := ResolvePercentMode("used", MagpiePrefs{QuotaLeft: true}); got != "used" {
		t.Fatalf("explicit used must win, got %s", got)
	}
	if got := ResolvePercentMode("remaining", MagpiePrefs{QuotaLeft: false}); got != "remaining" {
		t.Fatalf("explicit remaining must win, got %s", got)
	}

	// lang=system resolves through the OS locale; explicit prefs override it
	if got := resolveLangWithLocale("system", "zh-CN"); got != "zh" {
		t.Fatalf("system+zh-CN want zh, got %s", got)
	}
	if got := resolveLangWithLocale("system", "en-US"); got != "en" {
		t.Fatalf("system+en-US want en, got %s", got)
	}
	if got := resolveLangWithLocale("en", "zh-CN"); got != "en" {
		t.Fatalf("explicit en must win, got %s", got)
	}
	if got := resolveLangWithLocale("zh-TW", "en-US"); got != "zh-TW" {
		t.Fatalf("zh-TW should resolve to zh-TW, got %s", got)
	}
}

func TestQuotasClientRefreshLiveUsesGatewayRefresh(t *testing.T) {
	var mu sync.Mutex
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen = append(seen, r.Method+" "+r.URL.RequestURI())
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"object":"list","data":[{"provider":"codex","name":"ChatGPT","kind":"subscription","pin":"codex/a1","windows":[{"name":"5 hours","used":40,"remaining":60}]}]}`))
	}))

	logPath := filepath.Join(t.TempDir(), "requests.jsonl")
	client := &QuotasClient{
		BaseURL: srv.URL,
		HTTP:    srv.Client(),
		Logger:  NewRequestLogger(logPath),
	}

	gotKept, err := client.FetchKept(context.Background())
	if err != nil || len(gotKept) != 1 {
		t.Fatalf("FetchKept failed: err=%v len=%d", err, len(gotKept))
	}
	gotLive, err := client.RefreshLive(context.Background(), []string{"codex", "agy-tui", "codex"})
	if err != nil || len(gotLive) != 1 {
		t.Fatalf("RefreshLive failed: err=%v len=%d", err, len(gotLive))
	}

	mu.Lock()
	got := append([]string(nil), seen...)
	mu.Unlock()
	if len(got) != 4 || got[0] != "GET /v1/magpie/quotas?kept=1" || got[3] != "GET /v1/magpie/quotas?kept=1" {
		t.Fatalf("unexpected requests: %#v", got)
	}
	middle := []string{got[1], got[2]}
	sort.Strings(middle)
	if middle[0] != "POST /v1/magpie/quotas/refresh?provider=agy-tui" || middle[1] != "POST /v1/magpie/quotas/refresh?provider=codex" {
		t.Fatalf("unexpected refresh requests: %#v", got)
	}

	// Verify offline returns ErrGatewayOffline cleanly
	srv.Close()
	_, err = client.FetchKept(context.Background())
	if !errors.Is(err, ErrGatewayOffline) {
		t.Fatalf("expected ErrGatewayOffline after server close, got %v", err)
	}

	rawLog, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(rawLog)), "\n")
	if len(lines) != 5 {
		t.Fatalf("expected 5 log lines, got %d:\n%s", len(lines), string(rawLog))
	}
	if !strings.Contains(lines[0], `"mode":"poll-kept"`) || !strings.Contains(lines[0], `?kept=1`) {
		t.Fatalf("line 0 missing poll-kept: %s", lines[0])
	}
	manualRefresh, manualKept := 0, 0
	for _, line := range lines[1:4] {
		if strings.Contains(line, `"mode":"manual-refresh"`) {
			manualRefresh++
		} else if strings.Contains(line, `"mode":"manual-kept"`) {
			manualKept++
		}
	}
	if manualRefresh != 2 || manualKept != 1 {
		t.Fatalf("expected 2 manual-refresh and 1 manual-kept lines, got %d/%d:\n%s", manualRefresh, manualKept, string(rawLog))
	}
	if !strings.Contains(lines[4], `"error":"unreachable"`) {
		t.Fatalf("line 4 missing unreachable: %s", lines[4])
	}
}

func TestRefreshLiveDiscoversProvidersWhenListEmpty(t *testing.T) {
	var mu sync.Mutex
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen = append(seen, r.Method+" "+r.URL.RequestURI())
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"object":"list","data":[{"provider":"agy-tui","name":"Antigravity (agy TUI)","kind":"subscription","windows":[{"name":"7 days","used":48,"remaining":52}]}]}`))
	}))
	defer srv.Close()

	client := &QuotasClient{
		BaseURL: srv.URL,
		HTTP:    srv.Client(),
		Logger:  NewRequestLogger(filepath.Join(t.TempDir(), "requests.jsonl")),
	}
	if _, err := client.RefreshLive(context.Background(), nil); err != nil {
		t.Fatalf("RefreshLive failed: %v", err)
	}
	mu.Lock()
	got := append([]string(nil), seen...)
	mu.Unlock()
	want := []string{
		"GET /v1/magpie/quotas?kept=1",
		"POST /v1/magpie/quotas/refresh?provider=agy-tui",
		"GET /v1/magpie/quotas?kept=1",
	}
	if len(got) != len(want) {
		t.Fatalf("unexpected requests: %#v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("request %d = %q, want %q (all: %#v)", i, got[i], want[i], got)
		}
	}
}

func TestDistinctProviders(t *testing.T) {
	accounts := []AccountQuota{
		{Provider: "agy-tui"},
		{Provider: "agy-tui"},
		{Provider: "codex"},
		{Provider: " agy-cli "},
		{Provider: ""},
	}
	got := DistinctProviders(accounts)
	if len(got) != 3 || got[0] != "agy-cli" || got[1] != "agy-tui" || got[2] != "codex" {
		t.Fatalf("unexpected providers: %#v", got)
	}
}

func TestRealFixtureParsingAndEdgeSemantics(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "fixtures", "quotas.sample.json"))
	if err != nil {
		t.Fatalf("read real fixture: %v", err)
	}
	var env quotasEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatalf("unmarshal real fixture: %v", err)
	}
	if len(env.Data) != 9 {
		t.Fatalf("want 9 accounts in sample fixture, got %d", len(env.Data))
	}

	// Cursor has text:true window ("Free usage") and aside windows
	cursor := env.Data[0]
	if cursor.Provider != "cursor" {
		t.Fatalf("unexpected first account: %s", cursor.Provider)
	}
	var sawText bool
	for _, w := range cursor.Windows {
		if w.Text {
			sawText = true
			if w.HasPercentBar() {
				t.Fatalf("text window must not have percent bar: %+v", w)
			}
		}
	}
	if !sawText {
		t.Fatalf("expected a text:true window in cursor fixture")
	}
	if pw := PrimaryWindows(cursor, 3); len(pw) != 2 {
		t.Fatalf("cursor primary windows should skip aside=true (want 2, got %d)", len(pw))
	}

	// OpenRouter is balance + aside window -> PrimaryWindows returns nil so balance headline isn't cluttered
	openrouter := env.Data[8]
	if openrouter.Kind != "balance" || openrouter.Balance != "$0.00" {
		t.Fatalf("unexpected openrouter entry: %+v", openrouter)
	}
	if pw := PrimaryWindows(openrouter, 3); len(pw) != 0 {
		t.Fatalf("balance account with only aside window should return 0 primary windows, got %d", len(pw))
	}

	// Filter & sort by pin
	filtered := FilterAndSortAccounts(env.Data, []string{"workbuddy/demo-1", "workbuddy-ai/demo-1"}, []string{"openrouter/demo-1", "codex/demo-1"})
	if len(filtered) != 7 {
		t.Fatalf("want 7 visible accounts after hiding 2, got %d", len(filtered))
	}
	if filtered[0].StableKey() != "openrouter/demo-1" || filtered[1].StableKey() != "codex/demo-1" {
		t.Fatalf("order mismatch: got %s, %s", filtered[0].StableKey(), filtered[1].StableKey())
	}

	// Tightest window & tray tooltip
	tip := BuildTrayTooltip(true, filtered, time.Date(2026, 12, 18, 11, 10, 0, 0, time.FixedZone("CST", 8*3600)), "zh")
	if !strings.Contains(tip, "Qoder") || !strings.Contains(tip, "剩 0%") {
		t.Fatalf("expected tightest window Qoder 0%% in tooltip, got %q", tip)
	}
	if offTip := BuildTrayTooltip(false, filtered, time.Now(), "zh"); !strings.Contains(offTip, "Magpie 未运行") {
		t.Fatalf("offline tooltip mismatch: %q", offTip)
	}
	if enTip := BuildTrayTooltip(true, filtered, time.Date(2026, 12, 18, 11, 10, 0, 0, time.FixedZone("CST", 8*3600)), "en"); !strings.Contains(enTip, "left") {
		t.Fatalf("english tooltip mismatch: %q", enTip)
	}

	// Verify unlimited & error & stale semantics
	edge := AccountQuota{
		Provider: "claude", Name: "Claude", Kind: "subscription",
		AsOf: "2026-12-18T10:00:00Z",
		Windows: []QuotaWindow{
			{Name: "5 hours", Unlimited: true},
		},
	}
	if edge.Windows[0].HasPercentBar() {
		t.Fatalf("unlimited window must not draw percent bar")
	}
	if edge.StaleTimestamp() != "2026-12-18T10:00:00Z" {
		t.Fatalf("expected stale timestamp from AsOf")
	}
}

func TestClampWindowPositionMultiMonitor(t *testing.T) {
	primary := Rect2D{X: 0, Y: 0, Width: 1920, Height: 1040}
	secondary := Rect2D{X: 1920, Y: 0, Width: 2560, Height: 1400}
	winW, winH := 312, 300

	// Unsaved -> top-right of primary
	x, y := ClampWindowPosition(false, 0, 0, winW, winH, []Rect2D{primary, secondary}, primary)
	if x != 1920-winW-16 || y != 16 {
		t.Fatalf("default pos mismatch: got (%d, %d)", x, y)
	}

	// Saved on secondary while secondary is attached -> preserved
	x, y = ClampWindowPosition(true, 2200, 200, winW, winH, []Rect2D{primary, secondary}, primary)
	if x != 2200 || y != 200 {
		t.Fatalf("secondary preserved pos mismatch: got (%d, %d)", x, y)
	}

	// Secondary unplugged -> rescued back onto primary
	x, y = ClampWindowPosition(true, 2200, 200, winW, winH, []Rect2D{primary}, primary)
	if x < 0 || x+winW > primary.Width || y < 0 || y+winH > primary.Height {
		t.Fatalf("unplugged secondary was not clamped to primary: got (%d, %d)", x, y)
	}

	// Window grew taller near bottom edge -> shifted up to stay inside WorkArea
	x, y = ClampWindowPosition(true, 100, 900, winW, 300, []Rect2D{primary}, primary)
	if y != 1040-300 {
		t.Fatalf("bottom overflow clamp mismatch: want y=%d, got y=%d", 1040-300, y)
	}
}

func TestConfigAndOverridePrecedence(t *testing.T) {
	cfg := DefaultConfig()
	if cfg.PercentMode != "follow" || cfg.RefreshIntervalSec != 0 || !cfg.ShowHeader || !cfg.ShowResetCountdown || !cfg.ShowPlanBadge || !cfg.AlwaysOnTop || cfg.StartHidden || cfg.PositionPreset != "free" || cfg.AlertMode != "follow" || cfg.AccountsFollow {
		t.Fatalf("unexpected default config: %+v", cfg)
	}

	cfg.Normalize()
	if cfg.PercentMode != "follow" || cfg.RefreshIntervalSec != 0 || cfg.PositionPreset != "free" || cfg.AlertMode != "follow" {
		t.Fatalf("normalize should coerce empty choices to defaults: %+v", cfg)
	}

	cfg.PercentMode = "USED"
	cfg.PositionPreset = "Bottom-Right"
	cfg.AlertMode = "CRITICAL"
	cfg.Normalize()
	if cfg.PercentMode != "used" || cfg.PositionPreset != "bottom-right" || cfg.AlertMode != "critical" {
		t.Fatalf("normalize should accept valid choices: %+v", cfg)
	}

	cfg.PercentMode = "FOLLOW"
	cfg.Normalize()
	if cfg.PercentMode != "follow" {
		t.Fatalf("normalize should accept follow: %+v", cfg)
	}

	cfg.PercentMode = "weird"
	cfg.PositionPreset = "center"
	cfg.AlertMode = "always"
	cfg.RefreshIntervalSec = -5
	cfg.Normalize()
	if cfg.PercentMode != "follow" || cfg.PositionPreset != "free" || cfg.AlertMode != "follow" || cfg.RefreshIntervalSec != 0 {
		t.Fatalf("normalize should drop invalid choices: %+v", cfg)
	}

	area := Rect2D{X: 0, Y: 0, Width: 1920, Height: 1040}
	if x, y, ok := PresetWindowPosition("top-right", 312, 300, area); !ok || x != 1920-312-16 || y != 16 {
		t.Fatalf("top-right preset mismatch: (%d, %d, %v)", x, y, ok)
	}
	if x, y, ok := PresetWindowPosition("bottom-left", 312, 300, area); !ok || x != 16 || y != 1040-300-16 {
		t.Fatalf("bottom-left preset mismatch: (%d, %d, %v)", x, y, ok)
	}
	if _, _, ok := PresetWindowPosition("free", 312, 300, area); ok {
		t.Fatalf("free preset must not reposition")
	}

	cfg2 := DefaultConfig()
	cfg2.Style = "glass"
	cfg2.Opacity = 0.80
	cfg2.UpdatedAt = 1000

	op := 0.55
	st := WindowState{
		StyleOverride:   "numbers",
		OpacityOverride: &op,
		OverrideAt:      2000, // newer than config
	}
	if EffectiveStyle(cfg2, st) != "numbers" || EffectiveOpacity(cfg2, st) != 0.55 {
		t.Fatalf("newer local override should win")
	}

	cfg2.UpdatedAt = 3000 // settings page saved afterwards
	if EffectiveStyle(cfg2, st) != "glass" || EffectiveOpacity(cfg2, st) != 0.80 {
		t.Fatalf("newer config should win over older local override")
	}
}

func TestThemeResolution(t *testing.T) {
	if got := resolveTheme("", "follow", "dark"); got != "dark" {
		t.Fatalf("follow should use Magpie theme, got %q", got)
	}
	if got := resolveTheme("", "light", "dark"); got != "light" {
		t.Fatalf("explicit config theme should override Magpie, got %q", got)
	}
	if got := resolveTheme("dark", "light", "system"); got != "dark" {
		t.Fatalf("test flag should take precedence, got %q", got)
	}
	cfg := DefaultConfig()
	cfg.Theme = "DARK"
	cfg.Normalize()
	if cfg.Theme != "dark" {
		t.Fatalf("normalize should accept dark, got %q", cfg.Theme)
	}
	cfg.Theme = "auto"
	cfg.Normalize()
	if cfg.Theme != "follow" {
		t.Fatalf("normalize should coerce unknown theme to follow, got %q", cfg.Theme)
	}
}

func TestUIFontFollowsMagpie(t *testing.T) {
	defer setUIFontFamily("")
	setUIFontFamily("LXGW Neo XiHei Plus")
	if got := uiFontFamily(); !strings.HasPrefix(got, `"LXGW Neo XiHei Plus", "Segoe UI Variable Text"`) {
		t.Fatalf("font stack should prepend the Magpie family and keep fallbacks, got %q", got)
	}
	if taskbarFontFace() != "LXGW Neo XiHei Plus" || taskbarFontFaceSemibold() != "LXGW Neo XiHei Plus" {
		t.Fatalf("taskbar faces should follow the Magpie family, got %q / %q", taskbarFontFace(), taskbarFontFaceSemibold())
	}
	setUIFontFamily("")
	if uiFontFamily() != defaultUIFontFamily || taskbarFontFace() != defaultTaskbarFontFace || taskbarFontFaceSemibold() != defaultTaskbarFontFaceSemibold {
		t.Fatalf("empty family should restore defaults")
	}
}

func TestEvaluateQuotaAlerts(t *testing.T) {
	cloneAccounts := func(src []AccountQuota) []AccountQuota {
		out := make([]AccountQuota, len(src))
		for i, a := range src {
			out[i] = a
			out[i].Windows = append([]QuotaWindow(nil), a.Windows...)
		}
		return out
	}
	accounts := []AccountQuota{
		{
			Provider: "codex", Name: "ChatGPT", Kind: "subscription", Pin: "codex/a1",
			Windows: []QuotaWindow{{Name: "5 hours", Used: 60, Remaining: 40}},
		},
		{
			Provider: "cursor", Name: "Cursor", Kind: "subscription", Pin: "cursor/b2",
			Windows: []QuotaWindow{{Name: "7 days", Used: 20, Remaining: 80}},
		},
	}

	// Off mode clears state entirely
	if next, alerts := EvaluateQuotaAlerts(nil, accounts, nil, 80, "off", "zh"); next != nil || len(alerts) != 0 {
		t.Fatalf("off mode should return nil state and no alerts")
	}

	// First call seeds silently, even when a window is already over threshold
	seedOver := cloneAccounts(accounts)
	seedOver[0].Windows[0].Used = 90
	seedOver[0].Windows[0].Remaining = 10
	seeded, seedAlerts := EvaluateQuotaAlerts(nil, seedOver, nil, 80, "warn", "zh")
	if len(seedAlerts) != 0 {
		t.Fatalf("seed call must not alert, got %d", len(seedAlerts))
	}
	if !seeded["codex/a1|5 hours"] {
		t.Fatalf("seed should record over-threshold state: %#v", seeded)
	}

	// Seed under-threshold accounts, then cross the threshold -> exactly one alert
	state, alerts := EvaluateQuotaAlerts(nil, accounts, nil, 80, "warn", "zh")
	if len(alerts) != 0 || state["codex/a1|5 hours"] {
		t.Fatalf("under-threshold seed mismatch: %#v %#v", state, alerts)
	}
	over := cloneAccounts(accounts)
	over[0].Windows[0].Used = 90
	over[0].Windows[0].Remaining = 10
	state, alerts = EvaluateQuotaAlerts(state, over, nil, 80, "warn", "zh")
	if len(alerts) != 1 || !strings.Contains(alerts[0].Body, "ChatGPT") {
		t.Fatalf("expected one crossing alert for ChatGPT, got %#v", alerts)
	}
	if !state["codex/a1|5 hours"] {
		t.Fatalf("state should record over threshold: %#v", state)
	}

	// Repeated poll while over does not repeat the notification; second account crossing alerts once
	over2 := cloneAccounts(accounts)
	over2[0].Windows[0].Used = 92
	over2[0].Windows[0].Remaining = 8
	over2[1].Windows[0].Used = 85
	over2[1].Windows[0].Remaining = 15
	state, alerts = EvaluateQuotaAlerts(state, over2, nil, 80, "warn", "zh")
	if len(alerts) != 1 || !strings.Contains(alerts[0].Body, "Cursor") {
		t.Fatalf("expected crossing alert for Cursor, got %#v", alerts)
	}
	state, alerts = EvaluateQuotaAlerts(state, over2, nil, 80, "warn", "zh")
	if len(alerts) != 0 {
		t.Fatalf("repeat poll must not re-alert, got %#v", alerts)
	}

	// Dropping back under threshold resets state so the next crossing alerts again
	over[0].Windows[0].Used = 50
	over[0].Windows[0].Remaining = 50
	over[1].Windows[0].Used = 50
	over[1].Windows[0].Remaining = 50
	state, _ = EvaluateQuotaAlerts(state, over, nil, 80, "warn", "zh")
	state, alerts = EvaluateQuotaAlerts(state, over2, nil, 80, "warn", "zh")
	if len(alerts) != 2 {
		t.Fatalf("re-crossing both accounts should alert again, got %#v", alerts)
	}

	// Critical mode only alerts at 100%
	crit := []AccountQuota{{
		Provider: "claude", Name: "Claude", Kind: "subscription", Pin: "claude/c3",
		Windows: []QuotaWindow{{Name: "5 hours", Used: 85, Remaining: 15}},
	}}
	state, alerts = EvaluateQuotaAlerts(nil, crit, nil, 80, "critical", "zh")
	if len(alerts) != 0 || state["claude/c3|5 hours"] {
		t.Fatalf("critical seed below 100 should be quiet: %#v %#v", state, alerts)
	}
	crit[0].Windows[0].Used = 100
	crit[0].Windows[0].Remaining = 0
	state, alerts = EvaluateQuotaAlerts(state, crit, nil, 80, "critical", "zh")
	if len(alerts) != 1 || !alerts[0].Critical || !strings.Contains(alerts[0].Title, "用尽") {
		t.Fatalf("expected critical alert at 100%%, got %#v", alerts)
	}
	state, alerts = EvaluateQuotaAlerts(nil, crit, nil, 80, "critical", "en")
	crit[0].Windows[0].Used = 90
	crit[0].Windows[0].Remaining = 10
	state, _ = EvaluateQuotaAlerts(state, crit, nil, 80, "critical", "en")
	crit[0].Windows[0].Used = 100
	crit[0].Windows[0].Remaining = 0
	state, alerts = EvaluateQuotaAlerts(state, crit, nil, 80, "critical", "en")
	if len(alerts) != 1 || !strings.Contains(alerts[0].Title, "exhausted") || !strings.Contains(alerts[0].Body, "left") {
		t.Fatalf("expected english critical alert, got %#v", alerts)
	}

	// Hidden accounts never alert
	hidden := []AccountQuota{{
		Provider: "qoder", Name: "Qoder", Kind: "subscription", Pin: "qoder/d4",
		Windows: []QuotaWindow{{Name: "5 hours", Used: 10, Remaining: 90}},
	}}
	state, _ = EvaluateQuotaAlerts(nil, hidden, nil, 80, "warn", "zh")
	hidden[0].Windows[0].Used = 95
	hidden[0].Windows[0].Remaining = 5
	if _, alerts = EvaluateQuotaAlerts(state, hidden, []string{"qoder/d4"}, 80, "warn", "zh"); len(alerts) != 0 {
		t.Fatalf("hidden account must not alert: %#v", alerts)
	}
}

func TestApplyAccountPrefsFollowSnapshotAndNoOps(t *testing.T) {
	accounts := []AccountQuota{
		{Provider: "cursor", Pin: "cursor/demo-1", Name: "Cursor"},
		{Provider: "codex", Pin: "codex/demo-1", Name: "ChatGPT"},
		{Provider: "openrouter", Pin: "openrouter/demo-1", Name: "OpenRouter"},
		{Provider: "qoder", Pin: "qoder/demo-1", Name: "Qoder"},
	}
	followHidden := []string{"openrouter"}
	followOrder := []string{"codex", "cursor"}

	follow := AccountPrefs{Follow: true}

	// No-op edits keep Follow on: hiding an already hidden account, showing a visible one,
	// moving the first account up, and setting follow on when already on.
	if next, ok := ApplyAccountPrefs(follow, AccountAction{Kind: actionHide, Key: "openrouter/demo-1"}, accounts, followHidden, followOrder); ok {
		t.Fatalf("hiding a follow-hidden account must be a no-op, got %+v", next)
	}
	if next, ok := ApplyAccountPrefs(follow, AccountAction{Kind: actionShow, Key: "codex/demo-1"}, accounts, followHidden, followOrder); ok {
		t.Fatalf("showing a visible account must be a no-op, got %+v", next)
	}
	if next, ok := ApplyAccountPrefs(follow, AccountAction{Kind: actionMoveUp, Key: "codex/demo-1"}, accounts, followHidden, followOrder); ok {
		t.Fatalf("moving the first account up must be a no-op, got %+v", next)
	}
	if next, ok := ApplyAccountPrefs(follow, AccountAction{Kind: actionFollowOn}, accounts, followHidden, followOrder); ok || !next.Follow {
		t.Fatalf("follow-on while following must be a no-op, got ok=%v %+v", ok, next)
	}

	// Hiding a follow-visible account snapshots the effective layout and turns Follow off.
	next, ok := ApplyAccountPrefs(follow, AccountAction{Kind: actionHide, Key: "qoder/demo-1"}, accounts, followHidden, followOrder)
	if !ok || next.Follow {
		t.Fatalf("hide must unfollow: ok=%v prefs=%+v", ok, next)
	}
	if strings.Join(next.Hidden, ",") != "openrouter/demo-1,qoder/demo-1" {
		t.Fatalf("snapshot hidden mismatch: %v", next.Hidden)
	}
	if strings.Join(next.Order, ",") != "codex/demo-1,cursor/demo-1,qoder/demo-1,openrouter/demo-1" {
		t.Fatalf("snapshot order mismatch: %v", next.Order)
	}
	vis := rawKeys(FilterAndSortAccounts(accounts, next.Hidden, next.Order))
	if strings.Join(vis, ",") != "codex/demo-1,cursor/demo-1" {
		t.Fatalf("visible after hide mismatch: %v", vis)
	}

	// Moving down in follow mode unfollows and swaps only the visible order, keeping hidden tail.
	moved, ok := ApplyAccountPrefs(follow, AccountAction{Kind: actionMoveDown, Key: "codex/demo-1"}, accounts, followHidden, followOrder)
	if !ok || moved.Follow {
		t.Fatalf("move must unfollow: ok=%v prefs=%+v", ok, moved)
	}
	if strings.Join(moved.Order, ",") != "cursor/demo-1,codex/demo-1,qoder/demo-1,openrouter/demo-1" {
		t.Fatalf("move order mismatch: %v", moved.Order)
	}
	if strings.Join(moved.Hidden, ",") != "openrouter/demo-1" {
		t.Fatalf("move hidden mismatch: %v", moved.Hidden)
	}
	if vis := rawKeys(FilterAndSortAccounts(accounts, moved.Hidden, moved.Order)); strings.Join(vis, ",") != "cursor/demo-1,codex/demo-1,qoder/demo-1" {
		t.Fatalf("visible after move mismatch: %v", vis)
	}

	// Showing a hidden account while following snapshots then reveals it.
	shown, ok := ApplyAccountPrefs(follow, AccountAction{Kind: actionShow, Key: "openrouter/demo-1"}, accounts, followHidden, followOrder)
	if !ok || shown.Follow || len(shown.Hidden) != 0 {
		t.Fatalf("show must unfollow and clear hidden: ok=%v prefs=%+v", ok, shown)
	}
	vis = rawKeys(FilterAndSortAccounts(accounts, shown.Hidden, shown.Order))
	if vis[len(vis)-1] != "openrouter/demo-1" || len(vis) != 4 {
		t.Fatalf("shown account should appear after visible ones, got %v", vis)
	}

	// Show all snapshots follow hidden providers.
	all, ok := ApplyAccountPrefs(follow, AccountAction{Kind: actionShowAll}, accounts, followHidden, followOrder)
	if !ok || all.Follow || len(all.Hidden) != 0 {
		t.Fatalf("show-all must unfollow and clear hidden: ok=%v prefs=%+v", ok, all)
	}
	if len(FilterAndSortAccounts(accounts, all.Hidden, all.Order)) != 4 {
		t.Fatalf("show-all should show every account")
	}

	// Reset order clears the manual order; under follow it unfollows only when it changes the order.
	reset, ok := ApplyAccountPrefs(follow, AccountAction{Kind: actionResetOrder}, accounts, followHidden, followOrder)
	if !ok || reset.Follow || len(reset.Order) != 0 {
		t.Fatalf("reset-order under reordered follow must unfollow: ok=%v prefs=%+v", ok, reset)
	}
	if vis := rawKeys(FilterAndSortAccounts(accounts, reset.Hidden, reset.Order)); strings.Join(vis, ",") != "cursor/demo-1,codex/demo-1,qoder/demo-1" {
		t.Fatalf("raw order after reset mismatch: %v", vis)
	}
	if _, ok := ApplyAccountPrefs(follow, AccountAction{Kind: actionResetOrder}, accounts, followHidden, nil); ok {
		t.Fatalf("reset-order with raw follow order must be a no-op")
	}
	if _, ok := ApplyAccountPrefs(AccountPrefs{Follow: false}, AccountAction{Kind: actionResetOrder}, accounts, nil, nil); ok {
		t.Fatalf("reset-order with empty manual order must be a no-op")
	}

	// Follow off snapshots follow layout; follow on flips back without touching manual lists.
	off, ok := ApplyAccountPrefs(follow, AccountAction{Kind: actionFollowOff}, accounts, followHidden, followOrder)
	if !ok || off.Follow {
		t.Fatalf("follow-off must snapshot: ok=%v prefs=%+v", ok, off)
	}
	if strings.Join(off.Hidden, ",") != "openrouter/demo-1" {
		t.Fatalf("follow-off hidden mismatch: %v", off.Hidden)
	}
	on, ok := ApplyAccountPrefs(off, AccountAction{Kind: actionFollowOn}, accounts, followHidden, followOrder)
	if !ok || !on.Follow {
		t.Fatalf("follow-on must enable follow: ok=%v prefs=%+v", ok, on)
	}
	if len(on.Hidden) != 1 || on.Hidden[0] != "openrouter/demo-1" {
		t.Fatalf("manual lists should be preserved while following: %+v", on)
	}

	// Menu entries list visible accounts in effective order first, then hidden.
	entries := BuildAccountMenuEntries(accounts, follow, followHidden, followOrder)
	got := make([]string, 0, len(entries))
	for _, e := range entries {
		mark := "-"
		if e.Visible {
			mark = "+"
		}
		got = append(got, mark+e.Key)
	}
	if strings.Join(got, ",") != "+codex/demo-1,+cursor/demo-1,+qoder/demo-1,-openrouter/demo-1" {
		t.Fatalf("menu entries mismatch: %v", got)
	}
}

func TestFilterAccountsWithQuotaDataMatchesPanel(t *testing.T) {
	accounts := []AccountQuota{
		{Provider: "opencode-zen-free", Pin: "opencode-zen-free/demo-1"},
		{Provider: "codex", Pin: "codex/demo-1", Windows: []QuotaWindow{{Name: "5h", Used: 10}}},
		{Provider: "openrouter", Pin: "openrouter/demo-1", Balance: "$12.00"},
		{Provider: "qoder", Pin: "qoder/demo-1", Error: "boom"},
	}
	got := rawKeys(FilterAccountsWithQuotaData(accounts))
	if strings.Join(got, ",") != "codex/demo-1,openrouter/demo-1,qoder/demo-1" {
		t.Fatalf("expected accounts with data only, got %v", got)
	}
	if len(FilterAccountsWithQuotaData(nil)) != 0 {
		t.Fatalf("nil input should stay empty")
	}
}

func TestProviderIconNormalizationAndDecode(t *testing.T) {
	svg := []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path d="M2 2h20v20H2z"/></svg>`)
	svgLogo := "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString(svg)
	pngLogo := "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg=="

	logos := normalizeProviderLogos(map[string]ProviderLogo{
		"Codex":   {Src: svgLogo, Mono: true},
		"cursor":  {Src: pngLogo},
		"evil":    {Src: "javascript:alert(1)"},
		"bad key": {Src: svgLogo},
		"empty":   {},
	})
	if len(logos) != 2 || !logos["codex"].Mono || logos["cursor"].Mono {
		t.Fatalf("unexpected normalized logos: %+v", logos)
	}
	if normalizeProviderLogos(map[string]ProviderLogo{"big": {Src: "data:image/png;base64," + strings.Repeat("A", maxProviderLogoChars+1)}}) != nil {
		t.Fatalf("oversized logo must be dropped")
	}

	if normalizeIconMode("MONOGRAM") != "monogram" || normalizeIconMode("bogus") != "logo" || normalizeIconMode("") != "logo" {
		t.Fatalf("icon mode normalization mismatch")
	}
	if providerInitial("codex") != "C" || providerInitial("") != "?" {
		t.Fatalf("initial mismatch")
	}

	asset, ok := decodeProviderIcon(ProviderLogo{Src: svgLogo, Mono: true})
	if !ok || asset.svg == nil || !asset.mono || asset.bitmap != nil {
		t.Fatalf("svg decode failed: ok=%v asset=%+v", ok, asset)
	}
	asset, ok = decodeProviderIcon(ProviderLogo{Src: pngLogo})
	if !ok || asset.bitmap == nil || asset.svg != nil {
		t.Fatalf("png decode failed: ok=%v asset=%+v", ok, asset)
	}
	if _, ok := decodeProviderIcon(ProviderLogo{Src: "data:image/svg+xml;base64,!!!notbase64"}); ok {
		t.Fatalf("invalid base64 must fail")
	}
	if _, ok := decodeProviderIcon(ProviderLogo{Src: "data:image/webp;base64,AAAA"}); ok {
		t.Fatalf("unsupported image type must fail")
	}

	// Magpie serves stored .ico provider logos labeled image/svg+xml; decode by
	// bytes (32-bit BMP frame and PNG frame alike).
	icoBMP := testBMPICO(2, 2)
	icoBMPLogo := "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString(icoBMP)
	asset, ok = decodeProviderIcon(ProviderLogo{Src: icoBMPLogo})
	if !ok || asset.bitmap == nil || asset.svg != nil {
		t.Fatalf("mislabeled bmp ico decode failed: ok=%v asset=%+v", ok, asset)
	}
	if w, h := asset.bitmap.Size(); w != 2 || h != 2 {
		t.Fatalf("bmp ico size mismatch: %dx%d", w, h)
	}
	rawPNG, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(pngLogo, "data:image/png;base64,"))
	if err != nil {
		t.Fatal(err)
	}
	icoPNGLogo := "data:image/x-icon;base64," + base64.StdEncoding.EncodeToString(testPNGICO(rawPNG))
	if asset, ok = decodeProviderIcon(ProviderLogo{Src: icoPNGLogo}); !ok || asset.bitmap == nil {
		t.Fatalf("png ico decode failed: ok=%v asset=%+v", ok, asset)
	}
	if _, ok := decodeProviderIcon(ProviderLogo{Src: "data:image/x-icon;base64," + base64.StdEncoding.EncodeToString([]byte{0, 0, 1, 0, 1, 0, 0})}); ok {
		t.Fatalf("truncated ico must fail")
	}

	set := newProviderIconSet("logo", map[string]ProviderLogo{"codex": {Src: svgLogo, Mono: true}, "cursor": {Src: pngLogo}})
	builtins := builtinProviderGlyphs()
	if len(builtins) == 0 {
		t.Fatalf("bundled provider glyphs should parse")
	}
	if len(set.assets) != len(builtins) || set.assets["cursor"].bitmap == nil || set.assets["codex"] == builtins["codex"] {
		t.Fatalf("configured logos should override bundled glyphs, got %d assets", len(set.assets))
	}
	fresh := newProviderIconSet("logo", nil)
	if len(fresh.assets) != len(builtins) || fresh.assets["claude"].svg == nil || !fresh.assets["claude"].mono {
		t.Fatalf("logo mode should fall back to bundled glyphs, got %d assets", len(fresh.assets))
	}
	window := newProviderIconSet("dot", map[string]ProviderLogo{"codex": {Src: svgLogo}})
	if len(window.assets) != 0 {
		t.Fatalf("non-logo modes should not parse logos")
	}

	cfg := DefaultConfig()
	if cfg.ProviderIconMode != "logo" {
		t.Fatalf("default icon mode should be logo, got %q", cfg.ProviderIconMode)
	}
	cfg.ProviderIconMode = "bogus"
	cfg.ProviderLogos = map[string]ProviderLogo{"evil": {Src: "x"}}
	cfg.Normalize()
	if cfg.ProviderIconMode != "logo" || cfg.ProviderLogos != nil {
		t.Fatalf("config normalize should clean icon fields: %+v", cfg)
	}
}

func testBMPICO(w, h int) []byte {
	row := w * 4
	maskRow := ((w + 31) / 32) * 4
	frame := make([]byte, 40+row*h+maskRow*h)
	binary.LittleEndian.PutUint32(frame[0:4], 40)
	binary.LittleEndian.PutUint32(frame[4:8], uint32(w))
	binary.LittleEndian.PutUint32(frame[8:12], uint32(h*2))
	binary.LittleEndian.PutUint16(frame[12:14], 1)
	binary.LittleEndian.PutUint16(frame[14:16], 32)
	for y := 0; y < h; y++ {
		o := 40 + y*row
		frame[o], frame[o+1], frame[o+2], frame[o+3] = 10, 20, 30, 255
	}
	ico := make([]byte, 22+len(frame))
	binary.LittleEndian.PutUint16(ico[2:4], 1)
	binary.LittleEndian.PutUint16(ico[4:6], 1)
	ico[6], ico[7] = byte(w), byte(h)
	binary.LittleEndian.PutUint16(ico[10:12], 1)
	binary.LittleEndian.PutUint16(ico[12:14], 32)
	binary.LittleEndian.PutUint32(ico[14:18], uint32(len(frame)))
	binary.LittleEndian.PutUint32(ico[18:22], 22)
	copy(ico[22:], frame)
	return ico
}

func testPNGICO(png []byte) []byte {
	ico := make([]byte, 22+len(png))
	binary.LittleEndian.PutUint16(ico[2:4], 1)
	binary.LittleEndian.PutUint16(ico[4:6], 1)
	ico[6], ico[7] = 1, 1
	binary.LittleEndian.PutUint16(ico[10:12], 1)
	binary.LittleEndian.PutUint16(ico[12:14], 32)
	binary.LittleEndian.PutUint32(ico[14:18], uint32(len(png)))
	binary.LittleEndian.PutUint32(ico[18:22], 22)
	copy(ico[22:], png)
	return ico
}
