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
	if pid <= 4 || names[pid] == "" {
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

// Counter labels start with pid_N_luid_... . Sum GPU time per physical
// engine, and record dedicated bytes separately for each process/adapter.
func record(values map[string]float64, label string, n float64, owner uint32, parents map[uint32]uint32, names map[uint32]string, vram bool) {
	val, ok := external(label, n, owner, parents, names)
	if !ok || val < 0 {
		return
	}
	key := strings.SplitN(label, "_", 3)[2]
	if vram {
		key = label
	}
	values[key] += val
}
func maximum(values map[string]float64, vram bool) *float64 {
	if len(values) == 0 {
		return nil
	}
	var peak float64
	for _, val := range values {
		if val > peak {
			peak = val
		}
	}
	if vram {
		peak /= 1024 * 1024
	} else if peak > 100 {
		peak = 100
	}
	return &peak
}
