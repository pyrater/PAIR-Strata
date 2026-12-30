// SPDX-License-Identifier: Apache-2.0
// Windows x64 only. Sample GPU engines attributed to processes outside this PAIR instance.
package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var pdh = syscall.NewLazyDLL(os.Getenv("SystemRoot") + "\\System32\\pdh.dll")

func api(name string) *syscall.LazyProc { return pdh.NewProc("Pdh" + name) }

type item struct {
	Name   *uint16
	Status uint32
	Pad    uint32
	Value  float64
}

func main() {
	if len(os.Args) < 2 {
		os.Exit(1)
	}
	owner, e := strconv.Atoi(os.Args[1])
	if e != nil || owner < 1 {
		os.Exit(1)
	}
	var q uintptr
	if r, _, _ := api("OpenQueryW").Call(0, 0, uintptr(unsafe.Pointer(&q))); r != 0 {
		os.Exit(2)
	}
	defer api("CloseQuery").Call(q)
	add := func(counter string) uintptr {
		var c uintptr
		path, _ := syscall.UTF16PtrFromString(counter)
		r, _, _ := api("AddEnglishCounterW").Call(q, uintptr(unsafe.Pointer(path)), 0, uintptr(unsafe.Pointer(&c)))
		runtime.KeepAlive(path)
		if r != 0 {
			return 0
		}
		return c
	}
	gpu := add(`\GPU Engine(*)\Utilization Percentage`)
	memory := add(`\GPU Process Memory(*)\Dedicated Usage`)
	adapter := add(`\GPU Adapter Memory(*)\Dedicated Usage`)
	adapterBytes := map[string]float64{}
	if gpu == 0 && memory == 0 {
		os.Exit(3)
	}
	collect := api("CollectQueryData")
	collect.Call(q)
	time.Sleep(1200 * time.Millisecond)
	if r, _, _ := collect.Call(q); r != 0 {
		os.Exit(4)
	}
	h, e := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if e != nil {
		os.Exit(5)
	}
	defer syscall.CloseHandle(h)
	var x syscall.ProcessEntry32
	x.Size = uint32(unsafe.Sizeof(x))
	parents := map[uint32]uint32{}
	names := map[uint32]string{}
	for e = syscall.Process32First(h, &x); e == nil; e = syscall.Process32Next(h, &x) {
		parents[x.ProcessID] = x.ParentProcessID
		names[x.ProcessID] = strings.ToLower(syscall.UTF16ToString(x.ExeFile[:]))
	}
	if e != syscall.ERROR_NO_MORE_FILES || names[uint32(owner)] == "" {
		os.Exit(6)
	}
	var cfg policy
	if len(os.Args) > 2 {
		_ = json.Unmarshal([]byte(os.Args[2]), &cfg)
	}
	roots := workerRoots(cfg, listeners(), names, []string{filepath.Join(os.Getenv("LOCALAPPDATA"), "Strata", "runtime"), os.Getenv("STRATA_RUNTIME_DIR")})
	rows := map[uint32]*usage{}
	sample := func(c uintptr, vram bool) *float64 {
		if c == 0 {
			return nil
		}
		read := api("GetFormattedCounterArrayW")
		var size, count uint32
		for tries := 0; tries < 4; tries++ {
			var buf []byte
			var ptr uintptr
			if size > 0 && size < 64<<20 {
				buf = make([]byte, size)
				ptr = uintptr(unsafe.Pointer(&buf[0]))
			}
			rc, _, _ := read.Call(c, 0x200, uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&count)), ptr)
			if uint32(rc) == 0x800007d2 {
				continue
			}
			if rc != 0 || count == 0 || uint64(count)*24 > uint64(len(buf)) {
				return nil
			}
			values := map[string]float64{}
			for _, it := range unsafe.Slice((*item)(unsafe.Pointer(&buf[0])), int(count)) {
				if it.Status > 1 || it.Name == nil {
					continue
				}
				var ch []uint16
				for i := 0; i < 512; i++ {
					v := *(*uint16)(unsafe.Add(unsafe.Pointer(it.Name), i*2))
					if v == 0 {
						break
					}
					ch = append(ch, v)
				}
				label := strings.ToLower(syscall.UTF16ToString(ch))
				if c == adapter {
					if it.Value > 0 {
						adapterBytes[label] = it.Value
					}
					continue
				}
				parts := strings.SplitN(label, "_", 3)
				if len(parts) != 3 {
					continue
				}
				num, err := strconv.ParseUint(parts[1], 10, 32)
				pid := uint32(num)
				if err != nil || pid <= 4 || names[pid] == "" || it.Value <= 0 {
					record(values, label, 0, uint32(owner), parents, names, vram)
					continue
				}
				row := rows[pid]
				if row == nil {
					path := image(pid)
					row = &usage{Pid: pid, Name: names[pid], Path: path, Ignored: classify(pid, uint32(owner), path, cfg, parents, roots)}
					row.MemoryIgnored = compositorVRAM(row.Name, path, names[parents[pid]], os.Getenv("SystemRoot"))
					rows[pid] = row
				}
				if vram {
					if impossibleDWM(row, parts[2], it.Value, adapterBytes) {
						row.MemoryIgnored = true
					}
					row.MiB = max(row.MiB, it.Value/1048576)
				} else {
					row.GPU = min(100, row.GPU+it.Value)
				}
				value := countedValue(row, vram, it.Value)
				record(values, label, value, uint32(owner), parents, names, vram)
			}
			runtime.KeepAlive(buf)
			return maximum(values, vram)
		}
		return nil
	}
	sample(adapter, true)
	json.NewEncoder(os.Stdout).Encode(map[string]any{"gpu": sample(gpu, false), "mib": sample(memory, true), "rows": rows})
}
