//go:build windows

// SPDX-License-Identifier: Apache-2.0
//
// Windows session detection via the WTS API, using only the standard library
// (syscall + LazyDLL). No elevated user-controlled binaries are involved: the
// worker queries the active console session id and maps it to a session state.
package main

import (
	"fmt"
	"syscall"
)

var (
	modkernel32                 = syscall.NewLazyDLL("kernel32.dll")
	procWTSGetActiveConsoleSessionId = modkernel32.NewProc("WTSGetActiveConsoleSessionId")
)

// wtsSession reads the active console session id.
type wtsSession struct{}

// State reports whether an interactive user session is present.
//
// WTSGetActiveConsoleSessionId returns the session id of the active console
// session, or 0xFFFFFFFF when no interactive session is logged on. A successful
// call with a real session id means the desktop may be starting; 0xFFFFFFFF means
// the machine is still pre-login.
func (wtsSession) State() (SessionState, error) {
	r1, _, err := procWTSGetActiveConsoleSessionId.Call()
	if err != nil {
		return SessionUnknown, fmt.Errorf("WTSGetActiveConsoleSessionId: %w", err)
	}
	sid := uint32(r1)
	if sid == 0xFFFFFFFF {
		return SessionNone, nil
	}
	return SessionActive, nil
}

// NewSessionSource returns the Windows session source.
func NewSessionSource() SessionSource { return wtsSession{} }