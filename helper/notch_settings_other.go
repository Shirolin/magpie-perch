//go:build !windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

const notchSettingsView = "plugin-magpie-perch"

// openNotchSettings asks the running Magpie app to show this plugin's page.
func (a *perchApp) openNotchSettings() {
	exe := findMagpieExe()
	if exe == "" {
		fmt.Fprintf(os.Stderr, "[magpie-perch] open settings: magpie executable not found\n")
		return
	}
	cmd := exec.Command(exe, "gui", notchSettingsView)
	if err := cmd.Start(); err != nil {
		fmt.Fprintf(os.Stderr, "[magpie-perch] open settings failed: %v\n", err)
		return
	}
	_ = cmd.Process.Release()
}

func findMagpieExe() string {
	if lp, err := exec.LookPath("magpie"); err == nil {
		return lp
	}
	var candidates []string
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		candidates = append(candidates,
			filepath.Join(home, ".local", "bin", "magpie"),
			filepath.Join(home, "bin", "magpie"),
		)
	}
	if runtime.GOOS == "darwin" {
		candidates = append(candidates,
			"/usr/local/bin/magpie",
			"/opt/homebrew/bin/magpie",
			"/Applications/Magpie.app/Contents/MacOS/magpie",
		)
	} else {
		candidates = append(candidates, "/usr/local/bin/magpie", "/usr/bin/magpie")
	}
	for _, p := range candidates {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	return ""
}
