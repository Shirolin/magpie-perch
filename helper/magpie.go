package main

import (
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// MagpiePrefs is the read-only subset of Magpie's own settings the HUD aligns with.
type MagpiePrefs struct {
	QuotaLeft        bool     // Magpie settings.json quotaLeft: true = show remaining, false/absent = used
	Theme            string   // "system" | "light" | "dark"
	Lang             string   // raw pref: "system" | "en" | "zh"
	Accent           string   // "#rrggbb" or "" for Magpie's default accent
	UIFontFamily     string   // Magpie uiFont.family; "" keeps the built-in font stack
	TrayUsageEvery   int      // minutes between Magpie tray usage refreshes (default 3)
	UsageOrder       []string // Usage page provider order
	PanelUsageHidden []string // provider ids hidden from Magpie's tray panel Allowances tab
}

func defaultMagpiePrefs() MagpiePrefs {
	return MagpiePrefs{Theme: "system", Lang: "system", TrayUsageEvery: 3}
}

// sameAs compares two preference snapshots. Slices make MagpiePrefs non-comparable with ==.
func (p MagpiePrefs) sameAs(q MagpiePrefs) bool {
	return p.QuotaLeft == q.QuotaLeft &&
		p.Theme == q.Theme &&
		p.Lang == q.Lang &&
		p.Accent == q.Accent &&
		p.UIFontFamily == q.UIFontFamily &&
		p.TrayUsageEvery == q.TrayUsageEvery &&
		slices.Equal(p.UsageOrder, q.UsageOrder) &&
		slices.Equal(p.PanelUsageHidden, q.PanelUsageHidden)
}

func cleanPrefIDs(list []string) []string {
	out := make([]string, 0, len(list))
	for _, v := range list {
		if s := strings.ToLower(strings.TrimSpace(v)); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// magpieConfigDirs lists candidate Magpie config directories, most specific first.
func magpieConfigDirs(lookupEnv func(string) string, userHome func() (string, error)) []string {
	var dirs []string
	if lookupEnv != nil {
		if xdg := strings.TrimSpace(lookupEnv("XDG_CONFIG_HOME")); xdg != "" {
			dirs = append(dirs, filepath.Join(xdg, "magpie"))
		}
	}
	if userHome != nil {
		if home, err := userHome(); err == nil && home != "" {
			dirs = append(dirs, filepath.Join(home, ".config", "magpie"))
		}
	}
	return dirs
}

func normalizeUIFontFamily(v string) string {
	v = strings.TrimSpace(v)
	if v == "" || strings.ContainsAny(v, "\",\n\r") {
		return ""
	}
	return v
}

func normalizeThemePref(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "light":
		return "light"
	case "dark":
		return "dark"
	default:
		return "system"
	}
}

func normalizeLangPref(v string) string {
	low := strings.ToLower(strings.TrimSpace(v))
	switch {
	case low == "zh" || strings.HasPrefix(low, "zh-"):
		return "zh"
	case low == "en" || strings.HasPrefix(low, "en-"):
		return "en"
	default:
		return "system"
	}
}

// normalizeAccentPref keeps only a #rrggbb colour; anything else falls back to Magpie's default.
func normalizeAccentPref(v string) string {
	s := strings.TrimSpace(v)
	if len(s) != 7 || s[0] != '#' {
		return ""
	}
	for _, c := range s[1:] {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return ""
		}
	}
	return strings.ToLower(s)
}

// parseHexRGB parses "#rrggbb" into 8-bit channels.
func parseHexRGB(v string) (uint8, uint8, uint8, bool) {
	s := normalizeAccentPref(v)
	if s == "" {
		return 0, 0, 0, false
	}
	n, err := strconv.ParseUint(s[1:], 16, 32)
	if err != nil {
		return 0, 0, 0, false
	}
	return uint8(n >> 16), uint8(n >> 8), uint8(n), true
}

// canonicalLang maps a raw Magpie lang preference or OS locale to one of
// "en", "zh", "zh-TW", "ja", or "ko" (or "" if unrecognized/system).
func canonicalLang(raw string) string {
	low := strings.ToLower(strings.TrimSpace(raw))
	low = strings.ReplaceAll(low, "_", "-")
	if low == "" || low == "system" || low == "auto" {
		return ""
	}
	switch {
	case low == "zh-tw" || low == "zh-hk" || low == "zh-mo" || low == "zh-hant" || strings.HasPrefix(low, "zh-hant-"):
		return "zh-TW"
	case low == "zh" || strings.HasPrefix(low, "zh-"):
		return "zh"
	case low == "ja" || strings.HasPrefix(low, "ja-") || low == "jp":
		return "ja"
	case low == "ko" || strings.HasPrefix(low, "ko-") || low == "kr":
		return "ko"
	case low == "en" || strings.HasPrefix(low, "en-"):
		return "en"
	default:
		return ""
	}
}

// resolveLangWithLocale resolves Magpie's lang preference ("system" uses the OS locale).
func resolveLangWithLocale(pref, locale string) string {
	if lang := canonicalLang(pref); lang != "" {
		return lang
	}
	if lang := canonicalLang(locale); lang != "" {
		return lang
	}
	return "en"
}

// magpiePrefsFileStamp identifies the Magpie settings.json file that
// LoadMagpiePrefs would read, using only os.Stat so the 1.5s heartbeat skips
// reading and parsing unchanged files.
func magpiePrefsFileStamp(lookupEnv func(string) string, userHome func() (string, error)) string {
	for _, dir := range magpieConfigDirs(lookupEnv, userHome) {
		path := filepath.Join(dir, "settings.json")
		st, err := os.Stat(path)
		if err != nil {
			continue
		}
		return path + ":" + strconv.FormatInt(st.Size(), 10) + ":" + strconv.FormatInt(st.ModTime().UnixNano(), 10)
	}
	return ""
}

// LoadMagpiePrefs reads Magpie's settings.json (read-only).
func LoadMagpiePrefs(lookupEnv func(string) string, userHome func() (string, error)) MagpiePrefs {
	prefs := defaultMagpiePrefs()
	for _, dir := range magpieConfigDirs(lookupEnv, userHome) {
		raw, err := os.ReadFile(filepath.Join(dir, "settings.json"))
		if err != nil {
			continue
		}
		var s struct {
			QuotaLeft bool   `json:"quotaLeft"`
			Theme     string `json:"theme"`
			Lang      string `json:"lang"`
			Accent    string `json:"accent"`
			UIFont    struct {
				Family string `json:"family"`
			} `json:"uiFont"`
			TrayUsageEvery   int      `json:"trayUsageEvery"`
			UsageOrder       []string `json:"usageOrder"`
			PanelUsageHidden []string `json:"panelUsageHidden"`
		}
		if json.Unmarshal(raw, &s) != nil {
			continue
		}
		prefs.QuotaLeft = s.QuotaLeft
		prefs.Theme = normalizeThemePref(s.Theme)
		prefs.Lang = normalizeLangPref(s.Lang)
		prefs.Accent = normalizeAccentPref(s.Accent)
		prefs.UIFontFamily = normalizeUIFontFamily(s.UIFont.Family)
		if s.TrayUsageEvery > 0 {
			prefs.TrayUsageEvery = s.TrayUsageEvery
		}
		prefs.UsageOrder = cleanPrefIDs(s.UsageOrder)
		prefs.PanelUsageHidden = cleanPrefIDs(s.PanelUsageHidden)
		return prefs
	}
	return prefs
}

// ResolvePercentMode turns the plugin's percentMode ("follow" | "remaining" | "used") into
// the effective HUD mode. "follow" reads Magpie's quotaLeft switch.
func ResolvePercentMode(mode string, prefs MagpiePrefs) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "used":
		return "used"
	case "remaining":
		return "remaining"
	default:
		if prefs.QuotaLeft {
			return "remaining"
		}
		return "used"
	}
}

