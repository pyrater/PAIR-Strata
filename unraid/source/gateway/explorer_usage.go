// SPDX-License-Identifier: Apache-2.0
package main

import (
	"fmt"
	"net/url"
	"sort"
	"strings"
	"time"
)

func (c *capture) routing(id, engine, stats, retried string) {
	r := c.rec
	if a, b, ok := strings.Cut(id, ":"); ok && (engine == "" || engine == a) {
		engine = a
		id = b
	}
	r.Worker = explorerLabel(id, 128)
	r.Engine = explorerLabel(engine, 128)
	var model string
	if n, _ := fmt.Sscan(stats, &model, &r.Retries, &r.Affinity); n == 3 {
		r.Stats = true
		// The normal engine sends a digest, not a human-readable model.
		if len(model) != 64 && explorerLabel(model, 512) != "" {
			r.ActualModel, r.ActualModelSource = model, "facade stats"
		}
		if r.Model == "" && len(model) != 64 {
			r.Model = explorerLabel(model, 512)
		}
	}
	for _, raw := range strings.Split(retried, ",") {
		if v, e := url.QueryUnescape(raw); e == nil && v != "" && len(r.Retried) < 16 {
			r.Retried = append(r.Retried, explorerLabel(v, 128))
		}
	}
}

type clientBucket struct {
	At       int64 `json:"at"`
	Requests int   `json:"requests"`
	Tokens   int   `json:"tokens"`
}

type clientUsage struct {
	ClientID   string         `json:"clientId"`
	SourceIP   string         `json:"sourceIP"`
	KeyName    string         `json:"keyName"`
	AppID      string         `json:"appId"`
	UserName   string         `json:"userName"`
	LastActive int64          `json:"lastActive"`
	Tokens     int            `json:"tokens"`
	Trend      []clientBucket `json:"trend"`
	buckets    map[int64]int
}

func (v *explorerUsageRow) addClient(r *explorerRecord, width int64) {
	if v.clientUsage == nil {
		v.clientUsage = &clientUsage{ClientID: v.Key, SourceIP: r.SourceIP, KeyName: r.KeyName, AppID: r.AppID, UserName: r.UserName, buckets: make(map[int64]int)}
		if name := r.displayClient(); name != "" {
			v.Key = name
		}
		if v.Key == r.SourceIP {
			clients.Lock()
			label := clients.names[v.Key]
			clients.Unlock()
			if label.name != "" && label.until.After(time.Now()) {
				v.Key += " · " + explorerLabel(label.name, 253)
			}
		}
	}
	v.LastActive = max(v.LastActive, r.At, r.EndAt)
	v.Tokens += r.Input + r.Output
	at := r.At - r.At%width
	i, ok := v.buckets[at]
	if !ok {
		i = len(v.Trend)
		v.buckets[at] = i
		v.Trend = append(v.Trend, clientBucket{At: at})
	}
	v.Trend[i].Requests++
	v.Trend[i].Tokens += r.Input + r.Output
}

type explorerUsageRow struct {
	*clientUsage
	Key          string  `json:"key"`
	Requests     int     `json:"requests"`
	Errors       int     `json:"errors"`
	Retries      int     `json:"retries"`
	Stats        int     `json:"stats"`
	Input        int     `json:"input"`
	Output       int     `json:"output"`
	Cached       int     `json:"cached"`
	CacheSamples int     `json:"cacheSamples"`
	Duration     float64 `json:"avgDuration"`
	First        float64 `json:"avgTTFT"`
	Prefill      float64 `json:"prefill"`
	Decode       float64 `json:"decode"`
	Availability string  `json:"availability,omitempty"`
	counts       [4]int
}

func explorerUsage(since int64, group string) ([]explorerUsageRow, error) {
	rows, _, err := explorerSearch(explorerQuery{Since: since, MetaOnly: true})
	if err != nil {
		return nil, err
	}
	by := map[string]*explorerUsageRow{}
	width := int64(300)
	if group == "client" {
		span := time.Now().Unix() - since
		if since == 0 || span > 7*86400 {
			width = 86400
		} else if span > 3601 {
			width = 3600
		}
	}
	var pauses map[string]workerPause
	if group == "node" {
		pauses = workerPauses()
	}
	for _, r := range rows {
		var k string
		switch group {
		case "cluster":
			k = "Cluster"
		case "model":
			k = r.Model
		case "node":
			k = r.Worker
			if k != "" && r.Engine != "" {
				k = r.Engine + " / " + k
			}
		case "context":
			if r.Input > 0 {
				k = ">128K"
				for _, limit := range []int{2, 8, 32, 128} {
					if r.Input <= limit*1024 {
						k = fmt.Sprintf("≤%dK", limit)
						break
					}
				}
			}
		case "source":
			k = r.Source
		case "client":
			k = r.ClientID
			if k == "" {
				k = r.Client
			}
		case "trace":
			if r.Trace == "" {
				continue
			}
			k = r.Trace
		default:
			return nil, fmt.Errorf("unknown group")
		}
		if k == "" {
			k = "unknown"
		}
		if by[k] == nil {
			by[k] = &explorerUsageRow{Key: k}
		}
		v := by[k]
		if group == "client" {
			v.addClient(r, width)
		}
		if pause, ok := pauses[r.Worker]; ok {
			v.Availability = pause.State
		}
		v.Requests++
		if !r.OK {
			v.Errors++
		}
		if r.Stats {
			v.Stats++
			v.Retries += r.Retries
		}
		v.Input += r.Input
		v.Output += r.Output
		if r.Cached != nil {
			v.CacheSamples++
			v.Cached += *r.Cached
		}
		for i, x := range []float64{r.Duration, r.First, r.Prefill, r.Decode} {
			if x > 0 {
				v.counts[i]++
				avg := []*float64{&v.Duration, &v.First, &v.Prefill, &v.Decode}[i]
				*avg += (x - *avg) / float64(v.counts[i])
			}
		}
	}
	out := make([]explorerUsageRow, 0, len(by))
	for _, v := range by {
		if group == "client" {
			sort.Slice(v.Trend, func(i, j int) bool { return v.Trend[i].At < v.Trend[j].At })
			v.buckets = nil
		}
		out = append(out, *v)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Requests == out[j].Requests {
			if group == "client" && out[i].Key == out[j].Key {
				return out[i].ClientID < out[j].ClientID
			}
			return out[i].Key < out[j].Key
		}
		return out[i].Requests > out[j].Requests
	})
	return out, nil
}
