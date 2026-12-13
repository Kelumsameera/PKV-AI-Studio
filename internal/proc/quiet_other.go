//go:build !windows

// Package proc holds settings shared by every program PKV starts.
package proc

import "os/exec"

// Quiet does nothing outside Windows.
func Quiet(cmd *exec.Cmd) *exec.Cmd { return cmd }