// ResolveRefreshInterval turns the plugin's refreshIntervalSec (0 = follow) into seconds.
// Following uses Magpie's trayUsageEvery (minutes), clamped to 10..1800 seconds.
func ResolveRefreshInterval(cfgSec int, prefs MagpiePrefs) int {
	if cfgSec > 0 {
		if cfgSec < 10 {
			return 10
		}
		if cfgSec > 300 {
			return 300
		}
		return cfgSec
	}
	mins := prefs.TrayUsageEvery
	if mins <= 0 {
		mins = 3
	}
	sec := mins * 60
	if sec < 10 {
		return 10
	}
	if sec > 1800 {
		return 1800
	}
	return sec
}

// OwnAlertMode maps the plugin's alertMode to the helper's own notification engine.
// "follow" delegates to Magpie's own usageAlert notifications, so the helper stays silent.
func OwnAlertMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "warn":
		return "warn"
	case "critical":
		return "critical"
	default:
		return "off"
	}
}

// parseAddrPort extracts a valid TCP port from "127.0.0.1:3425" or a bare port string.
func parseAddrPort(addr string) int {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return 0
	}
	_, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		portStr = addr
	}
	p, err := strconv.Atoi(strings.TrimSpace(portStr))
	if err != nil || p <= 0 || p >= 65536 {
		return 0
	}
	return p
}

// DiscoverMagpiePort resolves the Magpie gateway port:
// explicit configPort (>0) -> gateway.json addr -> settings.json port -> 3425.
// Read-only: never writes Magpie's config files.
func DiscoverMagpiePort(configPort int, lookupEnv func(string) string, userHome func() (string, error)) int {
	if configPort > 0 && configPort < 65536 {
		return configPort
	}
	dirs := magpieConfigDirs(lookupEnv, userHome)
	for _, dir := range dirs {
		raw, err := os.ReadFile(filepath.Join(dir, "gateway.json"))
		if err != nil {
			continue
		}
		var gw struct {
			Addr string `json:"addr"`
		}
		if json.Unmarshal(raw, &gw) == nil {
			if p := parseAddrPort(gw.Addr); p > 0 {
				return p
			}
		}
	}
	for _, dir := range dirs {
		raw, err := os.ReadFile(filepath.Join(dir, "settings.json"))
		if err != nil {
			continue
		}
		var cfg struct {
			Port int `json:"port"`
		}
		if err := json.Unmarshal(raw, &cfg); err == nil && cfg.Port > 0 && cfg.Port < 65536 {
			return cfg.Port
		}
	}
	return defaultMagpiePort
}
