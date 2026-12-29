package main

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

var serviceLock sync.Mutex
var versions = map[string]string{
	"nvpair-cluster-manager":  "1.2.3",
	"nvpair-engine-manager":   "0.30.2",
	"nvpair-errors":           "0.8.1",
	"nvpair-job-scheduler":    "0.6.3",
	"nvpair-manual-nodes":     "0.13.2",
	"nvpair-node-info":        "0.14.4",
	"nvpair-node-scanner":     "0.23.4",
	"nvpair-node-settings":    "1.0.8",
	"nvpair-proxy":            "1.6.3",
	"nvpair-ui-broker":        "1.10.1",
	"nvpair-workload-manager": "0.15.5",
}

func levelFile() string        { return filepath.Join(env("PAIR_STATE_DIR", "/data"), "broker-level") }
func validLevel(v string) bool { return v == "debug" || v == "info" || v == "warn" || v == "error" }
func savedLevel() string {
	d, _ := os.ReadFile(levelFile())
	v := strings.TrimSpace(string(d))
	if validLevel(v) {
		return v
	}
	return "info"
}
func service(w http.ResponseWriter, b caller, q change, ctx context.Context) {
	serviceLock.Lock()
	defer serviceLock.Unlock()
	test, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	if q.Action == "log-level" {
		if !validLevel(q.Level) {
			apiError(w, 400, "Invalid level")
			return
		}
		file, err := os.CreateTemp(filepath.Dir(levelFile()), ".broker-level-*")
		if err != nil {
			apiError(w, 500, "Unable to save log level")
			return
		}
		defer os.Remove(file.Name())
		_, err = file.WriteString(q.Level)
		closeErr := file.Close()
		if err != nil || closeErr != nil {
			apiError(w, 500, "Write failed")
			return
		}
		if _, err = b.rpc(test, "log/set-level", map[string]string{"level": q.Level}); err != nil {
			apiError(w, 502, "Broker rejected level")
			return
		}
		if os.Rename(file.Name(), levelFile()) != nil {
			apiError(w, 500, "Level applied for this session only")
			return
		}
	}
	var status struct {
		Ready bool `json:"ready"`
		Port  int  `json:"port"`
	}
	raw, err := b.rpc(test, "strata-proxy:get-status", nil)
	if err != nil || json.Unmarshal(raw, &status) != nil {
		apiError(w, 503, "Strata proxy unavailable")
		return
	}
	jsonResponse(w, 200, map[string]any{"version": version, "components": versions, "level": savedLevel(), "proxy": status})
}
