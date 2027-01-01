// SPDX-License-Identifier: Apache-2.0
package main

import (
	"os"
	"syscall"
	"time"
	"unsafe"
)

// Join before spawning the broker or Basalt, so there is no gap in which
// grandchildren can escape accounting. No breakaway, elevation or PID kills.
func trackChildren() (func() error, error) {
	dll := syscall.NewLazyDLL(os.Getenv("SystemRoot") + `\System32\kernel32.dll`)
	job, _, err := dll.NewProc("CreateJobObjectW").Call(0, 0)
	if job == 0 {
		return nil, err
	}
	self, _ := syscall.GetCurrentProcess()
	ok, _, err := dll.NewProc("AssignProcessToJobObject").Call(job, uintptr(self))
	if ok == 0 {
		syscall.CloseHandle(syscall.Handle(job))
		return nil, err
	}
	query := dll.NewProc("QueryInformationJobObject")
	return func() error {
		defer syscall.CloseHandle(syscall.Handle(job))
		// JOBOBJECT_BASIC_ACCOUNTING_INFORMATION; only this worker may remain.
		var info struct {
			Times                             [4]int64
			Faults, Total, Active, Terminated uint32
		}
		until := time.Now().Add(5 * time.Second)
		for {
			ok, _, _ := query.Call(job, 1, uintptr(unsafe.Pointer(&info)), unsafe.Sizeof(info), 0)
			if ok == 0 || info.Active == 0 {
				return errUnverifiedExit
			}
			if info.Active == 1 {
				return nil
			}
			if time.Now().After(until) {
				return errUnverifiedExit
			}
			time.Sleep(100 * time.Millisecond)
		}
	}, nil
}
