package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Config holds declarative preferences written by the Magpie plugin shell/settings page.
type Config struct {
	Theme              string                  `json:"theme"`              // "follow" | "light" | "dark"
	Style              string                  `json:"style"`              // "glass" | "rings" | "numbers" | "tabs"
	Opacity            float64                 `json:"opacity"`            // 0.30..1.00 (controls glass tint/veil)
	RefreshIntervalSec int                     `json:"refreshIntervalSec"` // 0 = follow Magpie trayUsageEvery; else 10..300
	WarnThresholdPct   int                     `json:"warnThresholdPct"`   // 50..99, default 80
	Port               int                     `json:"port"`               // 0 = auto from Magpie settings.json
	HiddenAccounts     []string                `json:"hiddenAccounts"`     // list of StableKey / pin
	AccountOrder       []string                `json:"accountOrder"`       // optional ordered pins
	PercentMode        string                  `json:"percentMode"`        // "follow" | "remaining" | "used"
	ShowHeader         bool                    `json:"showHeader"`
	ShowResetCountdown bool                    `json:"showResetCountdown"`
	ShowPlanBadge      bool                    `json:"showPlanBadge"`
	ShowPaceMarks      bool                    `json:"showPaceMarks"`
	ShowSparkline      bool                    `json:"showSparkline"`
	BarColorMode       string                  `json:"barColorMode"` // "status" | "provider"
	AlwaysOnTop        bool                    `json:"alwaysOnTop"`
	StartHidden        bool                    `json:"startHidden"`
	PositionPreset     string                  `json:"positionPreset"`   // "free" | "top-right" | "top-left" | "bottom-right" | "bottom-left"
	AlertMode          string                  `json:"alertMode"`        // "off" | "follow" | "warn" | "critical"
	AccountsFollow     bool                    `json:"accountsFollow"`   // use Magpie panelUsageHidden / usageOrder
	ProviderIconMode   string                  `json:"providerIconMode"` // "logo" | "monogram" | "dot" | "off"
	ProviderLogos      map[string]ProviderLogo `json:"providerLogos,omitempty"`
	NotchShow          string                  `json:"notchShow"`             // "show" | "hover" | "hide"
	NotchSlots         []string                `json:"notchSlots"`            // account pins shown as rings; empty = all
	NotchEdge          string                  `json:"notchEdge"`             // "right" | "left" | "top" | "bottom"
	Surface            string                  `json:"surface,omitempty"`     // "hud" | "notch" | "taskbar" (empty = derive legacy state)
	TaskbarMode        string                  `json:"taskbarMode,omitempty"` // "off" | "left" | "right"
	NotchRecentreAt    int64                   `json:"notchRecentreAt"`       // settings-requested recentre nonce (ms)
	NotchWeeklyRing    string                  `json:"notchWeeklyRing,omitempty"`
	NotchWeeklyDashed  bool                    `json:"notchWeeklyRingDashed,omitempty"`
	NotchAdaptiveOff   bool                    `json:"notchAdaptiveOff,omitempty"`
	NotchAA            string                  `json:"notchAA,omitempty"`
	NotchColorMode     string                  `json:"notchColorTransition,omitempty"`
	NotchWatchPct      int                     `json:"notchWatchPct,omitempty"`
	NotchCriticalPct   int                     `json:"notchCriticalPct,omitempty"`
	NotchResetAlerts   bool                    `json:"notchResetAlerts,omitempty"`
	NotchResetSound    bool                    `json:"notchResetSound,omitempty"`
	NotchScale         float64                 `json:"notchScale,omitempty"`
	NotchBorderWidth   float64                 `json:"notchBorderWidth,omitempty"`
	NotchBorderOpacity float64                 `json:"notchBorderOpacity,omitempty"`
	NotchBorderColor   string                  `json:"notchBorderColor,omitempty"`
	UpdatedAt          int64                   `json:"updatedAt,omitempty"`
}

