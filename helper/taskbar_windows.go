//go:build windows

package main

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"github.com/egoist/mygo"
)

// --- Win32 bindings for the taskbar child strip ---

var (
	tbUser32   = syscall.NewLazyDLL("user32.dll")
	tbGdi32    = syscall.NewLazyDLL("gdi32.dll")
	tbKernel32 = syscall.NewLazyDLL("kernel32.dll")
	tbAdvapi32 = syscall.NewLazyDLL("advapi32.dll")
	tbOle32    = syscall.NewLazyDLL("ole32.dll")

	tbProcRegisterClassExW           = tbUser32.NewProc("RegisterClassExW")
	tbProcUnregisterClassW           = tbUser32.NewProc("UnregisterClassW")
	tbProcCreateWindowExW            = tbUser32.NewProc("CreateWindowExW")
	tbProcDefWindowProcW             = tbUser32.NewProc("DefWindowProcW")
	tbProcDestroyWindow              = tbUser32.NewProc("DestroyWindow")
	tbProcFindWindowW                = tbUser32.NewProc("FindWindowW")
	tbProcFindWindowExW              = tbUser32.NewProc("FindWindowExW")
	tbProcIsWindow                   = tbUser32.NewProc("IsWindow")
	tbProcIsWindowVisible            = tbUser32.NewProc("IsWindowVisible")
	tbProcIsChild                    = tbUser32.NewProc("IsChild")
	tbProcGetParent                  = tbUser32.NewProc("GetParent")
	tbProcGetWindowRect              = tbUser32.NewProc("GetWindowRect")
	tbProcGetClientRect              = tbUser32.NewProc("GetClientRect")
	tbProcClientToScreen             = tbUser32.NewProc("ClientToScreen")
	tbProcSetWindowPos               = tbUser32.NewProc("SetWindowPos")
	tbProcShowWindow                 = tbUser32.NewProc("ShowWindow")
	tbProcUpdateLayeredWindow        = tbUser32.NewProc("UpdateLayeredWindow")
	tbProcGetWindowLongPtrW          = tbUser32.NewProc("GetWindowLongPtrW")
	tbProcSetWindowLongPtrW          = tbUser32.NewProc("SetWindowLongPtrW")
	tbProcGetDpiForWindow            = tbUser32.NewProc("GetDpiForWindow")
	tbProcGetWindowDpiAwarenessCtx   = tbUser32.NewProc("GetWindowDpiAwarenessContext")
	tbProcSetThreadDpiAwarenessCtx   = tbUser32.NewProc("SetThreadDpiAwarenessContext")
	tbProcMonitorFromWindow          = tbUser32.NewProc("MonitorFromWindow")
	tbProcGetMonitorInfoW            = tbUser32.NewProc("GetMonitorInfoW")
	tbProcGetForegroundWindow        = tbUser32.NewProc("GetForegroundWindow")
	tbProcGetClassNameW              = tbUser32.NewProc("GetClassNameW")
	tbProcGetWindowThreadProcessID   = tbUser32.NewProc("GetWindowThreadProcessId")
	tbProcTrackMouseEvent            = tbUser32.NewProc("TrackMouseEvent")
	tbProcGetCursorPos               = tbUser32.NewProc("GetCursorPos")
	tbProcValidateRect               = tbUser32.NewProc("ValidateRect")
	tbProcLoadCursorW                = tbUser32.NewProc("LoadCursorW")
	tbProcSetCursor                  = tbUser32.NewProc("SetCursor")
	tbProcSetCapture                 = tbUser32.NewProc("SetCapture")
	tbProcReleaseCapture             = tbUser32.NewProc("ReleaseCapture")
	tbProcCreateCompatibleDC         = tbGdi32.NewProc("CreateCompatibleDC")
	tbProcCreateDIBSection           = tbGdi32.NewProc("CreateDIBSection")
	tbProcSelectObject               = tbGdi32.NewProc("SelectObject")
	tbProcDeleteObject               = tbGdi32.NewProc("DeleteObject")
	tbProcDeleteDC                   = tbGdi32.NewProc("DeleteDC")
	tbProcCreateFontW                = tbGdi32.NewProc("CreateFontW")
	tbProcSetBkMode                  = tbGdi32.NewProc("SetBkMode")
	tbProcSetTextColor               = tbGdi32.NewProc("SetTextColor")
	tbProcDrawTextW                  = tbUser32.NewProc("DrawTextW")
	tbProcGetTextExtentPoint32W      = tbGdi32.NewProc("GetTextExtentPoint32W")
	tbProcGetModuleHandleW           = tbKernel32.NewProc("GetModuleHandleW")
	tbProcLstrlenW                   = tbKernel32.NewProc("lstrlenW")
	tbProcOpenProcess                = tbKernel32.NewProc("OpenProcess")
	tbProcQueryFullProcessImageNameW = tbKernel32.NewProc("QueryFullProcessImageNameW")
	tbProcCloseHandle                = tbKernel32.NewProc("CloseHandle")
	tbProcRegOpenKeyExW              = tbAdvapi32.NewProc("RegOpenKeyExW")
	tbProcRegQueryValueExW           = tbAdvapi32.NewProc("RegQueryValueExW")
	tbProcRegCloseKey                = tbAdvapi32.NewProc("RegCloseKey")
	tbProcCoInitializeEx             = tbOle32.NewProc("CoInitializeEx")
	tbProcCoCreateInstance           = tbOle32.NewProc("CoCreateInstance")
	tbProcCoUninitialize             = tbOle32.NewProc("CoUninitialize")
)

const (
	tbStripClass = "PerchTaskbarStrip"
	tbCardClass  = "PerchTaskbarCard"

	tbWSChild        = 0x40000000
	tbWSClipSiblings = 0x04000000
	tbWSVisible      = 0x10000000
	tbWSPopup        = 0x80000000

	tbWSExLayered     = 0x00080000
	tbWSExNoActivate  = 0x08000000
	tbWSExToolWindow  = 0x00000080
	tbWSExTopmost     = 0x00000008
	tbWSExTransparent = 0x00000020

	tbSWPNoSize     = 0x0001
	tbSWPNoMove     = 0x0002
	tbSWPHideWindow = 0x0080
	tbSWPNoActivate = 0x0010
	tbSWPShowWindow = 0x0040

	tbHWNDTop     = 0
	tbHWNDTopmost = ^uintptr(0)

	tbWMNCCreate       = 0x0081
	tbWMDestroy        = 0x0002
	tbWMPaint          = 0x000F
	tbWMEraseBkgnd     = 0x0014
	tbWMSettingChange  = 0x001A
	tbWMSetCursor      = 0x0020
	tbWMNCHitTest      = 0x0084
	tbWMMouseActivate  = 0x0021
	tbWMMouseMove      = 0x0200
	tbWMLButtonDown    = 0x0201
	tbWMLButtonUp      = 0x0202
	tbWMRButtonDown    = 0x0204
	tbWMRButtonUp      = 0x0205
	tbWMCaptureChanged = 0x0215
	tbWMMouseLeave     = 0x02A3
	tbWMCancelMode     = 0x001F
	tbWMNCDestroy      = 0x0082
	tbWMMouseWheel     = 0x020A

	tbSWHide = 0

	tbTMELEAVE = 0x0002

	tbDTLeft        = 0x0000
	tbDTCenter      = 0x0001
	tbDTRight       = 0x0002
	tbDTVCenter     = 0x0004
	tbDTSingleLine  = 0x0020
	tbDTNoPrefix    = 0x0800
	tbDTEndEllipsis = 0x8000

	tbGWLStyle          = ^uintptr(15) // -16
	tbGWLExStyle        = ^uintptr(19) // -20
	tbWSWhatsCaption    = 0x00C00000
	tbWSWhatsThickFrame = 0x00040000

	tbProcessQueryLimitedInformation = 0x1000
	tbMonitorDefaultToPrimary        = 1
)

type tbWinRect struct {
	Left, Top, Right, Bottom int32
}

type tbRect = tbWinRect

type tbWinPoint struct{ X, Y int32 }

type tbSize struct{ W, H int32 }

