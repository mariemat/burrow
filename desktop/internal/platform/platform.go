// Package platform holds every OS-specific behaviour of the burrow core: where data lives,
// how processes are probed and terminated, and how launch commands are quoted.
// Per-OS code is selected by filename suffix or build tag; the rest of the module is portable.
package platform

import "errors"

// ErrNoProcess is returned by Terminate when the pid does not exist (any more).
var ErrNoProcess = errors.New("no such process")
