// SPDX-License-Identifier: Apache-2.0
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type startedKey struct{}
type totals struct {
	At                                                                                                                             int64
	ID                                                                                                                             string
	Requests, Retries, Affinity, Failures, Input, Output, Cached, CacheReports, Usage, Streams, Prefills, Decodes, Samples, Paused int
	Prefill, Decode, First, GPU, VRAM                                                                                              float64
}
type profile struct {
	Prefill, Decode float64
	At              int64
}
type archive struct {
	Buckets map[int64]map[string]*totals
	Rates   map[string]profile
}

var perf = struct {
	sync.Mutex
	archive
	Loaded map[string][]string
	At     int64
}{archive: archive{make(map[int64]map[string]*totals), make(map[string]profile)}}

func stateFile(name string) string {
	return filepath.Join(env("PAIR_STATE_DIR", "/data"), name+".json")
}
func saveJSON(name string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(stateFile(name)), "."+name+"-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	e := f.Close()
	if err != nil {
		return err
	}
	if e != nil {
		return e
	}
	return os.Rename(f.Name(), stateFile(name))
}
func bucket(id string, now int64) *totals {
	at := now - now%300
	if perf.Buckets[at] == nil {
		perf.Buckets[at] = map[string]*totals{}
	}
	if perf.Buckets[at][id] == nil {
		perf.Buckets[at][id] = &totals{At: at, ID: id}
	}
	return perf.Buckets[at][id]
}
func (o *observation) record(ok bool) {
	if requestPolicy(o.ctx).Level == "off" {
		return
	}
	perf.Lock()
	defer perf.Unlock()
	now := time.Now().Unix()
	v := bucket(o.id, now)
	v.Retries += o.retries
	if !ok {
		v.Failures++
		return
	}
	v.Requests++
	if o.affinity {
		v.Affinity++
	}
	if o.first > 0 {
		v.First += o.first
		v.Streams++
	}
	if o.input+o.output > 0 {
		v.Usage++
		v.Input += o.input
		v.Output += o.output
	}
	if o.cached != nil {
		v.CacheReports++
		v.Cached += int(*o.cached)
	}
	if o.sample.Prefill > 0 {
		v.Prefills++
		v.Prefill += o.sample.Prefill
	}
	if o.sample.Decode > 0 {
		v.Decodes++
		v.Decode += o.sample.Decode
	}
	if len(o.model) != 64 || o.sample.Prefill+o.sample.Decode <= 0 {
		return
	}
	id := o.id
	switch o.engine {
	case "ollama", "lmstudio", "llamacpp", "vllm":
		id += "#" + o.engine
	}
	key := id + ":" + o.model
	prev := perf.Rates[key]
	smooth := func(old, n float64) float64 {
		if n <= 0 {
			return old
		}
		if old <= 0 {
			return n
		}
		return old*.75 + n*.25
	}
	if prev.At > 0 || len(perf.Rates) < 2048 {
		perf.Rates[key] = profile{smooth(prev.Prefill, o.sample.Prefill), smooth(prev.Decode, o.sample.Decode), now}
	}
}
func performance(w http.ResponseWriter, r *http.Request) {
	span := map[string]int64{"1h": 3600, "24h": 86400, "7d": 604800, "30d": 2592000}[r.URL.Query().Get("range")]
	if span == 0 {
		apiError(w, 400, "Choose a time range")
		return
	}
	now := time.Now().Unix()
	step := max(int64(300), span/96)
	rows := map[int64]map[string]*totals{}
	perf.Lock()
	for at, group := range perf.Buckets {
		if at < now-span || at > now {
			continue
		}
		slot := at - at%step
		if rows[slot] == nil {
			rows[slot] = map[string]*totals{}
		}
		for id, v := range group {
			a := rows[slot][id]
			if a == nil {
				a = &totals{At: slot, ID: id}
				rows[slot][id] = a
			}
			a.Requests += v.Requests
			a.Failures += v.Failures
			a.Retries += v.Retries
			a.Affinity += v.Affinity
			a.Input += v.Input
			a.Output += v.Output
			a.Cached += v.Cached
			a.CacheReports += v.CacheReports
			a.Usage += v.Usage
			a.Streams += v.Streams
			a.Prefills += v.Prefills
			a.Decodes += v.Decodes
			a.Samples += v.Samples
			a.Paused += v.Paused
			a.Prefill += v.Prefill
			a.Decode += v.Decode
			a.First += v.First
			a.GPU += v.GPU
			a.VRAM += v.VRAM
		}
	}
	perf.Unlock()
	jsonResponse(w, 200, map[string]any{"rows": rows, "now": now, "step": step, "span": span})
}

