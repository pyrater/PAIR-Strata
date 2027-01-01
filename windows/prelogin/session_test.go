// SPDX-License-Identifier: Apache-2.0
package main

import (
	"context"
	"testing"
)

func TestSession_RequiresStableEmptyConsole(t *testing.T) {
	empty := sessionInfo{1, 1, false}
	for _, tc := range []struct {
		name          string
		before, after uint32
		rows          []sessionInfo
		want          SessionState
	}{
		{"logon screen", 1, 1, []sessionInfo{empty}, SessionNone},
		{"console user", 1, 1, []sessionInfo{{1, 0, true}}, SessionActive},
		{"remote", 1, 1, []sessionInfo{empty, {2, 0, true}}, SessionActive},
		{"disconnected", 1, 1, []sessionInfo{empty, {2, 4, true}}, SessionActive},
		{"connecting", 1, 1, []sessionInfo{empty, {2, 2, false}}, SessionUnknown},
		{"transition", 0xffffffff, 0xffffffff, []sessionInfo{empty}, SessionUnknown},
		{"switch", 1, 2, []sessionInfo{empty}, SessionUnknown},
		{"missing", 1, 1, nil, SessionUnknown},
		{"active without identity", 1, 1, []sessionInfo{{1, 0, false}}, SessionUnknown},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := classifySessions(tc.before, tc.after, tc.rows); got != tc.want {
				t.Fatal(got)
			}
		})
	}
}
func TestRun_NoLaunchWithoutClearSession(t *testing.T) {
	for _, s := range []SessionSource{nil, &fakeSession{state: SessionActive}, &fakeSession{state: SessionUnknown}, &fakeSession{state: SessionNone, err: errTest}} {
		w, p := newTestWorker(t, s, nil)
		writeConfig(t, p, true)
		ctx, cancel := context.WithTimeout(context.Background(), 100000000)
		_ = w.Run(ctx)
		cancel()
		if w.broker.(*fakeBroker).started {
			t.Fatal("started without session clearance")
		}
	}
}
