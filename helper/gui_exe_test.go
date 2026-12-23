//go:build windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
)

var (
	helperTestExeOnce sync.Once
	helperTestExePath string
	helperTestExeOut  string
	helperTestExeErr  error
)

// helperTestExe builds the GUI helper once for capture and tooltip tests.
func helperTestExe(t *testing.T) string {
	t.Helper()
	helperTestExeOnce.Do(func() {
		dir, err := os.MkdirTemp("", "magpie-perch-gui-test-")
		if err != nil {
			helperTestExeErr = err
			return
		}
		exe := filepath.Join(dir, "magpie-perch.exe")
		build := exec.Command("go", "build", "-tags", "mygo_nowebview,mygo_noinspector", "-o", exe, ".")
		build.Env = append(os.Environ(), "CGO_ENABLED=0")
		out, err := build.CombinedOutput()
		helperTestExeOut = string(out)
		if err != nil {
			helperTestExeErr = err
			return
		}
		helperTestExePath = exe
	})
	if helperTestExeErr != nil {
		t.Fatalf("build helper: %v\n%s", helperTestExeErr, helperTestExeOut)
	}
	return helperTestExePath
}
