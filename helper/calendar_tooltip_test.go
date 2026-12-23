//go:build windows

package main

import (
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

var (
	tooltipUser32                     = syscall.NewLazyDLL("user32.dll")
	tooltipGdi32                      = syscall.NewLazyDLL("gdi32.dll")
	procTooltipEnumWindows            = tooltipUser32.NewProc("EnumWindows")
	procTooltipGetWindowText          = tooltipUser32.NewProc("GetWindowTextW")
	procTooltipGetWindowPid           = tooltipUser32.NewProc("GetWindowThreadProcessId")
	procTooltipIsVisible              = tooltipUser32.NewProc("IsWindowVisible")
	procTooltipGetWindowRect          = tooltipUser32.NewProc("GetWindowRect")
	procTooltipSetCursorPos           = tooltipUser32.NewProc("SetCursorPos")
	procTooltipGetDC                  = tooltipUser32.NewProc("GetDC")
	procTooltipReleaseDC              = tooltipUser32.NewProc("ReleaseDC")
	procTooltipBitBlt                 = tooltipGdi32.NewProc("BitBlt")
	procTooltipCreateCompatibleDC     = tooltipGdi32.NewProc("CreateCompatibleDC")
	procTooltipCreateCompatibleBitmap = tooltipGdi32.NewProc("CreateCompatibleBitmap")
	procTooltipSelectObject           = tooltipGdi32.NewProc("SelectObject")
	procTooltipDeleteDC               = tooltipGdi32.NewProc("DeleteDC")
	procTooltipDeleteObject           = tooltipGdi32.NewProc("DeleteObject")
	procTooltipGetDIBits              = tooltipGdi32.NewProc("GetDIBits")
)

type tooltipRect struct {
	Left, Top, Right, Bottom int32
}

// TestCalendarDarkTooltipUsesDarkFill hovers the calendar refresh button and
// checks that the tip is a dark surface. MyGo's default tip is near-white in the dark theme.
func TestCalendarDarkTooltipUsesDarkFill(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "magpie-perch.exe")
	build := exec.Command("go", "build", "-tags", "mygo_nowebview,mygo_noinspector", "-o", exe, ".")
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build helper: %v\n%s", err, out)
	}

	state := filepath.Join(dir, "state")
	shot := filepath.Join(dir, "dark-tip.png")
	run := exec.Command(exe,
		"--fixture", filepath.Join("..", "fixtures", "quotas.sample.json"),
		"--state-dir", state,
		"--theme", "dark",
		"--calendar-open",
		"--auto-exit", "12",
	)
	if err := run.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = run.Process.Kill()
		_, _ = run.Process.Wait()
	}()

	hwnd := waitCalendarWindow(t, uint32(run.Process.Pid), 8*time.Second)
	rect := windowRect(hwnd)
	hoverX := int(rect.Right) - 70
	hoverY := int(rect.Top) + 30
	deadline := time.Now().Add(1100 * time.Millisecond)
	for time.Now().Before(deadline) {
		setCursorPos(hoverX, hoverY)
		time.Sleep(40 * time.Millisecond)
	}

	img := captureScreenRect(rect)
	f, err := os.Create(shot)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		t.Fatal(err)
	}
	f.Close()

	if box, ok := largestNearWhiteBox(img); ok {
		t.Fatalf("dark calendar tooltip is still near-white: box %+v; screenshot %s", box, shot)
	}
}

func waitCalendarWindow(t *testing.T, pid uint32, timeout time.Duration) uintptr {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if hwnd := findCalendarWindow(pid); hwnd != 0 {
			return hwnd
		}
		time.Sleep(150 * time.Millisecond)
	}
	t.Fatal("calendar window not found")
	return 0
}

func findCalendarWindow(pid uint32) uintptr {
	var found uintptr
	cb := syscall.NewCallback(func(hwnd uintptr, _ uintptr) uintptr {
		var windowPid uint32
		procTooltipGetWindowPid.Call(hwnd, uintptr(unsafe.Pointer(&windowPid)))
		if windowPid != pid {
			return 1
		}
		vis, _, _ := procTooltipIsVisible.Call(hwnd)
		if vis == 0 {
			return 1
		}
		buf := make([]uint16, 256)
		procTooltipGetWindowText.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		title := syscall.UTF16ToString(buf)
		if title == "栖木 · 周期日历" || title == "Perch · Reset calendar" {
			found = hwnd
			return 0
		}
		return 1
	})
	procTooltipEnumWindows.Call(cb, 0)
	return found
}

func windowRect(hwnd uintptr) tooltipRect {
	var rect tooltipRect
	procTooltipGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&rect)))
	return rect
}

func setCursorPos(x, y int) {
	procTooltipSetCursorPos.Call(uintptr(x), uintptr(y))
}

func captureScreenRect(rect tooltipRect) *image.RGBA {
	w := int(rect.Right - rect.Left)
	h := int(rect.Bottom - rect.Top)
	hdc, _, _ := procTooltipGetDC.Call(0)
	mem, _, _ := procTooltipCreateCompatibleDC.Call(hdc)
	bmp, _, _ := procTooltipCreateCompatibleBitmap.Call(hdc, uintptr(w), uintptr(h))
	old, _, _ := procTooltipSelectObject.Call(mem, bmp)
	procTooltipBitBlt.Call(mem, 0, 0, uintptr(w), uintptr(h), hdc, uintptr(rect.Left), uintptr(rect.Top), 0x00CC0020)
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	bi := bitmapInfo{
		Size:        40,
		Width:       int32(w),
		Height:      -int32(h),
		Planes:      1,
		BitCount:    32,
		Compression: 0,
	}
	procTooltipGetDIBits.Call(mem, bmp, 0, uintptr(h), uintptr(unsafe.Pointer(&img.Pix[0])), uintptr(unsafe.Pointer(&bi)), 0)
	procTooltipSelectObject.Call(mem, old)
	procTooltipDeleteObject.Call(bmp)
	procTooltipDeleteDC.Call(mem)
	procTooltipReleaseDC.Call(0, hdc)
	// GetDIBits returns BGRA.
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+2] = img.Pix[i+2], img.Pix[i]
		img.Pix[i+3] = 255
	}
	return img
}

type bitmapInfo struct {
	Size          uint32
	Width         int32
	Height        int32
	Planes        uint16
	BitCount      uint16
	Compression   uint32
	SizeImage     uint32
	XPelsPerMeter int32
	YPelsPerMeter int32
	ClrUsed       uint32
	ClrImportant  uint32
}

func largestNearWhiteBox(img *image.RGBA) (alignBox, bool) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	x0 := max(0, w-340)
	y1 := min(h-1, 110)
	match := func(x, y int) bool {
		i := img.PixOffset(x, y)
		r, g, bl := int(img.Pix[i]), int(img.Pix[i+1]), int(img.Pix[i+2])
		return r > 220 && g > 220 && bl > 220
	}
	var best alignBox
	found := false
	for _, box := range components(x0, 46, w-1, y1, match) {
		if box.width() >= 70 && box.height() >= 16 {
			if !found || box.width()*box.height() > best.width()*best.height() {
				best = box
				found = true
			}
		}
	}
	return best, found
}
