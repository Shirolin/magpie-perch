//go:build windows

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

var (
	kernel32DLL             = syscall.NewLazyDLL("kernel32.dll")
	user32DLL               = syscall.NewLazyDLL("user32.dll")
	dwmapiDLL               = syscall.NewLazyDLL("dwmapi.dll")
	comctl32DLL             = syscall.NewLazyDLL("comctl32.dll")
	procCreateMutexW        = kernel32DLL.NewProc("CreateMutexW")
	procCloseHandle         = kernel32DLL.NewProc("CloseHandle")
	procGetWindowLongPtrW   = user32DLL.NewProc("GetWindowLongPtrW")
	procGetForegroundWindow = user32DLL.NewProc("GetForegroundWindow")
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

	wmNCDestroy  = 0x0082
	wmNCActivate = 0x0086

	dwmwaExtendedFrameBounds    = 9
	dwmwaWindowCornerPreference = 33
	dwmwaSystemBackdropType     = 38

	activeBackdropSubclassID = 0x50455243 // 'PERC'
)

var (
	activeBackdropOnce     sync.Once
	activeBackdropCallback uintptr
)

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

// systemLocale returns the Windows user default UI locale (e.g. "zh-CN") for resolving Magpie's lang=system.
func systemLocale() string {
	buf := make([]uint16, 85)
	n, _, _ := procGetUserLocaleName.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return systemLocaleFallback()
	}
	return syscall.UTF16ToString(buf[:n-1])
}
