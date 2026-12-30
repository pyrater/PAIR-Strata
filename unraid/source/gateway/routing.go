// SPDX-License-Identifier: Apache-2.0
package main

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
)

type routeSettings struct {
	Tasks      queuePolicy `json:"tasks"`
	CacheAware bool        `json:"cacheAware"`
	Mode       string      `json:"mode"`
	Order      []string    `json:"order"`
}

func manageRouting(w http.ResponseWriter, q change) {
	dir := env("PAIR_STATE_DIR", "/data")
	path := filepath.Join(dir, "routing.json")
	cfg := routeSettings{Tasks: defaultTasks(), Mode: "smart", Order: []string{}, CacheAware: true}
	if q.Action == "routing" {
		data, e := os.ReadFile(path)
		if !os.IsNotExist(e) && (e != nil || json.Unmarshal(data, &cfg) != nil) {
			apiError(w, 500, "Cannot read routing.json")
			return
		}
	} else {
		if (q.Mode != "smart" && q.Mode != "automatic" && q.Mode != "preferred" && q.Mode != "fixed") || len(q.Order) > 256 || (q.Mode == "fixed" && len(q.Order) == 0) {
			apiError(w, 400, "Invalid routing mode or worker count")
			return
		}
		valid := regexp.MustCompile("^[a-zA-Z0-9_.:-]{1,128}$")
		seen := map[string]bool{}
		for _, id := range q.Order {
			if !valid.MatchString(id) || seen[id] {
				apiError(w, 400, "Invalid or duplicate worker")
				return
			}
			seen[id] = true
		}
		// Older clients and dashboard card reorders can omit the preference.
		if data, err := os.ReadFile(path); err == nil {
			if json.Unmarshal(data, &cfg) != nil {
				apiError(w, 500, "Cannot read routing.json")
				return
			}
		} else if !os.IsNotExist(err) {
			apiError(w, 500, "Cannot read routing.json")
			return
		}
		if q.CacheAware != nil {
			cfg.CacheAware = *q.CacheAware
		}
		if q.Tasks != nil {
			if !q.Tasks.valid() {
				apiError(w, 400, "Queue wait must be 1–3600 seconds and capacity 1–200 requests")
				return
			}
			cfg.Tasks = *q.Tasks
		}
		cfg.Mode, cfg.Order = q.Mode, q.Order
		file, e := os.CreateTemp(dir, ".routing-*")
		if e == nil {
			defer os.Remove(file.Name())
			e = json.NewEncoder(file).Encode(cfg)
			if err := file.Close(); e == nil {
				e = err
			}
			if e == nil {
				e = os.Rename(file.Name(), path)
			}
		}
		if e != nil {
			apiError(w, 500, "Unable to save routing settings")
			return
		}
	}
	jsonResponse(w, 200, cfg)
}