type tbWndClassEx struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type tbBitmapInfoHeader struct {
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

type tbBitmapInfo struct {
	Header tbBitmapInfoHeader
	Colors uint32
}

type tbBlendFunction struct {
	BlendOp, BlendFlags, SourceConstantAlpha, AlphaFormat byte
}

type tbMonitorInfo struct {
	Size    uint32
	Monitor tbWinRect
	Work    tbWinRect
	Flags   uint32
}

type tbTrackMouseEvent struct {
	Size      uint32
	Flags     uint32
	HwndTrack uintptr
	HoverTime uint32
}

type tbGUID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

var (
	tbCLSIDCUIAutomation = tbGUID{0xff48dba4, 0x60ef, 0x4201, [8]byte{0xaa, 0x87, 0x54, 0x10, 0x3e, 0xef, 0x59, 0x4e}}
	tbIIDIUIAutomation   = tbGUID{0x30cbe57d, 0xd9d0, 0x452a, [8]byte{0xab, 0x13, 0x7a, 0xc5, 0xac, 0x48, 0x25, 0xee}}
	tbIIDIUIAutomation2  = tbGUID{0x34723aff, 0x0c9d, 0x49d0, [8]byte{0x98, 0x96, 0x7a, 0xb5, 0x2d, 0xf8, 0xcd, 0x8a}}
)

func tbUTF16(s string) *uint16 {
	p, err := syscall.UTF16PtrFromString(s)
	if err != nil {
		p, _ = syscall.UTF16PtrFromString("")
	}
	return p
}

func tbUTF16PtrToString(ptr uintptr) string {
	if ptr == 0 {
		return ""
	}
	n, _, _ := tbProcLstrlenW.Call(ptr)
	if n == 0 || n > 1024 {
		return ""
	}
	buf := make([]uint16, int(n))
	_, _, _ = tbProcRtlMoveMemory.Call(uintptr(unsafe.Pointer(&buf[0])), ptr, n*2)
	return syscall.UTF16ToString(buf)
}

// --- bitmap surface for UpdateLayeredWindow ---

type tbBitmapSurface struct {
	dc, hbmp, oldBmp uintptr
	bits             unsafe.Pointer
	w, h             int
}

func newTbBitmapSurface() *tbBitmapSurface { return &tbBitmapSurface{} }

func (s *tbBitmapSurface) ensure(w, h int) bool {
	if w <= 0 || h <= 0 {
		return false
	}
	if s.dc != 0 && s.hbmp != 0 && s.w == w && s.h == h {
		return true
	}
	s.release()
	dc, _, _ := tbProcCreateCompatibleDC.Call(0)
	if dc == 0 {
		return false
	}
	bi := tbBitmapInfo{}
	bi.Header = tbBitmapInfoHeader{
		Size:        uint32(unsafe.Sizeof(tbBitmapInfoHeader{})),
		Width:       int32(w),
		Height:      -int32(h),
		Planes:      1,
		BitCount:    32,
		Compression: 0,
	}
	var bits unsafe.Pointer
	hbmp, _, _ := tbProcCreateDIBSection.Call(dc, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if hbmp == 0 || bits == nil {
		tbProcDeleteDC.Call(dc)
		return false
	}
	old, _, _ := tbProcSelectObject.Call(dc, hbmp)
	s.dc, s.hbmp, s.bits, s.oldBmp = dc, hbmp, bits, old
	s.w, s.h = w, h
	return true
}

func (s *tbBitmapSurface) pixels() []uint32 {
	if s.bits == nil || s.w <= 0 || s.h <= 0 {
		return nil
	}
	return unsafe.Slice((*uint32)(s.bits), s.w*s.h)
}

func (s *tbBitmapSurface) release() {
	if s.dc != 0 {
		if s.oldBmp != 0 {
			tbProcSelectObject.Call(s.dc, s.oldBmp)
		}
		tbProcDeleteDC.Call(s.dc)
	}
	if s.hbmp != 0 {
		tbProcDeleteObject.Call(s.hbmp)
	}
	s.dc, s.hbmp, s.bits, s.oldBmp = 0, 0, nil, 0
	s.w, s.h = 0, 0
}

// --- window class registration & helpers ---

var (
	tbWndProcCb uintptr
	tbHinstance uintptr
	tbClassOnce sync.Once
	tbClassErr  error
	tbWindows   sync.Map // hwnd -> *taskbarRuntime
)

func tbEnsureClasses() error {
	tbClassOnce.Do(func() {
		tbWndProcCb = syscall.NewCallback(tbWindowProc)
		tbHinstance, _, _ = tbProcGetModuleHandleW.Call(0)
		for _, name := range []string{tbStripClass, tbCardClass} {
			cls := tbUTF16(name)
			wc := tbWndClassEx{
				cbSize:        uint32(unsafe.Sizeof(tbWndClassEx{})),
				lpfnWndProc:   tbWndProcCb,
				hInstance:     tbHinstance,
				lpszClassName: cls,
			}
			r, _, _ := tbProcRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
			if r == 0 {
				if e, ok := syscall.GetLastError().(syscall.Errno); ok && e != 0 && e != 1410 { // ERROR_CLASS_ALREADY_EXISTS
					tbClassErr = e
				}
			}
		}
	})
	return tbClassErr
}

var (
	tbIsWindowFn     = tbIsWindow
	tbSetWindowPosFn = tbSetWindowPos
	tbSystemDarkFn   = tbSystemDark
	tbRunOnMain      = mygo.RunOnMain
)

func tbSetWindowPos(hwnd, insertAfter uintptr, x, y, cx, cy int32, flags uintptr) {
	tbProcSetWindowPos.Call(hwnd, insertAfter, uintptr(x), uintptr(y), uintptr(cx), uintptr(cy), flags)
}

func tbIsWindow(hwnd uintptr) bool {
	if hwnd == 0 {
		return false
	}
	r, _, _ := tbProcIsWindow.Call(hwnd)
	return r != 0
}

func tbGetWindowRect(hwnd uintptr) (taskbarRect, bool) {
	var r tbWinRect
	if ok, _, _ := tbProcGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r))); ok == 0 {
		return taskbarRect{}, false
	}
	return taskbarRect{int(r.Left), int(r.Top), int(r.Right), int(r.Bottom)}, true
}

func tbClientOrigin(hwnd uintptr) (int, int, bool) {
	var p tbWinPoint
	if ok, _, _ := tbProcClientToScreen.Call(hwnd, uintptr(unsafe.Pointer(&p))); ok == 0 {
		return 0, 0, false
	}
	return int(p.X), int(p.Y), true
}

func tbMonitorRectForWindow(hwnd uintptr) (taskbarRect, bool) {
	mon, _, _ := tbProcMonitorFromWindow.Call(hwnd, tbMonitorDefaultToPrimary)
	if mon == 0 {
		return taskbarRect{}, false
	}
	mi := tbMonitorInfo{Size: uint32(unsafe.Sizeof(tbMonitorInfo{}))}
	if ok, _, _ := tbProcGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi))); ok == 0 {
		return taskbarRect{}, false
	}
	m := mi.Monitor
	return taskbarRect{int(m.Left), int(m.Top), int(m.Right), int(m.Bottom)}, true
}

func tbClientRect(hwnd uintptr) (taskbarRect, bool) {
	var rc tbWinRect
	if ok, _, _ := tbProcGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&rc))); ok == 0 {
		return taskbarRect{}, false
	}
	var p tbWinPoint
	if ok, _, _ := tbProcClientToScreen.Call(hwnd, uintptr(unsafe.Pointer(&p))); ok == 0 {
		return taskbarRect{}, false
	}
	return taskbarRect{int(p.X) + int(rc.Left), int(p.Y) + int(rc.Top), int(p.X) + int(rc.Right), int(p.Y) + int(rc.Bottom)}, true
}

func tbClassName(hwnd uintptr) string {
	if hwnd == 0 {
		return ""
	}
	var buf [256]uint16
	n, _, _ := tbProcGetClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:n])
}

type tbProcCache struct {
	hwnd uintptr
	pid  uint32
	name string
	ok   bool
}

func tbForegroundProcess(hwnd uintptr, cache *tbProcCache) string {
	if hwnd == 0 {
		return ""
	}
	var pid uint32
	tbProcGetWindowThreadProcessID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if cache != nil && cache.ok && cache.hwnd == hwnd && cache.pid == pid {
		return cache.name
	}
	name := ""
	if pid != 0 {
		h, _, _ := tbProcOpenProcess.Call(tbProcessQueryLimitedInformation, 0, uintptr(pid))
		if h != 0 {
			defer tbProcCloseHandle.Call(h)
			var buf [1024]uint16
			size := uint32(len(buf))
			r, _, _ := tbProcQueryFullProcessImageNameW.Call(h, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)))
			if r != 0 && size > 0 {
				full := syscall.UTF16ToString(buf[:size])
				if i := strings.LastIndex(full, "\\"); i >= 0 {
					full = full[i+1:]
				}
				name = strings.ToLower(full)
			}
		}
	}
	if cache != nil {
		*cache = tbProcCache{hwnd: hwnd, pid: pid, name: name, ok: true}
	}
	return name
}

func tbDesktopVisible(bar uintptr, bounds taskbarRect, fg uintptr, procCache *tbProcCache) bool {
	if vis, _, _ := tbProcIsWindowVisible.Call(bar); vis == 0 {
		return false
	}
	monitor, ok := tbMonitorRectForWindow(bar)
	if !ok {
		return false
	}
	if bounds.Top < monitor.Top || bounds.Bottom > monitor.Bottom || bounds.height() < 20 {
		return false
	}
	cls := tbClassName(fg)
	if taskbarShellSurface(cls, "") {
		return true
	}
	client, ok := tbClientRect(fg)
	if !ok {
		style, _, _ := tbProcGetWindowLongPtrW.Call(fg, tbGWLStyle)
		if uint32(style)&(tbWSWhatsCaption|tbWSWhatsThickFrame) == 0 {
			if r, ok2 := tbGetWindowRect(fg); ok2 {
				client = r
				ok = true
			}
		}
	}
	if !ok || !taskbarClientCoversMonitor(client, monitor) {
		return true
	}
	proc := tbForegroundProcess(fg, procCache)
	return taskbarShellSurface(cls, proc)
}

