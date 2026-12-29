package main

import (
	"strconv"
	"syscall"
)

func wait(pid string) bool {
	n, e := strconv.ParseUint(pid, 10, 32)
	if e != nil || n == 0 {
		return false
	}
	h, e := syscall.OpenProcess(syscall.SYNCHRONIZE, false, uint32(n))
	if e != nil {
		return e == syscall.Errno(87)
	}
	defer syscall.CloseHandle(h)
	s, e := syscall.WaitForSingleObject(h, 60000)
	return e == nil && s == syscall.WAIT_OBJECT_0
}
