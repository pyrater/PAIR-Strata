// SPDX-License-Identifier: Apache-2.0
package main

import (
	"testing"
	"time"
)

func TestExplorerDeltaObservation(t *testing.T) {
	for _, tc := range []struct {
		event        string
		failed, done bool
		output       int
	}{
		{`{"choices":[{"delta":{"content":"more"}}]}`, false, false, 0},
		{`{"choices":[{"delta":{"content":"\q"}}]}`, true, false, 0},
		{`{"choices":[{"delta":{"content":"more"},"finish_reason":"stop"}]}`, false, true, 0},
		{`{"choices":[{"delta":{"content":"more"}}],"usage":{"completion_tokens":17}}`, false, false, 17},
		{`{"choices":[{"delta":{"content":"more"}}],"error":true,"choices":[{"delta":{"content":"more"}}]}`, true, false, 0},
	} {
		o := observation{sse: true, started: time.Now().Add(-time.Second)}
		o.parse([]byte(`data: {"choices":[{"delta":{"content":"first"}}]}`))
		first := o.first
		o.parse([]byte("data: " + tc.event))
		if first <= 0 || first != o.first || o.failed != tc.failed || o.done != tc.done || o.output != tc.output {
			t.Fatalf("unexpected observation for %s: %+v", tc.event, o)
		}
	}
}
