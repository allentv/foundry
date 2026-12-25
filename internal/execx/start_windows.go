//go:build windows

package execx

import "syscall"

// detachAttr is a no-op on Windows: CreateProcess already starts the
// child independently, and the caller never waits on it.
func detachAttr() *syscall.SysProcAttr {
	return nil
}
