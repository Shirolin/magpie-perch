package main

import (
	"fmt"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"testing"
)

// TestCalendarHeaderIconsAreVerticallyCentered captures the calendar window and
// checks that the month arrows and the close icon sit on the vertical center of
// the header controls. Text glyphs for ‹, › and × used to draw below that center.
func TestCalendarHeaderIconsAreVerticallyCentered(t *testing.T) {
	requireGUIDisplay(t)
	dir := t.TempDir()
	exe := helperTestExe(t)

	for _, theme := range []string{"dark", "light"} {
		t.Run(theme, func(t *testing.T) {
			t.Parallel()
			shot := filepath.Join(dir, theme+".png")
			state := filepath.Join(dir, "state-"+theme)
			run := exec.Command(exe,
				"--fixture", filepath.Join("..", "fixtures", "quotas.sample.json"),
				"--state-dir", state,
				"--theme", theme,
				"--calendar-open",
				"--capture-out", shot,
				"--auto-exit", "5",
			)
			run.Env = helperTestEnv()
			if out, err := run.CombinedOutput(); err != nil {
				t.Fatalf("capture calendar: %v\n%s", err, out)
			}
			checkCalendarHeaderAlignment(t, shot, theme)
		})
	}
}

type alignBox struct {
	minX, minY, maxX, maxY int
	area                   int
}

func (b alignBox) centerY() float64 { return float64(b.minY+b.maxY) / 2 }
func (b alignBox) width() int       { return b.maxX - b.minX + 1 }
func (b alignBox) height() int      { return b.maxY - b.minY + 1 }

func checkCalendarHeaderAlignment(t *testing.T, path, theme string) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()

	rgb := func(x, y int) (int, int, int) {
		r, g, b, _ := img.At(bounds.Min.X+x, bounds.Min.Y+y).RGBA()
		return int(r >> 8), int(g >> 8), int(b >> 8)
	}
	lum := func(x, y int) int {
		r, g, b := rgb(x, y)
		return (r*299 + g*587 + b*114) / 1000
	}

	// Captures are in physical pixels (calendarWindowWidth logical px wide), so
	// the scan height must scale with the display DPI or the header buttons get
	// clipped at non-100% scaling.
	scale := float64(w) / float64(calendarWindowWidth)
	if scale <= 0 {
		scale = 1
	}
	top := min(int(60*scale)+1, h)
	left := w * 6 / 10
	pageR, pageG, pageB := rgb(left, 28)

	// Header buttons share one neutral fill. Find connected regions of that fill
	// in the top-right corner; the widest one is the month selector.
	fill := func(x, y int) bool {
		r, g, b := rgb(x, y)
		if absInt(r-pageR)+absInt(g-pageG)+absInt(b-pageB) < 18 {
			return false
		}
		// Neutral gray fill, excluding the tinted "today" button.
		return absInt(r-g) <= 14 && absInt(g-b) <= 14 && absInt(r-b) <= 14
	}
	fills := components(left, 0, w-1, top-1, fill)
	var neutral []alignBox
	for _, b := range fills {
		// Buttons are filled rectangles; thin neutral frame/outline components
		// (wider than the buttons but mostly empty) are not header buttons.
		if b.width() >= 20 && b.height() >= 20 && b.area*2 >= b.width()*b.height() {
			neutral = append(neutral, b)
		}
	}
	if len(neutral) < 2 {
		t.Fatalf("expected month selector and refresh button backgrounds, found %v", neutral)
	}
	sort.Slice(neutral, func(i, j int) bool { return neutral[i].width() > neutral[j].width() })
	month := neutral[0]
	refresh := neutral[1]
	if refresh.minX < month.minX {
		month, refresh = refresh, month
	}

	ink := func(x, y int) bool {
		l := lum(x, y)
		if theme == "light" {
			return l < 150
		}
		return l > 90
	}

	monthInk := components(month.minX, month.minY, month.maxX, month.maxY, ink)
	var glyphs []alignBox
	for _, b := range monthInk {
		if b.width() >= 2 && b.height() >= 3 {
			glyphs = append(glyphs, b)
		}
	}
	if len(glyphs) < 3 {
		t.Fatalf("expected two arrows and the month title, found %v", glyphs)
	}
	sort.Slice(glyphs, func(i, j int) bool { return glyphs[i].minX < glyphs[j].minX })
	leftArrow := glyphs[0]
	rightArrow := glyphs[len(glyphs)-1]

	closeInk := components(refresh.maxX+1, month.minY-2, w-1, month.maxY+2, ink)
	var close alignBox
	foundClose := false
	for _, b := range closeInk {
		if b.width() < 3 || b.height() < 3 {
			continue
		}
		if !foundClose || b.minX > close.minX {
			close = b
			foundClose = true
		}
	}
	if !foundClose {
		t.Fatal("close icon not found")
	}

	refreshInk := components(refresh.minX, refresh.minY, refresh.maxX, refresh.maxY, ink)
	var refreshIcon alignBox
	for _, b := range refreshInk {
		if b.width()*b.height() > refreshIcon.width()*refreshIcon.height() {
			refreshIcon = b
		}
	}

	ref := month.centerY()
	checks := []struct {
		name string
		box  alignBox
	}{
		{"left arrow", leftArrow},
		{"right arrow", rightArrow},
		{"close icon", close},
		{"refresh icon", refreshIcon},
	}
	failed := false
	for _, c := range checks {
		diff := c.box.centerY() - ref
		msg := fmt.Sprintf("%s: ink y %d-%d, center %.1f; header center %.1f (month background y %d-%d); offset %+.1f px",
			c.name, c.box.minY, c.box.maxY, c.box.centerY(), ref, month.minY, month.maxY, diff)
		if c.name != "refresh icon" && (diff > 1 || diff < -1) {
			t.Error(msg)
			failed = true
		} else {
			t.Log(msg)
		}
	}
	if failed {
		t.Logf("screenshot: %s", path)
	}
}

func components(x0, y0, x1, y1 int, match func(x, y int) bool) []alignBox {
	seen := map[[2]int]bool{}
	var out []alignBox
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			if seen[[2]int{x, y}] || !match(x, y) {
				continue
			}
			box := alignBox{minX: x, minY: y, maxX: x, maxY: y}
			stack := [][2]int{{x, y}}
			seen[[2]int{x, y}] = true
			for len(stack) > 0 {
				p := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				box.area++
				box.minX = min(box.minX, p[0])
				box.maxX = max(box.maxX, p[0])
				box.minY = min(box.minY, p[1])
				box.maxY = max(box.maxY, p[1])
				for dy := -1; dy <= 1; dy++ {
					for dx := -1; dx <= 1; dx++ {
						nx, ny := p[0]+dx, p[1]+dy
						if nx < x0 || nx > x1 || ny < y0 || ny > y1 || seen[[2]int{nx, ny}] || !match(nx, ny) {
							continue
						}
						seen[[2]int{nx, ny}] = true
						stack = append(stack, [2]int{nx, ny})
					}
				}
			}
			out = append(out, box)
		}
	}
	return out
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
