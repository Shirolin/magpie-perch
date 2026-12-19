//go:build windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

// notchSettingsView is Magpie's plugin-page view key for this package
// ("plugin-" + plugin.ShortName of package.json's name).
const notchSettingsView = "plugin-magpie-perch"

const (
	th32csSnapProcess              = 0x00000002
	processQueryLimitedInformation = 0x1000
	createNoWindow                 = 0x08000000
)

type processEntry32W struct {
	Size            uint32
	Usage           uint32
	ProcessID       uint32
	DefaultHeapID   uintptr
	ModuleID        uint32
	Threads         uint32
	ParentProcessID uint32
	PriClassBase    int32
	Flags           uint32
	ExeFile         [260]uint16
}

var (
	procCreateToolhelp32Snapshot   = kernel32DLL.NewProc("CreateToolhelp32Snapshot")
	procProcess32FirstW            = kernel32DLL.NewProc("Process32FirstW")
	procProcess32NextW             = kernel32DLL.NewProc("Process32NextW")
	procOpenProcess                = kernel32DLL.NewProc("OpenProcess")
	procQueryFullProcessImageNameW = kernel32DLL.NewProc("QueryFullProcessImageNameW")
)

// openNotchSettings asks the running Magpie app to show this plugin's page
// (one of Magpie's plugin pages, keyed "plugin-magpie-perch").
func (a *perchApp) openNotchSettings() {
	exe := findMagpieExe()
	if exe == "" {
		fmt.Fprintf(os.Stderr, "[magpie-perch] open settings: magpie executable not found\n")
		return
	}
	cmd := exec.Command(exe, "gui", notchSettingsView)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow}
	if err := cmd.Start(); err != nil {
		fmt.Fprintf(os.Stderr, "[magpie-perch] open settings failed: %v\n", err)
		return
	}
	_ = cmd.Process.Release()
}

// findMagpieExe returns the path of the running Magpie GUI, else an
// installed magpie.exe on the usual paths / PATH.
func findMagpieExe() string {
	if exe := runningMagpieExe(); exe != "" {
		return exe
	}
	var candidates []string
	if la := os.Getenv("LOCALAPPDATA"); la != "" {
		candidates = append(candidates, filepath.Join(la, "Programs", "magpie", "magpie.exe"))
	}
	if pf := os.Getenv("ProgramFiles"); pf != "" {
		candidates = append(candidates, filepath.Join(pf, "magpie", "magpie.exe"))
	}
	if lp, err := exec.LookPath("magpie.exe"); err == nil {
		candidates = append(candidates, lp)
	}
	for _, p := range candidates {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	return ""
}

// runningMagpieExe resolves magpie.exe's image path from a process snapshot,
// so custom install locations work without hardcoding.
func runningMagpieExe() string {
	snap, _, _ := procCreateToolhelp32Snapshot.Call(th32csSnapProcess, 0)
	if snap == 0 || snap == ^uintptr(0) {
		return ""
	}
	defer procCloseHandle.Call(snap)
	var pe processEntry32W
	pe.Size = uint32(unsafe.Sizeof(pe))
	ok, _, _ := procProcess32FirstW.Call(snap, uintptr(unsafe.Pointer(&pe)))
	for ok != 0 {
		if strings.EqualFold(syscall.UTF16ToString(pe.ExeFile[:]), "magpie.exe") {
			h, _, _ := procOpenProcess.Call(processQueryLimitedInformation, 0, uintptr(pe.ProcessID))
			if h != 0 {
				var buf [1024]uint16
				size := uint32(len(buf))
				r, _, _ := procQueryFullProcessImageNameW.Call(h, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)))
				procCloseHandle.Call(h)
				if r != 0 && size > 0 {
					return syscall.UTF16ToString(buf[:size])
				}
			}
		}
		ok, _, _ = procProcess32NextW.Call(snap, uintptr(unsafe.Pointer(&pe)))
	}
	return ""
}
