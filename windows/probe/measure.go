package main

import (
	"strconv"
	"strings"
)

func external(label string, percent float64, owner uint32, parents map[uint32]uint32, names map[uint32]string) (float64, bool) {
	parts := strings.SplitN(strings.ToLower(label), "_", 3)
	if len(parts) != 3 || parts[0] != "pid" {
		return 0, false
	}
	n, e := strconv.ParseUint(parts[1], 10, 32)
	if e != nil {
		return 0, false
	}
	pid := uint32(n)
	if pid <= 4 || names[pid] == "dwm.exe" || names[pid] == "" {
		return 0, true
	}
	for i := 0; i < 64 && pid > 0; i++ {
		if pid == owner {
			return 0, true
		}
		pid = parents[pid]
	}
	return percent, true
}
