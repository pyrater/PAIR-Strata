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