func tbWithParentDPI(parent uintptr, fn func()) {
	ctx, _, _ := tbProcGetWindowDpiAwarenessCtx.Call(parent)
	if ctx == 0 {
		fn()
		return
	}
	old, _, _ := tbProcSetThreadDpiAwarenessCtx.Call(ctx)
	fn()
	if old != 0 {
		tbProcSetThreadDpiAwarenessCtx.Call(old)
	}
}

func tbUpdateLayered(hwnd uintptr, surf *tbBitmapSurface, w, h int) bool {
	if hwnd == 0 || surf == nil || surf.dc == 0 {
		return false
	}
	sz := tbSize{W: int32(w), H: int32(h)}
	var src tbWinPoint
	bf := tbBlendFunction{BlendOp: 0, BlendFlags: 0, SourceConstantAlpha: 255, AlphaFormat: 1}
	r, _, _ := tbProcUpdateLayeredWindow.Call(
		hwnd, 0, 0, uintptr(unsafe.Pointer(&sz)), surf.dc,
		uintptr(unsafe.Pointer(&src)), 0, uintptr(unsafe.Pointer(&bf)), 2, // ULW_ALPHA
	)
	return r != 0
}

// --- system theme ---

func tbSystemDark() bool {
	hkey := uintptr(0)
	sub := tbUTF16(`Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`)
	r, _, _ := tbProcRegOpenKeyExW.Call(0x80000001, uintptr(unsafe.Pointer(sub)), 0, 0x20019, uintptr(unsafe.Pointer(&hkey)))
	if r != 0 || hkey == 0 {
		return false
	}
	defer tbProcRegCloseKey.Call(hkey)
	name := tbUTF16("AppsUseLightTheme")
	var val, typ uint32
	size := uint32(4)
	r, _, _ = tbProcRegQueryValueExW.Call(hkey, uintptr(unsafe.Pointer(name)), 0, uintptr(unsafe.Pointer(&typ)), uintptr(unsafe.Pointer(&val)), uintptr(unsafe.Pointer(&size)))
	if r == 0 && size >= 4 {
		return val == 0
	}
	return false
}

// --- UIA occupancy detection (read-only tree walk, MTA thread) ---

func tbComCall(obj unsafe.Pointer, idx int, args ...uintptr) uintptr {
	if obj == nil {
		return 0x80004003
	}
	vtbl := *(*unsafe.Pointer)(obj)
	fn := *(*uintptr)(unsafe.Add(vtbl, uintptr(idx)*unsafe.Sizeof(uintptr(0))))
	callArgs := make([]uintptr, 1+len(args))
	callArgs[0] = uintptr(obj)
	copy(callArgs[1:], args)
	r, _, _ := syscall.SyscallN(fn, callArgs...)
	return r
}

func tbComRelease(obj unsafe.Pointer) {
	if obj != nil {
		tbComCall(obj, 2)
	}
}

func tbInitUIA() unsafe.Pointer {
	hr, _, _ := tbProcCoInitializeEx.Call(0, 0) // COINIT_MULTITHREADED
	if uint32(hr) != 0 && uint32(hr) != 1 {     // S_OK / S_FALSE
		return nil
	}
	var uia unsafe.Pointer
	clsid := tbCLSIDCUIAutomation
	iid := tbIIDIUIAutomation
	hr, _, _ = tbProcCoCreateInstance.Call(
		uintptr(unsafe.Pointer(&clsid)), 0, 1, /* CLSCTX_INPROC_SERVER */
		uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&uia)),
	)
	runtime.KeepAlive(&clsid)
	runtime.KeepAlive(&iid)
	if uint32(hr) != 0 || uia == nil {
		tbProcCoUninitialize.Call()
		return nil
	}
	var uia2 unsafe.Pointer
	iid2 := tbIIDIUIAutomation2
	hr = tbComCall(uia, 0, uintptr(unsafe.Pointer(&iid2)), uintptr(unsafe.Pointer(&uia2)))
	runtime.KeepAlive(&iid2)
	if uint32(hr) == 0 && uia2 != nil {
		tbComCall(uia2, 61, 400) // put_ConnectionTimeout
		tbComCall(uia2, 63, 400) // put_TransactionTimeout
		tbComRelease(uia2)
	}
	return uia
}

func tbOccupied(uia unsafe.Pointer, bar uintptr, bounds taskbarRect, strip uintptr) ([]taskbarRect, bool) {
	if uia == nil || bar == 0 {
		return nil, false
	}
	var root unsafe.Pointer
	if uint32(tbComCall(uia, 6, bar, uintptr(unsafe.Pointer(&root)))) != 0 || root == nil {
		return nil, false
	}
	defer tbComRelease(root)
	var walker unsafe.Pointer
	if uint32(tbComCall(uia, 16, uintptr(unsafe.Pointer(&walker)))) != 0 || walker == nil {
		return nil, false
	}
	defer tbComRelease(walker)
	var first unsafe.Pointer
	if uint32(tbComCall(walker, 4, uintptr(root), uintptr(unsafe.Pointer(&first)))) != 0 {
		return nil, false
	}
	if first == nil {
		return nil, false
	}
	stack := []unsafe.Pointer{first}
	occupied := make([]taskbarRect, 0, 32)
	visited := 0
	selfPid := int32(os.Getpid())
	releaseStack := func() {
		for _, e := range stack {
			tbComRelease(e)
		}
	}
	for len(stack) > 0 {
		n := len(stack) - 1
		e := stack[n]
		stack = stack[:n]
		visited++
		if visited > 1600 {
			tbComRelease(e)
			releaseStack()
			return nil, false
		}
		var sib unsafe.Pointer
		if uint32(tbComCall(walker, 6, uintptr(e), uintptr(unsafe.Pointer(&sib)))) == 0 && sib != nil {
			stack = append(stack, sib)
		}
		var native unsafe.Pointer
		tbComCall(e, 36, uintptr(unsafe.Pointer(&native)))
		var pid int32
		tbComCall(e, 20, uintptr(unsafe.Pointer(&pid)))
		ours := pid == selfPid
		if !ours && native != nil && strip != 0 {
			nativeHWND := uintptr(native)
			if nativeHWND == strip {
				ours = true
			} else if r, _, _ := tbProcIsChild.Call(strip, nativeHWND); r != 0 {
				ours = true
			}
		}
		if ours {
			tbComRelease(e)
			continue
		}
		var offscreen int32
		if uint32(tbComCall(e, 38, uintptr(unsafe.Pointer(&offscreen)))) == 0 && offscreen != 0 {
			tbComRelease(e)
			continue
		}
		var child unsafe.Pointer
		if uint32(tbComCall(walker, 4, uintptr(e), uintptr(unsafe.Pointer(&child)))) == 0 && child != nil {
			stack = append(stack, child)
		}
		var ct int32
		if uint32(tbComCall(e, 21, uintptr(unsafe.Pointer(&ct)))) != 0 {
			tbComRelease(e)
			continue
		}
		switch ct {
		case 50000, 50007, 50011, 50020, 50006, 50005: // Button, ListItem, MenuItem, Text, Image, Hyperlink
		default:
			tbComRelease(e)
			continue
		}
		var r tbWinRect
		if uint32(tbComCall(e, 43, uintptr(unsafe.Pointer(&r)))) != 0 {
			tbComRelease(e)
			releaseStack()
			return nil, false
		}
		w := int(r.Right - r.Left)
		h := int(r.Bottom - r.Top)
		if w > 0 && h > 0 && w < bounds.width()/2 {
			occupied = append(occupied, taskbarRect{int(r.Left), int(r.Top), int(r.Right), int(r.Bottom)})
		}
		tbComRelease(e)
	}
	tray, _, _ := tbProcFindWindowExW.Call(bar, 0, uintptr(unsafe.Pointer(tbUTF16("TrayNotifyWnd"))), 0)
	if tray != 0 {
		if r, ok := tbGetWindowRect(tray); ok {
			r.Right = bounds.Right
			occupied = append(occupied, r)
		}
	}
	if len(occupied) == 0 {
		return nil, false
	}
	return occupied, true
}

// --- main-thread runtime ---

type tbLayoutMsg struct {
	enabled bool
	parent  uintptr
	monitor taskbarRect
	screen  taskbarRect
	local   taskbarRect
	width   int
	height  int
	dpi     float64
}

// tbPointerState mirrors codenotch's strip Input: presses latch an account key
// so a release only counts when it lands on the same account, even if the
// accounts moved or the reading changed between press and release.
type tbPointerState struct {
	pressed      string
	rightPressed string
	rightDown    bool
}

// releaseLeft clears the left press and returns the account to refresh, or ""
// when the release did not match (including a second release).
func (in *tbPointerState) releaseLeft(selected string) string {
	pressed := in.pressed
	in.pressed = ""
	if pressed != "" && pressed == selected {
		return selected
	}
	return ""
}

// releaseRight clears the right press and reports whether it was a click on
// the same account (or the same empty area) the button went down on.
func (in *tbPointerState) releaseRight(selected string) bool {
	matched := in.rightDown && in.rightPressed == selected
	in.rightDown = false
	in.rightPressed = ""
	return matched
}

func (in *tbPointerState) reset() {
	*in = tbPointerState{}
}

