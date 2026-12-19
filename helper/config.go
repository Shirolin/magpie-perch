package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// Config holds declarative preferences written by the Magpie plugin shell/settings page.
type Config struct {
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
	BarColorMode       string                  `json:"barColorMode"`       // "status" | "provider"
	AlwaysOnTop        bool                    `json:"alwaysOnTop"`
	StartHidden        bool                    `json:"startHidden"`
	PositionPreset     string                  `json:"positionPreset"` // "free" | "top-right" | "top-left" | "bottom-right" | "bottom-left"
	AlertMode          string                  `json:"alertMode"`      // "off" | "follow" | "warn" | "critical"
	AccountsFollow     bool                    `json:"accountsFollow"` // use Magpie panelUsageHidden / usageOrder
	ProviderIconMode   string                  `json:"providerIconMode"` // "logo" | "monogram" | "dot" | "off"
	ProviderLogos      map[string]ProviderLogo `json:"providerLogos,omitempty"`
	NotchShow          string                  `json:"notchShow"`       // "show" | "hover" | "hide"
	NotchSlots         []string                `json:"notchSlots"`      // account pins shown as rings; empty = all
	NotchEdge          string                  `json:"notchEdge"`       // "right" | "left" | "top" | "bottom"
	NotchRecentreAt    int64                   `json:"notchRecentreAt"` // settings-requested recentre nonce (ms)
	UpdatedAt          int64                   `json:"updatedAt,omitempty"`
}

func DefaultConfig() Config {
	return Config{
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
	}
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
	c.NotchSlots = normalizeNotchSlots(c.NotchSlots)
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

	Docked          bool               `json:"docked,omitempty"`
	NotchEdge       string             `json:"notchEdge,omitempty"`
	NotchAlong      map[string]float64 `json:"notchAlong,omitempty"`
	NotchMonitor    string             `json:"notchMonitor,omitempty"`
	NotchCfgEdge    string             `json:"notchCfgEdge,omitempty"` // last notchEdge value adopted from config
	NotchShowLocal  string             `json:"notchShowOverride,omitempty"`
	NotchEdgeLocal  string             `json:"notchEdgeOverride,omitempty"`
	NotchOverrideAt int64              `json:"notchOverrideAt,omitempty"`
	NotchRecentreAt int64              `json:"notchRecentreAt,omitempty"`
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
