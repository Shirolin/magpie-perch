package main

import (
	"os"
	"strings"
)

// tr picks the Simplified Chinese or English text for a resolved UI language ("zh" | "en").
func tr(lang, zh, en string) string {
	if lang == "en" {
		return en
	}
	return zh
}

// resolvedPrefsLang resolves Magpie's lang preference against the OS locale.
func resolvedPrefsLang(prefs MagpiePrefs) string {
	return resolveLangWithLocale(prefs.Lang, systemLocale())
}

// systemLocale returns the user's default UI locale, e.g. "zh-CN" or "en-US".
func systemLocaleFallback() string {
	for _, k := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			return v
		}
	}
	return ""
}
