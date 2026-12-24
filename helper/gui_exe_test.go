package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)

var (
	helperTestExeOnce sync.Once
	helperTestExePath string
	helperTestExeOut  string
	helperTestExeErr  error
)

func requireGUIDisplay(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "linux" &&
		strings.TrimSpace(os.Getenv("DISPLAY")) == "" &&
		strings.TrimSpace(os.Getenv("WAYLAND_DISPLAY")) == "" {
		t.Skip("no GUI display (DISPLAY/WAYLAND_DISPLAY unset); run under xvfb-run or WSLg")
	}
}

func helperTestEnv() []string {
	env := os.Environ()
	if runtime.GOOS == "linux" && strings.TrimSpace(os.Getenv("GDK_BACKEND")) == "" {
		env = append(env, "GDK_BACKEND=x11")
	}
	return env
}

// helperTestExe builds the GUI helper once for capture and tooltip tests.
func helperTestExe(t *testing.T) string {
	t.Helper()
	helperTestExeOnce.Do(func() {
		dir, err := os.MkdirTemp("", "magpie-perch-gui-test-")
		if err != nil {
			helperTestExeErr = err
			return
		}
		name := "magpie-perch"
		if runtime.GOOS == "windows" {
			name += ".exe"
		}
		exe := filepath.Join(dir, name)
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