type taskbarRuntime struct {
	app  *perchApp
	text *tbTextEngine

	stripSurf *tbBitmapSurface
	cardSurf  *tbBitmapSurface
	stripCanv *tbCanvas
	cardCanv  *tbCanvas

	stripHwnd       uintptr
	cardHwnd        uintptr
	stripParent     uintptr
	stripHwndAtomic atomic.Uint64
	stopped         atomic.Bool

	enabled bool
	visible bool

	stripW, stripH int
	stripScreen    taskbarRect
	stripLocal     taskbarRect
	monitor        taskbarRect
	dpi            float64

	snap taskbarSnapshot
	dark bool

	hover int
	input tbPointerState

	// refreshing holds each clicked cell's key until its pressed size ends.
	refreshing map[string]time.Time
	icons      tbIconCache

	activityMu sync.Mutex
	workStates map[string]string
	shown      atomic.Bool

	cardVisible     bool
	cardInteractive bool
	cardIdx         int
	cardScroll      int
	cardMaxScroll   int
	hoverEpoch      uint64
	hideAt          time.Time

	cardX, cardY, cardW, cardH int
	glideEpoch                 uint64

	layoutKey   string
	layoutSlots []taskbarSlot

	stripBaseKey uint64
	stripBaseW   int
	stripBaseH   int
	stripBasePx  []uint8

	watchStatus atomic.Int32

	holdUntil time.Time
	holdIdx   int

	occupiedScans atomic.Uint64

	// Optional hooks used only in unit tests; nil in production.
	testApplyLayout func(tbLayoutMsg)
	testRenderStrip func()
	testShowCard    func()
}

func (a *perchApp) startTaskbar() {
	if a.taskbar != nil {
		return
	}
	rt := &taskbarRuntime{
		app:       a,
		text:      newTbTextEngine(),
		stripSurf: newTbBitmapSurface(),
		cardSurf:  newTbBitmapSurface(),
		hover:     -1,
		cardIdx:   -1,
		holdIdx:   -1,
	}
	a.taskbar = rt
	go rt.watch(a.ctx)
	go rt.watchActivity(a.ctx)
	go func() {
		t := time.NewTicker(80 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-a.ctx.Done():
				return
			case <-t.C:
				mygo.RunOnMain(func() {
					if !rt.stopped.Load() {
						rt.tick()
					}
				})
			}
		}
	}()
}

func (a *perchApp) stopTaskbar() {
	rt := a.taskbar
	if rt == nil {
		return
	}
	rt.stopped.Store(true)
	rt.destroyWindows()
	if rt.text != nil {
		rt.text.release()
	}
	if rt.stripSurf != nil {
		rt.stripSurf.release()
	}
	if rt.cardSurf != nil {
		rt.cardSurf.release()
	}
	a.taskbar = nil
}

func (a *perchApp) taskbarActive() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.taskbarActiveLocked()
}

// applyTaskbarMode reconciles the HUD/notch and tray with the active mode.
// Runs on the main thread.
func (a *perchApp) applyTaskbarMode() {
	a.mu.Lock()
	active := EffectiveTaskbarMode(a.cfg, a.winState) != "off"
	hidden := a.winState.Hidden
	docked := a.winState.Docked
	a.mu.Unlock()
	rt := a.taskbar
	if active {
		if rt != nil {
			rt.enabled = true
		}
		if a.win != nil && !a.win.IsDestroyed() && a.win.IsVisible() {
			a.win.Hide()
		}
		if a.notch != nil {
			if a.notch.Dragging {
				a.notch.Dragging = false
			}
			if a.notch.WinVisible && a.notch.win != nil && !a.notch.win.IsDestroyed() {
				a.notch.win.Hide()
			}
			a.notch.WinVisible = false
			if a.notch.win != nil && !a.notch.win.IsDestroyed() {
				a.notch.win.SetInputRegion(nil)
			}
			a.notch.lastInputKey = ""
		}
		a.rebuildTrayMenu()
		return
	}
	if rt != nil {
		rt.enabled = false
		rt.hideAll()
	}
	if docked {
		if a.notch != nil {
			a.notch.hasLastBnds = false
		}
		a.applyNotch()
	} else if a.win != nil && !a.win.IsDestroyed() && !hidden {
		b := a.win.Bounds()
		nx, ny := a.clampOnCurrentDisplays(true, b.X, b.Y, b.Width, b.Height)
		a.suppressMv.Store(true)
		if nx != b.X || ny != b.Y {
			a.win.SetPosition(nx, ny)
		}
		a.suppressMv.Store(false)
		a.win.ShowInactive()
	}
	a.rebuildTrayMenu()
}

// taskbarOnModel refreshes the strip after new quota data lands (main thread).
func (a *perchApp) taskbarOnModel() {
	rt := a.taskbar
	if rt == nil || rt.stopped.Load() {
		return
	}
	if !rt.visible || rt.stripHwnd == 0 || !tbIsWindow(rt.stripHwnd) {
		return
	}
	rt.dark = tbSystemDark()
	rt.snap = a.buildTaskbarSnapshot()
	if rt.hover >= len(rt.snap.Cells) {
		rt.hover = -1
		rt.hideCard()
	}
	if rt.cardIdx >= len(rt.snap.Cells) {
		rt.cardIdx = -1
		rt.hideCard()
	}
	rt.renderStrip()
	if rt.cardVisible {
		rt.showCard()
	}
}

func (rt *taskbarRuntime) createWindows(parent uintptr, local taskbarRect, w, h int) bool {
	if err := tbEnsureClasses(); err != nil {
		return false
	}
	var hinst uintptr
	hinst, _, _ = tbProcGetModuleHandleW.Call(0)
	var strip, card uintptr
	tbWithParentDPI(parent, func() {
		ex := uintptr(tbWSExNoActivate | tbWSExLayered)
		style := uintptr(tbWSChild | tbWSClipSiblings | tbWSVisible)
		strip, _, _ = tbProcCreateWindowExW.Call(
			ex, uintptr(unsafe.Pointer(tbUTF16(tbStripClass))), 0, style,
			uintptr(int32(local.Left)), uintptr(int32(local.Top)), uintptr(w), uintptr(h),
			parent, 0, hinst, 0,
		)
		if strip != 0 {
			ex2 := uintptr(tbWSExNoActivate | tbWSExLayered | tbWSExToolWindow | tbWSExTopmost | tbWSExTransparent)
			card, _, _ = tbProcCreateWindowExW.Call(
				ex2, uintptr(unsafe.Pointer(tbUTF16(tbCardClass))), 0, uintptr(tbWSPopup),
				0, 0, 1, 1, 0, 0, hinst, 0,
			)
		}
	})
	if strip == 0 {
		return false
	}
	rt.stripHwnd = strip
	rt.stripParent = parent
	rt.stripHwndAtomic.Store(uint64(strip))
	rt.cardHwnd = card
	tbWindows.Store(strip, rt)
	if card != 0 {
		tbWindows.Store(card, rt)
	}
	return true
}

func (rt *taskbarRuntime) destroyWindows() {
	if rt.stripHwnd != 0 {
		tbWindows.Delete(rt.stripHwnd)
		if tbIsWindow(rt.stripHwnd) {
			tbProcDestroyWindow.Call(rt.stripHwnd)
		}
	}
	if rt.cardHwnd != 0 {
		tbWindows.Delete(rt.cardHwnd)
		if tbIsWindow(rt.cardHwnd) {
			tbProcDestroyWindow.Call(rt.cardHwnd)
		}
	}
	rt.stripHwnd, rt.cardHwnd, rt.stripParent = 0, 0, 0
	rt.stripHwndAtomic.Store(0)
	rt.shown.Store(false)
	rt.visible = false
	rt.cardVisible = false
	rt.cardInteractive = false
	rt.cardScroll = 0
	rt.cardMaxScroll = 0
	rt.hover = -1
	rt.input.reset()
	rt.hoverEpoch++
	rt.hideAt = time.Time{}
	rt.glideEpoch++
	rt.refreshing = nil
}

func (rt *taskbarRuntime) hideAll() {
	if rt.stripHwnd != 0 && tbIsWindow(rt.stripHwnd) {
		tbProcShowWindow.Call(rt.stripHwnd, tbSWHide)
	}
	if rt.cardHwnd != 0 && tbIsWindow(rt.cardHwnd) {
		tbProcShowWindow.Call(rt.cardHwnd, tbSWHide)
	}
	rt.visible = false
	rt.shown.Store(false)
	rt.cardVisible = false
	rt.hover = -1
	rt.input.reset()
	rt.hoverEpoch++
	rt.hideAt = time.Time{}
	rt.glideEpoch++
}