func DefaultConfig() Config {
	return Config{
		Theme:              "follow",
		Style:              "glass",
		Opacity:            0.85,
		RefreshIntervalSec: 0,
		WarnThresholdPct:   80,
		Port:               0,
		PercentMode:        "follow",
		ShowHeader:         true,
		ShowResetCountdown: true,
		ShowPlanBadge:      true,
		ShowPaceMarks:      true,
		ShowSparkline:      true,
		BarColorMode:       "status",
		AlwaysOnTop:        true,
		StartHidden:        false,
		PositionPreset:     "free",
		AlertMode:          "follow",
		ProviderIconMode:   "logo",
		NotchShow:          "hover",
		NotchEdge:          "right",
		TaskbarMode:        "off",
		NotchWeeklyRing:    "outside",
		NotchAA:            "ssaa",
		NotchColorMode:     "hard_step",
		NotchResetAlerts:   true,
		NotchResetSound:    true,
		NotchScale:         1,
		NotchBorderWidth:   2.5,
		NotchBorderOpacity: 0.15,
		NotchBorderColor:   "#ffffff",
	}
}

func normalizeNotchWeeklyRing(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "off", "hidden", "none":
		return "off"
	case "inside", "inner":
		return "inside"
	default:
		return "outside"
	}
}

// normalizeNotchAA maps the border anti-aliasing setting (codenotch's
// antialias_border) to one of the supported tiers; default is SSAA 4x.
func normalizeNotchAA(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "off":
		return "off"
	case "subpixel":
		return "subpixel"
	case "vector":
		return "vector"
	case "ssaa8x":
		return "ssaa8x"
	case "ultra":
		return "ultra"
	default:
		return "ssaa"
	}
}

func normalizeNotchColorTransition(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "ramp":
		return "ramp"
	default:
		return "hard_step"
	}
}

func notchCardKey(c notchCard) string {
	var b strings.Builder
	b.WriteString(c.Title)
	b.WriteByte('|')
	b.WriteString(c.Subtitle)
	b.WriteByte('|')
	b.WriteString(c.Stale)
	b.WriteByte('|')
	b.WriteString(c.Error)
	b.WriteByte('|')
	b.WriteString(c.Notice)
	for _, n := range c.Notes {
		b.WriteByte('|')
		b.WriteString(n)
	}
	for _, r := range c.Windows {
		fmt.Fprintf(&b, "|%s|%s|%s|%s|%s|%.3f|%d|%v", r.Label, r.Group, r.PctText, r.ResetText, r.UsedText, r.Pct, r.Band, r.HasBar)
	}
	return b.String()
}

func normalizeNotchShow(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "show", "always":
		return "show"
	case "hide", "hidden":
		return "hide"
	default:
		return "hover"
	}
}

func normalizeNotchEdge(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "left", "top", "bottom", "right":
		return strings.ToLower(strings.TrimSpace(raw))
	default:
		return "right"
	}
}

func normalizeTaskbarMode(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "left":
		return "left"
	case "right":
		return "right"
	default:
		return "off"
	}
}

// normalizeSurface maps the three display surfaces; empty/invalid falls back to hud.
func normalizeSurface(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "notch":
		return "notch"
	case "taskbar":
		return "taskbar"
	default:
		return "hud"
	}
}

func normalizeNotchSlots(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, v := range in {
		v = strings.TrimSpace(v)
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func normalizeStyleName(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "numbers", "minimal":
		return "numbers"
	case "rings", "ring":
		return "rings"
	case "tabs", "tab", "codex":
		return "tabs"
	default:
		return "glass"
	}
}

func isHudStyle(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "glass", "rings", "ring", "numbers", "minimal", "tabs", "tab", "codex":
		return true
	default:
		return false
	}
}

func normalizeBarColorMode(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "provider", "brand":
		return "provider"
	default:
		return "status"
	}
}

