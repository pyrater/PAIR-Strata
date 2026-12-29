// SPDX-License-Identifier: Apache-2.0
package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

type workerPause struct {
	State   string `json:"state"`
	Reason  string `json:"reason"`
	Expires int64  `json:"expires"`
}

func workerPauses() map[string]workerPause {
	data, err := os.ReadFile(filepath.Join(env("PAIR_STATE_DIR", "/data"), "worker-pauses.json"))
	var entries map[string]workerPause
	if err != nil || json.Unmarshal(data, &entries) != nil {
		return map[string]workerPause{}
	}
	now := time.Now().Unix()
	for id, v := range entries {
		if v.Expires <= now || (v.State != "draining" && v.State != "paused" && v.State != "resuming") {
			delete(entries, id)
		}
	}
	return entries
}