func (rt *taskbarRuntime) applyLayout(m tbLayoutMsg) {
	if rt.testApplyLayout != nil {
		rt.testApplyLayout(m)
		return
	}
	if rt.stopped.Load() {
		return
	}
	if !m.enabled || m.parent == 0 || m.width <= 0 || m.height <= 0 {
		if rt.stripHwnd != 0 || rt.cardHwnd != 0 {
			rt.hideAll()
		}
		return
	}
	if rt.stripHwnd == 0 || rt.stripParent != m.parent || !tbIsWindowFn(rt.stripHwnd) {
		rt.destroyWindows()
		if !rt.createWindows(m.parent, m.local, m.width, m.height) {
			return
		}
	}
	rt.enabled = true
	rt.visible = true
	rt.shown.Store(true)
	rt.dpi = m.dpi
	rt.stripW, rt.stripH = m.width, m.height
	rt.stripLocal = m.local
	rt.stripScreen = m.screen
	rt.monitor = m.monitor
	rt.dark = tbSystemDarkFn()
	rt.snap = rt.app.buildTaskbarSnapshot()
	if rt.hover >= len(rt.snap.Cells) {
		rt.hover = -1
	}
	if rt.cardIdx >= len(rt.snap.Cells) {
		rt.cardIdx = -1
		rt.hideCard()
	}
	rt.renderStrip()
	if rt.cardVisible {
		rt.showCard()
	}
}

func (rt *taskbarRuntime) reassertZOrder(m tbLayoutMsg) {
	if rt.stopped.Load() {
		return
	}
	if !rt.visible || rt.stripHwnd == 0 || rt.stripParent != m.parent || !tbIsWindowFn(rt.stripHwnd) {
		rt.applyLayout(m)
		return
	}
	tbSetWindowPosFn(rt.stripHwnd, tbHWNDTop, 0, 0, 0, 0,
		tbSWPNoMove|tbSWPNoSize|tbSWPNoActivate|tbSWPShowWindow)
	if rt.cardVisible && rt.cardHwnd != 0 && tbIsWindowFn(rt.cardHwnd) {
		tbSetWindowPosFn(rt.cardHwnd, tbHWNDTopmost, 0, 0, 0, 0,
			tbSWPNoMove|tbSWPNoSize|tbSWPNoActivate)
	}
}

func (rt *taskbarRuntime) onSettingChange(lParam uintptr) {
	if rt.stopped.Load() {
		return
	}
	if lParam != 0 && tbUTF16PtrToString(lParam) != "ImmersiveColorSet" {
		return
	}
	dark := tbSystemDarkFn()
	if dark == rt.dark {
		return
	}
	rt.dark = dark
	rt.renderStrip()
	if rt.cardVisible {
		rt.showCard()
	}
}

func (rt *taskbarRuntime) slots() []taskbarSlot {
	if rt.stripW <= 0 || rt.stripH <= 0 || len(rt.snap.Cells) == 0 {
		return nil
	}
	var b strings.Builder
	b.Grow(32 + len(rt.snap.Cells)*8)
	fmt.Fprintf(&b, "%d,%d,%.3f,%.3f,%s|", rt.stripW, rt.stripH, rt.dpi, rt.snap.Scale, rt.snap.WeeklyRing)
	for _, c := range rt.snap.Cells {
		b.WriteString(c.PctText)
		if c.HasSecond {
			b.WriteByte('+')
		}
		b.WriteByte(';')
	}
	key := b.String()
	if key == rt.layoutKey && rt.layoutSlots != nil {
		return rt.layoutSlots
	}
	slots := taskbarLayout(rt.snap.Cells, float64(rt.stripW), float64(rt.stripH), rt.dpi, rt.snap.Scale, rt.snap.WeeklyRing)
	rt.layoutKey, rt.layoutSlots = key, slots
	return slots
}

func (rt *taskbarRuntime) renderStrip() {
	if rt.testRenderStrip != nil {
		rt.testRenderStrip()
		return
	}
	if !rt.visible || rt.stripHwnd == 0 || !tbIsWindow(rt.stripHwnd) || rt.stripW <= 0 || rt.stripH <= 0 {
		return
	}
	if !rt.stripSurf.ensure(rt.stripW, rt.stripH) {
		return
	}
	if rt.stripCanv == nil {
		rt.stripCanv = newTbCanvas(rt.stripW, rt.stripH)
	}
	rt.stripCanv.reset(rt.stripW, rt.stripH)
	drawTaskbarStrip(rt, rt.stripW, rt.stripH, rt.stripCanv)
	rt.stripCanv.writeTo(rt.stripSurf)
	if tbUpdateLayered(rt.stripHwnd, rt.stripSurf, rt.stripW, rt.stripH) {
		// SetWindowPos(HWND_TOP) keeps the child above the XAML content bridge.
		tbProcSetWindowPos.Call(rt.stripHwnd, tbHWNDTop,
			uintptr(int32(rt.stripLocal.Left)), uintptr(int32(rt.stripLocal.Top)),
			uintptr(rt.stripW), uintptr(rt.stripH), tbSWPNoActivate|tbSWPShowWindow)
	}
}

func (rt *taskbarRuntime) hideCard() {
	rt.setCardInteractive(false)
	if rt.cardHwnd != 0 && tbIsWindow(rt.cardHwnd) {
		tbProcShowWindow.Call(rt.cardHwnd, tbSWHide)
	}
	rt.cardVisible = false
	rt.cardScroll = 0
	rt.cardMaxScroll = 0
	rt.hideAt = time.Time{}
	rt.glideEpoch++
}

// setCardInteractive makes the hover card accept the pointer while it is
// over the card, as codenotch does for its taskbar tooltip. Normal cards stay
// click-through all the time; only a card with hidden overflow needs the wheel.
func (rt *taskbarRuntime) setCardInteractive(on bool) {
	if rt.cardInteractive == on || rt.cardHwnd == 0 || !tbIsWindow(rt.cardHwnd) {
		return
	}
	style, _, _ := tbProcGetWindowLongPtrW.Call(rt.cardHwnd, tbGWLExStyle)
	next := style | tbWSExTransparent
	if on {
		next = style &^ tbWSExTransparent
	}
	tbProcSetWindowLongPtrW.Call(rt.cardHwnd, tbGWLExStyle, next)
	rt.cardInteractive = on
}

// syncCardInteractive toggles card hit-testing from the pointer position.
func (rt *taskbarRuntime) syncCardInteractive() {
	rt.setCardInteractive(rt.cardVisible && rt.cardMaxScroll > 0 && rt.cursorInCard())
}

func (rt *taskbarRuntime) showCard() {
	if rt.testShowCard != nil {
		rt.testShowCard()
		return
	}
	if !rt.visible || rt.cardHwnd == 0 || !tbIsWindow(rt.cardHwnd) || rt.cardIdx < 0 || rt.cardIdx >= len(rt.snap.Cells) {
		rt.hideCard()
		return
	}
	cell := rt.snap.Cells[rt.cardIdx]
	cs := rt.dpi * rt.snap.Scale
	if cs <= 0 {
		cs = 1
	}
	w, h := taskbarCardSize(rt.snap, cell, rt.dpi, rt.text)
	maxW := rt.monitor.width() - int(16*cs)
	if maxW > 0 && w > maxW {
		w = maxW
		h = tbCardHeightForWidth(cell, float64(w), cs, rt.text)
	}
	fullH := h
	maxH := rt.monitor.height() - int(16*cs)
	if maxH > 0 && h > maxH {
		h = maxH
	}
	if w < 40 || h < 40 {
		rt.hideCard()
		return
	}
	gap := int(math.Round(notchTailGap * cs))
	if gap < 1 {
		gap = 1
	}
	tailLen := int(math.Round(notchTailLen * cs))
	if tailLen < 1 {
		tailLen = 1
	}
	totalH := h + tailLen
	if maxH > 0 && totalH > maxH {
		totalH = maxH
		h = totalH - tailLen
	}
	if h < 1 {
		rt.hideCard()
		return
	}
	slots := rt.slots()
	aim := float64(rt.stripScreen.Left) + float64(rt.stripW)/2
	for i := range slots {
		if slots[i].Index == rt.cardIdx {
			aim = float64(rt.stripScreen.Left) + float64(slots[i].CenterX)
			break
		}
	}
	x := int(math.Round(aim - float64(w)/2))
	margin := int(math.Round(8 * cs))
	if margin < 1 {
		margin = 1
	}
	minX := rt.monitor.Left + margin
	maxX := rt.monitor.Right - margin - w
	if maxX < minX {
		maxX = minX
	}
	if x < minX {
		x = minX
	} else if x > maxX {
		x = maxX
	}
	below := false
	y := rt.stripScreen.Top - totalH - gap
	if y < rt.monitor.Top+gap {
		below = true
		y = rt.stripScreen.Bottom + gap
	}
	if y+totalH > rt.monitor.Bottom-gap {
		y = rt.monitor.Bottom - gap - totalH
		if y < rt.monitor.Top+gap {
			y = rt.monitor.Top + gap
		}
	}
	if y < 0 {
		y = 0
	}
	if !rt.cardSurf.ensure(w, totalH) {
		rt.hideCard()
		return
	}
	// Content taller than the monitor scrolls inside the clamped card instead
	// of being cut off. The hidden overflow only becomes scrollable while the
	// pointer is over the card; otherwise the card stays click-through.
	rt.cardMaxScroll = fullH - h
	if rt.cardMaxScroll < 0 {
		rt.cardMaxScroll = 0
	}
	rt.cardScroll = clampInt(rt.cardScroll, 0, rt.cardMaxScroll)
	if rt.cardCanv == nil {
		rt.cardCanv = newTbCanvas(w, totalH)
	}
	rt.cardCanv.reset(w, totalH)
	drawTaskbarCard(rt, w, totalH, below, aim-float64(x), rt.cardCanv)
	rt.cardCanv.writeTo(rt.cardSurf)
	wasVisible := rt.cardVisible
	fromX := rt.cardX
	rt.cardX, rt.cardY, rt.cardW, rt.cardH = x, y, w, totalH
	updated := false
	tbWithParentDPI(rt.stripParent, func() {
		updated = tbUpdateLayered(rt.cardHwnd, rt.cardSurf, w, totalH)
	})
	if !updated {
		rt.hideCard()
		return
	}
	rt.cardVisible = true
	rt.syncCardInteractive()
	if wasVisible && fromX != x && rt.cardHwnd != 0 {
		// codenotch: place the resized card at the old left edge, then glide.
		rt.cardX = fromX
		tbProcSetWindowPos.Call(rt.cardHwnd, tbHWNDTopmost,
			uintptr(int32(fromX)), uintptr(int32(y)), uintptr(w), uintptr(totalH),
			tbSWPNoActivate|tbSWPShowWindow)
		rt.glideTo(fromX, x)
		return
	}
	rt.glideEpoch++
	tbProcSetWindowPos.Call(rt.cardHwnd, tbHWNDTopmost,
		uintptr(int32(x)), uintptr(int32(y)), uintptr(w), uintptr(totalH),
		tbSWPNoActivate|tbSWPShowWindow)
}

