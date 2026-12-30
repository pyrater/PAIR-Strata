// SPDX-License-Identifier: Apache-2.0
package main

import (
	"context"
	"encoding/json"
	"sync"
	"sync/atomic"
	"testing"
)

func TestRoadmapInventory(t *testing.T) {
	var scans atomic.Int32
	var cache inventoryCache
	var wg sync.WaitGroup
	scan := func() (json.RawMessage, error) {
		scans.Add(1)
		return json.RawMessage(`{"models":[{"id":"bad","complete":false},{"id":"live"},{"id":"half","status":"partial"}]}`), nil
	}
	for range 16 {
		wg.Go(func() {
			data, err := cache.read(t.Context(), scan)
			if err != nil || string(data) != `{"models":[{"id":"live"}]}` {
				t.Error(err, string(data))
			}
		})
	}
	wg.Wait()
	if scans.Load() != 1 {
		t.Fatal(scans.Load())
	}
	cache.reset()
	cache.read(t.Context(), scan)
	if scans.Load() != 2 {
		t.Fatal("cache retained after download")
	}
	if _, err := completeModels([]byte(`{"models":null}`)); err == nil {
		t.Fatal("invalid inventory")
	}
	if data, err := completeModels([]byte(`{"models":[]}`)); err != nil || string(data) != `{"models":[]}` {
		t.Fatal("valid empty inventory")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := cache.read(ctx, scan); err == nil {
		t.Fatal("cancelled read")
	}
}