func (c *Config) Normalize() {
	c.Style = normalizeStyleName(c.Style)
	c.BarColorMode = normalizeBarColorMode(c.BarColorMode)
	if c.Opacity < 0.30 || c.Opacity > 1.0 {
		if c.Opacity == 0 {
			c.Opacity = 0.85
		} else if c.Opacity < 0.30 {
			c.Opacity = 0.30
		} else {
			c.Opacity = 1.0
		}
	}
	if c.RefreshIntervalSec < 0 {
		c.RefreshIntervalSec = 0
	} else if c.RefreshIntervalSec > 0 && c.RefreshIntervalSec < 10 {
		c.RefreshIntervalSec = 10
	} else if c.RefreshIntervalSec > 300 {
		c.RefreshIntervalSec = 300
	}
	if c.WarnThresholdPct <= 0 {
		c.WarnThresholdPct = 80
	} else if c.WarnThresholdPct < 50 {
		c.WarnThresholdPct = 50
	} else if c.WarnThresholdPct > 95 {
		c.WarnThresholdPct = 95
	}
	if c.Port < 0 || c.Port >= 65536 {
		c.Port = 0
	}
	switch strings.ToLower(strings.TrimSpace(c.Theme)) {
	case "light":
		c.Theme = "light"
	case "dark":
		c.Theme = "dark"
	default:
		c.Theme = "follow"
	}
	switch strings.ToLower(strings.TrimSpace(c.PercentMode)) {
	case "used":
		c.PercentMode = "used"
	case "remaining":
		c.PercentMode = "remaining"
	default:
		c.PercentMode = "follow"
	}
	switch strings.ToLower(strings.TrimSpace(c.PositionPreset)) {
	case "top-right", "top-left", "bottom-right", "bottom-left":
		c.PositionPreset = strings.ToLower(strings.TrimSpace(c.PositionPreset))
	default:
		c.PositionPreset = "free"
	}
	switch strings.ToLower(strings.TrimSpace(c.AlertMode)) {
	case "off", "warn", "critical", "follow":
		c.AlertMode = strings.ToLower(strings.TrimSpace(c.AlertMode))
	default:
		c.AlertMode = "follow"
	}
	switch strings.ToLower(strings.TrimSpace(c.ProviderIconMode)) {
	case "logo", "monogram", "dot", "off":
		c.ProviderIconMode = strings.ToLower(strings.TrimSpace(c.ProviderIconMode))
	default:
		c.ProviderIconMode = "logo"
	}
	c.ProviderLogos = normalizeProviderLogos(c.ProviderLogos)
	c.NotchShow = normalizeNotchShow(c.NotchShow)
	c.NotchEdge = normalizeNotchEdge(c.NotchEdge)
	if strings.TrimSpace(c.Surface) != "" {
		c.Surface = normalizeSurface(c.Surface)
	}
	c.TaskbarMode = normalizeTaskbarMode(c.TaskbarMode)
	c.NotchSlots = normalizeNotchSlots(c.NotchSlots)
	c.NotchWeeklyRing = normalizeNotchWeeklyRing(c.NotchWeeklyRing)
	c.NotchAA = normalizeNotchAA(c.NotchAA)
	c.NotchColorMode = normalizeNotchColorTransition(c.NotchColorMode)
	c.NotchWatchPct = clampInt(c.NotchWatchPct, 0, 95)
	c.NotchCriticalPct = clampInt(c.NotchCriticalPct, 0, 100)
	c.NotchScale = snapNotchScale(c.NotchScale)
	c.NotchBorderWidth = clampNotchNumber(c.NotchBorderWidth, 0, 3, 2.5)
	c.NotchBorderOpacity = clampNotchNumber(c.NotchBorderOpacity, 0, 1, 0.15)
	c.NotchBorderColor = normalizeNotchHexColor(c.NotchBorderColor)
}

// notchScaleMin/Max/Step bound the adjustable notch scale. Small/Medium/Large
// keep codenotch's 0.8 / 1 / 1.25 presets while finer steps go down to 50%.
const (
	notchScaleMin  = 0.5
	notchScaleMax  = 1.25
	notchScaleStep = 0.05
)

// snapNotchScale clamps the notch scale and rounds it to 5% steps.
func snapNotchScale(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
		return 1
	}
	v = math.Round(v/notchScaleStep) * notchScaleStep
	if v < notchScaleMin {
		v = notchScaleMin
	} else if v > notchScaleMax {
		v = notchScaleMax
	}
	return math.Round(v*100) / 100
}

func clampNotchNumber(v, lo, hi, fallback float64) float64 {
	if v != v {
		return fallback
	}
	if v < lo {
		v = lo
	} else if v > hi {
		v = hi
	}
	return math.Round(v*100) / 100
}

func normalizeNotchHexColor(raw string) string {
	v := strings.ToLower(strings.TrimSpace(raw))
	if len(v) == 7 && v[0] == '#' {
		ok := true
		for _, c := range v[1:] {
			if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
				ok = false
				break
			}
		}
		if ok {
			return v
		}
	}
	return "#ffffff"
}

