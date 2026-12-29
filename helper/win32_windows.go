//go:build windows

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"github.com/egoist/mygo"
)

var (
	kernel32DLL             = syscall.NewLazyDLL("kernel32.dll")
	user32DLL               = syscall.NewLazyDLL("user32.dll")
	dwmapiDLL               = syscall.NewLazyDLL("dwmapi.dll")
	comctl32DLL             = syscall.NewLazyDLL("comctl32.dll")
	gdi32DLL                = syscall.NewLazyDLL("gdi32.dll")
	procCreateMutexW        = kernel32DLL.NewProc("CreateMutexW")
	procGetDC               = user32DLL.NewProc("GetDC")
	procReleaseDC           = user32DLL.NewProc("ReleaseDC")
	procGetPixel            = gdi32DLL.NewProc("GetPixel")
	procCreateCompatibleDC  = gdi32DLL.NewProc("CreateCompatibleDC")
	procCreateDIBSection    = gdi32DLL.NewProc("CreateDIBSection")
	procSelectObject        = gdi32DLL.NewProc("SelectObject")
	procDeleteObject        = gdi32DLL.NewProc("DeleteObject")
	procDeleteDC            = gdi32DLL.NewProc("DeleteDC")
	procBitBlt              = gdi32DLL.NewProc("BitBlt")
	procSystemParamInfoW    = user32DLL.NewProc("SystemParametersInfoW")
	procMessageBeep         = user32DLL.NewProc("MessageBeep")
	procCloseHandle         = kernel32DLL.NewProc("CloseHandle")
	procGetWindowLongPtrW   = user32DLL.NewProc("GetWindowLongPtrW")
	procGetForegroundWindow = user32DLL.NewProc("GetForegroundWindow")
	procIsWindowVisible     = user32DLL.NewProc("IsWindowVisible")
	procGetWindowRect       = user32DLL.NewProc("GetWindowRect")
	procGetCursorPos        = user32DLL.NewProc("GetCursorPos")
	procGetClassNameW       = user32DLL.NewProc("GetClassNameW")
	procMonitorFromWindow   = user32DLL.NewProc("MonitorFromWindow")
	procGetMonitorInfoW     = user32DLL.NewProc("GetMonitorInfoW")
	procGetUserLocaleName   = kernel32DLL.NewProc("GetUserDefaultLocaleName")
	procDefWindowProcW      = user32DLL.NewProc("DefWindowProcW")
	procDwmGetWindowAttr    = dwmapiDLL.NewProc("DwmGetWindowAttribute")
	procSetWindowSubclass   = comctl32DLL.NewProc("SetWindowSubclass")
	procRemoveWindowSub     = comctl32DLL.NewProc("RemoveWindowSubclass")
	procDefSubclassProc     = comctl32DLL.NewProc("DefSubclassProc")
)

const (
	errorAlreadyExists = 183

	gwlStyle   = ^uintptr(15) // -16
	gwlExStyle = ^uintptr(19) // -20

	wsCaption    = 0x00C00000
	wsThickFrame = 0x00040000
	wsPopup      = 0x80000000

	wsExTopmost             = 0x00000008
	wsExToolWindow          = 0x00000080
	wsExNoActivate          = 0x08000000
	wsExNoRedirectionBitmap = 0x00200000

	wmNCDestroy     = 0x0082
	wmNCActivate    = 0x0086
	wmEnterSizeMove = 0x0231
	wmExitSizeMove  = 0x0232

	dwmwaExtendedFrameBounds    = 9
	dwmwaCloaked                = 14
	dwmwaWindowCornerPreference = 33
	dwmwaSystemBackdropType     = 38
	monitorDefaultToNearest     = 2

	activeBackdropSubclassID = 0x50455243 // 'PERC'

	srccopy = 0x00CC0020
)

var (
	activeBackdropOnce     sync.Once
	activeBackdropCallback uintptr
	hudMoveHooks           struct {
		mu    sync.RWMutex
		start func()
		end   func()
	}
)

func setHudMoveHooks(start, end func()) {
	hudMoveHooks.mu.Lock()
	hudMoveHooks.start = start
	hudMoveHooks.end = end
	hudMoveHooks.mu.Unlock()
}

func bindHudMoveWindow(_ *mygo.Window) {}

func setHudMoveIgnore(_ func() bool) {}

