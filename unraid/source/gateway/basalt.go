// SPDX-License-Identifier: Apache-2.0
package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"slices"
	"sync"
	"time"
)

type trial struct {
	Engine, Model            string
	Prefill, Decode, Seconds float64
	At                       int64
}
type basaltWorker struct {
	Preset                                    *presetOptions
	Probe, ProbeID                            string
	Caps                                      []modelCap
	UpdateSession, UpdatePhase, LatestVersion string
	PairVersion                               string `json:"PairVersion,omitempty"`
	Model, State                              string
	Remote                                    bool
	Until                                     int64
	Results                                   []trial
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

var desktopMutex sync.Mutex

type updateRequest struct {
	Node, Session, Target string
	Until                 int64
}

var releaseNumber = regexp.MustCompile(`^[0-9]{1,6}\.[0-9]{1,6}\.[0-9]{1,6}$`)

func newerRelease(next, old string) bool {
	if !releaseNumber.MatchString(next) || !releaseNumber.MatchString(old) {
		return false
	}
	var a, b [3]int
	fmt.Sscanf(next, "%d.%d.%d", &a[0], &a[1], &a[2])
	fmt.Sscanf(old, "%d.%d.%d", &b[0], &b[1], &b[2])
	return slices.Compare(a[:], b[:]) > 0
}
func requestDesktopUpdate(w http.ResponseWriter, q change) {
	desktopMutex.Lock()
	defer desktopMutex.Unlock()
	workers := basaltWorkers()
	v, ok := workers[q.Node]
	if !ok || q.Node == "" || q.Confirm != q.Node || len(v.UpdateSession) != 32 || !newerRelease(q.Mode, v.PairVersion) || (q.Mode != desktopVersion && q.Mode != v.LatestVersion) || v.State == "benchmark" || v.State == "starting" {
		apiError(w, 409, "Refresh the card and check desktop version and availability")
		return
	}
	for _, peer := range workers {
		if slices.Contains([]string{"checking", "downloading", "waiting", "installing"}, peer.UpdatePhase) {
			apiError(w, 409, "Another desktop update is running")
			return
		}
	}
	now := time.Now().Unix()
	var prior updateRequest
	for _, suffix := range []string{"", ".sent"} {
		if b, e := os.ReadFile(stateFile("desktop-update") + suffix); e == nil && json.Unmarshal(b, &prior) == nil && prior.Until > now {
			apiError(w, 409, "A desktop update is already queued")
			return
		}
	}
	raw, _ := json.Marshal(updateRequest{q.Node, v.UpdateSession, q.Mode, now + 25})
	if saveJSON("desktop-update", raw) != nil {
		apiError(w, 503, "Cannot queue update")
		return
	}
	jsonResponse(w, 202, true)
}

// Only paired workers can place a short-lived probe marker in the live inventory.
// Never send a client-supplied port, prompt, URL, or launch option to the desktop.
func requestProbe(w http.ResponseWriter, q change) {
	desktopMutex.Lock()
	defer desktopMutex.Unlock()
	v, ok := basaltWorkers()[q.Node]
	if !ok || q.Node == "" || q.Confirm != q.Node || len(v.Caps) == 0 || v.Probe == "" || v.Probe == "testing" || v.UpdatePhase != "idle" || v.State == "benchmark" || v.State == "starting" {
		apiError(w, 409, "Wait for an idle 2.8.2 worker with a loaded model")
		return
	}
	if _, paused := workerPauses()[q.Node]; paused {
		apiError(w, 409, "Worker paused")
		return
	}
	index := -1
	for i, c := range v.Caps {
		if c.Engine == q.Engine && c.Model == q.Model && c.canTest(q.Mode) {
			index = i
			break
		}
	}
	if index < 0 {
		apiError(w, 409, "This test requires a current worker and an eligible loaded model")
		return
	}
	name := fmt.Sprintf("test-caps-%x", sha256.Sum256([]byte(q.Node)))
	now := time.Now().Unix()
	var prior struct{ Until int64 }
	if raw, err := os.ReadFile(stateFile(name)); err == nil && json.Unmarshal(raw, &prior) == nil && prior.Until > now {
		apiError(w, 409, "Test already requested")
		return
	}
	id := fmt.Sprintf("%d:%s:%d", index, q.Mode, time.Now().UnixNano())
	raw, _ := json.Marshal(map[string]any{"ID": id, "Index": index, "Key": q.Mode, "Until": now + 30, "Session": v.UpdateSession, "Caps": v.Caps})
	if v.UpdateSession == "" || saveJSON(name, raw) != nil {
		apiError(w, 503, "Cannot schedule test")
		return
	}
	jsonResponse(w, 202, map[string]string{"id": id})
}

func editBasalt(w http.ResponseWriter, q change) {
	desktopMutex.Lock()
	defer desktopMutex.Unlock()
	v, ok := basaltWorkers()[q.Node]
	_, paused := workerPauses()[q.Node]
	p := q.Preset
	if !ok || paused || q.Node == "" || q.Node != q.Confirm || !v.Remote || v.UpdateSession == "" || v.UpdatePhase != "idle" || v.Probe == "testing" || v.State != q.Mode || (v.State != "ready" && v.State != "off") || v.Preset == nil || v.Preset.Status == "applying" || p == nil || !p.valid() || p.Revision != v.Preset.Revision || p.Status != "" || p.Vision == "keep" && p.Running == 0 && p.Context == 0 {
		apiError(w, 409, "Check settings and reload this idle managed worker")
		return
	}
	name := fmt.Sprintf("basalt-preset-%x", sha256.Sum256([]byte(q.Node)))
	var prior struct{ Until int64 }
	if b, e := os.ReadFile(stateFile(name)); e == nil && json.Unmarshal(b, &prior) == nil && prior.Until > time.Now().Unix() {
		apiError(w, 409, "A preset change is pending")
		return
	}
	raw, _ := json.Marshal(map[string]any{"Until": time.Now().Unix() + 20, "Session": v.UpdateSession, "State": v.State, "Preset": p})
	if saveJSON(name, raw) != nil {
		apiError(w, 503, "Cannot write preset request")
		return
	}
	jsonResponse(w, 202, true)
}
