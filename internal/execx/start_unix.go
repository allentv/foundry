//go:build !windows

package execx

import "syscall"

// detachAttr puts the child in its own process group so it survives the
// caller's exit and never receives the terminal's interrupt signals —
// "detached" as the board's action spawn requires.
func detachAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setpgid: true}
}