func fireHudMoveHook(start bool) {
	hudMoveHooks.mu.RLock()
	fn := hudMoveHooks.end
	if start {
		fn = hudMoveHooks.start
	}
	hudMoveHooks.mu.RUnlock()
	if fn != nil {
		fn()
	}
}

func getActiveBackdropCallback() uintptr {
	activeBackdropOnce.Do(func() {
		activeBackdropCallback = syscall.NewCallback(activeBackdropSubclassProc)
	})
	return activeBackdropCallback
}

func activeBackdropSubclassProc(hwnd, msg, wParam, lParam, uIdSubclass, dwRefData uintptr) uintptr {
	switch msg {
	case wmNCActivate:
		// Keep Windows 11 DWM Acrylic framed active even for DisableFocus HUD windows,
		// matching MyGo's own flyout/menu approach (lParam=-1 prevents legacy non-client paint).
		ret, _, _ := procDefSubclassProc.Call(hwnd, msg, 1, ^uintptr(0))
		return ret
	case wmNCDestroy:
		procRemoveWindowSub.Call(hwnd, activeBackdropCallback, uIdSubclass)
	case wmEnterSizeMove:
		fireHudMoveHook(true)
	case wmExitSizeMove:
		fireHudMoveHook(false)
	}
	ret, _, _ := procDefSubclassProc.Call(hwnd, msg, wParam, lParam)
	return ret
}

// installActiveBackdropSubclass attaches a lightweight comctl32 subclass so DWM keeps
// rendering live Acrylic blur on our non-activating HUD window on local Win11 desktops.
func installActiveBackdropSubclass(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	procSetWindowSubclass.Call(hwnd, getActiveBackdropCallback(), activeBackdropSubclassID, 0)
	// Frame active immediately without taking keyboard focus.
	procDefWindowProcW.Call(hwnd, wmNCActivate, 1, ^uintptr(0))
}

func prepareRelaunch(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: 0x00000008 | 0x00000200, // DETACHED_PROCESS | CREATE_NEW_PROCESS_GROUP
		HideWindow:    true,
	}
}

// InstanceLock represents an OS-level single-instance lock scoped to one state directory.
type InstanceLock struct {
	handle uintptr
}

func (l *InstanceLock) Release() {
	if l != nil && l.handle != 0 {
		procCloseHandle.Call(l.handle)
		l.handle = 0
	}
}

// acquireSingleInstance acquires a Windows named mutex scoped to scopeKey (e.g. stateDir)
// so sandboxed Magpie instances with separate HOME do not collide with the user's real instance.
func acquireSingleInstance(scopeKey string) (*InstanceLock, bool) {
	norm := strings.ToLower(strings.TrimSpace(scopeKey))
	sum := sha256.Sum256([]byte(norm))
	name := "Local\\MagpiePerchHelper_" + hex.EncodeToString(sum[:8])
	namePtr, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return &InstanceLock{}, true
	}
	h, _, callErr := procCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(namePtr)))
	if h == 0 {
		return &InstanceLock{}, true
	}
	if errno, ok := callErr.(syscall.Errno); ok && errno == errorAlreadyExists {
		procCloseHandle.Call(h)
		return nil, false
	}
	return &InstanceLock{handle: h}, true
}

type Win32Probe struct {
	HWND                string `json:"hwnd"`
	StyleHex            string `json:"styleHex"`
	ExStyleHex          string `json:"exStyleHex"`
	HasCaption          bool   `json:"hasCaption"`
	HasThickFrame       bool   `json:"hasThickFrame"`
	IsPopup             bool   `json:"isPopup"`
	IsTopmost           bool   `json:"isTopmost"`
	IsToolWindow        bool   `json:"isToolWindow"`
	IsNoActivate        bool   `json:"isNoActivate"`
	HasNoRedirBitmap    bool   `json:"hasNoRedirectionBitmap"`
	DwmCornerPreference uint32 `json:"dwmCornerPreference"`
	DwmSystemBackdrop   uint32 `json:"dwmSystemBackdrop"`
	ForegroundHWND      string `json:"foregroundHwnd"`
	IsForeground        bool   `json:"isForeground"`
	ExtFrameLeft        int32  `json:"extFrameLeft"`
	ExtFrameTop         int32  `json:"extFrameTop"`
	ExtFrameRight       int32  `json:"extFrameRight"`
	ExtFrameBottom      int32  `json:"extFrameBottom"`
}

