package main

import (
	"encoding/base64"
	"sort"
	"strings"
	"unicode"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ProviderLogo is one provider's logo as Magpie's providers:list read returns it:
// a data: URL plus whether it is a one-colour mark drawn in the text colour.
type ProviderLogo struct {
	Src  string `json:"src"`
	Mono bool   `json:"mono,omitempty"`
}

const (
	maxProviderLogoChars = 256 << 10
	maxProviderLogoBytes = 256 << 10
	maxProviderLogoCount = 32
)

// normalizeProviderLogos keeps only well-formed, size-capped data: logos.
func normalizeProviderLogos(in map[string]ProviderLogo) map[string]ProviderLogo {
	if len(in) == 0 {
		return nil
	}
	keys := make([]string, 0, len(in))
	for k := range in {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make(map[string]ProviderLogo)
	used := 0
	for _, rawKey := range keys {
		if len(out) >= maxProviderLogoCount {
			break
		}
		key := strings.ToLower(strings.TrimSpace(rawKey))
		if key == "" || !validProviderKey(key) {
			continue
		}
		logo := in[rawKey]
		if !validDataURL(logo.Src) {
			continue
		}
		if len(logo.Src) > maxProviderLogoChars || used+len(logo.Src) > maxProviderLogoBytes {
			continue
		}
		if logo.Mono {
			out[key] = ProviderLogo{Src: logo.Src, Mono: true}
		} else {
			out[key] = ProviderLogo{Src: logo.Src}
		}
		used += len(logo.Src)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func validProviderKey(k string) bool {
	for _, c := range k {
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '.' || c == '_' || c == '-') {
			return false
		}
	}
	return true
}

func validDataURL(src string) bool {
	if !strings.HasPrefix(src, "data:image/") {
		return false
	}
	for _, prefix := range []string{
		"data:image/svg+xml;base64,",
		"data:image/png;base64,",
		"data:image/jpeg;base64,",
		"data:image/gif;base64,",
	} {
		if strings.HasPrefix(src, prefix) {
			return true
		}
	}
	return false
}

type providerIconAsset struct {
	svg    *ui.SVG
	bitmap *ui.Bitmap
	mono   bool
}

// ProviderIconSet holds the decoded logos for one config generation. Parse once
// outside the view so every re-render reuses the same SVG/Bitmap pointers.
type ProviderIconSet struct {
	mode   string
	assets map[string]*providerIconAsset
}

func newProviderIconSet(mode string, logos map[string]ProviderLogo) *ProviderIconSet {
	set := &ProviderIconSet{mode: normalizeIconMode(mode), assets: map[string]*providerIconAsset{}}
	if set.mode != "logo" {
		return set
	}
	for provider, logo := range normalizeProviderLogos(logos) {
		if asset, ok := decodeProviderIcon(logo); ok {
			set.assets[provider] = asset
		}
	}
	return set
}

func normalizeIconMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "logo", "monogram", "dot", "off":
		return strings.ToLower(strings.TrimSpace(mode))
	default:
		return "logo"
	}
}

func decodeProviderIcon(logo ProviderLogo) (*providerIconAsset, bool) {
	comma := strings.IndexByte(logo.Src, ',')
	if comma < 0 || !strings.Contains(logo.Src[:comma], ";base64") {
		return nil, false
	}
	header := strings.ToLower(logo.Src[len("data:"):comma])
	semi := strings.IndexByte(header, ';')
	if semi < 0 {
		return nil, false
	}
	mime := header[:semi]
	payload := logo.Src[comma+1:]
	if len(payload) > maxProviderLogoChars {
		return nil, false
	}
	raw, err := base64.StdEncoding.DecodeString(payload)
	if err != nil || len(raw) == 0 || len(raw) > maxProviderLogoBytes {
		return nil, false
	}
	switch mime {
	case "image/svg+xml":
		svg, err := ui.ParseSVG(raw)
		if err != nil {
			return nil, false
		}
		return &providerIconAsset{svg: svg, mono: logo.Mono}, true
	case "image/png", "image/jpeg", "image/gif":
		bmp, err := ui.DecodeBitmap(raw)
		if err != nil {
			return nil, false
		}
		return &providerIconAsset{bitmap: bmp}, true
	default:
		return nil, false
	}
}

func providerAccentPalette(provider string) (light [3]uint8, dark [3]uint8) {
	switch strings.ToLower(strings.TrimSpace(provider)) {
	case "claude", "anthropic":
		return [3]uint8{214, 102, 68}, [3]uint8{240, 138, 102}
	case "codex", "openai", "chatgpt":
		return [3]uint8{16, 156, 112}, [3]uint8{52, 218, 158}
	case "cursor":
		return [3]uint8{84, 92, 224}, [3]uint8{132, 144, 255}
	case "openrouter":
		return [3]uint8{124, 77, 226}, [3]uint8{168, 130, 255}
	case "gemini", "gemini-web", "ai-studio":
		return [3]uint8{38, 124, 232}, [3]uint8{94, 168, 255}
	case "deepseek":
		return [3]uint8{37, 99, 235}, [3]uint8{96, 165, 250}
	case "copilot", "github":
		return [3]uint8{72, 84, 102}, [3]uint8{170, 186, 208}
	case "qoder", "trae-cn", "workbuddy", "workbuddy-ai":
		return [3]uint8{14, 140, 168}, [3]uint8{56, 198, 226}
	default:
		return [3]uint8{96, 112, 134}, [3]uint8{148, 166, 190}
	}
}

func providerAccentTint(provider string) s.Color {
	light, dark := providerAccentPalette(provider)
	return s.LightDark(
		s.RGBA(light[0], light[1], light[2], 0.18),
		s.RGBA(dark[0], dark[1], dark[2], 0.24),
	)
}

func providerInitial(provider string) string {
	src := strings.TrimSpace(provider)
	if src == "" {
		src = "?"
	}
	for _, r := range src {
		return string(unicode.ToUpper(r))
	}
	return "?"
}

func renderMonogramBadge(provider string, size float32) ui.Element {
	return ui.Row().Style(
		s.Width(s.Px(size)),
		s.Height(s.Px(size)),
		s.NoShrink(true),
		s.Radius(size*0.28),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Background(providerAccentTint(provider)),
	).Children(func() {
		ui.Text(providerInitial(provider)).Style(
			s.FontSize(size*0.66),
			s.FontWeight(s.Bold),
			s.SingleLine(true),
			s.TextColor(providerAccentColor(provider)),
		)
	})
}

// providerIconElement renders the configured leading mark for an account:
// logo (falling back to a letter badge), letter badge, coloured dot, or nothing.
func providerIconElement(m RenderModel, a AccountQuota, size, dotSize float32) (ui.Element, bool) {
	mode := normalizeIconMode(m.ProviderIconMode)
	if mode == "off" {
		return ui.Element{}, false
	}
	if mode == "dot" {
		return ui.Box().Style(
			s.Width(s.Px(dotSize)),
			s.Height(s.Px(dotSize)),
			s.Radius(dotSize/2),
			s.NoShrink(true),
			s.Background(providerAccentColor(a.Provider)),
		), true
	}
	if mode == "logo" && m.ProviderIcons != nil {
		if asset := m.ProviderIcons.assets[strings.ToLower(strings.TrimSpace(a.Provider))]; asset != nil {
			switch {
			case asset.svg != nil && asset.mono:
				return ui.Icon(asset.svg).Style(
					s.Width(s.Px(size)),
					s.Height(s.Px(size)),
					s.NoShrink(true),
					s.TextColor(s.LightDark(s.RGB(24, 28, 38), s.RGB(240, 244, 255))),
				), true
			case asset.svg != nil:
				return ui.Image(asset.svg).Style(
					s.Width(s.Px(size)),
					s.Height(s.Px(size)),
					s.NoShrink(true),
					s.Radius(size*0.22),
				), true
			case asset.bitmap != nil:
				return ui.Image(asset.bitmap).Style(
					s.Width(s.Px(size)),
					s.Height(s.Px(size)),
					s.NoShrink(true),
					s.Radius(size*0.22),
				), true
			}
		}
	}
	return renderMonogramBadge(a.Provider, size), true
}
