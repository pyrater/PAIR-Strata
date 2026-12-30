// SPDX-License-Identifier: Apache-2.0
package workloadstore

import (
	"fmt"
	"testing"
)

func TestRoadmapPlacement(t *testing.T) {
	s := New()
	apply := func(run, worker string, seq int) bool {
		x, ok := ParseIncoming([]byte(fmt.Sprintf(`{"originatedFrom":"a","id":"1","engine":"strata","runId":"%s","scheduledOn":"%s","state":"queued","seq":%d}`, run, worker, seq)))
		if !ok {
			t.Fatal("parse")
		}
		return s.Apply(x)
	}
	if !apply("r", "a", 1) || !apply("r", "b", 3) || apply("r", "a", 2) || apply("r", "b", 5) || apply("r", "a", 4) || !apply("s", "a", 1) || s.Len() != 2 {
		t.Fatal("late placement or restart")
	}
}
