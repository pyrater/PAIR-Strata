package main

import "testing"

func TestExternal(t *testing.T) {
	p := map[uint32]uint32{105: 104, 104: 103, 103: 102, 102: 101, 101: 100, 220: 9}
	names := map[uint32]string{105: "strata.exe", 220: "game.exe", 77: "dwm.exe"}
	for label, want := range map[string]float64{"pid_105_luid_0_engtype_Compute": 0, "pid_220_luid_0_engtype_3D": 92, "pid_77_luid_0_engtype_3D": 92} {
		if n, ok := external(label, 92, 100, p, names); !ok || n != want {
			t.Fatal(label, n)
		}
	}
}

func TestResources(t *testing.T) {
	p := map[uint32]uint32{80: 81, 81: 82, 82: 83}
	names := map[uint32]string{80: "other", 90: "anything", 91: "anything"}
	vals := map[string]float64{}
	if maximum(vals, true) != nil {
		t.Fatal("unavailable")
	}
	record(vals, "pid_80_luid_a_phys_0", 9<<30, 83, p, names, true)
	record(vals, "pid_90_luid_a_phys_0", 700<<20, 83, p, names, true)
	record(vals, "pid_91_luid_a_phys_0", 100<<20, 83, p, names, true)
	if *maximum(vals, true) != 700 {
		t.Fatal(vals)
	}
	vals = map[string]float64{}
	record(vals, "pid_80_luid_x_eng_1", 95, 83, p, names, false)
	record(vals, "pid_90_luid_x_eng_1", 15, 83, p, names, false)
	record(vals, "pid_91_luid_x_eng_1", 12, 83, p, names, false)
	record(vals, "pid_91_luid_x_eng_2", 21, 83, p, names, false)
	if *maximum(vals, false) != 27 {
		t.Fatal(vals)
	}
}
