package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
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
}

func TestQuotasClientStrictKeptVsLiveAndLogging(t *testing.T) {
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.URL.RequestURI())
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
	gotLive, err := client.FetchLive(context.Background())
	if err != nil || len(gotLive) != 1 {
		t.Fatalf("FetchLive failed: err=%v len=%d", err, len(gotLive))
	}

	if len(seen) != 2 || seen[0] != "/v1/magpie/quotas?kept=1" || seen[1] != "/v1/magpie/quotas" {
		t.Fatalf("unexpected request URIs: %#v", seen)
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
	if len(lines) != 3 {
		t.Fatalf("expected 3 log lines, got %d:\n%s", len(lines), string(rawLog))
	}
	if !strings.Contains(lines[0], `"mode":"poll-kept"`) || !strings.Contains(lines[0], `?kept=1`) {
		t.Fatalf("line 0 missing poll-kept: %s", lines[0])
	}
	if !strings.Contains(lines[1], `"mode":"manual-live"`) || strings.Contains(lines[1], `kept=1`) {
		t.Fatalf("line 1 invalid manual-live: %s", lines[1])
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
	tip := BuildTrayTooltip(true, filtered, time.Date(2026, 12, 18, 11, 10, 0, 0, time.FixedZone("CST", 8*3600)))
	if !strings.Contains(tip, "Qoder") || !strings.Contains(tip, "剩 0%") {
		t.Fatalf("expected tightest window Qoder 0%% in tooltip, got %q", tip)
	}
	if offTip := BuildTrayTooltip(false, filtered, time.Now()); !strings.Contains(offTip, "Magpie 未运行") {
		t.Fatalf("offline tooltip mismatch: %q", offTip)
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
	cfg.Style = "glass"
	cfg.Opacity = 0.80
	cfg.UpdatedAt = 1000

	op := 0.55
	st := WindowState{
		StyleOverride:   "numbers",
		OpacityOverride: &op,
		OverrideAt:      2000, // newer than config
	}
	if EffectiveStyle(cfg, st) != "numbers" || EffectiveOpacity(cfg, st) != 0.55 {
		t.Fatalf("newer local override should win")
	}

	cfg.UpdatedAt = 3000 // settings page saved afterwards
	if EffectiveStyle(cfg, st) != "glass" || EffectiveOpacity(cfg, st) != 0.80 {
		t.Fatalf("newer config should win over older local override")
	}
}