type winRect struct {
	Left, Top, Right, Bottom int32
}

// displayPhysicalBounds returns the display's rectangle in screen pixels.
// id is mygo.Display.ID (an HMONITOR).
func displayPhysicalBounds(id int64) (x, y, w, h int, ok bool) {
	if id == 0 {
		return 0, 0, 0, 0, false
	}
	var mi winMonitorInfo
	mi.Size = uint32(unsafe.Sizeof(mi))
	if r, _, _ := procGetMonitorInfoW.Call(uintptr(id), uintptr(unsafe.Pointer(&mi))); r == 0 {
		return 0, 0, 0, 0, false
	}
	return int(mi.Monitor.Left), int(mi.Monitor.Top),
		int(mi.Monitor.Right - mi.Monitor.Left), int(mi.Monitor.Bottom - mi.Monitor.Top), true
}

// scratch structs stay out of the heap on the main-thread hot paths.
var (
	cursorPtPx   scratchPoint
	windowRectPx winRect
)

type scratchPoint struct{ X, Y int32 }

func cursorPhysicalPoint() (x, y int, ok bool) {
	if r, _, _ := syscall.Syscall(procGetCursorPos.Addr(), 1, uintptr(unsafe.Pointer(&cursorPtPx)), 0, 0); r == 0 {
		return 0, 0, false
	}
	return int(cursorPtPx.X), int(cursorPtPx.Y), true
}

func windowPhysicalBounds(hwnd uintptr) (x, y, w, h int, ok bool) {
	if hwnd == 0 {
		return 0, 0, 0, 0, false
	}
	if res, _, _ := syscall.Syscall(procGetWindowRect.Addr(), 2, hwnd, uintptr(unsafe.Pointer(&windowRectPx)), 0); res == 0 {
		return 0, 0, 0, 0, false
	}
	return int(windowRectPx.Left), int(windowRectPx.Top),
		int(windowRectPx.Right - windowRectPx.Left), int(windowRectPx.Bottom - windowRectPx.Top), true
}

func probeWindow(hwnd uintptr) Win32Probe {
	style, _, _ := procGetWindowLongPtrW.Call(hwnd, gwlStyle)
	exStyle, _, _ := procGetWindowLongPtrW.Call(hwnd, gwlExStyle)
	fg, _, _ := procGetForegroundWindow.Call()

	var cornerPref uint32
	procDwmGetWindowAttr.Call(hwnd, dwmwaWindowCornerPreference, uintptr(unsafe.Pointer(&cornerPref)), 4)

	var backdrop uint32
	procDwmGetWindowAttr.Call(hwnd, dwmwaSystemBackdropType, uintptr(unsafe.Pointer(&backdrop)), 4)

	var rect winRect
	procDwmGetWindowAttr.Call(hwnd, dwmwaExtendedFrameBounds, uintptr(unsafe.Pointer(&rect)), unsafe.Sizeof(rect))

	return Win32Probe{
		HWND:                fmt.Sprintf("0x%X", hwnd),
		StyleHex:            fmt.Sprintf("0x%08X", uint32(style)),
		ExStyleHex:          fmt.Sprintf("0x%08X", uint32(exStyle)),
		HasCaption:          (style & wsCaption) == wsCaption,
		HasThickFrame:       (style & wsThickFrame) != 0,
		IsPopup:             (style & wsPopup) != 0,
		IsTopmost:           (exStyle & wsExTopmost) != 0,
		IsToolWindow:        (exStyle & wsExToolWindow) != 0,
		IsNoActivate:        (exStyle & wsExNoActivate) != 0,
		HasNoRedirBitmap:    (exStyle & wsExNoRedirectionBitmap) != 0,
		DwmCornerPreference: cornerPref,
		DwmSystemBackdrop:   backdrop,
		ForegroundHWND:      fmt.Sprintf("0x%X", fg),
		IsForeground:        fg == hwnd && hwnd != 0,
		ExtFrameLeft:        rect.Left,
		ExtFrameTop:         rect.Top,
		ExtFrameRight:       rect.Right,
		ExtFrameBottom:      rect.Bottom,
	}
}

type winMonitorInfo struct {
	Size    uint32
	Monitor winRect
	Work    winRect
	Flags   uint32
}

