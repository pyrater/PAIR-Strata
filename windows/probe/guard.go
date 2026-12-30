// SPDX-License-Identifier: Apache-2.0
package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

type policy struct {
	Ports   map[string]int
	Exclude []string
}
type usage struct {
	Pid           uint32
	Path          string
	Name          string
	GPU           float64
	MiB           float64
	MemoryIgnored bool `json:",omitempty"`
	Ignored       string
}

func workerRoots(p policy, listeners map[int]uint32, names map[uint32]string, dirs []string) map[uint32]string {
	roots := map[uint32]string{}
	for engine, port := range p.Ports {
		pid := listeners[port]
		if pid <= 4 || port < 1 {
			continue
		}
		name := strings.ToLower(names[pid])
		if engine == "basalt" && (name == "basalt.exe" || name == "python.exe" || name == "pythonw.exe") {
			roots[pid] = "PAIR Basalt"
		}
		if engine == "ollama" && name == "ollama.exe" {
			roots[pid] = "PAIR Ollama"
		}
		if engine == "strata" && (strings.Contains(name, "strata") || name == "python.exe" || name == "pythonw.exe" || name == "llama-server.exe") {
			roots[pid] = "PAIR Strata"
		}
	}
	for _, dir := range dirs {
		if dir == "" {
			continue
		}
		files, _ := filepath.Glob(filepath.Join(dir, "launch-pair*.json"))
		for _, file := range files {
			base := strings.ToLower(filepath.Base(file))
			if !(strings.HasPrefix(base, "launch-pair-") || strings.HasPrefix(base, "launch-pair.")) || !(strings.HasSuffix(base, ".child.json") || strings.HasSuffix(base, ".ready.json")) {
				continue
			}
			var rec struct {
				PID   uint32
				Bound int `json:"bound_port"`
				Port  int
			}
			data, e := os.ReadFile(file)
			if e != nil || json.Unmarshal(data, &rec) != nil || rec.PID <= 4 {
				continue
			}
			if rec.Bound == 0 {
				rec.Bound = rec.Port
			}
			name := strings.ToLower(names[rec.PID])
			if strings.Contains(name, "strata") || name == "python.exe" || name == "pythonw.exe" || name == "llama-server.exe" {
				if rec.Bound > 0 && p.Ports["strata"] > 0 && rec.Bound != p.Ports["strata"] {
					continue
				}
				roots[rec.PID] = "PAIR Strata"
			}
		}
	}
	return roots
}
func classify(pid, owner uint32, path string, p policy, parents map[uint32]uint32, roots map[uint32]string) string {
	for _, x := range p.Exclude {
		if path != "" && strings.EqualFold(path, x) {
			return "Excluded"
		}
	}
	for i := 0; i < 64 && pid > 4; i++ {
		if pid == owner {
			return "PAIR"
		}
		if why := roots[pid]; why != "" {
			return why
		}
		pid = parents[pid]
	}
	return ""
}

// DWM's per-process dedicated counter may exceed the entire adapter.
// Keep its GPU samples. Never give a same-named user executable a pass.
func compositorVRAM(name, imagePath, parent, systemRoot string) bool {
	if !strings.EqualFold(name, "dwm.exe") {
		return false
	}
	if imagePath != "" {
		return systemRoot != "" && strings.EqualFold(imagePath, filepath.Join(systemRoot, "System32", "dwm.exe"))
	}
	// Protected DWM commonly denies QueryFullProcessImageName to desktop users.
	return strings.EqualFold(parent, "winlogon.exe")
}
func countedValue(row *usage, vram bool, value float64) float64 {
	if row.Ignored != "" || (vram && row.MemoryIgnored) {
		return 0
	}
	return value
}

// A protected compositor can hide its path and its parent may have exited.
// Reject an impossible reading only on the matching adapter, with headroom
// for sampling skew. An unavailable adapter counter never masks other apps.
func impossibleDWM(row *usage, adapter string, bytes float64, totals map[string]float64) bool {
	total := totals[adapter]
	return row.Path == "" && strings.EqualFold(row.Name, "dwm.exe") && total > 0 && bytes > total+(128<<20)
}
