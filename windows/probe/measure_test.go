package main

import "testing"

func TestExternal(t *testing.T) {
	p := map[uint32]uint32{105: 104, 104: 103, 103: 102, 102: 101, 101: 100, 220: 9}
	names := map[uint32]string{105: "strata.exe", 220: "game.exe", 77: "dwm.exe"}
	for label, want := range map[string]float64{"pid_105_luid_0_engtype_Compute": 0, "pid_220_luid_0_engtype_3D": 92, "pid_77_luid_0_engtype_3D": 0} {
		if n, ok := external(label, 92, 100, p, names); !ok || n != want {
			t.Fatal(label, n)
		}
	}
}