func (rt *taskbarRuntime) glideTo(from, to int) {
	rt.glideEpoch++
	epoch := rt.glideEpoch
	start := time.Now()
	go func() {
		t := time.NewTicker(15 * time.Millisecond)
		defer t.Stop()
		for range t.C {
			done := false
			mygo.RunOnMain(func() { done = rt.glideStep(epoch, from, to, start) })
			if done {
				return
			}
		}
	}()
}

// glideStep moves the card with codenotch's 300ms cubic ease-out.
func (rt *taskbarRuntime) glideStep(epoch uint64, from, to int, start time.Time) bool {
	if rt.stopped.Load() || !rt.cardVisible || rt.cardHwnd == 0 || rt.glideEpoch != epoch {
		return true
	}
	t := time.Since(start).Seconds() / 0.3
	x := to
	if t < 1 {
		if t < 0 {
			t = 0
		}
		ease := 1 - math.Pow(1-t, 3)
		x = from + int(math.Round(float64(to-from)*ease))
	}
	rt.cardX = x
	tbProcSetWindowPos.Call(rt.cardHwnd, tbHWNDTopmost,
		uintptr(int32(x)), uintptr(int32(rt.cardY)), uintptr(rt.cardW), uintptr(rt.cardH),
		tbSWPNoActivate|tbSWPShowWindow)
	return t >= 1
}

// cursorInCard reports whether the pointer is over the (click-through) card.
func (rt *taskbarRuntime) cursorInCard() bool {
	if !rt.cardVisible || rt.cardHwnd == 0 {
		return false
	}
	var p tbWinPoint
	ok := false
	tbWithParentDPI(rt.stripParent, func() {
		r, _, _ := tbProcGetCursorPos.Call(uintptr(unsafe.Pointer(&p)))
		ok = r != 0
	})
	if !ok {
		return false
	}
	x, y := int(p.X), int(p.Y)
	return x >= rt.cardX && x < rt.cardX+rt.cardW && y >= rt.cardY && y < rt.cardY+rt.cardH
}

func (rt *taskbarRuntime) tick() {
	if rt.stopped.Load() || !rt.visible {
		return
	}
	now := timeNow()
	if !rt.hideAt.IsZero() && !now.Before(rt.hideAt) {
		switch {
		case rt.hover >= 0:
			rt.hideAt = time.Time{}
		case !rt.cardVisible:
			rt.hideAt = time.Time{}
		case rt.cursorInCard():
			rt.hideAt = now.Add(120 * time.Millisecond)
		default:
			rt.hideAt = time.Time{}
			rt.hideCard()
		}
	}
	rt.syncCardInteractive()
	changed := false
	for k, until := range rt.refreshing {
		if !now.Before(until) {
			delete(rt.refreshing, k)
			changed = true
		}
	}
	if rt.holding() {
		if rt.hover != rt.holdIdx || !rt.cardVisible {
			rt.hover = rt.holdIdx
			rt.cardIdx = rt.holdIdx
			rt.hideAt = time.Time{}
			rt.showCard()
			changed = true
		}
	}
	if changed || rt.hasWorkActivity() {
		rt.renderStrip()
	}
}

func (rt *taskbarRuntime) holding() bool {
	return rt != nil && rt.holdIdx >= 0 && timeNow().Before(rt.holdUntil)
}

func (a *perchApp) taskbarReadyForOpen(idx int) bool {
	rt := a.taskbar
	return rt != nil && !rt.stopped.Load() && rt.visible && idx >= 0 && idx < len(rt.snap.Cells)
}

func (a *perchApp) taskbarCardOpen() bool {
	rt := a.taskbar
	return rt != nil && rt.cardVisible
}

func (a *perchApp) forceTaskbarOpen(idx int) {
	rt := a.taskbar
	if rt == nil || rt.stopped.Load() || !rt.visible || idx < 0 {
		return
	}
	if idx >= len(rt.snap.Cells) {
		return
	}
	rt.holdIdx = idx
	rt.holdUntil = timeNow().Add(30 * time.Second)
	rt.hover = idx
	rt.cardIdx = idx
	rt.hideAt = time.Time{}
	rt.hoverEpoch++
	rt.showCard()
	rt.renderStrip()
}

func (rt *taskbarRuntime) isRefreshing(key string, now time.Time) bool {
	if rt.refreshing == nil || key == "" {
		return false
	}
	until, ok := rt.refreshing[key]
	return ok && now.Before(until)
}

func tbMouseXY(lp uintptr) (int, int) {
	x := int(int16(uint16(lp & 0xffff)))
	y := int(int16(uint16((lp >> 16) & 0xffff)))
	return x, y
}

func (rt *taskbarRuntime) onMouseMove(x, y int) {
	if !rt.visible || rt.stripHwnd == 0 {
		return
	}
	if rt.holding() {
		return
	}
	tme := tbTrackMouseEvent{Size: uint32(unsafe.Sizeof(tbTrackMouseEvent{})), Flags: tbTMELEAVE, HwndTrack: rt.stripHwnd}
	tbProcTrackMouseEvent.Call(uintptr(unsafe.Pointer(&tme)))
	idx := taskbarSlotAt(rt.slots(), float32(x), float32(y), float32(rt.stripH))
	if idx == rt.hover {
		return
	}
	rt.hover = idx
	rt.hideAt = time.Time{}
	if idx >= 0 {
		rt.requestCard(idx)
	} else {
		rt.hoverEpoch++
		rt.scheduleHide()
	}
	rt.renderStrip()
}

// requestCard opens the hover card after codenotch's 140ms dwell when closed;
// switching rings while the card is open glides immediately.
func (rt *taskbarRuntime) requestCard(idx int) {
	if rt.cardIdx != idx {
		rt.cardScroll = 0
	}
	rt.cardIdx = idx
	rt.hoverEpoch++
	epoch := rt.hoverEpoch
	if rt.cardVisible {
		rt.showCard()
		return
	}
	go func() {
		time.Sleep(140 * time.Millisecond)
		mygo.RunOnMain(func() {
			if rt.stopped.Load() || rt.hoverEpoch != epoch || rt.hover != idx || rt.cardVisible {
				return
			}
			rt.showCard()
		})
	}()
}

func (rt *taskbarRuntime) scheduleHide() {
	if rt.cardVisible {
		rt.hideAt = timeNow().Add(180 * time.Millisecond)
	}
}

func (rt *taskbarRuntime) onMouseLeave() {
	if rt.holding() {
		return
	}
	wasDown := rt.input.pressed != "" || rt.input.rightDown
	rt.input.reset()
	if rt.hover == -1 && !rt.cardVisible && rt.hideAt.IsZero() && !wasDown {
		return
	}
	rt.hover = -1
	rt.hoverEpoch++
	rt.scheduleHide()
	rt.renderStrip()
}

// accountKeyAt resolves the account under a strip point the way codenotch's
// target() does: empty slots and the placeholder cell select nothing.
func (rt *taskbarRuntime) accountKeyAt(x, y int) string {
	idx := taskbarSlotAt(rt.slots(), float32(x), float32(y), float32(rt.stripH))
	if idx < 0 || idx >= len(rt.snap.Cells) {
		return ""
	}
	key := rt.snap.Cells[idx].Key
	if key == "" || key == "__empty" {
		return ""
	}
	return key
}

func (rt *taskbarRuntime) onMouseDown(x, y int) {
	if !rt.visible {
		return
	}
	idx := taskbarSlotAt(rt.slots(), float32(x), float32(y), float32(rt.stripH))
	if idx < 0 {
		return
	}
	rt.hover = idx
	rt.hideAt = time.Time{}
	rt.hoverEpoch++
	rt.cardIdx = idx
	rt.input.pressed = rt.accountKeyAt(x, y)
	tbProcSetCapture.Call(rt.stripHwnd)
	rt.renderStrip()
	rt.showCard()
}

