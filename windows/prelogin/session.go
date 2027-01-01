// SPDX-License-Identifier: Apache-2.0
//
// session reports whether an interactive user session is present. The pre-login
// worker serves before login; when a user logs in and the desktop starts, the
// worker must hand off. Session uncertainty (the session state cannot be read)
// pauses the worker rather than guessing, so it never fights the desktop for the
// broker.
package main

// SessionState describes the interactive session situation.
type SessionState int

const (
	// SessionUnknown means the state could not be determined. The worker pauses
	// on uncertainty instead of guessing.
	SessionUnknown SessionState = iota
	// SessionNone means no interactive user is logged in (pre-login).
	SessionNone
	// SessionActive means an interactive user is logged in (desktop may take over).
	SessionActive
)

// String renders the state for logs and the owner record.
func (s SessionState) String() string {
	switch s {
	case SessionNone:
		return "none"
	case SessionActive:
		return "active"
	default:
		return "unknown"
	}
}

// SessionSource reports the interactive session state.
type SessionSource interface {
	State() (SessionState, error)
}

// SessionSourceFunc adapts a function to SessionSource.
type SessionSourceFunc func() (SessionState, error)

// State calls fn.
func (f SessionSourceFunc) State() (SessionState, error) { return f() }