// PresetWindowPosition computes the top-left corner for a named screen corner preset
// inside area (a display WorkArea), keeping the same 16px margin as the default position.
func PresetWindowPosition(preset string, winW, winH int, area Rect2D) (int, int, bool) {
	const margin = 16
	left := area.X + margin
	right := area.X + area.Width - winW - margin
	if right < left {
		right = left
	}
	top := area.Y + margin
	bottom := area.Y + area.Height - winH - margin
	if bottom < top {
		bottom = top
	}
	switch preset {
	case "top-left":
		return left, top, true
	case "top-right":
		return right, top, true
	case "bottom-left":
		return left, bottom, true
	case "bottom-right":
		return right, bottom, true
	default:
		return 0, 0, false
	}
}

// WindowState holds helper-owned runtime state (window placement, lock, hide, local quick-overrides).
type WindowState struct {
	HasPosition       bool     `json:"hasPosition"`
	X                 int      `json:"x"`
	Y                 int      `json:"y"`
	Locked            bool     `json:"locked"`
	Hidden            bool     `json:"hidden"`
	PrioritySort      bool     `json:"prioritySort,omitempty"`
	ResetTimeAbsolute bool     `json:"resetTimeAbsolute,omitempty"`
	AppliedPreset     string   `json:"appliedPreset,omitempty"`
	StyleOverride     string   `json:"styleOverride,omitempty"`
	BarColorOverride  string   `json:"barColorOverride,omitempty"`
	PercentOverride   string   `json:"percentOverride,omitempty"`
	OpacityOverride   *float64 `json:"opacityOverride,omitempty"`
	OverrideAt        int64    `json:"overrideAt,omitempty"`
	FocusedPin        string   `json:"focusedPin,omitempty"`

	Docked                bool               `json:"docked,omitempty"`
	NotchEdge             string             `json:"notchEdge,omitempty"`
	NotchAlong            map[string]float64 `json:"notchAlong,omitempty"`
	NotchMonitor          string             `json:"notchMonitor,omitempty"`
	NotchCfgEdge          string             `json:"notchCfgEdge,omitempty"` // last notchEdge value adopted from config
	NotchShowLocal        string             `json:"notchShowOverride,omitempty"`
	NotchEdgeLocal        string             `json:"notchEdgeOverride,omitempty"`
	NotchOverrideAt       int64              `json:"notchOverrideAt,omitempty"`
	NotchRecentreAt       int64              `json:"notchRecentreAt,omitempty"`
	NotchWeeklyRing       string             `json:"notchWeeklyRing,omitempty"`       // "off" | "inside" | "outside"
	NotchWeeklyRingDashed bool               `json:"notchWeeklyRingDashed,omitempty"` // dashed ticks
	NotchAdaptiveOff      bool               `json:"notchAdaptiveOff,omitempty"`      // folded pill follows the backdrop unless off
	NotchAA               string             `json:"notchAA,omitempty"`               // border AA: off|subpixel|vector|ssaa|ssaa8x|ultra
	NotchColorTransition  string             `json:"notchColorTransition,omitempty"`  // "hard_step" | "ramp"
	NotchWatchPct         int                `json:"notchWatchPct,omitempty"`         // 0 = follow WarnThresholdPct
	NotchCriticalPct      int                `json:"notchCriticalPct,omitempty"`      // 0 = 100%
	NotchResetAlertsOff   bool               `json:"notchResetAlertsOff,omitempty"`   // reset-window cards off
	NotchResetSoundOff    bool               `json:"notchResetSoundOff,omitempty"`    // reset-window card sound off
	NotchStyleAt          int64              `json:"notchStyleAt,omitempty"`          // local tray overrides newer than config
	NotchScale            float64            `json:"notchScale,omitempty"`            // 0.5..1.25 in 0.05 steps
	NotchBorderWidth      *float64           `json:"notchBorderWidth,omitempty"`      // 0..3 px, nil = config
	NotchBorderOpacity    *float64           `json:"notchBorderOpacity,omitempty"`    // 0..1, nil = config
	NotchBorderColor      string             `json:"notchBorderColor,omitempty"`      // #rrggbb, "" = config
	TaskbarModeLocal      string             `json:"taskbarModeOverride,omitempty"`   // "off" | "left" | "right"
	TaskbarOverrideAt     int64              `json:"taskbarOverrideAt,omitempty"`
	SurfaceLocal          string             `json:"surfaceOverride,omitempty"` // "hud" | "notch" | "taskbar"
	SurfaceOverrideAt     int64              `json:"surfaceOverrideAt,omitempty"`
}

// Rect2D is a lightweight platform-independent screen rectangle for multi-monitor clamping.
type Rect2D struct {
	X, Y, Width, Height int
}