func (rt *taskbarRuntime) onMouseUp(x, y int) {
	// Read the pressed account before releasing capture: WM_CAPTURECHANGED
	// clears the pointer state, as codenotch's handler does.
	up := taskbarSlotAt(rt.slots(), float32(x), float32(y), float32(rt.stripH))
	released := rt.input.releaseLeft(rt.accountKeyAt(x, y))
	tbProcReleaseCapture.Call()
	if released != "" {
		for _, cell := range rt.snap.Cells {
			if cell.Key != released || strings.TrimSpace(cell.Provider) == "" {
				continue
			}
			if rt.refreshing == nil {
				rt.refreshing = map[string]time.Time{}
			}
			rt.refreshing[released] = timeNow().Add(time.Second)
			go rt.app.refreshProvider(cell.Provider)
			break
		}
	}
	rt.hover = up
	rt.hideAt = time.Time{}
	if rt.hover >= 0 {
		rt.requestCard(rt.hover)
	} else {
		rt.hoverEpoch++
		rt.scheduleHide()
	}
	rt.renderStrip()
}

// tbCardWheelScroll applies one wheel delta to a card's scroll offset:
// one 120-unit notch moves 48 CSS units, clamped to the hidden overflow.
func tbCardWheelScroll(cur, maxScroll, delta int, cs float64) int {
	if maxScroll <= 0 {
		return 0
	}
	if cs <= 0 {
		cs = 1
	}
	if delta != 0 {
		step := int(math.Round(48 * cs))
		cur -= delta * step / 120
	}
	return clampInt(cur, 0, maxScroll)
}

// onCardWheel scrolls a card whose content is taller than the monitor.
func (rt *taskbarRuntime) onCardWheel(delta int) {
	if !rt.cardVisible || rt.cardMaxScroll <= 0 || delta == 0 {
		return
	}
	next := tbCardWheelScroll(rt.cardScroll, rt.cardMaxScroll, delta, rt.dpi*rt.snap.Scale)
	if next == rt.cardScroll {
		return
	}
	rt.cardScroll = next
	rt.showCard()
}

func (rt *taskbarRuntime) onRightButtonDown(x, y int) {
	if !rt.visible {
		return
	}
	rt.input.rightPressed = rt.accountKeyAt(x, y)
	rt.input.rightDown = true
	rt.renderStrip()
}

// A right click on the strip opens Magpie's perch settings, as codenotch does.
func (rt *taskbarRuntime) onRightButtonUp(x, y int) {
	matched := rt.input.releaseRight(rt.accountKeyAt(x, y))
	rt.renderStrip()
	if !matched || !rt.visible {
		return
	}
	rt.hoverEpoch++
	rt.hideAt = time.Time{}
	rt.hideCard()
	go rt.app.openNotchSettings()
}

// onPointerCancel clears held pointer state without acting, matching
// codenotch's WM_CANCELMODE / WM_CAPTURECHANGED handling.
func (rt *taskbarRuntime) onPointerCancel() {
	if rt.input.pressed == "" && rt.input.rightPressed == "" && !rt.input.rightDown {
		return
	}
	rt.input.reset()
	rt.renderStrip()
}

func tbWindowProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	switch msg {
	case tbWMNCCreate:
		return 1
	case tbWMNCHitTest:
		if v, ok := tbWindows.Load(hwnd); ok {
			rt := v.(*taskbarRuntime)
			if rt.cardHwnd == hwnd {
				if rt.cardInteractive {
					return 1 // HTCLIENT while scrolling the card
				}
				return ^uintptr(0) // HTTRANSPARENT
			}
		}
		return 1 // HTCLIENT
	case tbWMMouseActivate:
		return 3 // MA_NOACTIVATE
	case tbWMEraseBkgnd:
		return 1
	case tbWMSettingChange:
		if v, ok := tbWindows.Load(hwnd); ok {
			rt := v.(*taskbarRuntime)
			if hwnd == rt.cardHwnd {
				rt.onSettingChange(lParam)
			}
		}
		return 0
	case tbWMPaint:
		tbProcValidateRect.Call(hwnd, 0)
		return 0
	case tbWMSetCursor:
		if v, ok := tbWindows.Load(hwnd); ok && v.(*taskbarRuntime).cardHwnd != hwnd {
			hc, _, _ := tbProcLoadCursorW.Call(0, 32649) // IDC_HAND
			if hc != 0 {
				tbProcSetCursor.Call(hc)
				return 1
			}
		}
	case tbWMMouseWheel:
		if v, ok := tbWindows.Load(hwnd); ok {
			rt := v.(*taskbarRuntime)
			if hwnd == rt.cardHwnd {
				rt.onCardWheel(int(int16(uint16(wParam >> 16))))
			}
		}
		return 0
	case tbWMMouseMove:
		if v, ok := tbWindows.Load(hwnd); ok {
			rt := v.(*taskbarRuntime)
			if hwnd != rt.cardHwnd {
				x, y := tbMouseXY(lParam)
				rt.onMouseMove(x, y)
			}
		}
		return 0
	case tbWMMouseLeave:
		if v, ok := tbWindows.Load(hwnd); ok {
			rt := v.(*taskbarRuntime)
			if hwnd != rt.cardHwnd {
				rt.onMouseLeave()
			}
		}
		return 0
	case tbWMLButtonDown:
		if v, ok := tbWindows.Load(hwnd); ok {
			rt := v.(*taskbarRuntime)
			if hwnd != rt.cardHwnd {
				x, y := tbMouseXY(lParam)
				rt.onMouseDown(x, y)
			}
		}
		return 0
	case tbWMLButtonUp:
		if v, ok := tbWindows.Load(hwnd); ok {
			rt := v.(*taskbarRuntime)
			if hwnd != rt.cardHwnd {
				x, y := tbMouseXY(lParam)
				rt.onMouseUp(x, y)
			}
		}
		return 0
	case tbWMRButtonDown:
		if v, ok := tbWindows.Load(hwnd); ok {
			rt := v.(*taskbarRuntime)
			if hwnd != rt.cardHwnd {
				x, y := tbMouseXY(lParam)
				rt.onRightButtonDown(x, y)
			}
		}
		return 0
	case tbWMRButtonUp:
		if v, ok := tbWindows.Load(hwnd); ok {
			rt := v.(*taskbarRuntime)
			if hwnd != rt.cardHwnd {
				x, y := tbMouseXY(lParam)
				rt.onRightButtonUp(x, y)
			}
		}
		return 0
	case tbWMCancelMode, tbWMCaptureChanged:
		if v, ok := tbWindows.Load(hwnd); ok {
			rt := v.(*taskbarRuntime)
			if hwnd != rt.cardHwnd {
				rt.onPointerCancel()
			}
		}
		return 0
	case tbWMNCDestroy:
		tbWindows.Delete(hwnd)
		return 0
	}
	r, _, _ := tbProcDefWindowProcW.Call(hwnd, msg, wParam, lParam)
	return r
}

// --- watcher goroutine: free-space layout, fullscreen gate & debounce ---

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func (rt *taskbarRuntime) sendLayout(m tbLayoutMsg) {
	if rt.app != nil {
		rt.app.mu.Lock()
		stopped := rt.stopped.Load()
		rt.app.mu.Unlock()
		_ = stopped
	}
	if rt.stopped.Load() {
		return
	}
	tbRunOnMain(func() {
		if rt.stopped.Load() {
			return
		}
		rt.applyLayout(m)
	})
}

func (rt *taskbarRuntime) sendReassert(m tbLayoutMsg) {
	if rt.stopped.Load() {
		return
	}
	tbRunOnMain(func() {
		if rt.stopped.Load() {
			return
		}
		rt.reassertZOrder(m)
	})
}

type tbWatchAction int

const (
	tbWatchActionNone tbWatchAction = iota
	tbWatchActionLayout
	tbWatchActionReassert
)

func tbNextWatchAction(msg, lastMsg tbLayoutMsg, hasLastMsg bool, now, sentAt time.Time) tbWatchAction {
	if !hasLastMsg || msg != lastMsg {
		return tbWatchActionLayout
	}
	if msg.enabled && now.Sub(sentAt) >= time.Second {
		return tbWatchActionReassert
	}
	return tbWatchActionNone
}

func (rt *taskbarRuntime) dispatchWatchMsg(msg tbLayoutMsg, lastMsg *tbLayoutMsg, hasLastMsg *bool, sentAt *time.Time, now time.Time) tbWatchAction {
	action := tbNextWatchAction(msg, *lastMsg, *hasLastMsg, now, *sentAt)
	switch action {
	case tbWatchActionLayout:
		rt.sendLayout(msg)
		*lastMsg, *hasLastMsg, *sentAt = msg, true, now
	case tbWatchActionReassert:
		rt.sendReassert(msg)
		*sentAt = now
	}
	return action
}

