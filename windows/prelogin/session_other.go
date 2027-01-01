//go:build !windows

// SPDX-License-Identifier: Apache-2.0
//
// Non-Windows session source. The pre-login worker is a Windows feature, but the
// state machine and its tests run on any host. This source reads an explicit
// override so the handoff logic can be exercised on Linux/macOS without a real
// console session; when no override is set it reports SessionUnknown, which makes
// the worker pause rather than guess.
package main

import (
	"os"
	"strings"
)

// fileSession reads the session state from an environment override.
type fileSession struct{}

// State reports the session state from PAIR_PRELOGIN_SESSION_STATE.
func (fileSession) State() (SessionState, error) {
	v := strings.ToLower(strings.TrimSpace(os.Getenv("PAIR_PRELOGIN_SESSION_STATE")))
	switch v {
	case "none":
		return SessionNone, nil
	case "active":
		return SessionActive, nil
	default:
		return SessionUnknown, nil
	}
}

// NewSessionSource returns the non-Windows session source.
func NewSessionSource() SessionSource { return fileSession{} }