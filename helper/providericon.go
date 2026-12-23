package main

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"sort"
	"strings"
	"sync/atomic"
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
		"data:image/x-icon;base64,",
		"data:image/vnd.microsoft.icon;base64,",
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
	// img is the decoded bitmap for the taskbar's software renderer.
	img  image.Image
	mono bool
}

// ProviderIconSet holds the decoded logos for one config generation. Parse once
// outside the view so every re-render reuses the same SVG/Bitmap pointers.
type ProviderIconSet struct {
	mode   string
	assets map[string]*providerIconAsset
	id     uint64
}

var providerIconSetSeq atomic.Uint64

func newProviderIconSet(mode string, logos map[string]ProviderLogo) *ProviderIconSet {
	set := &ProviderIconSet{mode: normalizeIconMode(mode), assets: map[string]*providerIconAsset{}, id: providerIconSetSeq.Add(1)}
	if set.mode != "logo" {
		return set
	}
	for provider, asset := range builtinProviderGlyphs() {
		set.assets[provider] = asset
	}
	// Logos supplied by Magpie replace the bundled glyph of the same key.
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
	// Magpie's providers:list types a stored .ico icon as image/svg+xml, so
	// pick the decoder from the bytes rather than trusting the MIME label.
	if isICO(raw) {
		bmp, img, ok := decodeICO(raw)
		if !ok {
			return nil, false
		}
		return &providerIconAsset{bitmap: bmp, img: img}, true
	}
	if isRasterImage(raw) {
		bmp, err := ui.DecodeBitmap(raw)
		if err != nil {
			return nil, false
		}
		return &providerIconAsset{bitmap: bmp, img: decodeIconPreview(raw)}, true
	}
	switch mime {
	case "image/svg+xml":
		svg, err := ui.ParseSVG(raw)
		if err != nil {
			return nil, false
		}
		return &providerIconAsset{svg: svg, mono: logo.Mono}, true
	case "image/png", "image/jpeg", "image/gif", "image/x-icon", "image/vnd.microsoft.icon":
		bmp, err := ui.DecodeBitmap(raw)
		if err != nil {
			return nil, false
		}
		return &providerIconAsset{bitmap: bmp, img: decodeIconPreview(raw)}, true
	default:
		return nil, false
	}
}

func isICO(b []byte) bool {
	return len(b) >= 6 && b[0] == 0 && b[1] == 0 && b[2] == 1 && b[3] == 0 && b[4] != 0
}

func isRasterImage(b []byte) bool {
	if len(b) < 4 {
		return false
	}
	switch {
	case b[0] == 0x89 && b[1] == 'P' && b[2] == 'N' && b[3] == 'G':
		return true
	case b[0] == 0xFF && b[1] == 0xD8 && b[2] == 0xFF:
		return true
	case b[0] == 'G' && b[1] == 'I' && b[2] == 'F' && b[3] == '8':
		return true
	}
	return false
}

func decodeIconPreview(raw []byte) image.Image {
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil
	}
	return img
}

// decodeICO decodes the largest frame of an ICO file into a bitmap. Frames may
// hold a PNG (passed straight to MyGo) or a 32-bit BMP DIB with an AND mask.
func decodeICO(raw []byte) (*ui.Bitmap, image.Image, bool) {
	count := int(binary.LittleEndian.Uint16(raw[4:6]))
	bestOff, bestSize, bestScore := 0, 0, -1
	for i := 0; i < count; i++ {
		entry := 6 + i*16
		if entry+16 > len(raw) {
			break
		}
		w, h := int(raw[entry]), int(raw[entry+1])
		if w == 0 {
			w = 256
		}
		if h == 0 {
			h = 256
		}
		bpp := int(binary.LittleEndian.Uint16(raw[entry+6 : entry+8]))
		size := int(binary.LittleEndian.Uint32(raw[entry+8 : entry+12]))
		off := int(binary.LittleEndian.Uint32(raw[entry+12 : entry+16]))
		if size <= 0 || off < 0 || off+size > len(raw) {
			continue
		}
		score := w * h * (bpp + 1)
		if score > bestScore {
			bestOff, bestSize, bestScore = off, size, score
		}
	}
	if bestScore < 0 {
		return nil, nil, false
	}
	frame := raw[bestOff : bestOff+bestSize]
	if isRasterImage(frame) {
		bmp, err := ui.DecodeBitmap(frame)
		if err != nil {
			return nil, nil, false
		}
		return bmp, decodeIconPreview(frame), true
	}
	return decodeICODIB(frame)
}

func decodeICODIB(frame []byte) (*ui.Bitmap, image.Image, bool) {
	if len(frame) < 40 {
		return nil, nil, false
	}
	headerSize := int(binary.LittleEndian.Uint32(frame[0:4]))
	if headerSize < 40 || headerSize > len(frame) {
		return nil, nil, false
	}
	width := int(int32(binary.LittleEndian.Uint32(frame[4:8])))
	doubleHeight := int(int32(binary.LittleEndian.Uint32(frame[8:12])))
	bpp := int(binary.LittleEndian.Uint16(frame[14:16]))
	compression := binary.LittleEndian.Uint32(frame[16:20])
	if width <= 0 || width > 512 || doubleHeight <= 0 || doubleHeight > 1024 {
		return nil, nil, false
	}
	height := doubleHeight / 2
	if bpp != 32 || (compression != 0 && compression != 3) {
		return nil, nil, false
	}
	rowSize := width * 4
	if headerSize+rowSize*height > len(frame) {
		return nil, nil, false
	}
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	hasAlpha := false
	for y := 0; y < height; y++ {
		src := headerSize + (height-1-y)*rowSize
		for x := 0; x < width; x++ {
			o := src + x*4
			a := frame[o+3]
			if a != 0 {
				hasAlpha = true
			}
			img.SetNRGBA(x, y, color.NRGBA{R: frame[o+2], G: frame[o+1], B: frame[o], A: a})
		}
	}
	if !hasAlpha {
		// No alpha channel: the 1-bit AND mask says what is transparent.
		maskStart := headerSize + rowSize*height
		maskRow := ((width + 31) / 32) * 4
		if maskStart+maskRow*height <= len(frame) {
			for y := 0; y < height; y++ {
				mask := maskStart + (height-1-y)*maskRow
				for x := 0; x < width; x++ {
					c := img.NRGBAAt(x, y)
					if frame[mask+x/8]&(0x80>>uint(x%8)) != 0 {
						c.A = 0
					} else {
						c.A = 255
					}
					img.SetNRGBA(x, y, c)
				}
			}
		} else {
			for i := 3; i < len(img.Pix); i += 4 {
				img.Pix[i] = 255
			}
		}
	}
	return ui.NewBitmap(img), img, true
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
	case "qoder", "qoder-cn", "qoder-team":
		return [3]uint8{36, 120, 210}, [3]uint8{92, 164, 244}
	case "trae-cn", "trae-global":
		return [3]uint8{14, 140, 168}, [3]uint8{56, 198, 226}
	case "workbuddy":
		return [3]uint8{92, 140, 24}, [3]uint8{150, 204, 64}
	case "workbuddy-ai":
		return [3]uint8{176, 140, 12}, [3]uint8{232, 196, 60}
	case "opencode-go":
		return [3]uint8{196, 112, 20}, [3]uint8{240, 164, 72}
	case "agy-tui", "antigravity":
		return [3]uint8{196, 62, 132}, [3]uint8{240, 112, 176}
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
