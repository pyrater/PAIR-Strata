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

type sessionInfo struct {
	id, state uint32
	user      bool
}

// Only an observed, stable, empty console is proof of pre-login.
func classifySessions(before, after uint32, rows []sessionInfo) SessionState {
	if before == 0 || before == ^uint32(0) || before != after {
		return SessionUnknown
	}
	emptyConsole := false
	for _, row := range rows {
		if row.user {
			return SessionActive
		} // includes locked and disconnected RDP users
		if row.id != before || row.state != 1 { // WTSConnected, not active or transitioning
			return SessionUnknown
		}
		emptyConsole = true
	}
	if emptyConsole {
		return SessionNone
	}
	return SessionUnknown
}

// SessionSource reports the interactive session state.
type SessionSource interface {
	State() (SessionState, error)
}

// SessionSourceFunc adapts a function to SessionSource.
type SessionSourceFunc func() (SessionState, error)

// State calls fn.
func (f SessionSourceFunc) State() (SessionState, error) { return f() }
