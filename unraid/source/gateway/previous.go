// SPDX-License-Identifier: Apache-2.0
package main

import (
	"encoding/json"
	"os"
	"slices"
	"sync"
)

var previousMu sync.Mutex

// For display only. Never add a stale capability to the routing inventory
// or to the live list used to address a manual probe by index.
func previousCaps(result map[string]any, workers map[string]basaltWorker) map[string][]modelCap {
	nodes, ok := result["nodes"].([]row)
	if !ok {
		return nil
	}
	previousMu.Lock()
	defer previousMu.Unlock()
	cache := map[string][]modelCap{}
	raw, err := os.ReadFile(stateFile("dashboard-capabilities"))
	if err == nil {
		json.Unmarshal(raw, &cache)
	}
	if cache == nil {
		cache = map[string][]modelCap{}
	}
	var inventory map[string]memo
	if raw, err := os.ReadFile(stateFile("task-inventory")); err == nil {
		json.Unmarshal(raw, &inventory)
	}
	changed := false
	out := map[string][]modelCap{}
	for _, n := range nodes {
		var id, trust string
		json.Unmarshal(n["hostUuid"], &id)
		json.Unmarshal(n["identityVerification"], &trust)
		if id == "" || trust != "pinned" {
			continue
		}
		if live := workers[id].Caps; len(live) > 0 {
			if !slices.Equal(cache[id], live) {
				cache[id] = live
				changed = true
			}
			continue
		}
		if len(cache[id]) == 0 && len(inventory[id].Caps) > 0 {
			cache[id] = inventory[id].Caps
			changed = true
		}
		if len(cache[id]) > 0 {
			out[id] = cache[id]
		}
	}
	if changed {
		if b, err := json.Marshal(cache); err == nil {
			saveJSON("dashboard-capabilities", b)
		}
	}
	return out
}
