package main

import (
	"embed"
	"path"
	"strings"
	"sync"

	"github.com/egoist/mygo/ui"
)

// builtinProviderGlyphs are the bundled monochrome provider marks used when
// Magpie does not supply a logo for a provider. Files come from
// @lobehub/icons-static-svg (MIT); see glyphs/NOTICE.md.
//
//go:embed glyphs/*.svg
var providerGlyphFS embed.FS

var (
	builtinGlyphOnce   sync.Once
	builtinGlyphAssets map[string]*providerIconAsset
)

func builtinProviderGlyphs() map[string]*providerIconAsset {
	builtinGlyphOnce.Do(func() {
		builtinGlyphAssets = map[string]*providerIconAsset{}
		entries, _ := providerGlyphFS.ReadDir("glyphs")
		for _, entry := range entries {
			name := entry.Name()
			if entry.IsDir() || path.Ext(name) != ".svg" {
				continue
			}
			raw, err := providerGlyphFS.ReadFile("glyphs/" + name)
			if err != nil {
				continue
			}
			svg, err := ui.ParseSVG(raw)
			if err != nil {
				continue
			}
			builtinGlyphAssets[strings.TrimSuffix(name, ".svg")] = &providerIconAsset{svg: svg, mono: true}
		}
	})
	return builtinGlyphAssets
}