type inventory struct {
	Nodes []struct {
		ID, HostUUID, IdentityVerification string
		LoadedByEngine, ModelsByEngine     struct{ Strata, Ollama, LMStudio, LlamaCPP, VLLM []string }
		Info                               struct {
			TelemetryValid bool
			MsSince        int64
			GPUs           []struct {
				IdleMeasured, EmptyMeasured bool
				Util                        *float64 `json:"utilization_percent"`
				Used                        *float64 `json:"vram_used_bytes"`
				Total                       float64  `json:"vram_bytes"`
			}
		}
	}
}

func discover(ctx context.Context, b caller) (inventory, bool) {
	var d inventory
	raw, e := b.rpc(ctx, "discovery:get-nodes", nil)
	ok := e == nil && json.Unmarshal(raw, &d) == nil && d.Nodes != nil
	return d, ok
}
func sampleCluster(b caller, sample bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	d, ok := discover(ctx, b)
	if !ok {
		return
	}
	paused := workerPauses()
	perf.Lock()
	defer perf.Unlock()
	perf.At = time.Now().Unix()
	perf.Loaded = map[string][]string{}
	seen := map[string]bool{}
	for _, n := range d.Nodes {
		if n.IdentityVerification != "pinned" && n.IdentityVerification != "local" {
			continue
		}
		id := n.HostUUID
		if id == "" {
			id = n.ID
		}
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		for e, items := range map[string][]string{"ollama": n.LoadedByEngine.Ollama, "lmstudio": n.LoadedByEngine.LMStudio, "llamacpp": n.LoadedByEngine.LlamaCPP, "vllm": n.LoadedByEngine.VLLM} {
			if items != nil {
				perf.Loaded[id+"#"+e] = items
			}
		}
		if n.ModelsByEngine.Strata != nil || n.LoadedByEngine.Strata != nil {
			perf.Loaded[id] = n.LoadedByEngine.Strata
		}
		if !sample {
			continue
		}
		if _, yes := paused[id]; yes {
			bucket(id, perf.At).Paused++
		}
		if !n.Info.TelemetryValid || n.Info.MsSince > 30000 || len(n.Info.GPUs) == 0 {
			continue
		}
		g := n.Info.GPUs[0]
		if g.Util == nil && g.IdleMeasured {
			g.Util = new(float64)
		}
		if g.Used == nil && g.EmptyMeasured {
			g.Used = new(float64)
		}
		if g.Total <= 0 || g.Util == nil || g.Used == nil || *g.Used < 0 || *g.Used > g.Total || *g.Util < 0 || *g.Util > 100 {
			continue
		}
		v := bucket(id, perf.At)
		v.Samples++
		v.GPU += *g.Util
		v.VRAM += 100 * *g.Used / g.Total
	}
}

var diskMu sync.Mutex

