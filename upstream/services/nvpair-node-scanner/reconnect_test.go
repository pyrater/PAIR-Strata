// SPDX-License-Identifier: Apache-2.0
package main

import "testing"

func TestRoadmapReconnect(t *testing.T) {
	m := memberHint{"other", "192.168.1.24", "member"}
	if !m.eligible("self") || m.eligible("other") {
		t.Fatal("incorrect member")
	}
	m.State = "pending"
	if m.eligible("self") {
		t.Fatal("pending invitation")
	}
	m.State = "member"
	for _, ip := range []string{"", "127.0.0.1", "224.0.0.1", "1.1.1.1", "invalid"} {
		m.IPAddress = ip
		if m.eligible("self") {
			t.Fatal(ip)
		}
	}
}
