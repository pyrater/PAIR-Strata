//go:build windows

// SPDX-License-Identifier: Apache-2.0
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"
)

var (
	consoleID = syscall.NewLazyDLL("kernel32.dll").NewProc("WTSGetActiveConsoleSessionId")
	wts       = syscall.NewLazyDLL(filepath.Join(os.Getenv("SystemRoot"), "System32", "wtsapi32.dll"))
	enumerate = wts.NewProc("WTSEnumerateSessionsW")
	query     = wts.NewProc("WTSQuerySessionInformationW")
	free      = wts.NewProc("WTSFreeMemory")
)

type wtsSession struct{}

func NewSessionSource() SessionSource { return wtsSession{} }

func hasUser(id uint32) (bool, error) {
	var name *uint16
	var size uint32
	const wtsUserName = 5
	ok, _, err := query.Call(0, uintptr(id), wtsUserName, uintptr(unsafe.Pointer(&name)), uintptr(unsafe.Pointer(&size)))
	if ok == 0 {
		return false, fmt.Errorf("WTS username: %w", err)
	}
	defer free.Call(uintptr(unsafe.Pointer(name)))
	if name == nil || size < 2 || size%2 != 0 {
		return false, fmt.Errorf("invalid WTS username buffer")
	}
	return *name != 0, nil
}

func (wtsSession) State() (SessionState, error) {
	for _, p := range []*syscall.LazyProc{consoleID, enumerate, query, free} {
		if err := p.Find(); err != nil {
			return SessionUnknown, err
		}
	}
	// LastError is not a success indicator for any of these APIs.
	before, _, _ := consoleID.Call()
	type info struct {
		id      uint32
		station *uint16
		state   uint32
	}
	var rows *info
	var count uint32
	ok, _, err := enumerate.Call(0, 0, 1, uintptr(unsafe.Pointer(&rows)), uintptr(unsafe.Pointer(&count)))
	if ok == 0 {
		return SessionUnknown, fmt.Errorf("WTS enumerate: %w", err)
	}
	defer free.Call(uintptr(unsafe.Pointer(rows)))
	if rows == nil {
		return SessionUnknown, fmt.Errorf("missing WTS sessions")
	}
	var sessions []sessionInfo
	for _, r := range unsafe.Slice(rows, count) {
		if r.id == 0 || r.state == 6 {
			continue
		} // services and WTSListen
		user, err := hasUser(r.id)
		if err != nil {
			return SessionUnknown, err
		}
		sessions = append(sessions, sessionInfo{r.id, r.state, user})
	}
	after, _, _ := consoleID.Call()
	return classifySessions(uint32(before), uint32(after), sessions), nil
}
