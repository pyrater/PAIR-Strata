// SPDX-License-Identifier: Apache-2.0
package main

import (
	"encoding/binary"
	"os"
	"syscall"
	"unsafe"
)

func image(pid uint32) string {
	h, e := syscall.OpenProcess(0x1000, false, pid)
	if e != nil {
		return ""
	}
	defer syscall.CloseHandle(h)
	buf := make([]uint16, 32768)
	n := uint32(len(buf))
	ok, _, _ := syscall.NewLazyDLL(os.Getenv("SystemRoot")+"\\System32\\kernel32.dll").NewProc("QueryFullProcessImageNameW").Call(uintptr(h), 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n)))
	if ok == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:n])
}
func listeners() map[int]uint32 {
	out := map[int]uint32{}
	get := syscall.NewLazyDLL(os.Getenv("SystemRoot") + "\\System32\\iphlpapi.dll").NewProc("GetExtendedTcpTable")
	for _, spec := range [][4]int{{2, 24, 8, 20}, {23, 56, 20, 52}} {
		var n uint32
		get.Call(0, uintptr(unsafe.Pointer(&n)), 0, uintptr(spec[0]), 3, 0)
		if n < 4 || n > 16777216 {
			continue
		}
		b := make([]byte, n)
		r, _, _ := get.Call(uintptr(unsafe.Pointer(&b[0])), uintptr(unsafe.Pointer(&n)), 0, uintptr(spec[0]), 3, 0)
		if r != 0 {
			continue
		}
		for i, k := 4, int(binary.LittleEndian.Uint32(b)); i+spec[1] <= len(b) && k > 0; i, k = i+spec[1], k-1 {
			out[int(binary.BigEndian.Uint16(b[i+spec[2]:]))] = binary.LittleEndian.Uint32(b[i+spec[3]:])
		}
	}
	return out
}
