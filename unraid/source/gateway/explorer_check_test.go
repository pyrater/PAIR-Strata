// SPDX-License-Identifier: Apache-2.0
package main

import (
	"context"
	"fmt"
	"testing"
)

func init() {
	abStart = func(t *testing.T) func(int, string, string) {
		resetExplorer(t)
		if currentPolicy().Level != "full" {
			t.Fatal("A/B requires Full Trace")
		}
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() { defer close(done); explorerWriter(ctx) }()
		return func(n int, body, answer string) {
			cancel()
			<-done
			explorerFlush()
			correct := 0
			for id := range explorer.index {
				r, e := explorerGet(id)
				if e == nil && r != nil && r.Request == body && r.Response == answer && !r.Incomplete {
					correct++
				}
			}
			fmt.Printf("verified=%d/%d\n", correct, n)
			if correct != n {
				t.Errorf("capture loss: %+v", explorerHealthReport())
			}
		}
	}
}
