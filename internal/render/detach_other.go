//go:build !windows

package render

import "os/exec"

func detach(*exec.Cmd) {}
