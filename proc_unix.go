//go:build unix

package main

import (
	"os/exec"
	"syscall"
)

// sysProcAttr puts each spawned gate command in its OWN process group (Setpgid),
// so a timed-out `go test`/`cargo test` subtree — compiler, linker, spawned test
// binaries — can be killed as a group rather than leaving orphans that keep the
// output pipe open and hang Wait().
func sysProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setpgid: true}
}

// killProcGroup SIGKILLs the whole process group of c (negative pid == the group
// led by the child). Used as exec.Cmd.Cancel on timeout. Nil-guarded: if the
// process never started there is nothing to kill.
func killProcGroup(c *exec.Cmd) error {
	if c.Process == nil {
		return nil
	}
	return syscall.Kill(-c.Process.Pid, syscall.SIGKILL)
}
