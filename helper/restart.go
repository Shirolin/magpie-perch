package main

import (
	"os"
	"os/exec"
)

// relaunchHelper starts a detached copy of this process with the same arguments.
// The caller must release the single-instance lock first.
func relaunchHelper() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(exe, os.Args[1:]...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	prepareRelaunch(cmd)
	return cmd.Start()
}
