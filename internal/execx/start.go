package execx

import (
	"os"
	"os/exec"
)

// StartFunc launches name with args detached from the caller: the child's
// combined output is captured to logFile and the call returns as soon as
// the process is started, never waiting for it to finish. dir becomes the
// child's cwd ("" inherits the caller's).
//
// This is the shared-surface addition of openspec change add-board-actions:
// the dashboard's action endpoints spawn the foundry CLI through it
// (design decision #1 — the one process-launching seam, beside
// ExecInherit/Capture).
type StartFunc func(dir, name, logFile string, args ...string) error

// Start is the live detached-start seam; tests swap and restore it.
var Start StartFunc = startDefault

func startDefault(dir, name, logFile string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	f, err := os.OpenFile(logFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	// An *os.File stdio passes the descriptor straight through: the child
	// writes to logFile directly, no pipes for the parent to drain.
	cmd.Stdout = f
	cmd.Stderr = f
	cmd.SysProcAttr = detachAttr()
	if err := cmd.Start(); err != nil {
		_ = f.Close()
		return err
	}
	// Reap on a goroutine so the caller never blocks on the child.
	go func() {
		_ = cmd.Wait()
		_ = f.Close()
	}()
	return nil
}
