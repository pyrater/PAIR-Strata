// SPDX-License-Identifier: Apache-2.0
package main

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"
)

func TestTextDeltaValidation(t *testing.T) {
	for i := 0; i < 256; i++ {
		for _, middle := range [][]byte{{byte(i)}, {'\\', byte(i)}, {byte(i), '"'}} {
			frame := append([]byte(`{"choices":[{"delta":{"content":"left`), middle...)
			frame = append(frame, `right"}}]}`...)
			if textOnlyDelta(frame) != (!bytes.Contains(middle, []byte(`"`)) && json.Valid(frame)) {
				t.Fatalf("incorrect text-only validation for %x", middle)
			}
		}
	}
}

func BenchmarkTextDelta(b *testing.B) {
	frame := append([]byte(`{"choices":[{"delta":{"content":"`), bytes.Repeat([]byte("aZ90"), 32)...)
	frame = append(frame, `"}}]}`...)
	for b.Loop() {
		if !textOnlyDelta(frame) {
			b.Fatal("unrecognized text delta")
		}
	}
}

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