func archiveDay(day int64) string { return fmt.Sprintf("performance-%d", day) }
func loadPerformance() {
	perf.Buckets = make(map[int64]map[string]*totals)
	today := time.Now().Unix() / 86400
	for day := today - 30; day <= today; day++ {
		var part map[int64]map[string]*totals
		if raw, e := os.ReadFile(stateFile(archiveDay(day))); e == nil && json.Unmarshal(raw, &part) == nil {
			for k, v := range part {
				if k/86400 == day {
					perf.Buckets[k] = v
				}
			}
		}
	}
	paths, _ := filepath.Glob(stateFile("performance-*"))
	for _, path := range paths {
		var day int64
		if _, e := fmt.Sscanf(filepath.Base(path), "performance-%d.json", &day); e == nil && day < today-30 && path == stateFile(archiveDay(day)) {
			os.Remove(path)
		}
	}

	var history archive
	raw, e := os.ReadFile(stateFile("performance"))
	if e == nil && json.Unmarshal(raw, &history) == nil && history.Buckets != nil && history.Rates != nil {
		perf.Rates = history.Rates
	}
}
func persistPerformance(full bool) error {
	diskMu.Lock()
	defer diskMu.Unlock()
	now := time.Now().Unix()
	perf.Lock()
	for k, v := range perf.Rates {
		if now-v.At > 86400 {
			delete(perf.Rates, k)
		}
	}
	for k := range perf.Buckets {
		if now-k > 2592000 {
			delete(perf.Buckets, k)
		}
	}
	rates := make(map[string]profile)
	for k, v := range perf.Rates {
		rates[k] = v
	}
	seedProfiles(rates, basaltWorkers(), now)
	forecast, _ := json.Marshal(map[string]any{"Rates": rates, "Loaded": perf.Loaded, "At": perf.At})
	var raw []byte
	shards := map[int64][]byte{}
	if full {
		raw, _ = json.Marshal(archive{Rates: perf.Rates, Buckets: map[int64]map[string]*totals{}})
		for day := (now - 120) / 86400; day <= now/86400; day++ {
			part := map[int64]map[string]*totals{}
			for k, v := range perf.Buckets {
				if k/86400 == day {
					part[k] = v
				}
			}
			if len(part) > 0 {
				shards[day], _ = json.Marshal(part)
			}
		}
	}

	perf.Unlock()
	if full && len(raw) > 0 {
		os.Remove(stateFile(archiveDay(now/86400 - 31)))
		for day, part := range shards {
			if e := saveJSON(archiveDay(day), part); e != nil {
				return e
			}
		}
		if e := saveJSON("performance", raw); e != nil {
			return e
		}
	}
	return saveJSON("forecast", forecast)
}
func monitor(b caller) {
	tick := time.NewTicker(10 * time.Second)
	defer tick.Stop()
	for i := 0; ; i++ {
		sampleCluster(b, i%6 == 0)
		if err := persistPerformance(i%6 == 0); err != nil {
			println("Cannot save PAIR performance data", err.Error())
		}
		<-tick.C
	}
}

// Serialize with periodic writes. Only clear the exact series, never its
// sibling engine, the live worker or routing profiles.
func clearHistory(id string) error {
	diskMu.Lock()
	defer diskMu.Unlock()
	today := time.Now().Unix() / 86400
	pending := map[string][]byte{}
	for day := today - 30; day <= today; day++ {
		name := archiveDay(day)
		raw, err := os.ReadFile(stateFile(name))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		var part map[int64]map[string]json.RawMessage
		if err = json.Unmarshal(raw, &part); err != nil {
			return err
		}
		changed := false
		for k, group := range part {
			if _, ok := group[id]; ok {
				delete(group, id)
				changed = true
				if len(group) == 0 {
					delete(part, k)
				}
			}
		}
		if changed {
			if pending[name], err = json.Marshal(part); err != nil {
				return err
			}
		}
	}
	for name, data := range pending {
		if err := saveJSON(name, data); err != nil {
			return err
		}
	}
	perf.Lock()
	defer perf.Unlock()
	for k, group := range perf.Buckets {
		delete(group, id)
		if len(group) == 0 {
			delete(perf.Buckets, k)
		}
	}
	return nil
}