// DefaultStateDir resolves the helper's persistent state directory outside the plugin package folder
// so bun plugin updates never wipe user state.
func DefaultStateDir() string {
	if custom := strings.TrimSpace(os.Getenv("MAGPIE_PERCH_STATE_DIR")); custom != "" {
		return custom
	}
	if localAppData := strings.TrimSpace(os.Getenv("LOCALAPPDATA")); localAppData != "" {
		return filepath.Join(localAppData, "magpie-perch")
	}
	if xdg := strings.TrimSpace(os.Getenv("XDG_STATE_HOME")); xdg != "" {
		return filepath.Join(xdg, "magpie-perch")
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, ".config", "magpie-perch")
	}
	return filepath.Join(os.TempDir(), "magpie-perch")
}

// LoadConfig reads a JSON config file, returning defaults + digest when missing or unreadable.
func LoadConfig(path string) (Config, string, bool) {
	cfg := DefaultConfig()
	if strings.TrimSpace(path) == "" {
		return cfg, "", false
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return cfg, "", false
	}
	sum := sha256.Sum256(raw)
	digest := hex.EncodeToString(sum[:])
	if err := json.Unmarshal(raw, &cfg); err != nil {
		def := DefaultConfig()
		return def, digest, false
	}
	cfg.Normalize()
	return cfg, digest, true
}

// LoadWindowState reads helper's private state.json.
func LoadWindowState(path string) WindowState {
	var st WindowState
	if strings.TrimSpace(path) == "" {
		return st
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return st
	}
	_ = json.Unmarshal(raw, &st)
	return st
}

// WriteJSONAtomic writes JSON safely via temp file + rename to avoid half-written files.
func WriteJSONAtomic(path string, v any) error {
	if strings.TrimSpace(path) == "" {
		return nil
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		// On Windows, Rename fails if target exists in rare locked cases; fallback to direct write.
		_ = os.Remove(tmp)
		return os.WriteFile(path, data, 0o600)
	}
	return nil
}

// EffectiveStyle resolves style between declarative config and right-click local override (latest wins).
func EffectiveStyle(cfg Config, st WindowState) string {
	if st.StyleOverride != "" && st.OverrideAt >= cfg.UpdatedAt {
		return normalizeStyleName(st.StyleOverride)
	}
	return normalizeStyleName(cfg.Style)
}

// EffectiveBarColorMode resolves bar color mode between declarative config and local quick override.
func EffectiveBarColorMode(cfg Config, st WindowState) string {
	if st.BarColorOverride != "" && st.OverrideAt >= cfg.UpdatedAt {
		return normalizeBarColorMode(st.BarColorOverride)
	}
	return normalizeBarColorMode(cfg.BarColorMode)
}

// EffectivePercentMode resolves remaining/used between declarative config, Magpie prefs, and quick HUD toggle.
func EffectivePercentMode(cfg Config, st WindowState, prefs MagpiePrefs) string {
	if (st.PercentOverride == "remaining" || st.PercentOverride == "used") && st.OverrideAt >= cfg.UpdatedAt {
		return st.PercentOverride
	}
	return ResolvePercentMode(cfg.PercentMode, prefs)
}

// EffectiveOpacity resolves opacity between declarative config and right-click local override (latest wins).
func EffectiveOpacity(cfg Config, st WindowState) float64 {
	if st.OpacityOverride != nil && st.OverrideAt >= cfg.UpdatedAt {
		v := *st.OpacityOverride
		if v >= 0.30 && v <= 1.0 {
			return v
		}
	}
	return cfg.Opacity
}

// EffectiveSurface resolves the visible surface: free HUD, edge notch, or taskbar strip.
// Newer local tray/notch commands win over the settings page; when no explicit surface
// exists it derives one from legacy taskbarMode / docked state for backward compatibility.
func EffectiveSurface(cfg Config, st WindowState) string {
	surface := "hud"
	if st.SurfaceLocal != "" && st.SurfaceOverrideAt >= cfg.UpdatedAt {
		surface = normalizeSurface(st.SurfaceLocal)
	} else if st.SurfaceLocal == "" && st.TaskbarModeLocal != "" && st.TaskbarOverrideAt >= cfg.UpdatedAt {
		if normalizeTaskbarMode(st.TaskbarModeLocal) != "off" {
			surface = "taskbar"
		} else if st.Docked {
			surface = "notch"
		}
	} else if strings.TrimSpace(cfg.Surface) != "" {
		surface = normalizeSurface(cfg.Surface)
	} else if normalizeTaskbarMode(cfg.TaskbarMode) != "off" {
		surface = "taskbar"
	} else if st.Docked {
		surface = "notch"
	}
	if surface == "taskbar" && runtime.GOOS != "windows" {
		if st.Docked {
			return "notch"
		}
		return "hud"
	}
	return surface
}

