// Package proc holds settings shared by every program PKV starts.
package proc

import (
	"os/exec"
	"syscall"
)

const createNoWindow = 0x08000000

// Quiet runs a program without a console of its own: none flashes up in the desktop
// app, and closing the caller's console does not end it before it can tidy up.
func Quiet(cmd *exec.Cmd) *exec.Cmd {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow}
	return cmd
}
