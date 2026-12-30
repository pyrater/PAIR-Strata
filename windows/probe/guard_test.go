package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDetached(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "launch-pair-abc.child.json"), []byte(`{"pid":30}`), 0600)
	p := policy{map[string]int{"strata": 17832, "ollama": 11435}, []string{"C:/exact/wallpaper.exe"}}
	roots := workerRoots(p, map[int]uint32{11435: 40, 11434: 41, 17832: 90}, map[uint32]string{30: "python.exe", 40: "ollama.exe", 41: "ollama.exe", 90: "strata.exe"}, []string{dir})
	for pid, why := range map[uint32]string{30: "PAIR Strata", 31: "PAIR Strata", 40: "PAIR Ollama", 41: "", 90: "PAIR Strata", 55: ""} {
		if got := classify(pid, 10, "C:/other/wallpaper.exe", p, map[uint32]uint32{31: 30}, roots); got != why {
			t.Fatal(pid, got)
		}
	}
	if classify(55, 10, "C:/exact/wallpaper.exe", p, nil, roots) != "Excluded" {
		t.Fatal("exclusion")
	}
}

func TestCompositorVRAM(t *testing.T) {
	root := "Windows"
	if !compositorVRAM("DWM.exe", filepath.Join(root, "System32", "dwm.exe"), "", root) || !compositorVRAM("dwm.exe", "", "WINLOGON.EXE", root) {
		t.Fatal("system compositor")
	}
	if compositorVRAM("dwm.exe", "other/dwm.exe", "winlogon.exe", root) || compositorVRAM("dwm.exe", "", "", root) || compositorVRAM("game.exe", "", "winlogon.exe", root) {
		t.Fatal("unverified exemption")
	}
	row := &usage{MemoryIgnored: true}
	if countedValue(row, true, 4416) != 0 || countedValue(row, false, 2.5) != 2.5 || countedValue(&usage{}, true, 3000) != 3000 {
		t.Fatal("wrong resource suppressed")
	}
}

func TestDWMAdapterCheck(t *testing.T) {
	totals := map[string]float64{"gpu0": 1428 << 20, "gpu1": 6000 << 20}
	row := &usage{Name: "dwm.exe"}
	if !impossibleDWM(row, "gpu0", 4416<<20, totals) {
		t.Fatal("JoeGaming stale counter")
	}
	for _, key := range []string{"gpu1", "missing"} {
		if impossibleDWM(row, key, 4416<<20, totals) {
			t.Fatal(key)
		}
	}
	if impossibleDWM(row, "gpu0", 1500<<20, totals) || impossibleDWM(&usage{Name: "game.exe"}, "gpu0", 4416<<20, totals) {
		t.Fatal("valid usage or other application")
	}
	row.Path = "other/dwm.exe"
	if impossibleDWM(row, "gpu0", 4416<<20, totals) {
		t.Fatal("different path")
	}
}