var (
	fgFullMu    sync.Mutex
	fgFullAt    time.Time
	fgFullFg    uintptr
	fgFullOwn   uintptr
	fgFullState bool
	fgFullValid bool
)

// foregroundFullScreen reports whether the foreground app is a borderless or
// exclusive fullscreen window covering one whole monitor (not the desktop/shell
// and not our own notch window), mirroring codenotch's full_screen flag.
func foregroundFullScreen(own uintptr) bool {
	fg, _, _ := procGetForegroundWindow.Call()
	now := time.Now()
	fgFullMu.Lock()
	if fgFullValid && fgFullFg == fg && fgFullOwn == own && now.Sub(fgFullAt) < 200*time.Millisecond {
		res := fgFullState
		fgFullMu.Unlock()
		return res
	}
	fgFullMu.Unlock()
	result := foregroundFullScreenProbe(fg, own)
	fgFullMu.Lock()
	fgFullFg, fgFullOwn = fg, own
	fgFullAt, fgFullState, fgFullValid = now, result, true
	fgFullMu.Unlock()
	return result
}

func foregroundFullScreenProbe(fg, own uintptr) bool {
	if fg == 0 || fg == own {
		return false
	}
	if vis, _, _ := procIsWindowVisible.Call(fg); vis == 0 {
		return false
	}
	var cloaked uint32
	procDwmGetWindowAttr.Call(fg, dwmwaCloaked, uintptr(unsafe.Pointer(&cloaked)), 4)
	if cloaked != 0 {
		return false
	}
	var cls [64]uint16
	if n, _, _ := procGetClassNameW.Call(fg, uintptr(unsafe.Pointer(&cls[0])), uintptr(len(cls))); n > 0 {
		switch syscall.UTF16ToString(cls[:n]) {
		case "Progman", "WorkerW", "Shell_TrayWnd", "Shell_SecondaryTrayWnd":
			return false
		}
	}
	var rect winRect
	if ok, _, _ := procGetWindowRect.Call(fg, uintptr(unsafe.Pointer(&rect))); ok == 0 {
		return false
	}
	mon, _, _ := procMonitorFromWindow.Call(fg, monitorDefaultToNearest)
	if mon == 0 {
		return false
	}
	mi := winMonitorInfo{Size: uint32(unsafe.Sizeof(winMonitorInfo{}))}
	if ok, _, _ := procGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi))); ok == 0 {
		return false
	}
	covers := rect.Left <= mi.Monitor.Left && rect.Top <= mi.Monitor.Top &&
		rect.Right >= mi.Monitor.Right && rect.Bottom >= mi.Monitor.Bottom
	if !covers {
		return false
	}
	style, _, _ := procGetWindowLongPtrW.Call(fg, gwlStyle)
	// Maximized ordinary windows still carry caption + thick frame; borderless
	// fullscreen apps and exclusive games do not.
	return (style&wsCaption) != wsCaption || (style&wsThickFrame) == 0
}

// screenLuminanceAt samples one physical screen pixel and returns its perceived
// luminance (0..255). It fails if the pixel cannot be read.
// Retained for Windows benchmark comparison against the batched BitBlt sampler.
func screenLuminanceAt(x, y int) (float64, bool) {
	hdc, _, _ := procGetDC.Call(0)
	if hdc == 0 {
		return 0, false
	}
	defer procReleaseDC.Call(0, hdc)
	v, _, _ := procGetPixel.Call(hdc, uintptr(x), uintptr(y))
	if uint32(v) == 0xFFFFFFFF { // CLR_INVALID
		return 0, false
	}
	r := float64(v & 0xFF)
	g := float64((v >> 8) & 0xFF)
	b := float64((v >> 16) & 0xFF)
	return 0.2126*r + 0.7152*g + 0.0722*b, true
}