// effectiveTaskbarSide is the remembered left/right taskbar gap preference.
func effectiveTaskbarSide(cfg Config, st WindowState) string {
	if st.TaskbarModeLocal != "" && st.TaskbarOverrideAt >= cfg.UpdatedAt {
		if mode := normalizeTaskbarMode(st.TaskbarModeLocal); mode != "off" {
			return mode
		}
	}
	if mode := normalizeTaskbarMode(cfg.TaskbarMode); mode != "off" {
		return mode
	}
	return normalizeTaskbarMode(st.TaskbarModeLocal)
}

// EffectiveTaskbarMode resolves the Windows taskbar strip side, or "off" when another surface is active.
func EffectiveTaskbarMode(cfg Config, st WindowState) string {
	if EffectiveSurface(cfg, st) != "taskbar" {
		return "off"
	}
	if side := effectiveTaskbarSide(cfg, st); side != "off" {
		return side
	}
	return "left"
}

// EffectiveNotchShow resolves the notch visibility mode (config vs local tray/context override).
func EffectiveNotchShow(cfg Config, st WindowState) string {
	if st.NotchShowLocal != "" && st.NotchOverrideAt >= cfg.UpdatedAt {
		return normalizeNotchShow(st.NotchShowLocal)
	}
	return normalizeNotchShow(cfg.NotchShow)
}

// EffectiveNotchEdge resolves the edge the notch is docked on.
func EffectiveNotchEdge(cfg Config, st WindowState) string {
	if st.NotchEdgeLocal != "" && st.NotchOverrideAt >= cfg.UpdatedAt {
		return normalizeNotchEdge(st.NotchEdgeLocal)
	}
	if st.Docked && st.NotchEdge != "" {
		return normalizeNotchEdge(st.NotchEdge)
	}
	return normalizeNotchEdge(cfg.NotchEdge)
}

// notchStyleLocalWins reports whether a tray-set Notch appearance override is
// newer than the settings page's saved options.
func notchStyleLocalWins(cfg Config, st WindowState) bool {
	return st.NotchStyleAt > 0 && st.NotchStyleAt >= cfg.UpdatedAt
}

func EffectiveNotchWeeklyRing(cfg Config, st WindowState) string {
	if notchStyleLocalWins(cfg, st) && st.NotchWeeklyRing != "" {
		return normalizeNotchWeeklyRing(st.NotchWeeklyRing)
	}
	return normalizeNotchWeeklyRing(cfg.NotchWeeklyRing)
}

func EffectiveNotchWeeklyDashed(cfg Config, st WindowState) bool {
	if notchStyleLocalWins(cfg, st) {
		return st.NotchWeeklyRingDashed
	}
	return cfg.NotchWeeklyDashed
}

func EffectiveNotchAdaptiveOff(cfg Config, st WindowState) bool {
	if notchStyleLocalWins(cfg, st) {
		return st.NotchAdaptiveOff
	}
	return cfg.NotchAdaptiveOff
}

func EffectiveNotchAA(cfg Config, st WindowState) string {
	if notchStyleLocalWins(cfg, st) && st.NotchAA != "" {
		return normalizeNotchAA(st.NotchAA)
	}
	return normalizeNotchAA(cfg.NotchAA)
}

func EffectiveNotchColorTransition(cfg Config, st WindowState) string {
	if notchStyleLocalWins(cfg, st) && st.NotchColorTransition != "" {
		return normalizeNotchColorTransition(st.NotchColorTransition)
	}
	return normalizeNotchColorTransition(cfg.NotchColorMode)
}

func EffectiveNotchWatchPct(cfg Config, st WindowState) int {
	if notchStyleLocalWins(cfg, st) {
		return clampInt(st.NotchWatchPct, 0, 95)
	}
	return clampInt(cfg.NotchWatchPct, 0, 95)
}

func EffectiveNotchCriticalPct(cfg Config, st WindowState) int {
	if notchStyleLocalWins(cfg, st) {
		return clampInt(st.NotchCriticalPct, 0, 100)
	}
	return clampInt(cfg.NotchCriticalPct, 0, 100)
}

