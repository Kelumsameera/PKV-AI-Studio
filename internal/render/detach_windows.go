package render

import (
	"os/exec"
	"syscall"
)

const createNoWindow = 0x08000000

// detach keeps the worker off this console. Closing the console would end it at once;
// this way it notices that its input closed, stops and removes its unfinished file.
func detach(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow} }
