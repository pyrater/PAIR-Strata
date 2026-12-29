// SPDX-License-Identifier: Apache-2.0
package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"time"
)

type trial struct {
	Engine, Model            string
	Prefill, Decode, Seconds float64
	At                       int64
}
type basaltWorker struct {
	PairVersion  string `json:"PairVersion,omitempty"`
	Model, State string
	Remote       bool
	Until        int64
	Results      []trial
}

func basaltWorkers() map[string]basaltWorker {
	var all map[string]basaltWorker
	data, err := os.ReadFile(stateFile("basalt-workers"))
	if err != nil || json.Unmarshal(data, &all) != nil {
		return map[string]basaltWorker{}
	}
	for id, w := range all {
		if w.Until <= time.Now().Unix() {
			delete(all, id)
		}
	}
	return all
}
func controlBasalt(w http.ResponseWriter, q change) {
	v, ok := basaltWorkers()[q.Node]
	if !ok || !v.Remote || q.Node == "" || q.Confirm != q.Node || !(q.Mode == "start" && v.State == "off" || q.Mode == "stop" && v.State == "ready") {
		apiError(w, 409, "Check desktop permission and engine state")
		return
	}
	if _, blocked := workerPauses()[q.Node]; blocked {
		apiError(w, 409, "Worker paused")
		return
	}
	raw, _ := json.Marshal(map[string]any{"Mode": q.Mode, "Until": time.Now().Unix() + 20})
	if saveJSON(fmt.Sprintf("basalt-command-%x", sha256.Sum256([]byte(q.Node))), raw) != nil {
		apiError(w, 503, "Cannot save command")
		return
	}
	jsonResponse(w, 202, true)
}

// Benchmark seeds are only used until that worker and engine report real timings.
func seedProfiles(dst map[string]profile, workers map[string]basaltWorker, now int64) {
	for id, w := range workers {
		for _, r := range w.Results {
			if r.At < now-86400 || r.At > now+120 {
				continue
			}
			key := id
			if r.Engine == "basalt" {
				key += "#basalt"
			}
			key += fmt.Sprintf(":%x", sha256.Sum256([]byte(r.Model)))
			p := dst[key]
			if p.Prefill <= 0 {
				p.Prefill = r.Prefill
			}
			if p.Decode <= 0 {
				p.Decode = r.Decode
			}
			dst[key] = p
		}
	}
}