func EffectiveNotchResetAlertsOff(cfg Config, st WindowState) bool {
	if notchStyleLocalWins(cfg, st) {
		return st.NotchResetAlertsOff
	}
	return !cfg.NotchResetAlerts
}

func EffectiveNotchResetSoundOff(cfg Config, st WindowState) bool {
	if notchStyleLocalWins(cfg, st) {
		return st.NotchResetSoundOff
	}
	return !cfg.NotchResetSound
}

func EffectiveNotchScale(cfg Config, st WindowState) float64 {
	if notchStyleLocalWins(cfg, st) && st.NotchScale > 0 {
		return snapNotchScale(st.NotchScale)
	}
	return snapNotchScale(cfg.NotchScale)
}

func EffectiveNotchBorderWidth(cfg Config, st WindowState) float64 {
	if notchStyleLocalWins(cfg, st) && st.NotchBorderWidth != nil {
		return clampNotchNumber(*st.NotchBorderWidth, 0, 3, 2.5)
	}
	return clampNotchNumber(cfg.NotchBorderWidth, 0, 3, 2.5)
}

func EffectiveNotchBorderOpacity(cfg Config, st WindowState) float64 {
	if notchStyleLocalWins(cfg, st) && st.NotchBorderOpacity != nil {
		return clampNotchNumber(*st.NotchBorderOpacity, 0, 1, 0.15)
	}
	return clampNotchNumber(cfg.NotchBorderOpacity, 0, 1, 0.15)
}

func EffectiveNotchBorderColor(cfg Config, st WindowState) string {
	if notchStyleLocalWins(cfg, st) && st.NotchBorderColor != "" {
		return normalizeNotchHexColor(st.NotchBorderColor)
	}
	return normalizeNotchHexColor(cfg.NotchBorderColor)
}

// ClampWindowPosition guarantees a window of (winW, winH) stays visible inside at least one
// active display's WorkArea. If saved (x, y) is off-screen (e.g. disconnected monitor),
// it clamps into the primary display (or first display) with a clean margin.
func ClampWindowPosition(hasSaved bool, x, y, winW, winH int, workAreas []Rect2D, primary Rect2D) (int, int) {
	if primary.Width <= 0 || primary.Height <= 0 {
		if len(workAreas) > 0 {
			primary = workAreas[0]
		} else {
			primary = Rect2D{X: 0, Y: 0, Width: 1920, Height: 1080}
		}
	}

	const margin = 16
	defaultPos := func(area Rect2D) (int, int) {
		dx := area.X + area.Width - winW - margin
		dy := area.Y + margin
		if dx < area.X+margin {
			dx = area.X + margin
		}
		return dx, dy
	}

	if !hasSaved {
		return defaultPos(primary)
	}

	// Pick the display with the largest intersection area with the saved window rect.
	bestArea := -1
	bestIdx := -1
	for i, wa := range workAreas {
		inter := intersectionArea(Rect2D{X: x, Y: y, Width: winW, Height: winH}, wa)
		if inter > bestArea {
			bestArea = inter
			bestIdx = i
		}
	}

	// Require at least 25% of the window (or 48x48 px) to intersect a live display;
	// otherwise the monitor was unplugged or DPI shifted severely -> move to primary.
	minVisible := min(winW*winH/4, 48*48)
	var target Rect2D
	if bestIdx >= 0 && bestArea >= minVisible {
		target = workAreas[bestIdx]
	} else {
		return defaultPos(primary)
	}

	cx := x
	cy := y
	maxX := target.X + target.Width - winW
	maxY := target.Y + target.Height - winH
	if maxX < target.X {
		cx = target.X
	} else {
		if cx < target.X {
			cx = target.X
		}
		if cx > maxX {
			cx = maxX
		}
	}
	if maxY < target.Y {
		cy = target.Y
	} else {
		if cy < target.Y {
			cy = target.Y
		}
		if cy > maxY {
			cy = maxY
		}
	}
	return cx, cy
}

func intersectionArea(a, b Rect2D) int {
	left := max(a.X, b.X)
	top := max(a.Y, b.Y)
	right := min(a.X+a.Width, b.X+b.Width)
	bottom := min(a.Y+a.Height, b.Y+b.Height)
	if right <= left || bottom <= top {
		return 0
	}
	return (right - left) * (bottom - top)
}