type winBitmapInfoHeader struct {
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

type winBitmapInfo struct {
	Header winBitmapInfoHeader
	Colors [1]uint32
}

// winBackdropSampler reuses a small 32-bit top-down DIBSection sized to the
// backdrop probe bounding box so all 8 sample points are captured in a single
// desktop BitBlt off the UI main thread.
type winBackdropSampler struct {
	mu     sync.Mutex
	dc     uintptr
	hbmp   uintptr
	oldBmp uintptr
	bits   unsafe.Pointer
	w, h   int
}

var sharedBackdropSampler winBackdropSampler

func (s *winBackdropSampler) ensureLocked(w, h int) bool {
	if w <= 0 || h <= 0 {
		return false
	}
	if s.dc != 0 && s.hbmp != 0 && s.bits != nil && s.w == w && s.h == h {
		return true
	}
	s.releaseLocked()
	dc, _, _ := procCreateCompatibleDC.Call(0)
	if dc == 0 {
		return false
	}
	bi := winBitmapInfo{
		Header: winBitmapInfoHeader{
			Size:        uint32(unsafe.Sizeof(winBitmapInfoHeader{})),
			Width:       int32(w),
			Height:      -int32(h), // top-down DIB
			Planes:      1,
			BitCount:    32,
			Compression: 0, // BI_RGB
		},
	}
	var bits unsafe.Pointer
	hbmp, _, _ := procCreateDIBSection.Call(dc, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if hbmp == 0 || bits == nil {
		procDeleteDC.Call(dc)
		return false
	}
	old, _, _ := procSelectObject.Call(dc, hbmp)
	s.dc, s.hbmp, s.bits, s.oldBmp = dc, hbmp, bits, old
	s.w, s.h = w, h
	return true
}

func (s *winBackdropSampler) releaseLocked() {
	if s.dc != 0 {
		if s.oldBmp != 0 {
			procSelectObject.Call(s.dc, s.oldBmp)
		}
		procDeleteDC.Call(s.dc)
	}
	if s.hbmp != 0 {
		procDeleteObject.Call(s.hbmp)
	}
	s.dc, s.hbmp, s.bits, s.oldBmp = 0, 0, nil, 0
	s.w, s.h = 0, 0
}

func (s *winBackdropSampler) release() {
	s.mu.Lock()
	s.releaseLocked()
	s.mu.Unlock()
}

func (s *winBackdropSampler) sample(pts [8]backdropPoint) (float64, bool) {
	minX, minY, w, h, ok := backdropBoundingBox(pts[:])
	if !ok {
		return 0, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.ensureLocked(w, h) {
		return 0, false
	}
	screenDC, _, _ := procGetDC.Call(0)
	if screenDC == 0 {
		return 0, false
	}
	defer procReleaseDC.Call(0, screenDC)
	ret, _, _ := procBitBlt.Call(
		s.dc, 0, 0, uintptr(w), uintptr(h),
		screenDC, uintptr(minX), uintptr(minY),
		srccopy,
	)
	if ret == 0 {
		return 0, false
	}
	buf := unsafe.Slice((*byte)(s.bits), w*h*4)
	return backdropLuminanceFromBGRA(buf, w, h, minX, minY, pts[:])
}

// sampleScreenBackdrop captures the bounding box of the 8 probe coordinates in
// one desktop BitBlt and returns their average perceived luminance (0..255).
func sampleScreenBackdrop(pts [8]backdropPoint) (float64, bool) {
	return sharedBackdropSampler.sample(pts)
}

// resetBackdropSampler releases cached GDI handles for the backdrop sampler.
func resetBackdropSampler() {
	sharedBackdropSampler.release()
}

var (
	animPrefAt atomic.Int64
	animPrefOn atomic.Bool
)

// systemAnimationsEnabled reports the Windows "Show animations in Windows"
// accessibility setting (SPI_GETCLIENTAREAANIMATION), used like codenotch's
// prefers-reduced-motion to skip motion when the user asks for less of it.
// The notch poll reads this every 12ms, so cache the SPI answer briefly.
func systemAnimationsEnabled() bool {
	now := time.Now().UnixNano()
	if at := animPrefAt.Load(); at != 0 && now-at < int64(2*time.Second) {
		return animPrefOn.Load()
	}
	var on int32
	r, _, _ := procSystemParamInfoW.Call(0x1042, 0, uintptr(unsafe.Pointer(&on)), 0)
	result := r == 0 || on != 0
	animPrefOn.Store(result)
	animPrefAt.Store(now)
	return result
}

// playAlertSound plays the standard Windows asterisk chime for reset alerts.
func playAlertSound() {
	procMessageBeep.Call(0x00000040)
}

// systemLocale returns the Windows user default UI locale (e.g. "zh-CN") for resolving Magpie's lang=system.
func systemLocale() string {
	buf := make([]uint16, 85)
	n, _, _ := procGetUserLocaleName.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return systemLocaleFallback()
	}
	return syscall.UTF16ToString(buf[:n-1])
}
