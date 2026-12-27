package main

import (
	"fmt"
	"os"
	"strings"
	"time"
)

type i18nEntry struct {
	zhTW string
	ja   string
	ko   string
}

// tr picks the localized text for a resolved UI language ("en" | "zh" | "zh-TW" | "ja" | "ko").
func tr(lang, zh, en string) string {
	switch lang {
	case "en":
		return en
	case "zh":
		return zh
	case "zh-TW":
		if e, ok := i18nCatalog[en]; ok && e.zhTW != "" {
			return e.zhTW
		}
		return zh
	case "ja":
		if e, ok := i18nCatalog[en]; ok && e.ja != "" {
			return e.ja
		}
		return en
	case "ko":
		if e, ok := i18nCatalog[en]; ok && e.ko != "" {
			return e.ko
		}
		return en
	default:
		return zh
	}
}

// trf formats a localized printf template for the resolved UI language.
func trf(lang, zhFmt, enFmt string, args ...any) string {
	return fmt.Sprintf(tr(lang, zhFmt, enFmt), args...)
}

// resolvedPrefsLang resolves Magpie's lang preference against the OS locale.
func resolvedPrefsLang(prefs MagpiePrefs) string {
	return resolveLangWithLocale(prefs.Lang, systemLocale())
}

// systemLocaleFallback returns the user's default UI locale from POSIX env vars.
func systemLocaleFallback() string {
	for _, k := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			return v
		}
	}
	return ""
}

// localizedShortWeekday returns a compact weekday label for non-English UI locales.
func localizedShortWeekday(wd time.Weekday, lang string) string {
	switch lang {
	case "zh-TW":
		return [...]string{"週日", "週一", "週二", "週三", "週四", "週五", "週六"}[wd]
	case "ja":
		return [...]string{"日", "月", "火", "水", "木", "金", "土"}[wd]
	case "ko":
		return [...]string{"일", "월", "화", "수", "목", "금", "토"}[wd]
	case "en":
		return [...]string{"Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"}[wd]
	default:
		return [...]string{"周日", "周一", "周二", "周三", "周四", "周五", "周六"}[wd]
	}
}
