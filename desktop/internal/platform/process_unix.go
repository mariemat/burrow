//go:build !windows

package platform

import (
	"errors"
	"syscall"
)

// IsAlive is kill(pid, 0): alive if it succeeds or fails with EPERM.
func IsAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}

// Terminate sends SIGTERM (force=false) or SIGKILL (force=true).
func Terminate(pid int, force bool) error {
	if pid <= 1 {
		return ErrNoProcess
	}
	sig := syscall.SIGTERM
	if force {
		sig = syscall.SIGKILL
	}
	if err := syscall.Kill(pid, sig); err != nil {
		if errors.Is(err, syscall.ESRCH) {
			return ErrNoProcess
		}
		return err
	}
	return nil
}
