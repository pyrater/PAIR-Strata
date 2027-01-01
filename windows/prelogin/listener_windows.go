// SPDX-License-Identifier: Apache-2.0
package main

import (
	"encoding/binary"
	"errors"
	"os"
	"syscall"
	"unsafe"
)

// TCP_TABLE_OWNER_PID_LISTENER, AF_INET. Reject wildcard and duplicate binds.
func basaltListener() (int, error) {
	get := syscall.NewLazyDLL(os.Getenv("SystemRoot") + `\System32\iphlpapi.dll`).NewProc("GetExtendedTcpTable")
	var n uint32
	get.Call(0, uintptr(unsafe.Pointer(&n)), 0, 2, 3, 0)
	bad := errors.New("cannot verify Basalt port owner")
	if n < 4 || n > 16<<20 {
		return 0, bad
	}
	buf := make([]byte, n)
	rc, _, _ := get.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n)), 0, 2, 3, 0)
	count := int(binary.LittleEndian.Uint32(buf))
	if rc != 0 || count > (len(buf)-4)/24 {
		return 0, bad
	}
	pid := 0
	for i := 0; i < count; i++ {
		row := buf[4+24*i:]
		if binary.BigEndian.Uint16(row[8:]) != 17836 {
			continue
		}
		if pid != 0 || binary.BigEndian.Uint32(row[4:]) != 0x7f000001 {
			return 0, bad
		}
		pid = int(binary.LittleEndian.Uint32(row[20:]))
		if pid == 0 {
			return 0, bad
		}
	}
	return pid, nil
}
