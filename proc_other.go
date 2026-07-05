//go:build !unix

package main

import (
	"os/exec"
	"syscall"
)

// sysProcAttr is a no-op on non-unix platforms (no process groups here); returning
// nil leaves the default attributes so cross-compilation to windows still builds.
func sysProcAttr() *syscall.SysProcAttr {
	return nil
}

// killProcGroup falls back to killing just the child process (no group semantics
// on non-unix). Nil-guarded like the unix variant.
func killProcGroup(c *exec.Cmd) error {
	if c.Process != nil {
		return c.Process.Kill()
	}
	return nil
}