func (rt *taskbarRuntime) watch(ctx context.Context) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var uia unsafe.Pointer
	defer func() {
		if uia != nil {
			tbComRelease(uia)
			tbProcCoUninitialize.Call()
		}
	}()
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()

	var (
		layoutKey    string
		hasLayoutKey bool
		cachedPos    taskbarRect
		hasCached    bool
		pendingAt    time.Time
		hasPending   bool
		lastVerified time.Time
		hasVerified  bool
		nextRead     time.Time
		lastWanted   int
		nextUIA      time.Time
		lastMsg      tbLayoutMsg
		hasLastMsg   bool
		sentAt       time.Time
		procCache    tbProcCache
		lastReason   int32
		snapCache    taskbarSnapshot
		snapRev      uint64
		hasSnapCache bool
	)
	setStatus := func(code int32) {
		if rt.watchStatus.Swap(code) != code {
			mygo.RunOnMain(func() { rt.app.rebuildTrayMenu() })
		}
	}
	reset := func() {
		hasLayoutKey = false
		hasCached = false
		hasPending = false
		hasVerified = false
		lastWanted = 0
		cachedPos = taskbarRect{}
		nextRead = time.Time{}
		hasSnapCache = false
	}

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		if rt.stopped.Load() {
			return
		}
		mode, hidden := rt.app.taskbarStatus()
		enabled := mode != "off" && !hidden
		if !enabled {
			if mode == "off" {
				setStatus(tbWatchOK)
			} else {
				setStatus(tbWatchHidden)
			}
			lastReason = tbWatchOK
			reset()
			layoutKey = ""
			msg := tbLayoutMsg{enabled: false}
			if !hasLastMsg || lastMsg != msg {
				rt.sendLayout(msg)
				lastMsg, hasLastMsg, sentAt = msg, true, time.Now()
			}
			continue
		}
		now := time.Now()
		if uia == nil && !now.Before(nextUIA) {
			uia = tbInitUIA()
			if uia == nil {
				nextUIA = now.Add(2 * time.Second)
			}
		}
		bar, _, _ := tbProcFindWindowW.Call(uintptr(unsafe.Pointer(tbUTF16("Shell_TrayWnd"))), 0)
		if bar == 0 {
			lastReason = tbWatchBarMissing
			setStatus(lastReason)
			reset()
			layoutKey = ""
			msg := tbLayoutMsg{enabled: false}
			if !hasLastMsg || lastMsg != msg {
				rt.sendLayout(msg)
				lastMsg, hasLastMsg, sentAt = msg, true, now
			}
			continue
		}
		var msg tbLayoutMsg
		layoutKeyNow := ""
		reason := lastReason
		tbWithParentDPI(bar, func() {
			bounds, ok := tbGetWindowRect(bar)
			if !ok {
				reason = tbWatchBarMissing
				reset()
				return
			}
			monitor, ok := tbMonitorRectForWindow(bar)
			if !ok {
				reason = tbWatchBarMissing
				reset()
				return
			}
			fg, _, _ := tbProcGetForegroundWindow.Call()
			if !tbDesktopVisible(bar, bounds, fg, &procCache) {
				reason = tbWatchDesktopHidden
				reset()
				return
			}
			height := bounds.height() - 6
			if height <= 0 {
				reason = tbWatchBarMissing
				reset()
				return
			}
			dpiRaw, _, _ := tbProcGetDpiForWindow.Call(bar)
			dpi := float64(dpiRaw) / 96.0
			if dpi < 1 {
				dpi = 1
			}
			// Rebuilding cells every 100ms is unnecessary while state is stable;
			// stateRev bumps on data/config/window-state changes.
			rt.app.mu.Lock()
			rev := rt.app.stateRev
			rt.app.mu.Unlock()
			if !hasSnapCache || rev != snapRev {
				snapCache = rt.app.buildTaskbarSnapshot()
				snapRev = rev
				hasSnapCache = true
			}
			snap := snapCache
			wanted := int(math.Ceil(taskbarContentWidth(snap.Cells, float64(height), dpi, snap.Scale, snap.WeeklyRing)))
			if wanted <= 0 {
				wanted = int(math.Round(taskbarFallbackWidth * dpi))
			}
			layoutKeyNow = fmt.Sprintf("%x|%d,%d,%d,%d|%s|%.3f|%.3f|%s",
				bar, bounds.Left, bounds.Top, bounds.Right, bounds.Bottom, mode, dpi, snap.Scale, snap.WeeklyRing)
			if !hasLayoutKey || layoutKey != layoutKeyNow {
				layoutKey = layoutKeyNow
				hasLayoutKey = true
				hasCached = false
				hasPending = false
				hasVerified = false
				lastWanted = 0
				nextRead = now
			}
			if wanted != lastWanted {
				lastWanted = wanted
				nextRead = now
			}
			if !now.Before(nextRead) {
				rt.occupiedScans.Add(1)
				occupied, ok := tbOccupied(uia, bar, bounds, uintptr(rt.stripHwndAtomic.Load()))
				if uia == nil {
					reason = tbWatchUIAMissing
				} else if !ok {
					reason = tbWatchUIAFailed
				} else {
					reason = tbWatchOK
				}
				if ok {
					lastVerified = now
					hasVerified = true
					candidate, has := taskbarRefreshPosition(bounds, occupied, true, cachedPos, hasCached, mode == "right",
						wanted, int(8*dpi), minInt(wanted, int(100*dpi)))
					if hasCached && has && candidate != cachedPos && (!hasPending || now.Sub(pendingAt) < taskbarSettleMs*time.Millisecond) {
						if !hasPending {
							pendingAt = now
							hasPending = true
						}
						nextRead = now.Add(taskbarSettleMs * time.Millisecond)
					} else {
						cachedPos = candidate
						hasCached = has
						hasPending = false
						if has {
							reason = tbWatchOK
							nextRead = now.Add(taskbarLayoutPollMs * time.Millisecond)
						} else {
							reason = tbWatchNoGap
							nextRead = now.Add(taskbarLayoutRetryMs * time.Millisecond)
						}
					}
				} else {
					if uia == nil {
						reason = tbWatchUIAMissing
					} else {
						reason = tbWatchUIAFailed
					}
					if !hasVerified || now.Sub(lastVerified) >= 6*time.Second {
						hasCached = false
						cachedPos = taskbarRect{}
					}
					hasPending = false
					nextRead = now.Add(taskbarUIAFailedPoll * time.Millisecond)
				}
			}
			if hasCached && cachedPos.width() > 0 {
				ox, oy, ok := tbClientOrigin(bar)
				if !ok {
					return
				}
				local := taskbarRect{
					Left:   cachedPos.Left - ox,
					Top:    cachedPos.Top - oy,
					Right:  cachedPos.Right - ox,
					Bottom: cachedPos.Bottom - oy,
				}
				msg = tbLayoutMsg{
					enabled: true,
					parent:  bar,
					monitor: monitor,
					screen:  cachedPos,
					local:   local,
					width:   cachedPos.width(),
					height:  height,
					dpi:     dpi,
				}
				reason = tbWatchOK
			}
		})
		if !msg.enabled {
			reset()
		} else {
			reason = tbWatchOK
		}
		lastReason = reason
		setStatus(reason)
		rt.dispatchWatchMsg(msg, &lastMsg, &hasLastMsg, &sentAt, now)
	}
}

func tbSurfacePNG(s *tbBitmapSurface) ([]byte, error) {
	if s == nil || s.bits == nil || s.w <= 0 || s.h <= 0 {
		return nil, fmt.Errorf("empty taskbar surface")
	}
	src := unsafe.Slice((*byte)(s.bits), s.w*s.h*4)
	img := image.NewNRGBA(image.Rect(0, 0, s.w, s.h))
	for i := 0; i < s.w*s.h; i++ {
		b, g, r, a := src[i*4], src[i*4+1], src[i*4+2], src[i*4+3]
		if a > 0 && a < 255 {
			r = uint8(uint32(r) * 255 / uint32(a))
			g = uint8(uint32(g) * 255 / uint32(a))
			b = uint8(uint32(b) * 255 / uint32(a))
		}
		img.Pix[i*4] = r
		img.Pix[i*4+1] = g
		img.Pix[i*4+2] = b
		img.Pix[i*4+3] = a
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func (a *perchApp) captureTaskbarFiles(stripPath, cardPath string) error {
	rt := a.taskbar
	if rt == nil || rt.stopped.Load() || !rt.visible || rt.stripSurf == nil {
		return fmt.Errorf("taskbar strip not ready")
	}
	if stripPath != "" {
		pngBytes, err := tbSurfacePNG(rt.stripSurf)
		if err != nil {
			return err
		}
		if err := os.WriteFile(stripPath, pngBytes, 0o644); err != nil {
			return err
		}
	}
	if cardPath != "" && rt.cardVisible && rt.cardSurf != nil {
		pngBytes, err := tbSurfacePNG(rt.cardSurf)
		if err != nil {
			return err
		}
		if err := os.WriteFile(cardPath, pngBytes, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func (a *perchApp) taskbarProbe() map[string]any {
	rt := a.taskbar
	if rt == nil {
		return nil
	}
	return map[string]any{
		"visible":       rt.visible,
		"hover":         rt.hover,
		"cardVisible":   rt.cardVisible,
		"cardIdx":       rt.cardIdx,
		"holdIdx":       rt.holdIdx,
		"strip":         []int{rt.stripScreen.Left, rt.stripScreen.Top, rt.stripScreen.Right, rt.stripScreen.Bottom},
		"watchStatus":   rt.watchStatus.Load(),
		"occupiedScans": rt.occupiedScans.Load(),
		"cells":         len(rt.snap.Cells),
	}
}
