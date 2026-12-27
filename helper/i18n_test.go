package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestResolveLangWithLocaleFiveLanguages(t *testing.T) {
	cases := []struct {
		pref   string
		locale string
		want   string
	}{
		{"en", "zh-CN", "en"},
		{"en-US", "ja-JP", "en"},
		{"zh", "en-US", "zh"},
		{"zh-CN", "en-US", "zh"},
		{"zh-Hans", "en-US", "zh"},
		{"zh-TW", "en-US", "zh-TW"},
		{"zh-HK", "en-US", "zh-TW"},
		{"zh-Hant", "en-US", "zh-TW"},
		{"zh_Hant_TW", "en-US", "zh-TW"},
		{"ja", "en-US", "ja"},
		{"ja-JP", "en-US", "ja"},
		{"ko", "en-US", "ko"},
		{"ko-KR", "en-US", "ko"},
		{"system", "zh-CN", "zh"},
		{"system", "zh-TW", "zh-TW"},
		{"system", "ja-JP", "ja"},
		{"system", "ko-KR", "ko"},
		{"system", "en-US", "en"},
		{"system", "fr-FR", "en"},
		{"", "ko_KR.UTF-8", "ko"},
	}
	for _, tc := range cases {
		if got := resolveLangWithLocale(tc.pref, tc.locale); got != tc.want {
			t.Errorf("resolveLangWithLocale(%q, %q) = %q, want %q", tc.pref, tc.locale, got, tc.want)
		}
	}
}

func TestI18nCatalogCoversAllHelperStrings(t *testing.T) {
	// 1. Every catalog entry must have non-empty zh-TW, ja, and ko translations.
	for key, entry := range i18nCatalog {
		if strings.TrimSpace(entry.zhTW) == "" {
			t.Errorf("i18nCatalog[%q] missing zhTW", key)
		}
		if strings.TrimSpace(entry.ja) == "" {
			t.Errorf("i18nCatalog[%q] missing ja", key)
		}
		if strings.TrimSpace(entry.ko) == "" {
			t.Errorf("i18nCatalog[%q] missing ko", key)
		}
	}

	// 2. Scan every non-test Go file in helper/ via AST and ensure every literal
	// tr()/trf() English key and menuOption English label is present in i18nCatalog.
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	checked := 0
	for _, ent := range entries {
		name := ent.Name()
		if ent.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") || name == "i18n_catalog.go" {
			continue
		}
		file, err := parser.ParseFile(fset, filepath.Join(".", name), nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			ident, ok := call.Fun.(*ast.Ident)
			if !ok || (ident.Name != "tr" && ident.Name != "trf") || len(call.Args) < 3 {
				return true
			}
			lit, ok := call.Args[2].(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				// Dynamic variable like option.En is checked via menuOption below.
				return true
			}
			enKey, err := strconv.Unquote(lit.Value)
			if err != nil {
				t.Errorf("%s: unquote %s: %v", name, lit.Value, err)
				return true
			}
			checked++
			if _, exists := i18nCatalog[enKey]; !exists {
				pos := fset.Position(call.Pos())
				t.Errorf("%s:%d: missing i18nCatalog entry for %q", name, pos.Line, enKey)
			}
			return true
		})
	}
	for _, group := range [][]menuOption{surfaceMenuOptions, styleMenuOptions, notchShowMenuOptions, notchEdgeMenuOptions} {
		for _, opt := range group {
			checked++
			if _, exists := i18nCatalog[opt.En]; !exists {
				t.Errorf("menuOption %q missing i18nCatalog entry", opt.En)
			}
		}
	}
	if checked < 150 {
		t.Fatalf("expected to verify at least 150 tr/trf/menu calls, got %d", checked)
	}
}

func TestI18nFiveLanguageFormatting(t *testing.T) {
	d := time.Date(2026, 12, 23, 15, 4, 0, 0, time.UTC)
	if got := calendarMonthTitle(d, "ko"); got != "2026년 12월" {
		t.Fatalf("ko month title = %q", got)
	}
	if got := calendarDayTitle(d, "zh-TW"); got != "12月23日 週三" {
		t.Fatalf("zh-TW day title = %q", got)
	}
	if got := calendarDayTitle(d, "ja"); got != "12月23日 (水)" {
		t.Fatalf("ja day title = %q", got)
	}
	if got := calendarDayTitle(d, "ko"); got != "12월 23일 (수)" {
		t.Fatalf("ko day title = %q", got)
	}
	if got := tr("ja", "立即刷新", "Refresh now"); got != "今すぐ更新" {
		t.Fatalf("ja Refresh now = %q", got)
	}
	if got := tr("ko", "立即刷新", "Refresh now"); got != "지금 새로고침" {
		t.Fatalf("ko Refresh now = %q", got)
	}
	if got := tr("zh-TW", "立即刷新", "Refresh now"); got != "立即重新整理" {
		t.Fatalf("zh-TW Refresh now = %q", got)
	}
}
